package physics

import (
	"errors"
	"math"
)

// ShotInput is everything a client is allowed to send. The server turns
// it into initial ball state; clients never report outcomes.
type ShotInput struct {
	CueBallID int     `json:"cueBallId"`
	Angle     float64 `json:"angle"`     // aim direction, radians from +X
	CueSpeed  float64 `json:"cueSpeed"`  // cue speed at impact, m/s
	TipX      float64 `json:"tipX"`      // side offset, fraction of R, + is right english
	TipY      float64 `json:"tipY"`      // vertical offset, fraction of R, + is follow
	Elevation float64 `json:"elevation"` // cue elevation, radians; small values only
}

var (
	ErrMiscue        = errors.New("physics: tip offset beyond miscue limit")
	ErrInvalidShot   = errors.New("physics: invalid shot input")
	ErrCueBallAbsent = errors.New("physics: cue ball not found or pocketed")
)

// MiscueLimit is the largest tip offset, as a fraction of R, that chalk
// friction can hold: mu_tip/sqrt(1+mu_tip^2) with mu_tip ~ 0.6 gives ~0.5.
const MiscueLimit = 0.5

// Strike applies the cue strike model to a stationary cue ball.
//
// Center-hit ball speed follows Alciatore TP A.30:
//
//	v = (1 + e_tip) / (1 + m/M) * V
//
// Off-center hits lose linear speed because part of the transferred
// energy becomes rotation: KE grows by (1 + 2.5*b^2), so speed scales
// by 1/sqrt(1 + 2.5*b^2) at constant efficiency.
// Spin ratio is R*omega/v = 2.5*b for offset b in units of R.
// Side offset also squirts the ball off the aim line (TP A.31 endmass
// model), opposite the side struck.
func Strike(p Profile, b *Ball, in ShotInput) error {
	if b.Pocketed || in.CueSpeed <= 0 || in.CueSpeed > 15 ||
		math.IsNaN(in.Angle) || math.IsNaN(in.TipX) || math.IsNaN(in.TipY) ||
		in.Elevation < 0 || in.Elevation > 0.6 {
		return ErrInvalidShot
	}
	offset := math.Hypot(in.TipX, in.TipY)
	if offset > MiscueLimit {
		return ErrMiscue
	}
	r := p.BallRadius
	v := (1 + p.TipRestitution) / (1 + p.BallMass/p.CueMass) * in.CueSpeed
	v /= math.Sqrt(1 + 2.5*offset*offset)
	v *= math.Cos(in.Elevation)

	aim := Vec2{math.Cos(in.Angle), math.Sin(in.Angle)}
	left := aim.Left()

	// Squirt: tan(theta) from the endmass model, signed by TipX.
	// Positive TipX (right english) deflects the ball to the left.
	dir := aim
	if in.TipX != 0 {
		bx := in.TipX
		tanSquirt := 2.5 * bx * math.Sqrt(math.Max(0, 1-bx*bx)) /
			(1 + p.EndMassRatio + 2.5*(1-bx*bx))
		dir = aim.Add(left.Scale(tanSquirt)).Norm()
		left = dir.Left()
	}

	b.Vel = dir.Scale(v)
	// Follow/draw spin about the horizontal axis perpendicular to travel.
	omega := Vec3{left.X, left.Y, 0}.Scale(2.5 * v * in.TipY / r)
	// English: right english is clockwise from above, negative Omega.Z.
	omega.Z = -2.5 * v * in.TipX / r
	// Elevated cue with side offset tilts the spin axis toward the aim
	// direction, which is what makes the ball swerve (masse) through
	// sliding friction. Jump shots are not modeled in this version.
	if in.Elevation > 0 && in.TipX != 0 {
		tilt := 2.5 * v * in.TipX * math.Sin(in.Elevation) / r
		omega.X += dir.X * tilt
		omega.Y += dir.Y * tilt
	}
	b.Omega = omega
	return nil
}
