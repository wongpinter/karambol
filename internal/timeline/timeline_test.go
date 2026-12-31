package timeline

import (
	"math"
	"testing"

	"github.com/wongpinter/karambol/physics"
)

func TestBuildQuantizesAndOrdersByBallID(t *testing.T) {
	q3 := physics.Quat{W: 1} // identity
	q0 := physics.Quat{Y: math.Sin(math.Pi / 8), W: math.Cos(math.Pi / 8)}
	res := physics.Result{Keyframes: []physics.Keyframe{
		{Time: 0, Balls: []physics.BallSnapshot{
			{ID: 3, Pos: physics.Vec2{X: 1.23456, Y: -0.00004}, Orient: q3},
			{ID: 0, Pos: physics.Vec2{X: -0.635, Y: 0}, Orient: q0},
		}},
		{Time: 1.0 / 30, Balls: []physics.BallSnapshot{
			{ID: 0, Pos: physics.Vec2{X: -0.6349, Y: 0.0001}, Orient: physics.Quat{W: 1}},
			{ID: 3, Pos: physics.Vec2{X: 1.235, Y: 0}, Orient: q0},
		}},
	}}
	ids, frames := Build(res)
	if len(ids) != 2 || ids[0] != 3 || ids[1] != 0 {
		t.Fatalf("ids = %v, want [3 0]", ids)
	}
	if len(frames) != 2 {
		t.Fatalf("frames = %d, want 2", len(frames))
	}
	if frames[0].T != 0 || frames[1].T != 33 {
		t.Fatalf("times = %d, %d; want 0, 33", frames[0].T, frames[1].T)
	}
	if got := frames[0].P; got[0] != 12346 || got[1] != 0 || got[2] != -6350 || got[3] != 0 {
		t.Fatalf("frame 0 = %v", got)
	}
	// Coordinates stay aligned with the fixed IDs array even when the source
	// snapshot lists ball 0 before ball 3.
	if got := frames[1].P; got[0] != 12350 || got[1] != 0 || got[2] != -6349 || got[3] != 1 {
		t.Fatalf("frame 1 coordinates = %v", got)
	}
	// Orientation is quantized to four int16 components per ball, in the
	// same fixed ID order and independent of snapshot order.
	if len(frames[0].Q) != 8 || len(frames[1].Q) != 8 {
		t.Fatalf("quaternion lengths = %d, %d; want 8", len(frames[0].Q), len(frames[1].Q))
	}
	const scale = 32767
	if got := frames[0].Q; got[0] != 0 || got[1] != 0 || got[2] != 0 || got[3] != scale {
		t.Fatalf("ball 3 identity quaternion = %v", got[:4])
	}
	if got := frames[0].Q[4:]; got[0] != 0 || got[1] != int16(math.Round(q0.Y*scale)) ||
		got[2] != 0 || got[3] != int16(math.Round(q0.W*scale)) {
		t.Fatalf("ball 0 quaternion = %v", got)
	}
	if got := frames[1].Q; got[0] != 0 || got[1] != int16(math.Round(q0.Y*scale)) ||
		got[2] != 0 || got[3] != int16(math.Round(q0.W*scale)) {
		t.Fatalf("frame 1 ball 3 quaternion = %v", got[:4])
	}
	if got := frames[1].Q[4:]; got[0] != 0 || got[1] != 0 || got[2] != 0 || got[3] != scale {
		t.Fatalf("frame 1 ball 0 quaternion = %v", got)
	}
}

func TestBuildEmpty(t *testing.T) {
	ids, frames := Build(physics.Result{})
	if ids != nil || frames != nil {
		t.Fatalf("empty result produced ids=%v frames=%v", ids, frames)
	}
}
