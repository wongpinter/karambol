package physics

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
)

// EventType identifies a physical event during a shot. Rules engines
// consume these; physics itself knows no rules.
type EventType string

const (
	EventCueStrike     EventType = "cue_strike"
	EventBallCollision EventType = "ball_collision"
	EventCushionHit    EventType = "cushion_hit"
	EventJawHit        EventType = "jaw_hit"
	EventPocketed      EventType = "pocketed"
	EventSlidingToRoll EventType = "sliding_to_rolling"
	EventBallsStopped  EventType = "balls_stopped"
)

// Event is one entry in the shot timeline. Impulse is in N*s and is
// what a client should map to collision sound volume.
type Event struct {
	Time        float64   `json:"time"`
	Type        EventType `json:"type"`
	BallID      int       `json:"ballId"`
	OtherBallID int       `json:"otherBallId"` // -1 when not applicable
	PocketID    int       `json:"pocketId"`    // -1 when not applicable
	CushionID   int       `json:"cushionId"`   // -1 when not applicable
	Impulse     float64   `json:"impulse"`
	Pos         Vec2      `json:"pos"`
}

// BallSnapshot is one ball in a keyframe, for client playback.
type BallSnapshot struct {
	ID       int    `json:"id"`
	Pos      Vec2   `json:"pos"`
	Vel      Vec2   `json:"vel"`
	Omega    Vec3   `json:"omega"`
	Orient   Quat   `json:"orient"`
	State    string `json:"state"`
	Pocketed bool   `json:"pocketed"`
}

// Keyframe is the full table state at one time.
type Keyframe struct {
	Time  float64        `json:"time"`
	Balls []BallSnapshot `json:"balls"`
}

// Result is the complete outcome of simulating one shot to rest.
type Result struct {
	Duration           float64    `json:"duration"`
	Events             []Event    `json:"events"`
	Keyframes          []Keyframe `json:"keyframes"`
	Balls              []Ball     `json:"balls"`              // final state, sorted by ID
	FirstContactBallID int        `json:"firstContactBallId"` // -1 if none
	PocketedBallIDs    []int      `json:"pocketedBallIds"`
	CushionHits        int        `json:"cushionHits"`
	// Hash is a deterministic fingerprint of the final state quantized
	// to 0.1 mm, for replay verification and golden tests.
	Hash string `json:"hash"`
}

// Engine simulates shots for one table profile. It is pure: no IO, no
// clock, no randomness, no map iteration. Same input, same output.
type Engine struct {
	Profile          Profile
	Step             float64 // base timestep, seconds (default 1/960)
	MaxDuration      float64 // simulated seconds cap (default 60)
	KeyframeInterval float64 // seconds between keyframes (default 1/30)

	pockets  []Pocket
	cushions []Segment
	facings  []Segment
}

func NewEngine(p Profile) *Engine {
	return &Engine{
		Profile:          p,
		Step:             1.0 / 960,
		MaxDuration:      60,
		KeyframeInterval: 1.0 / 30,
		pockets:          p.Pockets(),
		cushions:         p.Cushions(),
		facings:          p.Facings(),
	}
}

var ErrInvalidState = errors.New("physics: invalid ball state")

// Simulate runs one shot to rest. If shot is nil, balls are simulated
// from their current velocities (useful for tests and bot search).
// Input balls are copied, never mutated.
func (e *Engine) Simulate(input []Ball, shot *ShotInput) (Result, error) {
	p := e.Profile
	if p.BallRadius <= 0 || p.BallMass <= 0 || p.MuSliding <= 0 ||
		p.MuRolling <= 0 || p.Length <= 0 || p.Width <= 0 ||
		p.CushionNoseHeightRatio >= 2 {
		return Result{}, ErrInvalidState
	}
	balls := make([]Ball, len(input))
	copy(balls, input)
	for i := range balls {
		if balls[i].Orient.IsZero() {
			balls[i].Orient = QuatIdentity()
		} else {
			balls[i].Orient = balls[i].Orient.Norm()
		}
	}
	sort.Slice(balls, func(i, j int) bool { return balls[i].ID < balls[j].ID })

	seen := make(map[int]bool, len(balls))
	for _, b := range balls {
		if seen[b.ID] || math.IsNaN(b.Pos.X) || math.IsNaN(b.Pos.Y) ||
			math.IsNaN(b.Vel.X) || math.IsNaN(b.Vel.Y) {
			return Result{}, ErrInvalidState
		}
		seen[b.ID] = true
	}
	for i := 0; i < len(balls); i++ {
		for j := i + 1; j < len(balls); j++ {
			if balls[i].Pocketed || balls[j].Pocketed {
				continue
			}
			if balls[i].Pos.Dist(balls[j].Pos) < 2*p.BallRadius-1e-6 {
				return Result{}, fmt.Errorf("%w: balls %d and %d overlap",
					ErrInvalidState, balls[i].ID, balls[j].ID)
			}
		}
	}

	res := Result{FirstContactBallID: -1}
	cueID := -1
	if shot != nil {
		cueID = shot.CueBallID
		found := false
		for i := range balls {
			if balls[i].ID == cueID && !balls[i].Pocketed {
				if err := Strike(p, &balls[i], *shot); err != nil {
					return Result{}, err
				}
				found = true
				res.Events = append(res.Events, Event{
					Time: 0, Type: EventCueStrike, BallID: cueID,
					OtherBallID: -1, PocketID: -1, CushionID: -1,
					Pos: balls[i].Pos,
				})
			}
		}
		if !found {
			return Result{}, ErrCueBallAbsent
		}
	}

	snapshot := func(t float64) Keyframe {
		kf := Keyframe{Time: t, Balls: make([]BallSnapshot, len(balls))}
		for i, b := range balls {
			kf.Balls[i] = BallSnapshot{
				ID: b.ID, Pos: b.Pos, Vel: b.Vel, Omega: b.Omega, Orient: b.Orient,
				State: b.State(p.BallRadius).String(), Pocketed: b.Pocketed,
			}
		}
		return kf
	}
	res.Keyframes = append(res.Keyframes, snapshot(0))
	nextKeyframe := e.KeyframeInterval

	t := 0.0
	for t < e.MaxDuration {
		maxSpeed, maxSlip := 0.0, 0.0
		for _, b := range balls {
			if b.Pocketed {
				continue
			}
			if b.Vel.Len() > maxSpeed {
				maxSpeed = b.Vel.Len()
			}
			if s := b.Slip(p.BallRadius).Len(); s > maxSlip {
				maxSlip = s
			}
		}
		// Slip matters: a ball at near-zero velocity with draw spin
		// remaining still has to pull back.
		if maxSpeed < 0.002 && maxSlip < 0.01 {
			break
		}
		// Adaptive step: no ball moves more than R/4 per step, so
		// break-speed balls cannot tunnel through each other.
		dt := e.Step
		if limit := (p.BallRadius / 4) / maxSpeed; limit < dt {
			dt = limit
		}

		prevStates := make([]BallState, len(balls))
		for i := range balls {
			prevStates[i] = balls[i].State(p.BallRadius)
			advanceCloth(p, &balls[i], dt)
		}
		t += dt
		for i := range balls {
			if prevStates[i] == Sliding &&
				balls[i].State(p.BallRadius) == Rolling {
				res.Events = append(res.Events, Event{
					Time: t, Type: EventSlidingToRoll, BallID: balls[i].ID,
					OtherBallID: -1, PocketID: -1, CushionID: -1,
					Pos: balls[i].Pos,
				})
			}
		}

		e.resolveContacts(balls, t, cueID, &res)

		if t >= nextKeyframe {
			res.Keyframes = append(res.Keyframes, snapshot(t))
			nextKeyframe += e.KeyframeInterval
		}
	}

	// Settle: kill residual creep so final state is exact rest.
	for i := range balls {
		if balls[i].Vel.Len() < 0.01 &&
			balls[i].Slip(p.BallRadius).Len() < 0.02 {
			balls[i].Vel = Vec2{}
			balls[i].Omega = Vec3{}
		}
	}
	res.Duration = t
	res.Balls = balls
	res.Keyframes = append(res.Keyframes, snapshot(t))
	res.Events = append(res.Events, Event{
		Time: t, Type: EventBallsStopped, BallID: -1,
		OtherBallID: -1, PocketID: -1, CushionID: -1,
	})
	res.Hash = hashBalls(balls)
	return res, nil
}

// resolveContacts runs pocket, jaw, cushion, and ball-ball resolution
// passes until no new contact is found, so clusters settle in one step.
func (e *Engine) resolveContacts(balls []Ball, t float64, cueID int, res *Result) {
	p := e.Profile
	r := p.BallRadius
	for pass := 0; pass < 8; pass++ {
		changed := false

		// Pocket capture: the ball drops once its centre has crossed the
		// slate cut (the fall line) between the pocket facings. Checked
		// even for a ball that just came to rest there: past the fall line
		// there is no slate, so it cannot stay on the table.
		for i := range balls {
			b := &balls[i]
			if b.Pocketed {
				continue
			}
			for _, pocket := range e.pockets {
				if pocket.Captures(b.Pos) {
					b.Pocketed = true
					b.Pos = pocket.Center
					b.Vel = Vec2{}
					b.Omega = Vec3{}
					res.PocketedBallIDs = append(res.PocketedBallIDs, b.ID)
					res.Events = append(res.Events, Event{
						Time: t, Type: EventPocketed, BallID: b.ID,
						OtherBallID: -1, PocketID: pocket.ID, CushionID: -1,
						Pos: pocket.Center,
					})
					changed = true
					break
				}
			}
		}

		// Cushions, pocket facings and back walls form one closed boundary
		// around the bed. Contacts past a segment end use the radial normal
		// from the end point, which rounds the pocket jaws and closes the
		// joins between cushions and facings.
		for i := range balls {
			b := &balls[i]
			if b.Pocketed || !b.Moving() {
				continue
			}
			for _, seg := range e.cushions {
				if e.hitBoundary(b, seg, r, t, res) {
					changed = true
				}
			}
			for _, seg := range e.facings {
				if e.hitBoundary(b, seg, r, t, res) {
					changed = true
				}
			}
		}

		// Ball to ball, deterministic pair order.
		for i := 0; i < len(balls); i++ {
			for j := i + 1; j < len(balls); j++ {
				if balls[i].Pocketed || balls[j].Pocketed {
					continue
				}
				imp, hit, separated := resolveBallBall(p, &balls[i], &balls[j])
				if separated {
					changed = true
				}
				if hit {
					res.Events = append(res.Events, Event{
						Time: t, Type: EventBallCollision,
						BallID: balls[i].ID, OtherBallID: balls[j].ID,
						PocketID: -1, CushionID: -1, Impulse: imp,
						Pos: balls[i].Pos.Add(balls[j].Pos).Scale(0.5),
					})
					if res.FirstContactBallID == -1 {
						if balls[i].ID == cueID {
							res.FirstContactBallID = balls[j].ID
						} else if balls[j].ID == cueID {
							res.FirstContactBallID = balls[i].ID
						}
					}
				}
			}
		}

		if !changed {
			break
		}
	}
}

func hashBalls(balls []Ball) string {
	h := sha256.New()
	for _, b := range balls {
		fmt.Fprintf(h, "%d:%.4f,%.4f,%t;", b.ID, b.Pos.X, b.Pos.Y, b.Pocketed)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// segHit is one contact between a ball and a boundary segment.
type segHit struct {
	normal Vec2
	depth  float64
	end    int // 0 interior, 1 at A, 2 at B
	ok     bool
}

// segmentHit tests a ball against a boundary segment. Interior contacts
// use the segment normal. Contacts past either end are radial off the end
// point: the ball sees each corner where a cushion meets a facing as a
// rounded jaw, so it cannot slip through the join.
func segmentHit(b *Ball, seg Segment, r float64) segHit {
	ab := seg.B.Sub(seg.A)
	l2 := ab.Len2()
	s := 0.0
	if l2 > 1e-18 {
		s = b.Pos.Sub(seg.A).Dot(ab) / l2
	}
	if s > 0 && s < 1 {
		d := b.Pos.Sub(seg.A).Dot(seg.Normal)
		if d >= r {
			return segHit{}
		}
		return segHit{normal: seg.Normal, depth: r - d, end: 0, ok: true}
	}
	end, which := seg.A, 1
	if s >= 1 {
		end, which = seg.B, 2
	}
	delta := b.Pos.Sub(end)
	dist := delta.Len()
	if dist >= r {
		return segHit{}
	}
	if dist < 1e-12 {
		return segHit{normal: seg.Normal, depth: r, end: which, ok: true}
	}
	return segHit{normal: delta.Scale(1 / dist), depth: r - dist, end: which, ok: true}
}

// hitBoundary resolves one ball against one boundary segment, emitting a
// jaw or cushion event. It reports whether anything changed.
func (e *Engine) hitBoundary(b *Ball, seg Segment, r, t float64, res *Result) bool {
	hit := segmentHit(b, seg, r)
	if !hit.ok || b.Vel.Dot(hit.normal) >= 0 {
		return false
	}
	b.Pos = b.Pos.Add(hit.normal.Scale(hit.depth))
	imp := resolveCushion(e.Profile, b, hit.normal)
	if imp <= 0 {
		return false
	}
	pocketID := seg.PocketID
	if pocketID < 0 {
		if hit.end == 1 && seg.JawA >= 0 {
			pocketID = seg.JawA
		} else if hit.end == 2 && seg.JawB >= 0 {
			pocketID = seg.JawB
		}
	}
	if pocketID >= 0 {
		res.Events = append(res.Events, Event{
			Time: t, Type: EventJawHit, BallID: b.ID,
			OtherBallID: -1, PocketID: pocketID, CushionID: -1,
			Impulse: imp, Pos: b.Pos,
		})
		return true
	}
	res.CushionHits++
	res.Events = append(res.Events, Event{
		Time: t, Type: EventCushionHit, BallID: b.ID,
		OtherBallID: -1, PocketID: -1, CushionID: seg.ID,
		Impulse: imp, Pos: b.Pos,
	})
	return true
}
