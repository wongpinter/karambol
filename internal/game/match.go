// Package game owns carom match state and rules for the three UMB
// disciplines. It is pure and deterministic: physics outcomes come from the
// supplied physics package, and no network, clock, or random source enters
// this package.
package game

import (
	"errors"
	"fmt"

	"github.com/wongpinter/karambol/physics"
)

// Errors shared with the transport layer.
var (
	ErrNotYourTurn = errors.New("not your turn")
	ErrMatchOver   = errors.New("match is over")
	ErrNotSolo     = errors.New("not a solo practice session")
	ErrNoRetry     = errors.New("no shot to retry")
)

// MaxTarget is the largest match distance a room may request.
const MaxTarget = 50

// State is an immutable snapshot of a match for the transport layer.
type State struct {
	Discipline       Discipline
	Balls            []physics.Ball
	TurnPlayerID     string
	PlayerIDs        [2]string
	Scores           map[string]int
	Innings          map[string]int
	HighRun          map[string]int
	CurrentRun       int
	ShotCount        int
	WinnerID         string
	Message          string
	Target           int
	Solo             bool
	OpeningPending   bool
	InContact        bool
	CanRetry         bool
	RequiredCushions int
}

// solosnapshot is the state a solo practice player can return to with
// RetryLastShot: everything before the last shot was applied.
type soloSnapshot struct {
	balls          []physics.Ball
	scores         map[string]int
	innings        map[string]int
	highRun        map[string]int
	currentRun     int
	shotCount      int
	openingPending bool
	turnPlayerID   string
	message        string
}

// Match is one carom game between two players, or a solo practice session
// when Solo is true.
type Match struct {
	table          *Table
	discipline     Discipline
	target         int
	solo           bool
	players        [2]string
	balls          []physics.Ball
	turnPlayerID   string
	scores         map[string]int
	innings        map[string]int
	highRun        map[string]int
	currentRun     int
	shotCount      int
	winnerID       string
	message        string
	openingPending bool
	preShot        *soloSnapshot
}

// NewMatch starts a fresh two-player match. breakerID shoots white (ball 0)
// and breaks; opponentID owns yellow (ball 1). target is the match distance
// in points (clamped to 1..MaxTarget).
func NewMatch(d Discipline, target int, breakerID, opponentID string) *Match {
	if _, ok := ParseDiscipline(string(d)); !ok {
		d = DisciplineTiga
	}
	target = clampTarget(target)
	m := &Match{
		table:          NewCaromTable(),
		discipline:     d,
		target:         target,
		players:        [2]string{breakerID, opponentID},
		turnPlayerID:   breakerID,
		scores:         map[string]int{breakerID: 0, opponentID: 0},
		innings:        map[string]int{breakerID: 1, opponentID: 0},
		highRun:        map[string]int{breakerID: 0, opponentID: 0},
		openingPending: true,
		message:        fmt.Sprintf("%s — %d poin. Bola putih memulai; pukulan pembuka harus mengenai bola merah lebih dulu.", d.Label(), target),
	}
	m.balls = m.table.OpeningLayout()
	return m
}

// NewSoloMatch starts an untimed practice session for one player, who
// always shoots white. Target is 0 (endless).
func NewSoloMatch(d Discipline, playerID string) *Match {
	if _, ok := ParseDiscipline(string(d)); !ok {
		d = DisciplineTiga
	}
	m := &Match{
		table:          NewCaromTable(),
		discipline:     d,
		target:         0,
		solo:           true,
		players:        [2]string{playerID, ""},
		turnPlayerID:   playerID,
		scores:         map[string]int{playerID: 0},
		innings:        map[string]int{playerID: 1},
		highRun:        map[string]int{playerID: 0},
		openingPending: true,
		message:        fmt.Sprintf("Latihan %s — meja bebas. Pukulan pembuka harus mengenai bola merah lebih dulu.", d.Label()),
	}
	m.balls = m.table.OpeningLayout()
	return m
}

func clampTarget(target int) int {
	if target <= 0 {
		target = 20
	}
	if target > MaxTarget {
		target = MaxTarget
	}
	return target
}

// Discipline is the rules variant this match runs under.
func (m *Match) Discipline() Discipline { return m.discipline }

// Target is the match distance in points (0 for solo practice).
func (m *Match) Target() int { return m.target }

// Solo reports whether this is a single-player practice session.
func (m *Match) Solo() bool { return m.solo }

// Table returns the match's table geometry.
func (m *Match) Table() *Table { return m.table }

// Balls returns a copy of the current ball states, sorted by ID.
func (m *Match) Balls() []physics.Ball { return cloneBalls(m.balls) }

// TurnPlayerID is the player who may act next.
func (m *Match) TurnPlayerID() string { return m.turnPlayerID }

// WinnerID is empty until the match is decided.
func (m *Match) WinnerID() string { return m.winnerID }

// ShotCount is the number of shots taken.
func (m *Match) ShotCount() int { return m.shotCount }

// CurrentRun is the shooter's unanswered scoring run.
func (m *Match) CurrentRun() int { return m.currentRun }

// Message is the last table call-out.
func (m *Match) Message() string { return m.message }

// Score returns a player's points.
func (m *Match) Score(playerID string) int { return m.scores[playerID] }

// Innings returns how many turns a player has started.
func (m *Match) Innings(playerID string) int { return m.innings[playerID] }

// HighRun returns a player's best scoring run so far.
func (m *Match) HighRun(playerID string) int { return m.highRun[playerID] }

// Opponent returns the other seated player, or "" for an unknown ID or a
// solo session.
func (m *Match) Opponent(playerID string) string {
	switch playerID {
	case m.players[0]:
		return m.players[1]
	case m.players[1]:
		return m.players[0]
	default:
		return ""
	}
}

// CueBallFor returns the ball ID the player strikes. Seat 0 (first player)
// owns white, seat 1 owns yellow; solo players shoot white.
func (m *Match) CueBallFor(playerID string) int {
	if playerID == m.players[0] {
		return BallWhite
	}
	if !m.solo && playerID == m.players[1] && playerID != "" {
		return BallYellow
	}
	return -1
}

func (m *Match) cueBallIDFor(playerID string) int { return m.CueBallFor(playerID) }

// InContact reports whether the player to shoot has their cue ball touching
// an object ball. UMB Art. 27 lets the incoming player play away from it;
// the engine handles the shot normally either way.
func (m *Match) InContact() bool {
	cue := m.cueBallIDFor(m.turnPlayerID)
	if cue < 0 {
		return false
	}
	var cuePos physics.Vec2
	found := false
	for _, b := range m.balls {
		if b.ID == cue && !b.Pocketed {
			cuePos, found = b.Pos, true
			break
		}
	}
	if !found {
		return false
	}
	limit := 2*m.table.Profile.BallRadius + 0.001
	for _, b := range m.balls {
		if b.ID == cue || b.Pocketed {
			continue
		}
		if b.Pos.Dist(cuePos) <= limit {
			return true
		}
	}
	return false
}

// State snapshots the match.
func (m *Match) State() State {
	scores := make(map[string]int, len(m.scores))
	for k, v := range m.scores {
		scores[k] = v
	}
	innings := make(map[string]int, len(m.innings))
	for k, v := range m.innings {
		innings[k] = v
	}
	highRun := make(map[string]int, len(m.highRun))
	for k, v := range m.highRun {
		highRun[k] = v
	}
	return State{
		Discipline:       m.discipline,
		Balls:            cloneBalls(m.balls),
		TurnPlayerID:     m.turnPlayerID,
		PlayerIDs:        m.players,
		Scores:           scores,
		Innings:          innings,
		HighRun:          highRun,
		CurrentRun:       m.currentRun,
		ShotCount:        m.shotCount,
		WinnerID:         m.winnerID,
		Message:          m.message,
		Target:           m.target,
		Solo:             m.solo,
		OpeningPending:   m.openingPending,
		InContact:        m.InContact(),
		CanRetry:         m.solo && m.preShot != nil,
		RequiredCushions: m.discipline.RequiredCushions(),
	}
}

// applyResult mutates the match from a simulated shot and verdict.
func (m *Match) applyResult(shooter string, res physics.Result, verdict ShotVerdict) {
	var snap *soloSnapshot
	if m.solo {
		snap = m.captureSnapshot()
	}
	m.balls = cloneBalls(res.Balls)
	m.shotCount++
	m.openingPending = false

	opponent := m.Opponent(shooter)
	verdict.NextPlayerID = opponent
	if m.solo {
		verdict.NextPlayerID = shooter
	}

	if verdict.Scored {
		m.scores[shooter] += verdict.Points
		m.currentRun += verdict.Points
		if m.currentRun > m.highRun[shooter] {
			m.highRun[shooter] = m.currentRun
		}
		if !m.solo && m.target > 0 && m.scores[shooter] >= m.target {
			m.winnerID = shooter
			verdict.WinnerID = shooter
			verdict.ContinueTurn = false
			verdict.Message = fmt.Sprintf("Target %d poin tercapai — permainan selesai.", m.target)
		} else {
			verdict.ContinueTurn = true
		}
	} else {
		m.currentRun = 0
		if m.solo {
			verdict.NextPlayerID = shooter
			verdict.ContinueTurn = false
		} else {
			m.turnPlayerID = opponent
			m.innings[opponent]++
			verdict.ContinueTurn = false
		}
	}
	m.message = verdict.Message
	if m.solo {
		m.preShot = snap
	}
}

func (m *Match) captureSnapshot() *soloSnapshot {
	scores := make(map[string]int, len(m.scores))
	for k, v := range m.scores {
		scores[k] = v
	}
	innings := make(map[string]int, len(m.innings))
	for k, v := range m.innings {
		innings[k] = v
	}
	highRun := make(map[string]int, len(m.highRun))
	for k, v := range m.highRun {
		highRun[k] = v
	}
	return &soloSnapshot{
		balls:          cloneBalls(m.balls),
		scores:         scores,
		innings:        innings,
		highRun:        highRun,
		currentRun:     m.currentRun,
		shotCount:      m.shotCount,
		openingPending: m.openingPending,
		turnPlayerID:   m.turnPlayerID,
		message:        m.message,
	}
}

// RetryLastShot restores the pre-shot table and stats in solo practice.
func (m *Match) RetryLastShot() error {
	if !m.solo {
		return ErrNotSolo
	}
	if m.preShot == nil {
		return ErrNoRetry
	}
	s := m.preShot
	m.balls = cloneBalls(s.balls)
	m.scores = s.scores
	m.innings = s.innings
	m.highRun = s.highRun
	m.currentRun = s.currentRun
	m.shotCount = s.shotCount
	m.openingPending = s.openingPending
	m.turnPlayerID = s.turnPlayerID
	m.message = "Tembakan diulang — posisi sebelum tembakan dipulihkan."
	return nil
}

// ResetTable restores the opening layout and clears the solo session stats.
func (m *Match) ResetTable() error {
	if !m.solo {
		return ErrNotSolo
	}
	player := m.players[0]
	m.balls = m.table.OpeningLayout()
	m.scores = map[string]int{player: 0}
	m.innings = map[string]int{player: 1}
	m.highRun = map[string]int{player: 0}
	m.currentRun = 0
	m.shotCount = 0
	m.winnerID = ""
	m.openingPending = true
	m.preShot = nil
	m.turnPlayerID = player
	m.message = fmt.Sprintf("Meja diatur ulang — %s, posisi pembuka siap.", m.discipline.Label())
	return nil
}

// Forfeit ends the match in favour of winnerID.
func (m *Match) Forfeit(winnerID, message string) {
	if winnerID == "" || m.winnerID != "" {
		return
	}
	m.winnerID = winnerID
	m.message = message
}

// TurnTimeout passes the turn when the shot clock runs out, with no penalty
// points. The opening requirement lapses with the starter's turn.
func (m *Match) TurnTimeout(message string) {
	if m.solo || m.winnerID != "" {
		return
	}
	opponent := m.Opponent(m.turnPlayerID)
	if opponent == "" {
		return
	}
	m.turnPlayerID = opponent
	m.innings[opponent]++
	m.currentRun = 0
	m.openingPending = false
	m.message = message
}

// ForfeitWinner returns the opponent of the given player, used when a
// player leaves or disconnects during an active match.
func (m *Match) ForfeitWinner(playerID string) string { return m.Opponent(playerID) }
