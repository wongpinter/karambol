package physics

import "math"

// BallState is derived from velocity and spin, never stored.
type BallState int

const (
	Stationary BallState = iota
	Sliding
	Rolling
	Spinning // no translation, vertical spin remains
	PocketedState
)

func (s BallState) String() string {
	switch s {
	case Sliding:
		return "sliding"
	case Rolling:
		return "rolling"
	case Spinning:
		return "spinning"
	case PocketedState:
		return "pocketed"
	default:
		return "stationary"
	}
}

// Ball is the complete physical state of one ball.
// Pos and Vel are in the table plane (m, m/s). Omega is angular velocity
// in rad/s with Z up: follow/draw and side spin live in Omega.X/Y,
// english (vertical-axis spin) is Omega.Z.
type Ball struct {
	ID       int    `json:"id"`
	Label    string `json:"label,omitempty"`
	Pos      Vec2   `json:"pos"`
	Vel      Vec2   `json:"vel"`
	Omega    Vec3   `json:"omega"`
	Orient   Quat   `json:"orient"`
	Pocketed bool   `json:"pocketed"`
}

// Slip is the velocity of the cloth contact point relative to the cloth:
// u = v + omega x (0,0,-R). Sliding friction opposes u until u = 0,
// which is the rolling condition.
func (b Ball) Slip(radius float64) Vec2 {
	return Vec2{
		b.Vel.X - radius*b.Omega.Y,
		b.Vel.Y + radius*b.Omega.X,
	}
}

// State classifies the ball from its slip and speed.
func (b Ball) State(radius float64) BallState {
	if b.Pocketed {
		return PocketedState
	}
	if b.Slip(radius).Len() > 1e-6 {
		return Sliding
	}
	if b.Vel.Len() > 1e-6 {
		return Rolling
	}
	if math.Abs(b.Omega.Z) > 1e-6 {
		return Spinning
	}
	return Stationary
}

// Moving reports whether the ball still translates. A ball spinning in
// place does not keep a shot alive.
func (b Ball) Moving() bool { return !b.Pocketed && b.Vel.Len() > 1e-9 }

// snapRolling locks horizontal spin to the rolling condition u = 0.
func (b *Ball) snapRolling(radius float64) {
	b.Omega.X = -b.Vel.Y / radius
	b.Omega.Y = b.Vel.X / radius
}

func decaySpinZ(b *Ball, decay, dt float64) {
	d := decay * dt
	if math.Abs(b.Omega.Z) <= d {
		b.Omega.Z = 0
	} else if b.Omega.Z > 0 {
		b.Omega.Z -= d
	} else {
		b.Omega.Z += d
	}
}

// advanceCloth integrates cloth interaction analytically over dt.
// Forces are constant within each regime, so sliding-to-rolling and
// rolling-to-stop transitions inside the step are split exactly instead
// of being overshot by a naive Euler step.
//
// Sliding: friction mu_s*g opposes slip u. Slip decays at (7/2)*mu_s*g,
// so time to rolling is |u| / (3.5*mu_s*g).
// Rolling: resistance mu_r*g opposes velocity, spin locked to speed.
// Vertical spin decays at SpinDecay rad/s^2 in every regime.
func advanceCloth(p Profile, b *Ball, dt float64) {
	if b.Pocketed {
		return
	}
	r := p.BallRadius
	remaining := dt
	for remaining > 1e-12 {
		slip := b.Slip(r)
		if slip.Len() > 1e-9 {
			// Sliding.
			tRoll := slip.Len() / (3.5 * p.MuSliding * gravity)
			h := math.Min(remaining, tRoll)
			uHat := slip.Norm()
			acc := uHat.Scale(-p.MuSliding * gravity)
			b.Pos = b.Pos.Add(b.Vel.Scale(h)).Add(acc.Scale(0.5 * h * h))
			b.Vel = b.Vel.Add(acc.Scale(h))
			w0 := b.Omega
			k := 2.5 * p.MuSliding * gravity / r
			b.Omega.X -= k * uHat.Y * h
			b.Omega.Y += k * uHat.X * h
			decaySpinZ(b, p.SpinDecay, h)
			remaining -= h
			if h >= tRoll-1e-12 {
				b.snapRolling(r)
			}
			b.rotate(w0.Add(b.Omega).Scale(0.5), h)
			continue
		}
		speed := b.Vel.Len()
		if speed <= 1e-9 {
			w0 := b.Omega
			b.Vel = Vec2{}
			b.Omega.X, b.Omega.Y = 0, 0
			decaySpinZ(b, p.SpinDecay, remaining)
			b.rotate(w0.Add(b.Omega).Scale(0.5), remaining)
			return
		}
		// Rolling. Nap makes resistance direction-dependent on snooker
		// cloth: lower with the nap (+X), higher against it.
		w0 := b.Omega
		mu := p.MuRolling
		if p.NapResistance != 0 {
			mu *= 1 - p.NapResistance*(b.Vel.X/speed)
		}
		decel := mu * gravity
		tStop := speed / decel
		h := math.Min(remaining, tStop)
		acc := b.Vel.Norm().Scale(-decel)
		b.Pos = b.Pos.Add(b.Vel.Scale(h)).Add(acc.Scale(0.5 * h * h))
		b.Vel = b.Vel.Add(acc.Scale(h))
		b.snapRolling(r)
		decaySpinZ(b, p.SpinDecay, h)
		remaining -= h
		if h >= tStop-1e-12 {
			b.Vel = Vec2{}
			b.Omega.X, b.Omega.Y = 0, 0
		}
		b.rotate(w0.Add(b.Omega).Scale(0.5), h)
	}
}
