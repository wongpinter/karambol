package game

import (
	"errors"
	"fmt"

	"github.com/wongpinter/karambol/physics"
)

// OutcomeKind classifies one shot's rules result. The client localises the
// call-out from this value plus the cushion counts.
type OutcomeKind string

const (
	OutcomePoint       OutcomeKind = "point"
	OutcomeMiss        OutcomeKind = "miss"
	OutcomeFoulCushion OutcomeKind = "foul_cushion"
	OutcomeFoulOpening OutcomeKind = "foul_opening"
)

// ShotFacts is the rules-relevant summary extracted from a physics result:
// which object balls the cue ball touched, in what order, and how many
// cushions it contacted before the second object ball.
type ShotFacts struct {
	CueBallID int
	// FirstContactID is the first ball the cue ball touched, -1 if none.
	FirstContactID int
	// Contacts lists every object ball the cue ball touched, in event order.
	Contacts []int
	// ObjectBallsHit is the number of distinct object balls contacted (0-2).
	ObjectBallsHit int
	// CushionsBeforeSecond counts cue-ball cushion hits before the cue ball
	// touched the second distinct object ball. When fewer than two object
	// balls were touched it counts all cue-ball cushions in the shot.
	CushionsBeforeSecond int
	// CushionsTotal counts every cushion contact by the cue ball.
	CushionsTotal int
}

// ShotVerdict explains what the rules did with a shot.
type ShotVerdict struct {
	Outcome      OutcomeKind
	Foul         bool
	Miss         bool
	Scored       bool
	Points       int
	Required     int
	Cushions     int
	Contacts     []int
	FirstContact int
	NextPlayerID string
	ContinueTurn bool
	WinnerID     string
	Message      string
}

// ShotOutcome pairs the physics result with its rules verdict.
type ShotOutcome struct {
	Result  physics.Result
	Facts   ShotFacts
	Verdict ShotVerdict
}

// FactsFromResult walks the event timeline once to gather rule inputs for
// the cue ball with the given ID.
func FactsFromResult(res physics.Result, cueID int) ShotFacts {
	facts := ShotFacts{
		CueBallID:      cueID,
		FirstContactID: -1,
	}
	seen := make(map[int]bool, 2)
	cushions := 0
	secondSeen := false
	for _, ev := range res.Events {
		switch ev.Type {
		case physics.EventCushionHit:
			if ev.BallID == cueID {
				cushions++
				facts.CushionsTotal++
			}
		case physics.EventBallCollision:
			if ev.BallID != cueID && ev.OtherBallID != cueID {
				continue
			}
			other := ev.OtherBallID
			if ev.OtherBallID == cueID {
				other = ev.BallID
			}
			if other == cueID || other < 0 {
				continue
			}
			facts.Contacts = append(facts.Contacts, other)
			if facts.FirstContactID == -1 {
				facts.FirstContactID = other
			}
			seen[other] = true
			facts.ObjectBallsHit = len(seen)
			if !secondSeen && len(seen) >= 2 {
				secondSeen = true
				facts.CushionsBeforeSecond = cushions
			}
		}
	}
	if !secondSeen {
		facts.CushionsBeforeSecond = cushions
	}
	return facts
}

// EvaluateShotFacts applies the carom rules for one discipline to a shot's
// facts. opening is true for the match's first shot, where UMB Art. 22
// requires the cue ball to hit red first.
func EvaluateShotFacts(facts ShotFacts, d Discipline, opening bool) ShotVerdict {
	req := d.RequiredCushions()
	v := ShotVerdict{
		Required:     req,
		Cushions:     facts.CushionsBeforeSecond,
		Contacts:     append([]int(nil), facts.Contacts...),
		FirstContact: facts.FirstContactID,
	}
	if facts.Contacts == nil {
		v.Contacts = []int{}
	}
	if opening && facts.FirstContactID != BallRed {
		v.Outcome = OutcomeFoulOpening
		v.Foul = true
		v.Message = "Foul pembuka: bola putih harus mengenai bola merah lebih dulu."
		return v
	}
	if facts.ObjectBallsHit >= 2 {
		if facts.CushionsBeforeSecond >= req {
			v.Outcome = OutcomePoint
			v.Scored = true
			v.Points = 1
			v.Message = "Bola masuk — 1 poin."
			return v
		}
		v.Outcome = OutcomeFoulCushion
		v.Foul = true
		switch req {
		case 1:
			v.Message = "Foul: kurang bantalan — butuh 1 bantalan sebelum bola kedua."
		default:
			v.Message = fmt.Sprintf("Foul: kurang bantalan — %d dari %d bantalan sebelum bola kedua.",
				facts.CushionsBeforeSecond, req)
		}
		return v
	}
	v.Outcome = OutcomeMiss
	v.Miss = true
	if facts.ObjectBallsHit == 0 {
		v.Message = "Meleset — bola pukul tidak mengenai bola objek."
	} else {
		v.Message = "Meleset — hanya satu bola objek yang tersentuh."
	}
	return v
}

// ApplyShot validates the turn, simulates the shot to rest, applies the
// carom rules, and returns the timeline plus verdict.
func (m *Match) ApplyShot(playerID string, in physics.ShotInput) (ShotOutcome, error) {
	if m.winnerID != "" {
		return ShotOutcome{}, ErrMatchOver
	}
	if playerID != m.turnPlayerID {
		return ShotOutcome{}, ErrNotYourTurn
	}
	cueID := m.cueBallIDFor(playerID)
	if cueID < 0 {
		return ShotOutcome{}, ErrNotYourTurn
	}
	in.CueBallID = cueID
	res, err := m.table.Engine.Simulate(m.balls, &in)
	if err != nil {
		return ShotOutcome{}, err
	}
	opening := m.openingPending
	facts := FactsFromResult(res, cueID)
	verdict := EvaluateShotFacts(facts, m.discipline, opening)
	m.applyResult(playerID, res, verdict)
	return ShotOutcome{Result: res, Facts: facts, Verdict: verdict}, nil
}

// InvalidShotReason converts a physics error to a short user-facing reason.
func InvalidShotReason(err error) string {
	switch {
	case errors.Is(err, physics.ErrMiscue):
		return "Ujung stik melewati batas miscue (tetap di dalam lingkaran kapur)."
	case errors.Is(err, physics.ErrInvalidShot):
		return "Tembakan tidak valid: periksa kecepatan, sudut, dan elevasi stik."
	case errors.Is(err, physics.ErrCueBallAbsent):
		return "Bola pukul tidak ada di meja."
	default:
		return "Tembakan tidak dapat disimulasikan. Coba lagi."
	}
}
