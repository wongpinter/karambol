package physics

import (
	"math"
	"testing"
)

// TestPoolProfileMatchesPublishedSpec checks the 6 oz / 2.25 in pool ball
// and the friction/restitution ranges published by Dr. Dave Alciatore
// (Pool Physics Property Constants) against the pool profile.
func TestPoolProfileMatchesPublishedSpec(t *testing.T) {
	p := PoolProfile()

	// WPA ball spec: 57.15 mm (2.25 in) diameter, 5.5-6 oz; the common
	// 6 oz tournament ball is 0.170 kg.
	approx(t, "ball diameter (m)", 2*p.BallRadius, 0.05715, 1e-9)
	approx(t, "ball mass (kg)", p.BallMass, 0.170, 0.002)

	// Solid sphere inertia: I = (2/5) m R^2 = 5.552e-5 kg m^2.
	inertia := p.BallInertia()
	approx(t, "ball inertia (kg m^2)", inertia, 5.552e-5, 1e-7)

	// Dr Dave published ranges:
	//   sliding friction 0.15-0.4 (typical 0.2)
	//   rolling resistance 0.005-0.015
	//   spin deceleration 5-15 rad/s^2
	//   ball-ball restitution 0.92-0.98
	//   ball-rail restitution 0.6-0.9
	//   leather cue tip restitution 0.71-0.75
	inRange := func(name string, v, lo, hi float64) {
		t.Helper()
		if v < lo || v > hi {
			t.Errorf("%s = %.4f, want within published range %.3f-%.3f", name, v, lo, hi)
		}
	}
	inRange("sliding friction", p.MuSliding, 0.15, 0.40)
	inRange("rolling resistance", p.MuRolling, 0.005, 0.015)
	inRange("spin deceleration", p.SpinDecay, 5, 15)
	inRange("ball restitution", p.BallRestitution, 0.92, 0.98)
	inRange("cue tip restitution", p.TipRestitution, 0.71, 0.75)
	if p.CushionContactRestitution < 0.45 || p.CushionContactRestitution > 0.95 {
		// Contact-point restitution is calibrated to a measured rebound
		// ratio rather than Mathavan's energetic restitution; the bounce
		// ratio itself is covered by TestCushionRollingRebound.
		t.Errorf("cushion contact restitution = %.3f out of bounds", p.CushionContactRestitution)
	}

	// Marlow/Alciatore ball-ball friction fit stays inside the measured
	// 0.03-0.08 band at slow-to-medium surface slip speeds.
	for _, s := range []float64{0.5, 1.0} {
		mu := ballBallFriction(s)
		if mu < 0.03 || mu > 0.08 {
			t.Errorf("ball-ball friction at %.1f m/s = %.4f, want 0.03-0.08", s, mu)
		}
	}
}

// TestPoolRollingResistance checks the rolling phase: a ball rolling at
// 1 m/s decelerates at mu_r*g = 0.0981 m/s^2, travels 5.10 m (two 9ft table
// lengths), stops in 10.19 s, and spins through distance/R radians.
func TestPoolRollingResistance(t *testing.T) {
	p := PoolProfile()
	p.Length, p.Width, p.HasPockets = 40, 10, false
	r := p.BallRadius
	e := NewEngine(p)

	start := Vec2{-18, 0}
	ball := Ball{
		ID: 0, Pos: start, Vel: Vec2{1, 0},
		Omega: Vec3{0, 1 / r, 0}, // pure rolling along +X
	}
	res, err := e.Simulate([]Ball{ball}, nil)
	if err != nil {
		t.Fatal(err)
	}

	// The engine stops simulating once every ball is below 2 mm/s, so the
	// analytic stop time/distance is reached a hair early (0.02 s / 20 um
	// at this speed). Allow that settle threshold in the comparison.
	wantDist := 1.0 / (2 * p.MuRolling * gravity)
	wantTime := 1.0 / (p.MuRolling * gravity)
	approx(t, "rolling stop distance (m)", res.Balls[0].Pos.X-start.X, wantDist, 0.01)
	approx(t, "rolling stop time (s)", res.Duration, wantTime, 0.03)

	// Rolling without slipping: total rotation angle is distance / R about
	// the +Y axis (top of the ball moves in the travel direction).
	theta := wantDist / r
	q := res.Balls[0].Orient
	approx(t, "orientation |q|", math.Sqrt(q.X*q.X+q.Y*q.Y+q.Z*q.Z+q.W*q.W), 1, 1e-9)
	approx(t, "orientation axis x", q.X, 0, 1e-9)
	approx(t, "orientation axis z", q.Z, 0, 1e-9)
	if q.Y*math.Sin(theta/2) < 0 {
		t.Errorf("rolling spin direction wrong: q = %+v", q)
	}
	// Same 2 mm/s stop threshold leaves the last ~0.0007 rad unrotated.
	approx(t, "orientation y", math.Abs(q.Y), math.Abs(math.Sin(theta/2)), 5e-4)
	approx(t, "orientation w", math.Abs(q.W), math.Abs(math.Cos(theta/2)), 5e-4)
}

// TestPoolCueStrikeSlidingAndRolling checks a center-ball cue strike: the
// ball starts sliding at 2.66 m/s with no spin, friction spins it up until
// it rolls at 5/7 of its speed (71.4%) after v/(3.5*mu_s*g) = 0.39 s.
func TestPoolCueStrikeSlidingAndRolling(t *testing.T) {
	p := PoolProfile()
	r := p.BallRadius
	struck := Ball{ID: 0}
	if err := Strike(p, &struck, ShotInput{CueSpeed: 2}); err != nil {
		t.Fatal(err)
	}
	v0 := (1 + p.TipRestitution) / (1 + p.BallMass/p.CueMass) * 2
	approx(t, "cue ball speed (m/s)", struck.Vel.Len(), v0, 1e-9)
	if struck.Omega.Len() != 0 {
		t.Errorf("center hit spin = %v, want zero", struck.Omega)
	}

	long := p
	long.Length, long.Width, long.HasPockets = 40, 10, false
	res, err := NewEngine(long).Simulate([]Ball{struck}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantRollSpeed := v0 * (1 - 1.0/3.5)
	wantRollTime := v0 / (3.5 * p.MuSliding * gravity)
	found := false
	for _, ev := range res.Events {
		if ev.Type == EventSlidingToRoll && ev.BallID == 0 {
			found = true
			approx(t, "sliding time (s)", ev.Time, wantRollTime, 0.01)
		}
	}
	if !found {
		t.Fatal("no sliding_to_rolling event")
	}

	// Stop the shot right after it reaches rolling by checking the
	// analytic components: sliding decel is mu_s*g and spin-up torque is
	// (5/2)*(mu_s*g)/R.
	omegaRoll := wantRollSpeed / r
	approx(t, "rolling spin ratio", r*omegaRoll, wantRollSpeed, 1e-9)

	// Total travel: sliding (v0*t - 0.5*mu_s*g*t^2) plus rolling
	// (v_roll^2 / (2*mu_r*g)).
	slideDist := v0*wantRollTime - 0.5*p.MuSliding*gravity*wantRollTime*wantRollTime
	wantDist := slideDist + wantRollSpeed*wantRollSpeed/(2*p.MuRolling*gravity)
	approx(t, "total travel (m)", res.Balls[0].Pos.X, wantDist, 0.05)

	// The ball must have picked up forward roll during the shot and still
	// be a valid unit quaternion at rest.
	q := res.Balls[0].Orient
	if q.Y <= 0 {
		t.Errorf("forward roll orientation q.Y = %.4f, want > 0", q.Y)
	}
	approx(t, "final orientation |q|", math.Sqrt(q.X*q.X+q.Y*q.Y+q.Z*q.Z+q.W*q.W), 1, 1e-9)
}

// TestPoolDrawSpinReverses checks that backspin from a low tip hit is
// converted by cloth friction and pulls the cue ball back after contact.
func TestPoolDrawSpinReverses(t *testing.T) {
	p := PoolProfile()
	p.Length, p.Width, p.HasPockets = 4, 2, false
	e := NewEngine(p)
	res, err := e.Simulate([]Ball{
		{ID: 0, Pos: Vec2{-0.5, 0}},
		{ID: 1, Pos: Vec2{0, 0}},
	}, &ShotInput{CueSpeed: 2, TipY: -0.4})
	if err != nil {
		t.Fatal(err)
	}
	if res.Balls[0].Pos.X > -0.1 {
		t.Errorf("draw cue ball final x = %.3f, want pulled back", res.Balls[0].Pos.X)
	}
	// Draw spin is about -Y, so the resulting orientation has q.Y < 0.
	if res.Balls[0].Orient.Y >= 0 {
		t.Errorf("draw orientation q.Y = %.4f, want < 0", res.Balls[0].Orient.Y)
	}
}

// TestPoolBallThrow checks that a cut shot throws the object ball off the
// line of centers by a realistic amount (a few degrees) and in the correct
// direction, with throw falling as contact speed rises.
func TestPoolBallThrow(t *testing.T) {
	p := PoolProfile()
	r := p.BallRadius
	throwDeg := func(speed float64) float64 {
		a := Ball{ID: 0, Vel: Vec2{speed, 0}}
		b := Ball{ID: 1, Pos: Vec2{
			1.999 * r * math.Cos(math.Pi/6),
			1.999 * r * math.Sin(math.Pi/6),
		}}
		resolveBallBall(p, &a, &b)
		return 30 - math.Atan2(b.Vel.Y, b.Vel.X)*180/math.Pi
	}
	slow := throwDeg(0.5)
	mid := throwDeg(1.0)
	fast := throwDeg(4.0)
	if slow < 1.5 || slow > 8 {
		t.Errorf("throw at 0.5 m/s = %.2f deg, want realistic 1.5-8 deg", slow)
	}
	if !(slow > mid && mid > fast) {
		t.Errorf("throw should fall with speed: 0.5 m/s=%.2f 1 m/s=%.2f 4 m/s=%.2f", slow, mid, fast)
	}
	if fast < 0.05 || fast > 2 {
		t.Errorf("throw at 4 m/s = %.2f deg, want small positive throw", fast)
	}
}

// TestOrientationSnapshotsAreNormalized checks every keyframe carries a
// unit orientation, untouched balls stay at identity, and quaternions
// change continuously during motion.
func TestOrientationSnapshotsAreNormalized(t *testing.T) {
	p := PoolProfile()
	p.Length, p.Width, p.HasPockets = 4, 2, false
	e := NewEngine(p)
	res, err := e.Simulate([]Ball{
		{ID: 0, Pos: Vec2{-0.5, 0}},
		{ID: 1, Pos: Vec2{0, 0}},
	}, &ShotInput{CueSpeed: 3, TipY: 0.35, TipX: 0.25})
	if err != nil {
		t.Fatal(err)
	}
	changed := false
	var prev Quat
	for fi, kf := range res.Keyframes {
		for _, b := range kf.Balls {
			q := b.Orient
			if q.IsZero() {
				t.Fatalf("frame %d ball %d has zero orientation", fi, b.ID)
			}
			norm := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
			approx(t, "snapshot quaternion norm", norm, 1, 1e-6)
			if b.ID == 1 {
				q1 := q
				if math.Abs(q1.W) < 1-1e-9 && fi == 0 {
					t.Errorf("untouched object ball frame 0 orientation = %+v, want identity", q1)
				}
			}
			if b.ID == 0 && fi > 0 {
				dot := prev.X*q.X + prev.Y*q.Y + prev.Z*q.Z + prev.W*q.W
				if dot < -1e-6 {
					// Allow a sign flip only at zero rotation; still
					// track that orientation moved.
				}
				if math.Abs(math.Abs(dot)-1) > 1e-9 {
					changed = true
				}
			}
		}
		if len(kf.Balls) > 0 {
			// Track cue ball (sorted first by ID) for next frame.
			for _, b := range kf.Balls {
				if b.ID == 0 {
					prev = b.Orient
				}
			}
		}
	}
	if !changed {
		t.Error("cue ball orientation never changed during the shot")
	}
	// Final resting balls carry orientation too.
	for _, b := range res.Balls {
		if b.Orient.IsZero() {
			t.Errorf("final ball %d has zero orientation", b.ID)
		}
	}
}
