package physics

import "math"

// ballBallFriction is Alciatore's fit to Marlow's measurements of
// ball-to-ball friction versus surface sliding speed s (m/s):
// mu(s) = 0.00995 + 0.108*exp(-1.088*s). Slow collisions throw more.
func ballBallFriction(s float64) float64 {
	return 0.00995 + 0.108*math.Exp(-1.088*s)
}

// resolveBallBall applies a frictional impulse collision between two
// equal balls. Returns the normal impulse (N*s) and whether a real
// collision happened (approach speed above a resting-contact threshold).
//
// Normal impulse uses restitution. Tangential impulse opposes the
// relative surface slip at the contact point, capped by mu*Jn, which
// produces throw and spin transfer. The impulse that would grip
// (zero the slip) is slip/7 per unit mass for two solid spheres.
func resolveBallBall(p Profile, a, b *Ball) (impulse float64, hit, separated bool) {
	r := p.BallRadius
	delta := b.Pos.Sub(a.Pos)
	dist := delta.Len()
	if dist >= 2*r || dist < 1e-12 {
		return 0, false, false
	}
	n := delta.Scale(1 / dist)
	// Separate overlap equally.
	push := (2*r - dist) / 2
	a.Pos = a.Pos.Sub(n.Scale(push))
	b.Pos = b.Pos.Add(n.Scale(push))

	relVel := b.Vel.Sub(a.Vel)
	vn := relVel.Dot(n)
	if vn >= -1e-9 {
		return 0, false, true // separating or resting contact
	}
	// Normal impulse per unit mass.
	jn := -(1 + p.BallRestitution) * vn / 2
	a.Vel = a.Vel.Sub(n.Scale(jn))
	b.Vel = b.Vel.Add(n.Scale(jn))

	// Relative surface slip at the contact point, in 3D.
	n3 := Vec3{n.X, n.Y, 0}
	rA := n3.Scale(r)
	rB := n3.Scale(-r)
	surfA := Vec3{a.Vel.X, a.Vel.Y, 0}.Add(a.Omega.Cross(rA))
	surfB := Vec3{b.Vel.X, b.Vel.Y, 0}.Add(b.Omega.Cross(rB))
	// Note: velocities above already include the normal impulse, which
	// does not change tangential slip.
	slip := surfB.Sub(surfA)
	slip = slip.Sub(n3.Scale(slip.Dot(n3)))
	if slip.Len() > 1e-9 {
		mu := ballBallFriction(slip.Len())
		jt := slip.Scale(-1.0 / 7.0) // grip impulse per unit mass
		if jt.Len() > mu*jn {
			jt = jt.Norm().Scale(mu * jn)
		}
		a.Vel.X -= jt.X
		a.Vel.Y -= jt.Y
		b.Vel.X += jt.X
		b.Vel.Y += jt.Y
		// Both balls receive the same angular change from the
		// tangential impulse: domega = -(5/2R) * (n x jt).
		domega := n3.Cross(jt).Scale(-2.5 / r)
		a.Omega = a.Omega.Add(domega)
		b.Omega = b.Omega.Add(domega)
	}
	return jn * p.BallMass, -vn > 0.01, true
}

// resolveCushion applies the dual-contact cushion impact model.
//
// The cushion nose contacts the ball above center, so during impact the
// ball has two contacts: the nose (friction CushionMu) and the cloth
// underneath (friction MuSliding, pressed harder by the downward nose
// impulse). Following Mathavan, Jackson and Parkin (2010), the impact
// is integrated as small normal impulse increments with friction
// impulses at both contacts, until the nose contact-point normal
// velocity reverses by the contact restitution. This is what makes
// follow, draw, and english change rebound angle and speed; a simple
// velocity reflection cannot reproduce it.
//
// n is the inward cushion normal. The ball must be moving into it.
func resolveCushion(p Profile, b *Ball, n Vec2) float64 {
	r := p.BallRadius
	t := n.Left() // tangent along cushion
	// Work in the (n, t, z) frame.
	v := Vec3{b.Vel.Dot(n), b.Vel.Dot(t), 0}
	w := Vec3{
		b.Omega.X*n.X + b.Omega.Y*n.Y,
		b.Omega.X*t.X + b.Omega.Y*t.Y,
		b.Omega.Z,
	}
	dz := (p.CushionNoseHeightRatio - 1) * r
	horiz := math.Sqrt(math.Max(r*r-dz*dz, 0))
	rI := Vec3{-horiz, 0, dz}        // nose contact point, rel center
	rC := Vec3{0, 0, -r}             // cloth contact point
	d := Vec3{horiz / r, 0, -dz / r} // nose impulse direction: in and down
	inertia := p.BallInertia()

	contactVel := func(rp Vec3) Vec3 { return v.Add(w.Cross(rp)) }
	vn0 := contactVel(rI).Dot(d)
	if vn0 >= -1e-9 {
		return 0
	}
	// Restitution drops at high impact speed (measured cushion bounce
	// falls from ~0.95 at 1 m/s to ~0.80 at 3.5 m/s on snooker).
	e := p.CushionContactRestitution -
		p.CushionRestitutionSpeedDrop*math.Max(0, math.Abs(v.X)-1)
	if e < 0.45 {
		e = 0.45
	}
	target := -e * vn0
	dP := p.BallMass * math.Abs(vn0) / 240
	totalNormal := 0.0

	apply := func(j Vec3, rp Vec3) {
		v = v.Add(j.Scale(1 / p.BallMass))
		w = w.Add(rp.Cross(j).Scale(1 / inertia))
	}
	for step := 0; step < 4000; step++ {
		uI := contactVel(rI)
		if step > 0 && uI.Dot(d) >= target {
			break
		}
		// Collect impulses from the same state, then apply together.
		type impulse struct {
			j  Vec3
			rp Vec3
		}
		clothNormal := dP * dz / r // balances downward nose component
		impulses := []impulse{
			{d.Scale(dP), rI},
			{Vec3{0, 0, clothNormal}, rC},
		}
		// Nose friction opposes tangential slip at the nose.
		slipI := uI.Sub(d.Scale(uI.Dot(d)))
		if slipI.Len() > 1e-9 {
			j := math.Min(p.CushionMu*dP, (2.0/7.0)*p.BallMass*slipI.Len())
			impulses = append(impulses, impulse{slipI.Norm().Scale(-j), rI})
		}
		// Cloth friction opposes slip at the cloth contact.
		uC := contactVel(rC)
		slipC := Vec3{uC.X, uC.Y, 0}
		if slipC.Len() > 1e-9 && clothNormal > 0 {
			j := math.Min(p.MuSliding*clothNormal, (2.0/7.0)*p.BallMass*slipC.Len())
			impulses = append(impulses, impulse{slipC.Norm().Scale(-j), rC})
		}
		for _, im := range impulses {
			apply(im.j, im.rp)
		}
		totalNormal += dP
	}

	// Back to table frame. Vertical velocity is discarded: the ball
	// stays on the cloth in this version (no airborne state).
	b.Vel = n.Scale(v.X).Add(t.Scale(v.Y))
	b.Omega = Vec3{
		n.X*w.X + t.X*w.Y,
		n.Y*w.X + t.Y*w.Y,
		w.Z,
	}
	return totalNormal
}
