// Package timeline converts raw physics keyframes into a compact transport
// format: 0.1 mm integer coordinates at the engine's 30 Hz keyframe rate.
package timeline

import (
	"math"
	"sort"

	"github.com/wongpinter/karambol/physics"
)

// UnitsPerMeter is the fixed-point scale for frame coordinates (0.1 mm).
const UnitsPerMeter = 10000

// QuatScale is the fixed-point scale for unit quaternion components.
const QuatScale = 32767

// Frame is one keyframe. T is milliseconds; P is a flat [x0,y0,x1,y1,...]
// list in the same ball order as BallIDs from the enclosing ShotResult.
// Q is the matching flat list of unit quaternions [x0,y0,z0,w0,...] scaled
// by QuatScale, carrying each ball's rolling orientation for client playback.
type Frame struct {
	T int     `json:"t"`
	P []int32 `json:"p"`
	Q []int16 `json:"q"`
}

// Build returns the ball IDs and compact frames for a physics result.
// Ball order is fixed by the first keyframe, so IDs can be sent once.
func Build(res physics.Result) ([]int, []Frame) {
	if len(res.Keyframes) == 0 {
		return nil, nil
	}
	first := res.Keyframes[0].Balls
	ids := make([]int, len(first))
	index := make(map[int]int, len(first))
	for i, b := range first {
		ids[i] = b.ID
		index[b.ID] = i
	}
	// Defensive: later frames normally keep the same order, but map by ID
	// so a future engine change cannot scramble positions.
	frames := make([]Frame, 0, len(res.Keyframes))
	for _, kf := range res.Keyframes {
		coords := make([]int32, len(ids)*2)
		quats := make([]int16, len(ids)*4)
		for _, b := range kf.Balls {
			i, ok := index[b.ID]
			if !ok {
				continue
			}
			coords[2*i] = quantize(b.Pos.X)
			coords[2*i+1] = quantize(b.Pos.Y)
			q := b.Orient.Norm()
			quats[4*i] = quantizeUnit(q.X)
			quats[4*i+1] = quantizeUnit(q.Y)
			quats[4*i+2] = quantizeUnit(q.Z)
			quats[4*i+3] = quantizeUnit(q.W)
		}
		frames = append(frames, Frame{
			T: int(math.Round(kf.Time * 1000)),
			P: coords,
			Q: quats,
		})
	}
	sort.SliceStable(frames, func(i, j int) bool { return frames[i].T < frames[j].T })
	return ids, frames
}

func quantize(meters float64) int32 {
	return int32(math.Round(meters * UnitsPerMeter))
}

func quantizeUnit(v float64) int16 {
	return int16(math.Round(v * QuatScale))
}
