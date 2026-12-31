package physics

import (
	"math"
	"testing"
)

func approx(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s: got %.4f, want %.4f +/- %.4f", name, got, want, tol)
	}
}

func TestCenterStrikeSpeed(t *testing.T) {
	p := SnookerProfile()
	b := Ball{ID: 0}
	if err := Strike(p, &b, ShotInput{CueSpeed: 2}); err != nil {
		t.Fatal(err)
	}
	want := (1 + p.TipRestitution) / (1 + p.BallMass/p.CueMass) * 2
	approx(t, "center strike speed", b.Vel.Len(), want, 1e-9)
	if b.Omega.Len() != 0 {
		t.Errorf("center strike spin: got %v, want zero", b.Omega)
	}
}

func TestFollowSpinRatioAndMiscue(t *testing.T) {
	p := SnookerProfile()
	b := Ball{ID: 0}
	// Tip at miscue limit: R*omega/v = 2.5 * 0.5 = 1.25.
	if err := Strike(p, &b, ShotInput{CueSpeed: 2, TipY: 0.5}); err != nil {
		t.Fatal(err)
	}
	approx(t, "spin ratio", p.BallRadius*b.Omega.Y/b.Vel.X, 1.25, 1e-9)

	if err := Strike(p, &b, ShotInput{CueSpeed: 2, TipY: 0.51}); err != ErrMiscue {
		t.Errorf("miscue: got err %v, want ErrMiscue", err)
	}
}

func TestSquirtDirection(t *testing.T) {
	p := SnookerProfile()
	right := Ball{ID: 0}
	if err := Strike(p, &right, ShotInput{CueSpeed: 2, TipX: 0.4}); err != nil {
		t.Fatal(err)
	}
	// Right english squirts the ball left and spins clockwise from above.
	if right.Vel.Y <= 0 {
		t.Errorf("right english squirt: vel.Y = %.4f, want > 0", right.Vel.Y)
	}
	if right.Omega.Z >= 0 {
		t.Errorf("right english spin: omega.Z = %.2f, want < 0", right.Omega.Z)
	}
}

func TestSlidingToRolling(t *testing.T) {
	p := SnookerProfile()
	p.Length, p.Width, p.HasPockets, p.NapResistance = 40, 10, false, 0
	e := NewEngine(p)
	// Center-ball sliding at 2 m/s, no spin.
	balls := []Ball{{ID: 0, Vel: Vec2{2, 0}}}
	res, err := e.Simulate(balls, nil)
	if err != nil {
		t.Fatal(err)
	}
	// t_roll = |u| / (3.5 * mu_s * g)
	wantT := 2 / (3.5 * p.MuSliding * gravity)
	found := false
	for _, ev := range res.Events {
		if ev.Type == EventSlidingToRoll {
			found = true
			approx(t, "rolling transition time", ev.Time, wantT, 0.01)
		}
	}
	if !found {
		t.Fatal("no sliding_to_rolling event")
	}
	// Rolling speed after transition is v*(1-1/3.5); total travel is
	// sliding distance plus v_roll^2/(2*mu_r*g).
	vRoll := 2 * (1 - 1.0/3.5)
	slideDist := 2*wantT - 0.5*p.MuSliding*gravity*wantT*wantT
	wantX := slideDist + vRoll*vRoll/(2*p.MuRolling*gravity)
	approx(t, "stop distance", res.Balls[0].Pos.X, wantX, 0.05)
}

func TestDrawAndFollowAfterCollision(t *testing.T) {
	p := SnookerProfile()
	p.Length, p.Width, p.HasPockets = 6, 3, false
	e := NewEngine(p)
	run := func(tipY float64) float64 {
		balls := []Ball{
			{ID: 0, Label: "cue", Pos: Vec2{-0.4, 0}},
			{ID: 1, Label: "object", Pos: Vec2{0, 0}},
		}
		res, err := e.Simulate(balls, &ShotInput{CueSpeed: 2, TipY: tipY})
		if err != nil {
			t.Fatal(err)
		}
		if res.FirstContactBallID != 1 {
			t.Fatalf("first contact = %d, want 1", res.FirstContactBallID)
		}
		return res.Balls[0].Pos.X
	}
	if x := run(-0.45); x > -0.1 {
		t.Errorf("draw: cue final x = %.3f, want well behind contact point", x)
	}
	if x := run(0.45); x < 0.1 {
		t.Errorf("follow: cue final x = %.3f, want through contact point", x)
	}
}

func TestStunTangentLine(t *testing.T) {
	p := SnookerProfile()
	r := p.BallRadius
	// 30 degree cut, cue ball sliding with no spin (stun).
	a := Ball{ID: 0, Vel: Vec2{2, 0}}
	b := Ball{ID: 1, Pos: Vec2{
		1.999 * r * math.Cos(math.Pi/6),
		1.999 * r * math.Sin(math.Pi/6),
	}}
	if _, hit, _ := resolveBallBall(p, &a, &b); !hit {
		t.Fatal("expected collision")
	}
	cos := a.Vel.Dot(b.Vel) / (a.Vel.Len() * b.Vel.Len())
	angle := math.Acos(cos) * 180 / math.Pi
	if angle < 78 || angle > 102 {
		t.Errorf("stun tangent angle = %.1f deg, want near 90", angle)
	}
}

func TestThrowDecreasesWithSpeed(t *testing.T) {
	p := SnookerProfile()
	r := p.BallRadius
	throwDeg := func(speed float64) float64 {
		a := Ball{ID: 0, Vel: Vec2{speed, 0}}
		b := Ball{ID: 1, Pos: Vec2{
			1.999 * r * math.Cos(math.Pi/6),
			1.999 * r * math.Sin(math.Pi/6),
		}}
		resolveBallBall(p, &a, &b)
		// Object ball direction versus the 30 degree line of centers.
		return 30 - math.Atan2(b.Vel.Y, b.Vel.X)*180/math.Pi
	}
	slow, fast := throwDeg(0.5), throwDeg(4)
	if slow <= 0 {
		t.Errorf("slow throw = %.3f deg, want positive (dragged toward cue line)", slow)
	}
	if slow <= fast {
		t.Errorf("throw slow %.3f deg should exceed fast %.3f deg", slow, fast)
	}
}

func TestCushionRollingRebound(t *testing.T) {
	for _, tc := range []struct {
		profile Profile
		lo, hi  float64
	}{
		{SnookerProfile(), 0.85, 0.97}, // measured ~0.91
		{PoolProfile(), 0.70, 0.83},    // measured ~0.77
	} {
		p := tc.profile
		b := Ball{ID: 0, Vel: Vec2{-1, 0}, Omega: Vec3{0, -1 / p.BallRadius, 0}}
		resolveCushion(p, &b, Vec2{1, 0})
		if b.Vel.X < tc.lo || b.Vel.X > tc.hi {
			t.Errorf("%s rolling rebound = %.3f, want %.2f-%.2f",
				p.Name, b.Vel.X, tc.lo, tc.hi)
		}
	}
}

func TestEnglishChangesCushionAngle(t *testing.T) {
	p := SnookerProfile()
	r := p.BallRadius
	reboundVy := func(wz float64) float64 {
		// Rolling diagonally into the cushion with side spin.
		b := Ball{ID: 0, Vel: Vec2{-1.5, 0.5},
			Omega: Vec3{-0.5 / r, -1.5 / r, wz}}
		resolveCushion(p, &b, Vec2{1, 0})
		return b.Vel.Y
	}
	if diff := reboundVy(60) - reboundVy(-60); diff < 0.2 {
		t.Errorf("english rebound vy difference = %.3f, want > 0.2", diff)
	}
}

func TestStraightPotsAndJawMiss(t *testing.T) {
	p := SnookerProfile()
	e := NewEngine(p)
	rolling := func(pos, vel Vec2) Ball {
		return Ball{ID: 1, Pos: pos, Vel: vel,
			Omega: Vec3{-vel.Y / p.BallRadius, vel.X / p.BallRadius, 0}}
	}
	// Corner pot along the diagonal.
	target := Vec2{p.Length/2 + 0.03, p.Width/2 + 0.03}
	start := Vec2{1.30, 0.45}
	vel := target.Sub(start).Norm().Scale(1.5)
	res, err := e.Simulate([]Ball{rolling(start, vel)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Balls[0].Pocketed {
		t.Error("corner pot: ball not pocketed")
	}
	// Middle pot straight in.
	res, err = e.Simulate([]Ball{rolling(Vec2{0, 0.45}, Vec2{0, 1.2})}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Balls[0].Pocketed {
		t.Error("middle pot: ball not pocketed")
	}
	// Off line: clips the jaw nose and rattles out instead of dropping.
	res, err = e.Simulate([]Ball{rolling(Vec2{0.04, 0.45}, Vec2{0, 1.2})}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Balls[0].Pocketed {
		t.Error("jaw miss: ball should rattle out, not drop")
	}
	jawHit := false
	for _, ev := range res.Events {
		if ev.Type == EventJawHit {
			jawHit = true
		}
	}
	if !jawHit {
		t.Error("jaw miss: expected a jaw_hit event")
	}
}

// TestHardShotsStayOnTable sweeps high shot speeds across both profiles:
// every ball must end pocketed, on the bed, or hanging on a pocket shelf.
// Past the fall line there is no slate, so a live ball may never rest there.
func TestHardShotsStayOnTable(t *testing.T) {
	for _, p := range []Profile{PoolProfile(), SnookerProfile()} {
		e := NewEngine(p)
		r := p.BallRadius
		hl, hw := p.Length/2, p.Width/2
		starts := []Vec2{{0, 0}, {0.55 * hl, 0.6 * hw}}
		for _, speed := range []float64{6, 9, 11} {
			for angle := 0; angle < 360; angle += 15 {
				rad := float64(angle) * math.Pi / 180
				dir := Vec2{math.Cos(rad), math.Sin(rad)}
				for _, start := range starts {
					ball := Ball{ID: 0, Pos: start, Vel: dir.Scale(speed)}
					res, err := e.Simulate([]Ball{ball}, nil)
					if err != nil {
						t.Fatalf("%s: %v", p.Name, err)
					}
					b := res.Balls[0]
					if b.Pocketed {
						continue
					}
					dropped := false
					hanging := false
					for _, pk := range e.pockets {
						if pk.Captures(b.Pos) {
							dropped = true
						}
						if pk.Hangs(b.Pos) {
							hanging = true
						}
					}
					if dropped {
						t.Errorf("%s %.0f m/s at %d deg from %v: rest at %v past the fall line but not pocketed",
							p.Name, speed, angle, start, b.Pos)
						continue
					}
					onBed := math.Abs(b.Pos.X) <= hl-r+1e-6 && math.Abs(b.Pos.Y) <= hw-r+1e-6
					if !onBed && !hanging {
						t.Errorf("%s %.0f m/s at %d deg from %v: rest at %v, outside the bed",
							p.Name, speed, angle, start, b.Pos)
					}
				}
			}
		}
	}
}

// TestPocketSpecGeometry checks the WPA table and pocket proportions: a
// 2:1 playing surface, mouths about two ball diameters, and a fall line
// (the slate cut) wide enough for the ball to drop through.
func TestPocketSpecGeometry(t *testing.T) {
	pool := PoolProfile()
	if pool.Length != 2.540 || pool.Width != 1.270 {
		t.Fatalf("pool surface = %.3f x %.3f, want 2.540 x 1.270 (100 x 50 in)",
			pool.Length, pool.Width)
	}
	d := 2 * pool.BallRadius
	if math.Abs(d-0.05715) > 1e-6 {
		t.Fatalf("pool ball diameter = %.5f m, want 57.15 mm", d)
	}
	pockets := pool.Pockets()
	if len(pockets) != 6 {
		t.Fatalf("pool pockets = %d, want 6", len(pockets))
	}
	corners, sides := 0, 0
	for _, pk := range pockets {
		fall := pk.FallB.Sub(pk.FallA).Len()
		ratio := pk.Mouth / d
		if pk.Corner {
			corners++
			if ratio < 1.98 || ratio > 2.06 {
				t.Errorf("corner %d mouth ratio = %.2f ball diameters, want 2.0 (WPA 4.5-4.625 in)", pk.ID, ratio)
			}
			if pk.CutAngle != 142 || pk.Shelf != 0.0381 {
				t.Errorf("corner %d cut/shelf = %.0f/%.4f, want 142/0.0381", pk.ID, pk.CutAngle, pk.Shelf)
			}
		} else {
			sides++
			if ratio < 2.2 || ratio > 2.3 {
				t.Errorf("side %d mouth ratio = %.2f ball diameters, want ~2.22 (WPA 5-5.125 in)", pk.ID, ratio)
			}
			if pk.CutAngle != 104 || pk.Shelf != 0.00635 {
				t.Errorf("side %d cut/shelf = %.0f/%.4f, want 104/0.00635", pk.ID, pk.CutAngle, pk.Shelf)
			}
		}
		if fall <= d+0.02 {
			t.Errorf("pocket %d fall line %.1f mm is too narrow for the %.1f mm ball", pk.ID, fall*1000, d*1000)
		}
	}
	if corners != 4 || sides != 2 {
		t.Errorf("pockets = %d corners + %d sides, want 4 + 2", corners, sides)
	}
	// The closed boundary around the bed: 6 cushion segments, one per rail
	// piece between the corner and side jaws (2 per long rail, 1 per short).
	if got := len(pool.Cushions()); got != 6 {
		t.Errorf("cushions = %d, want 6", got)
	}
	if got := len(pool.Facings()); got != 18 {
		t.Errorf("facing segments = %d, want 18 (3 per pocket)", got)
	}
	for _, p := range []Profile{SnookerProfile(), CaromProfile()} {
		for _, pk := range p.Pockets() {
			if pk.FallB.Sub(pk.FallA).Len() <= 2*p.BallRadius {
				t.Errorf("%s pocket %d fall line too narrow for its ball", p.Name, pk.ID)
			}
		}
	}
}

func TestSnookerBreakDeterministic(t *testing.T) {
	p := SnookerProfile()
	e := NewEngine(p)
	shot := &ShotInput{Angle: -0.045, CueSpeed: 7}
	res1, err := e.Simulate(SnookerSetup(), shot)
	if err != nil {
		t.Fatal(err)
	}
	res2, err := e.Simulate(SnookerSetup(), shot)
	if err != nil {
		t.Fatal(err)
	}
	if res1.Hash != res2.Hash {
		t.Errorf("determinism: hash %s != %s", res1.Hash, res2.Hash)
	}
	if res1.FirstContactBallID < 1 || res1.FirstContactBallID > 15 {
		t.Errorf("break first contact = %d, want a red", res1.FirstContactBallID)
	}
	for _, b := range res1.Balls {
		if math.IsNaN(b.Pos.X) || math.IsNaN(b.Pos.Y) {
			t.Fatalf("ball %d NaN position", b.ID)
		}
		if !b.Pocketed && (math.Abs(b.Pos.X) > p.Length/2+0.001 ||
			math.Abs(b.Pos.Y) > p.Width/2+0.001) {
			t.Errorf("ball %d escaped table at %v", b.ID, b.Pos)
		}
	}
	for i := 1; i < len(res1.Events); i++ {
		if res1.Events[i].Time < res1.Events[i-1].Time {
			t.Fatal("events out of time order")
		}
	}
}

func TestNapResistance(t *testing.T) {
	p := SnookerProfile()
	p.Length, p.Width, p.HasPockets = 40, 10, false
	e := NewEngine(p)
	travel := func(vx float64) float64 {
		b := Ball{ID: 0, Vel: Vec2{vx, 0},
			Omega: Vec3{0, vx / p.BallRadius, 0}}
		res, err := e.Simulate([]Ball{b}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return math.Abs(res.Balls[0].Pos.X)
	}
	// With the nap (+X) a ball runs farther than against it.
	if travel(1) <= travel(-1) {
		t.Error("nap: with-nap travel should exceed against-nap travel")
	}
}

func TestSetups(t *testing.T) {
	if n := len(SnookerSetup()); n != 22 {
		t.Errorf("snooker balls = %d, want 22", n)
	}
	pool := PoolSetup()
	if n := len(pool); n != 16 {
		t.Errorf("pool balls = %d, want 16", n)
	}
	e := NewEngine(PoolProfile())
	if _, err := e.Simulate(pool, &ShotInput{CueSpeed: 6}); err != nil {
		t.Errorf("pool break simulation: %v", err)
	}
}

func TestInvalidOverlap(t *testing.T) {
	e := NewEngine(SnookerProfile())
	balls := []Ball{{ID: 0}, {ID: 1, Pos: Vec2{0.01, 0}}}
	if _, err := e.Simulate(balls, nil); err == nil {
		t.Error("overlapping balls: want error")
	}
}

func BenchmarkSnookerBreak(b *testing.B) {
	e := NewEngine(SnookerProfile())
	setup := SnookerSetup()
	shot := &ShotInput{Angle: -0.045, CueSpeed: 7}
	for i := 0; i < b.N; i++ {
		if _, err := e.Simulate(setup, shot); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSingleShot(b *testing.B) {
	e := NewEngine(SnookerProfile())
	setup := SnookerSetup()
	shot := &ShotInput{Angle: 0.02, CueSpeed: 2, TipY: 0.3, TipX: 0.2}
	for i := 0; i < b.N; i++ {
		if _, err := e.Simulate(setup, shot); err != nil {
			b.Fatal(err)
		}
	}
}

// TestCaromProfileMatchesUMB pins the carom-10ft profile to UMB World Rules
// equipment specs: 2.84 x 1.42 m bed (+/-5 mm), 61-61.5 mm / 205-220 g
// balls, 37 mm cushion nose, no pockets.
func TestCaromProfileMatchesUMB(t *testing.T) {
	p := CaromProfile()
	if p.HasPockets {
		t.Error("carom table must be pocketless")
	}
	approx(t, "length (m)", p.Length, 2.84, 0.005)
	approx(t, "width (m)", p.Width, 1.42, 0.005)
	approx(t, "ball diameter (mm)", 2*p.BallRadius*1000, 61.5, 0.5)
	if p.BallMass < 0.205 || p.BallMass > 0.220 {
		t.Errorf("ball mass = %.3f kg, want 205-220 g", p.BallMass)
	}
	approx(t, "nose height (mm)", p.CushionNoseHeightRatio*p.BallRadius*1000, 37, 1)
	if len(p.Pockets()) != 0 {
		t.Errorf("pockets = %d, want 0", len(p.Pockets()))
	}
	if len(p.Cushions()) != 4 {
		t.Errorf("cushions = %d, want 4", len(p.Cushions()))
	}
}
