package physics

import "math"

// Quat is a unit quaternion (X, Y, Z, W) describing a ball's orientation in
// world coordinates (X baulk to top, Y across, Z up out of the cloth). It
// maps a point on the ball in its own frame to the world frame.
//
// The zero value is not a valid rotation; use QuatIdentity.
type Quat struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
	W float64 `json:"w"`
}

// QuatIdentity is the unrotated orientation.
func QuatIdentity() Quat { return Quat{W: 1} }

// IsZero reports whether q is the uninitialized zero value.
func (q Quat) IsZero() bool { return q.X == 0 && q.Y == 0 && q.Z == 0 && q.W == 0 }

// Norm returns q normalized, or identity for a zero or near-zero quaternion.
func (q Quat) Norm() Quat {
	l := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if l < 1e-12 {
		return QuatIdentity()
	}
	return Quat{X: q.X / l, Y: q.Y / l, Z: q.Z / l, W: q.W / l}
}

// Mul returns the quaternion product q*r: r is applied first, then q.
func (q Quat) Mul(r Quat) Quat {
	return Quat{
		X: q.W*r.X + q.X*r.W + q.Y*r.Z - q.Z*r.Y,
		Y: q.W*r.Y - q.X*r.Z + q.Y*r.W + q.Z*r.X,
		Z: q.W*r.Z + q.X*r.Y - q.Y*r.X + q.Z*r.W,
		W: q.W*r.W - q.X*r.X - q.Y*r.Y - q.Z*r.Z,
	}
}

// Rotate applies q to a 3D vector.
func (q Quat) Rotate(v Vec3) Vec3 {
	qv := Vec3{q.X, q.Y, q.Z}
	t := qv.Cross(v).Scale(2)
	return v.Add(t.Scale(q.W)).Add(qv.Cross(t))
}

// quatFromAngularVelocity is the exact rotation of angular velocity w held
// for dt seconds: axis = w/|w|, angle = |w|*dt.
func quatFromAngularVelocity(w Vec3, dt float64) Quat {
	speed := w.Len()
	if speed < 1e-12 {
		return QuatIdentity()
	}
	half := 0.5 * speed * dt
	s := math.Sin(half) / speed
	return Quat{X: w.X * s, Y: w.Y * s, Z: w.Z * s, W: math.Cos(half)}
}

// rotate advances the ball's orientation through angular velocity w for dt.
// Angular velocity is in the world frame, so the increment multiplies on
// the left.
func (b *Ball) rotate(w Vec3, dt float64) {
	if b.Orient.IsZero() {
		b.Orient = QuatIdentity()
	}
	b.Orient = quatFromAngularVelocity(w, dt).Mul(b.Orient).Norm()
}
