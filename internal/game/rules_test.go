package game

import (
	"math"
	"testing"

	"github.com/wongpinter/karambol/physics"
)

func collisionEvent(t float64, a, b int) physics.Event {
	return physics.Event{Time: t, Type: physics.EventBallCollision, BallID: a, OtherBallID: b, PocketID: -1, CushionID: -1}
}

func cushionEvent(t float64, ball int) physics.Event {
	return physics.Event{Time: t, Type: physics.EventCushionHit, BallID: ball, OtherBallID: -1, PocketID: -1, CushionID: 0}
}

func TestFactsFromResultCountsCueCushionsBeforeSecondBall(t *testing.T) {
	res := physics.Result{Events: []physics.Event{
		{Time: 0, Type: physics.EventCueStrike, BallID: BallWhite, OtherBallID: -1, PocketID: -1, CushionID: -1},
		cushionEvent(0.5, BallWhite),
		cushionEvent(0.9, BallYellow), // other ball's cushion does not count
		collisionEvent(1.0, BallWhite, BallRed),
		cushionEvent(1.4, BallWhite),
		cushionEvent(1.9, BallWhite),
		collisionEvent(2.0, BallWhite, BallYellow),
		cushionEvent(2.5, BallWhite), // after the second object ball: does not count
		collisionEvent(2.8, BallRed, BallYellow),
	}}
	facts := FactsFromResult(res, BallWhite)
	if facts.FirstContactID != BallRed {
		t.Fatalf("first contact = %d, want red", facts.FirstContactID)
	}
	if facts.ObjectBallsHit != 2 {
		t.Fatalf("object balls hit = %d, want 2", facts.ObjectBallsHit)
	}
	if facts.CushionsBeforeSecond != 3 {
		t.Fatalf("cushions before second = %d, want 3", facts.CushionsBeforeSecond)
	}
	if facts.CushionsTotal != 4 {
		t.Fatalf("cushions total = %d, want 4", facts.CushionsTotal)
	}
	if len(facts.Contacts) != 2 || facts.Contacts[0] != BallRed || facts.Contacts[1] != BallYellow {
		t.Fatalf("contacts = %v, want [red yellow]", facts.Contacts)
	}
}

func TestFactsFromResultZeroCushionsAndMisses(t *testing.T) {
	direct := physics.Result{Events: []physics.Event{
		collisionEvent(1.0, BallWhite, BallYellow),
		collisionEvent(1.5, BallWhite, BallRed),
		cushionEvent(2.0, BallWhite),
	}}
	facts := FactsFromResult(direct, BallWhite)
	if facts.CushionsBeforeSecond != 0 {
		t.Fatalf("direct cannon cushions = %d, want 0", facts.CushionsBeforeSecond)
	}
	miss := physics.Result{Events: []physics.Event{
		cushionEvent(0.5, BallWhite),
		cushionEvent(1.5, BallWhite),
	}}
	missFacts := FactsFromResult(miss, BallWhite)
	if missFacts.FirstContactID != -1 || missFacts.ObjectBallsHit != 0 {
		t.Fatalf("miss facts = %+v, want no contact", missFacts)
	}
	if missFacts.CushionsBeforeSecond != 2 {
		t.Fatalf("miss cushions = %d, want 2", missFacts.CushionsBeforeSecond)
	}
}

func TestEvaluateShotFactsDisciplines(t *testing.T) {
	cannon := func(cushions int) ShotFacts {
		return ShotFacts{FirstContactID: BallRed, ObjectBallsHit: 2, CushionsBeforeSecond: cushions, Contacts: []int{BallRed, BallYellow}}
	}
	cases := []struct {
		name    string
		d       Discipline
		facts   ShotFacts
		opening bool
		outcome OutcomeKind
		foul    bool
		miss    bool
		scored  bool
	}{
		{"bebas direct", DisciplineBebas, cannon(0), false, OutcomePoint, false, false, true},
		{"satu no cushion", DisciplineSatu, cannon(0), false, OutcomeFoulCushion, true, false, false},
		{"satu one cushion", DisciplineSatu, cannon(1), false, OutcomePoint, false, false, true},
		{"tiga two cushions", DisciplineTiga, cannon(2), false, OutcomeFoulCushion, true, false, false},
		{"tiga three cushions", DisciplineTiga, cannon(3), false, OutcomePoint, false, false, true},
		{"tiga four cushions", DisciplineTiga, cannon(4), false, OutcomePoint, false, false, true},
		{"miss no ball", DisciplineBebas, ShotFacts{FirstContactID: -1}, false, OutcomeMiss, false, true, false},
		{"miss one ball", DisciplineTiga, ShotFacts{FirstContactID: BallRed, ObjectBallsHit: 1, CushionsBeforeSecond: 5}, false, OutcomeMiss, false, true, false},
		{"opening wrong ball", DisciplineBebas, ShotFacts{FirstContactID: BallYellow, ObjectBallsHit: 2, CushionsBeforeSecond: 0}, true, OutcomeFoulOpening, true, false, false},
		{"opening no contact", DisciplineBebas, ShotFacts{FirstContactID: -1}, true, OutcomeFoulOpening, true, false, false},
		{"opening red first", DisciplineTiga, cannon(3), true, OutcomePoint, false, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := EvaluateShotFacts(tc.facts, tc.d, tc.opening)
			if v.Outcome != tc.outcome {
				t.Errorf("outcome = %q, want %q", v.Outcome, tc.outcome)
			}
			if v.Foul != tc.foul || v.Miss != tc.miss || v.Scored != tc.scored {
				t.Errorf("flags foul/miss/scored = %v/%v/%v, want %v/%v/%v",
					v.Foul, v.Miss, v.Scored, tc.foul, tc.miss, tc.scored)
			}
			if v.Required != tc.d.RequiredCushions() {
				t.Errorf("required = %d, want %d", v.Required, tc.d.RequiredCushions())
			}
			if v.Scored && v.Points != 1 {
				t.Errorf("points = %d, want 1", v.Points)
			}
			if v.Message == "" {
				t.Error("verdict has no call-out message")
			}
		})
	}
}

func TestOpeningLayoutMatchesUMB(t *testing.T) {
	table := NewCaromTable()
	if len(table.Initial) != 3 {
		t.Fatalf("initial balls = %d, want 3", len(table.Initial))
	}
	byID := map[int]physics.Ball{}
	for _, b := range table.Initial {
		byID[b.ID] = b
	}
	white, yellow, red := byID[BallWhite], byID[BallYellow], byID[BallRed]
	if white.Label != "white" || yellow.Label != "yellow" || red.Label != "red" {
		t.Errorf("labels = %q/%q/%q", white.Label, yellow.Label, red.Label)
	}
	if math.Abs(red.Pos.X-0.712) > 1e-9 || red.Pos.Y != 0 {
		t.Errorf("red on top spot = %v, want (0.712, 0)", red.Pos)
	}
	if math.Abs(yellow.Pos.X+0.712) > 1e-9 || yellow.Pos.Y != 0 {
		t.Errorf("yellow on bottom spot = %v, want (-0.712, 0)", yellow.Pos)
	}
	if math.Abs(white.Pos.X+0.712) > 1e-9 || math.Abs(math.Abs(white.Pos.Y)-0.1825) > 1e-9 {
		t.Errorf("white on starting spot = %v, want (-0.712, +/-0.1825)", white.Pos)
	}
	// No ball may overlap another at the draw.
	for i := 0; i < len(table.Initial); i++ {
		for j := i + 1; j < len(table.Initial); j++ {
			if table.Initial[i].Pos.Dist(table.Initial[j].Pos) < 2*table.Profile.BallRadius {
				t.Errorf("balls %d and %d overlap", table.Initial[i].ID, table.Initial[j].ID)
			}
		}
	}
	// All balls inside the cushion faces.
	hl, hw := table.Profile.Length/2, table.Profile.Width/2
	for _, b := range table.Initial {
		if math.Abs(b.Pos.X) > hl-table.Profile.BallRadius || math.Abs(b.Pos.Y) > hw-table.Profile.BallRadius {
			t.Errorf("ball %d at %v outside the bed", b.ID, b.Pos)
		}
	}
}

func TestMatchTurnFlowOnline(t *testing.T) {
	m := NewMatch(DisciplineBebas, 2, "alice", "bob")
	st := m.State()
	if st.TurnPlayerID != "alice" || st.Scores["alice"] != 0 || st.Innings["alice"] != 1 || st.Innings["bob"] != 0 {
		t.Fatalf("initial state = %+v", st)
	}
	if !st.OpeningPending || st.RequiredCushions != 0 {
		t.Fatalf("opening/required = %v/%d", st.OpeningPending, st.RequiredCushions)
	}
	if m.CueBallFor("alice") != BallWhite || m.CueBallFor("bob") != BallYellow {
		t.Fatal("players must own white and yellow respectively")
	}

	// Alice scores the opening cannon: she keeps the table and leads 1-0.
	score(m, "alice", true)
	st = m.State()
	if st.Scores["alice"] != 1 || st.TurnPlayerID != "alice" || st.Innings["bob"] != 0 {
		t.Fatalf("after score: %+v", st)
	}
	if st.CurrentRun != 1 || st.HighRun["alice"] != 1 || st.OpeningPending {
		t.Fatalf("after score run/opening: %+v", st)
	}

	// Alice misses: Bob takes over with one inning.
	missTurn(m, "alice")
	st = m.State()
	if st.TurnPlayerID != "bob" || st.Innings["bob"] != 1 || st.CurrentRun != 0 {
		t.Fatalf("after miss: %+v", st)
	}

	// Bob scores twice and reaches the target of 2.
	score(m, "bob", true)
	score(m, "bob", true)
	st = m.State()
	if st.WinnerID != "bob" || st.Scores["bob"] != 2 || st.HighRun["bob"] != 2 {
		t.Fatalf("after win: %+v", st)
	}
	if _, err := m.ApplyShot("bob", physics.ShotInput{Angle: 0, CueSpeed: 2}); err != ErrMatchOver {
		t.Fatalf("apply after win err = %v, want ErrMatchOver", err)
	}
}

func TestMatchFoulPassesTurnWithoutPenalty(t *testing.T) {
	m := NewMatch(DisciplineTiga, 20, "alice", "bob")
	m.applyResult("alice", physics.Result{Balls: m.Balls()}, EvaluateShotFacts(ShotFacts{
		FirstContactID: BallRed, ObjectBallsHit: 2, CushionsBeforeSecond: 2,
		Contacts: []int{BallRed, BallYellow},
	}, DisciplineTiga, true))
	st := m.State()
	if st.TurnPlayerID != "bob" {
		t.Fatalf("turn = %s, want bob", st.TurnPlayerID)
	}
	if st.Scores["alice"] != 0 || st.Scores["bob"] != 0 {
		t.Fatalf("foul must not award points: %v", st.Scores)
	}
	if st.Innings["bob"] != 1 || st.CurrentRun != 0 {
		t.Fatalf("after foul innings/run = %+v/%d", st.Innings, st.CurrentRun)
	}
	// Bob's opening requirement is gone: the opening rule applies only to
	// the match's first stroke.
	m.applyResult("bob", physics.Result{Balls: m.Balls()}, EvaluateShotFacts(ShotFacts{
		FirstContactID: BallYellow, ObjectBallsHit: 2, CushionsBeforeSecond: 3,
		Contacts: []int{BallWhite, BallRed},
	}, DisciplineTiga, false))
	if got := m.Score("bob"); got != 1 {
		t.Fatalf("bob score = %d, want 1", got)
	}
	if m.WinnerID() != "" {
		t.Fatal("match ended early")
	}
}

func TestMatchOpeningRequiresRedFirst(t *testing.T) {
	m := NewMatch(DisciplineBebas, 10, "alice", "bob")
	m.applyResult("alice", physics.Result{Balls: m.Balls()}, EvaluateShotFacts(ShotFacts{
		FirstContactID: BallYellow, ObjectBallsHit: 2, CushionsBeforeSecond: 0,
		Contacts: []int{BallYellow, BallRed},
	}, DisciplineBebas, true))
	st := m.State()
	if st.TurnPlayerID != "bob" || st.Scores["alice"] != 0 {
		t.Fatalf("opening foul state: %+v", st)
	}
}

func TestTurnTimeoutPassesTurn(t *testing.T) {
	m := NewMatch(DisciplineSatu, 10, "alice", "bob")
	m.TurnTimeout("Waktu habis.")
	st := m.State()
	if st.TurnPlayerID != "bob" || st.Innings["bob"] != 1 || st.OpeningPending {
		t.Fatalf("timeout state = %+v", st)
	}
	if st.Scores["alice"] != 0 || st.Scores["bob"] != 0 {
		t.Fatal("timeout must not award points")
	}
}

func TestSoloPracticeRetryAndReset(t *testing.T) {
	m := NewSoloMatch(DisciplineSatu, "solo")
	if !m.Solo() || m.Target() != 0 {
		t.Fatal("solo match setup wrong")
	}
	if m.CueBallFor("solo") != BallWhite || m.CueBallFor("other") != -1 {
		t.Fatal("solo cue ball must be white")
	}
	before := m.Balls()

	// A made cannon: score, run, and continuing turn.
	m.applyResult("solo", physics.Result{Balls: before}, EvaluateShotFacts(ShotFacts{
		FirstContactID: BallRed, ObjectBallsHit: 2, CushionsBeforeSecond: 1,
		Contacts: []int{BallRed, BallYellow},
	}, DisciplineSatu, true))
	st := m.State()
	if st.Scores["solo"] != 1 || st.CurrentRun != 1 || !st.CanRetry || st.TurnPlayerID != "solo" {
		t.Fatalf("solo after score: %+v", st)
	}

	// A miss: run resets but the solo player stays at the table.
	m.applyResult("solo", physics.Result{Balls: before}, EvaluateShotFacts(ShotFacts{FirstContactID: -1}, DisciplineSatu, false))
	st = m.State()
	if st.CurrentRun != 0 || st.Scores["solo"] != 1 || st.TurnPlayerID != "solo" || st.ShotCount != 2 {
		t.Fatalf("solo after miss: %+v", st)
	}

	// Retry restores the pre-shot table and stats.
	if err := m.RetryLastShot(); err != nil {
		t.Fatal(err)
	}
	st = m.State()
	if st.ShotCount != 1 || st.Scores["solo"] != 1 || st.CurrentRun != 1 {
		t.Fatalf("after retry: %+v", st)
	}
	if err := m.RetryLastShot(); err != nil {
		t.Fatalf("second retry: %v", err)
	}

	if err := m.ResetTable(); err != nil {
		t.Fatal(err)
	}
	st = m.State()
	if st.ShotCount != 0 || st.Scores["solo"] != 0 || st.HighRun["solo"] != 0 || !st.OpeningPending || st.CanRetry {
		t.Fatalf("after reset: %+v", st)
	}
	if len(st.Balls) != 3 || st.Balls[2].Pos != m.Table().TopSpot {
		t.Fatalf("reset layout wrong: %+v", st.Balls)
	}
}

func TestForfeit(t *testing.T) {
	m := NewMatch(DisciplineBebas, 10, "alice", "bob")
	m.Forfeit(m.ForfeitWinner("alice"), "alice keluar.")
	if m.WinnerID() != "bob" {
		t.Fatalf("winner = %q, want bob", m.WinnerID())
	}
	m.Forfeit("alice", "again")
	if m.WinnerID() != "bob" {
		t.Fatal("forfeit must not overwrite an existing winner")
	}
}

// score applies a synthetic scoring shot for shooter, using the current
// ball state as the resting state.
func score(m *Match, shooter string, opening bool) {
	cue := m.CueBallFor(shooter)
	contacts := []int{BallRed, BallYellow}
	first := BallRed
	if cue == BallYellow {
		contacts = []int{BallWhite, BallRed}
		first = BallWhite
	}
	facts := ShotFacts{
		CueBallID:            cue,
		FirstContactID:       first,
		Contacts:             contacts,
		ObjectBallsHit:       2,
		CushionsBeforeSecond: m.Discipline().RequiredCushions(),
	}
	v := EvaluateShotFacts(facts, m.Discipline(), opening && m.openingPending)
	m.applyResult(shooter, physics.Result{Balls: m.Balls()}, v)
}

// missTurn applies a synthetic no-contact shot for shooter.
func missTurn(m *Match, shooter string) {
	cue := m.CueBallFor(shooter)
	v := EvaluateShotFacts(ShotFacts{CueBallID: cue, FirstContactID: -1}, m.Discipline(), m.openingPending)
	m.applyResult(shooter, physics.Result{Balls: m.Balls()}, v)
}
