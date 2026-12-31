package physics

import "math"

// SnookerSetup returns the standard snooker layout.
// IDs: 0 cue, 1-15 reds, 16 yellow, 17 green, 18 brown, 19 blue,
// 20 pink, 21 black. Coordinates: +X toward the top (black) cushion,
// baulk at -X. Baulk line 737 mm from the bottom cushion, D radius
// 292 mm, black spot 324 mm from the top cushion.
func SnookerSetup() []Ball {
	p := SnookerProfile()
	hl := p.Length / 2
	baulkX := -hl + 0.737
	blue := Vec2{0, 0}
	pink := Vec2{hl / 2, 0}
	black := Vec2{hl - 0.324, 0}
	balls := []Ball{
		{ID: 0, Label: "cue", Pos: Vec2{baulkX, 0.15}},
		{ID: 16, Label: "yellow", Pos: Vec2{baulkX, -0.292}},
		{ID: 17, Label: "green", Pos: Vec2{baulkX, 0.292}},
		{ID: 18, Label: "brown", Pos: Vec2{baulkX, 0}},
		{ID: 19, Label: "blue", Pos: blue},
		{ID: 20, Label: "pink", Pos: pink},
		{ID: 21, Label: "black", Pos: black},
	}
	// Reds: triangle apex just behind pink, base toward black.
	d := 2 * p.BallRadius
	apexX := pink.X + d + 0.001
	id := 1
	for row := 0; row < 5; row++ {
		x := apexX + float64(row)*d*math.Sqrt(3)/2
		for k := 0; k <= row; k++ {
			y := (float64(k) - float64(row)/2) * d
			balls = append(balls, Ball{ID: id, Label: "red", Pos: Vec2{x, y}})
			id++
		}
	}
	return balls
}

// PoolSetup returns a standard 8-ball rack on a 9ft table.
// IDs: 0 cue, 1-7 solids, 8 black, 9-15 stripes. Apex on the foot
// spot (quarter length), 8-ball in the middle of the third row,
// one solid and one stripe in the back corners.
func PoolSetup() []Ball {
	p := PoolProfile()
	d := 2 * p.BallRadius
	apex := Vec2{p.Length / 4, 0}
	// Rack order by row; corners of the back row are 1 (solid) and
	// 9 (stripe), center of row three is the 8.
	order := []int{11, 3, 10, 2, 8, 12, 7, 14, 4, 15, 1, 13, 6, 5, 9}
	balls := []Ball{{ID: 0, Label: "cue", Pos: Vec2{-p.Length / 4, 0}}}
	idx := 0
	for row := 0; row < 5; row++ {
		x := apex.X + float64(row)*d*math.Sqrt(3)/2
		for k := 0; k <= row; k++ {
			y := (float64(k) - float64(row)/2) * d
			id := order[idx]
			label := "stripe"
			if id < 8 {
				label = "solid"
			} else if id == 8 {
				label = "eight"
			}
			balls = append(balls, Ball{ID: id, Label: label, Pos: Vec2{x, y}})
			idx++
		}
	}
	return balls
}
