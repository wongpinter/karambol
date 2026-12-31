package physics

import "math"

const gravity = 9.81

// Profile holds every physical parameter of a table, ball set, cloth,
// cushions, pockets, and cue. The solver contains no game-specific numbers;
// snooker, pool, and carom are profiles over the same engine.
//
// Parameter sources are documented in docs/RESEARCH.md.
type Profile struct {
	Name string `json:"name"`

	// Playing surface inside cushion faces, meters.
	Length float64 `json:"length"`
	Width  float64 `json:"width"`

	BallRadius float64 `json:"ballRadius"` // meters
	BallMass   float64 `json:"ballMass"`   // kg

	// Cloth.
	MuSliding float64 `json:"muSliding"` // ball-cloth sliding friction, ~0.20
	MuRolling float64 `json:"muRolling"` // rolling resistance, ~0.010 pool
	SpinDecay float64 `json:"spinDecay"` // vertical spin decay, rad/s^2, ~10
	// NapResistance is the fractional change in rolling resistance with
	// versus against the nap (nap runs +X, baulk to top). Snooker only.
	NapResistance float64 `json:"napResistance"`

	// Ball to ball.
	BallRestitution float64 `json:"ballRestitution"` // ~0.93-0.96

	// Cushion. CushionContactRestitution is the contact-point velocity
	// restitution used by the dual-contact impulse model, calibrated so a
	// rolling ball rebounds at the measured ratio (~0.91 snooker, ~0.77
	// pool). It is not Mathavan's energetic restitution definition.
	CushionMu                   float64 `json:"cushionMu"` // nose friction: 0.14 snooker, 0.32 pool
	CushionContactRestitution   float64 `json:"cushionContactRestitution"`
	CushionRestitutionSpeedDrop float64 `json:"cushionRestitutionSpeedDrop"` // per m/s above 1 m/s
	CushionNoseHeightRatio      float64 `json:"cushionNoseHeightRatio"`      // nose height / ball radius

	// Pockets. Mouths are the straight-line opening between the two
	// cushion nose points (jaws). Cut angles follow the WPA convention:
	// the angle between a cushion and its pocket facing, so a facing turns
	// (180 - cutAngle) into the rail. The shelf is the depth from the
	// mouth line to the slate cut where a ball drops.
	HasPockets           bool    `json:"hasPockets"`
	CornerPocketMouth    float64 `json:"cornerPocketMouth"`    // m
	SidePocketMouth      float64 `json:"sidePocketMouth"`      // m
	CornerPocketCutAngle float64 `json:"cornerPocketCutAngle"` // degrees
	SidePocketCutAngle   float64 `json:"sidePocketCutAngle"`   // degrees
	CornerPocketShelf    float64 `json:"cornerPocketShelf"`    // m
	SidePocketShelf      float64 `json:"sidePocketShelf"`      // m

	// Cue.
	CueMass        float64 `json:"cueMass"`        // kg
	TipRestitution float64 `json:"tipRestitution"` // ~0.73-0.75 leather tip
	EndMassRatio   float64 `json:"endMassRatio"`   // ball mass / shaft endmass, sets squirt
}

// BallInertia returns the ball's moment of inertia about its center for a
// solid sphere, I = (2/5) m R^2. For the 9ft pool profile (6 oz / 0.170 kg,
// 2.25 in / 57.15 mm ball) this is 5.55e-5 kg m^2.
func (p Profile) BallInertia() float64 {
	return 0.4 * p.BallMass * p.BallRadius * p.BallRadius
}

// SnookerProfile is a full-size 12ft table: 3569 x 1778 mm playing surface,
// 52.5 mm / 142 g balls, napped cloth, tight rounded pockets.
// Pocket mouths follow tournament template convention (corner ~86 mm,
// middle ~99 mm); the official WPBSA templates are not published as
// numbers, so cut angles and shelves use the pool values as a close
// approximation.
func SnookerProfile() Profile {
	return Profile{
		Name: "snooker", Length: 3.569, Width: 1.778,
		BallRadius: 0.0525 / 2, BallMass: 0.142,
		MuSliding: 0.20, MuRolling: 0.011, SpinDecay: 10, NapResistance: 0.05,
		BallRestitution:           0.96,
		CushionMu:                 0.14,
		CushionContactRestitution: 0.88, CushionRestitutionSpeedDrop: 0.030,
		CushionNoseHeightRatio: 1.40, // contact at 7/5 R (Mathavan)
		HasPockets:             true,
		CornerPocketMouth:      0.086, SidePocketMouth: 0.099,
		CornerPocketCutAngle: 142, SidePocketCutAngle: 104,
		CornerPocketShelf: 0.040, SidePocketShelf: 0.025,
		CueMass: 0.510, TipRestitution: 0.74, EndMassRatio: 30,
	}
}

// PoolProfile is a 9ft American pool table: 2540 x 1270 mm, 57.15 mm /
// 170 g balls, nap-free worsted cloth, and WPA-specification pockets:
// 4.5 in corner and 5 in side mouths (2.00 and 2.22 ball diameters),
// 142/104 degree cut angles, 1.5 in corner and 0.25 in side shelves.
func PoolProfile() Profile {
	return Profile{
		Name: "pool-9ft", Length: 2.540, Width: 1.270,
		BallRadius: 0.05715 / 2, BallMass: 0.170,
		MuSliding: 0.20, MuRolling: 0.010, SpinDecay: 10,
		BallRestitution:           0.94,
		CushionMu:                 0.32,
		CushionContactRestitution: 0.72, CushionRestitutionSpeedDrop: 0.040,
		CushionNoseHeightRatio: 1.27, // nose at 63.5% of diameter
		HasPockets:             true,
		CornerPocketMouth:      0.1143,  // 4.5 in  (WPA 4.5-4.625)
		SidePocketMouth:        0.127,   // 5.0 in  (WPA 5.0-5.125)
		CornerPocketCutAngle:   142,     // WPA 142 +/-1 degrees
		SidePocketCutAngle:     104,     // WPA 104 +/-1 degrees
		CornerPocketShelf:      0.0381,  // 1.5 in  (WPA 1-2.25)
		SidePocketShelf:        0.00635, // 0.25 in (WPA 0-0.375)
		CueMass:                0.540, TipRestitution: 0.75, EndMassRatio: 24,
	}
}

// CaromProfile is a 10ft three-cushion table: no pockets, 61.5 mm / 210 g
// balls, a 37 mm cushion nose (UMB Art. 11: 1.203 R), and a stiff carom
// shaft with low squirt (EndMassRatio 30, vs pool's 24).
func CaromProfile() Profile {
	p := PoolProfile()
	p.Name = "carom-10ft"
	p.Length, p.Width = 2.844, 1.422
	p.BallRadius, p.BallMass = 0.0615/2, 0.210
	p.HasPockets = false
	p.CushionMu = 0.20
	p.CushionContactRestitution = 0.85
	// UMB Art. 11: nose 37 mm +/-1 mm; 37 mm / 30.75 mm ball radius = 1.203.
	p.CushionNoseHeightRatio = 37.0 / 30.75
	p.EndMassRatio = 30
	return p
}

// pocketBackDepth is how far behind the fall line the pocket facings and
// rear wall extend. A ball is captured when its centre crosses the fall
// line, so the facings only need to close the boundary behind it.
const pocketBackDepth = 0.050

// Pocket is one opening between two cushion noses (the jaws). The mouth
// line joins the jaws; each facing turns from the cushion into the rail
// at the profile's cut angle; the fall line is the slate cut at shelf
// depth behind the mouth line, where a ball drops once its centre crosses.
//
// MouthA is the jaw on the long (top/bottom) rail and MouthB the jaw on
// the short rail for corners, or the left then right jaw for side pockets.
// U points along the mouth from MouthA to MouthB and Out points from the
// table into the pocket, so the facings converge toward +U / -U.
type Pocket struct {
	ID       int     `json:"id"`
	Corner   bool    `json:"corner"`
	Mouth    float64 `json:"mouth"`
	CutAngle float64 `json:"cutAngle"`
	Shelf    float64 `json:"shelf"`

	MouthA   Vec2 `json:"mouthA"`
	MouthB   Vec2 `json:"mouthB"`
	MouthMid Vec2 `json:"-"`
	Out, U   Vec2 `json:"-"`
	FallA    Vec2 `json:"fallA"`
	FallB    Vec2 `json:"fallB"`
	BackA    Vec2 `json:"backA"`
	BackB    Vec2 `json:"backB"`
	// InA, InB are unit normals from each facing line into the mouth.
	InA, InB Vec2 `json:"-"`
	// Center is the fall-line midpoint: aim point and drop target.
	Center Vec2 `json:"center"`
	// FallRadius is half the fall-line width.
	FallRadius float64 `json:"fallRadius"`
	// Jaws are MouthA and MouthB, for views that draw the mouth.
	Jaws [2]Vec2 `json:"jaws"`
	// BackDepth is the depth of BackA/BackB behind the mouth line.
	BackDepth float64 `json:"-"`
}

// Depth returns the signed distance of pos beyond the mouth line along
// Out: negative in front of the mouth, positive inside the pocket.
func (pk Pocket) Depth(pos Vec2) float64 {
	return pos.Sub(pk.MouthMid).Dot(pk.Out)
}

// Between reports whether pos lies between the two pocket facing lines.
func (pk Pocket) Between(pos Vec2) bool {
	return pos.Sub(pk.MouthA).Dot(pk.InA) > 0 &&
		pos.Sub(pk.MouthB).Dot(pk.InB) > 0
}

// Captures reports whether a ball centre at pos has crossed the fall line
// inside the facing lines, which is when the ball drops into the pocket.
// The slate ends at the fall line, shelf depth behind the mouth.
func (pk Pocket) Captures(pos Vec2) bool {
	return pk.Depth(pos) >= pk.Shelf && pk.Between(pos)
}

// Hangs reports whether a ball centre at pos rests on the pocket shelf:
// between the mouth line and the fall line, between the facings. The
// slate still supports the ball there, so it is a ball hanging in the
// jaws, not a pocketed ball.
func (pk Pocket) Hangs(pos Vec2) bool {
	d := pk.Depth(pos)
	return d >= 0 && d < pk.Shelf && pk.Between(pos)
}

// Inside reports whether pos lies in the pocket cut: behind the mouth
// line and between the pocket facings, out to the back wall. A ball
// centre may not be placed there; EdgeDist keeps placements clear.
func (pk Pocket) Inside(pos Vec2) bool {
	d := pos.Sub(pk.MouthMid).Dot(pk.Out)
	if d < 0 || d > pk.BackDepth {
		return false
	}
	return pos.Sub(pk.MouthA).Dot(pk.InA) > 0 &&
		pos.Sub(pk.MouthB).Dot(pk.InB) > 0
}

// EdgeDist returns the distance from pos to the pocket cut, zero when pos
// is inside it. A ball resting on the bed must keep its centre at least
// one ball radius from every cut.
func (pk Pocket) EdgeDist(pos Vec2) float64 {
	if pk.Inside(pos) {
		return 0
	}
	poly := [4]Vec2{pk.MouthA, pk.BackA, pk.BackB, pk.MouthB}
	best := math.Inf(1)
	for i := range poly {
		if d := pointSegDist(pos, poly[i], poly[(i+1)%4]); d < best {
			best = d
		}
	}
	return best
}

func pointSegDist(p, a, b Vec2) float64 {
	ab := b.Sub(a)
	l2 := ab.Len2()
	if l2 < 1e-18 {
		return p.Dist(a)
	}
	t := p.Sub(a).Dot(ab) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return p.Dist(a.Add(ab.Scale(t)))
}

// Segment is one straight boundary face: a cushion between pocket jaws,
// or a pocket facing or back wall. Normal points into the playable area
// (the bed for cushions, the mouth for facings). JawA and JawB are the
// pocket IDs at the segment ends, or -1 when the end is not a pocket jaw.
// PocketID is the pocket a facing or back wall belongs to, or -1 for a
// cushion.
type Segment struct {
	ID       int  `json:"id"`
	A, B     Vec2 `json:"-"`
	Normal   Vec2 `json:"normal"`
	JawA     int  `json:"-"`
	JawB     int  `json:"-"`
	PocketID int  `json:"-"`
}

// facingDir rotates the cushion direction away from the pocket by the WPA
// cut angle and returns the facing direction into the pocket. Of the two
// mirror-image rotations the one pointing furthest into the pocket wins.
func facingDir(away, out Vec2, cutAngleDeg float64) Vec2 {
	rad := cutAngleDeg * math.Pi / 180
	c, s := math.Cos(rad), math.Sin(rad)
	f1 := Vec2{away.X*c - away.Y*s, away.X*s + away.Y*c}
	f2 := Vec2{away.X*c + away.Y*s, -away.X*s + away.Y*c}
	if f1.Dot(out) >= f2.Dot(out) {
		return f1.Norm()
	}
	return f2.Norm()
}

// newPocket builds one pocket from its jaws, the cushion directions away
// from the pocket at each jaw, and the outward mouth normal.
func newPocket(id int, corner bool, mouth, cutAngle, shelf float64,
	jawA, jawB, awayA, awayB, out Vec2) Pocket {
	u := jawB.Sub(jawA).Norm()
	mid := jawA.Add(jawB).Scale(0.5)
	fA := facingDir(awayA, out, cutAngle)
	fB := facingDir(awayB, out, cutAngle)
	// The inward normals point from each facing line toward the mouth
	// centre. Pick the sign from the geometry so all six pockets are
	// oriented consistently, whatever quadrant or rail they sit on.
	inA := Vec2{fA.Y, -fA.X}
	if mid.Sub(jawA).Dot(inA) < 0 {
		inA = inA.Scale(-1)
	}
	inB := Vec2{-fB.Y, fB.X}
	if mid.Sub(jawB).Dot(inB) < 0 {
		inB = inB.Scale(-1)
	}
	backDepth := shelf + pocketBackDepth
	tFallA := shelf / fA.Dot(out)
	tFallB := shelf / fB.Dot(out)
	tBackA := backDepth / fA.Dot(out)
	tBackB := backDepth / fB.Dot(out)
	fallA := jawA.Add(fA.Scale(tFallA))
	fallB := jawB.Add(fB.Scale(tFallB))
	backA := jawA.Add(fA.Scale(tBackA))
	backB := jawB.Add(fB.Scale(tBackB))
	return Pocket{
		ID: id, Corner: corner, Mouth: mouth, CutAngle: cutAngle, Shelf: shelf,
		MouthA: jawA, MouthB: jawB, MouthMid: mid, Out: out.Norm(), U: u,
		FallA: fallA, FallB: fallB, BackA: backA, BackB: backB,
		InA:        inA,
		InB:        inB,
		Center:     fallA.Add(fallB).Scale(0.5),
		FallRadius: fallB.Sub(fallA).Len() / 2,
		Jaws:       [2]Vec2{jawA, jawB},
		BackDepth:  backDepth,
	}
}

// Pockets generates the six openings for the profile. Corner jaw points
// sit mouth/sqrt(2) along each rail from the corner so the straight-line
// distance between them is the mouth width; side jaws sit mouth/2 either
// side of the rail centre.
func (p Profile) Pockets() []Pocket {
	if !p.HasPockets {
		return nil
	}
	hl, hw := p.Length/2, p.Width/2
	ac := p.CornerPocketMouth / math.Sqrt2
	var pockets []Pocket
	id := 0
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			pockets = append(pockets, newPocket(
				id, true,
				p.CornerPocketMouth, p.CornerPocketCutAngle, p.CornerPocketShelf,
				Vec2{sx * (hl - ac), sy * hw}, // jaw on the long rail
				Vec2{sx * hl, sy * (hw - ac)}, // jaw on the short rail
				Vec2{-sx, 0},                  // long-rail cushion runs away from the pocket
				Vec2{0, -sy},                  // short-rail cushion runs away from the pocket
				Vec2{sx, sy}.Norm(),
			))
			id++
		}
	}
	for _, sy := range []float64{-1, 1} {
		pockets = append(pockets, newPocket(
			id, false,
			p.SidePocketMouth, p.SidePocketCutAngle, p.SidePocketShelf,
			Vec2{-p.SidePocketMouth / 2, sy * hw},
			Vec2{p.SidePocketMouth / 2, sy * hw},
			Vec2{-1, 0}, Vec2{1, 0},
			Vec2{0, sy},
		))
		id++
	}
	return pockets
}

// Cushions generates the straight cushion faces between pocket jaws.
// Together with the pocket facings and back walls they form a closed
// boundary around the bed.
func (p Profile) Cushions() []Segment {
	hl, hw := p.Length/2, p.Width/2
	cornerGap, sideGap := 0.0, 0.0
	var pockets []Pocket
	if p.HasPockets {
		pockets = p.Pockets()
		cornerGap = p.CornerPocketMouth / math.Sqrt2
		sideGap = p.SidePocketMouth / 2
	}
	jawAt := func(pos Vec2) int {
		for _, pk := range pockets {
			if pk.MouthA.Dist(pos) < 1e-9 || pk.MouthB.Dist(pos) < 1e-9 {
				return pk.ID
			}
		}
		return -1
	}
	var segs []Segment
	add := func(a, b, n Vec2) {
		segs = append(segs, Segment{
			ID: len(segs), A: a, B: b, Normal: n,
			JawA: jawAt(a), JawB: jawAt(b), PocketID: -1,
		})
	}
	for _, sy := range []float64{-1, 1} {
		y := sy * hw
		n := Vec2{0, -sy}
		if p.HasPockets {
			add(Vec2{-hl + cornerGap, y}, Vec2{-sideGap, y}, n)
			add(Vec2{sideGap, y}, Vec2{hl - cornerGap, y}, n)
		} else {
			add(Vec2{-hl, y}, Vec2{hl, y}, n)
		}
	}
	for _, sx := range []float64{-1, 1} {
		x := sx * hl
		add(Vec2{x, -hw + cornerGap}, Vec2{x, hw - cornerGap}, Vec2{-sx, 0})
	}
	return segs
}

// Facings returns the pocket facing segments and the back walls that close
// the boundary behind the fall line. With Cushions they form a closed
// boundary around the whole table, so a ball can never leave the bed
// without being pocketed. Normals point into the pocket mouth.
func (p Profile) Facings() []Segment {
	pockets := p.Pockets()
	segs := make([]Segment, 0, len(pockets)*3)
	for _, pk := range pockets {
		add := func(a, b, n Vec2) {
			segs = append(segs, Segment{
				ID: len(segs), A: a, B: b, Normal: n,
				JawA: -1, JawB: -1, PocketID: pk.ID,
			})
		}
		add(pk.MouthA, pk.BackA, pk.InA)
		add(pk.BackA, pk.BackB, pk.Out.Scale(-1))
		add(pk.BackB, pk.MouthB, pk.InB)
	}
	return segs
}
