package game

import (
	"sort"

	"github.com/wongpinter/karambol/physics"
)

// Ball IDs on a carom table. Each player owns one cue ball for the whole
// match; red is the shared object ball.
const (
	BallWhite  = 0
	BallYellow = 1
	BallRed    = 2
)

const (
	labelWhite  = "white"
	labelYellow = "yellow"
	labelRed    = "red"
)

// UMB markings (Art. 13): top and bottom spots sit 71 cm from the short
// cushions on the long centre line; the two starting spots sit 18.25 cm
// either side of the bottom spot.
const (
	spotFromShort   = 0.71
	startSpotOffset = 0.1825
)

// Table is the immutable carom table geometry and its engine. The physics
// engine is stateless between shots.
type Table struct {
	Profile  physics.Profile
	Engine   *physics.Engine
	Cushions []physics.Segment
	Initial  []physics.Ball
	// Spots in table coordinates (+X toward the top cushion).
	TopSpot    physics.Vec2
	BottomSpot physics.Vec2
	CentreSpot physics.Vec2
	StartSpots [2]physics.Vec2
}

// NewCaromTable builds the 10 ft UMB carom table with the standard opening
// layout: red on the top spot, yellow on the bottom spot, white on a
// starting spot.
func NewCaromTable() *Table {
	p := physics.CaromProfile()
	hl := p.Length / 2
	t := &Table{
		Profile:    p,
		Engine:     physics.NewEngine(p),
		Cushions:   p.Cushions(),
		TopSpot:    physics.Vec2{X: hl - spotFromShort, Y: 0},
		BottomSpot: physics.Vec2{X: -hl + spotFromShort, Y: 0},
		CentreSpot: physics.Vec2{X: 0, Y: 0},
	}
	t.StartSpots = [2]physics.Vec2{
		{X: t.BottomSpot.X, Y: startSpotOffset},
		{X: t.BottomSpot.X, Y: -startSpotOffset},
	}
	t.Initial = t.OpeningLayout()
	return t
}

// OpeningLayout returns the UMB starting position: red on the top spot,
// yellow on the bottom spot, white on a starting spot. Orientation is
// reset so the balls start unrotated.
func (t *Table) OpeningLayout() []physics.Ball {
	balls := []physics.Ball{
		{ID: BallWhite, Label: labelWhite, Pos: t.StartSpots[0]},
		{ID: BallYellow, Label: labelYellow, Pos: t.BottomSpot},
		{ID: BallRed, Label: labelRed, Pos: t.TopSpot},
	}
	for i := range balls {
		balls[i].Orient = physics.QuatIdentity()
	}
	sortBalls(balls)
	return balls
}

// InitialView returns a copy of the opening layout for the client preview.
func (t *Table) InitialView() []physics.Ball { return cloneBalls(t.Initial) }

// IsCueBall reports whether id belongs to one of the two cue balls.
func IsCueBall(id int) bool { return id == BallWhite || id == BallYellow }

// BowlLabels are the labels used on the wire for the three balls.
func BallLabel(id int) string {
	switch id {
	case BallWhite:
		return labelWhite
	case BallYellow:
		return labelYellow
	case BallRed:
		return labelRed
	default:
		return ""
	}
}

func sortBalls(balls []physics.Ball) {
	sort.Slice(balls, func(i, j int) bool { return balls[i].ID < balls[j].ID })
}

func cloneBalls(src []physics.Ball) []physics.Ball {
	dst := make([]physics.Ball, len(src))
	copy(dst, src)
	return dst
}
