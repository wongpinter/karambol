package server

import (
	"github.com/wongpinter/karambol/internal/game"
	"github.com/wongpinter/karambol/internal/protocol"
	"github.com/wongpinter/karambol/physics"
)

func buildTableView(t *game.Table) protocol.TableView {
	pt := func(v physics.Vec2) protocol.Point { return protocol.Point{X: v.X, Y: v.Y} }
	view := protocol.TableView{
		Length:     t.Profile.Length,
		Width:      t.Profile.Width,
		BallRadius: t.Profile.BallRadius,
		Spots: protocol.SpotsView{
			Top:    pt(t.TopSpot),
			Bottom: pt(t.BottomSpot),
			Centre: pt(t.CentreSpot),
			Starts: [2]protocol.Point{pt(t.StartSpots[0]), pt(t.StartSpots[1])},
		},
		Preview: make([]protocol.BallView, 0, len(t.Initial)),
	}
	for _, b := range t.Initial {
		view.Preview = append(view.Preview, protocol.BallView{
			ID:     b.ID,
			Label:  b.Label,
			Pos:    protocol.Point{X: b.Pos.X, Y: b.Pos.Y},
			Orient: orientArray(b.Orient),
		})
	}
	return view
}

func ballView(b physics.Ball) protocol.BallView {
	return protocol.BallView{
		ID:     b.ID,
		Label:  b.Label,
		Pos:    protocol.Point{X: b.Pos.X, Y: b.Pos.Y},
		Orient: orientArray(b.Orient),
	}
}

func (r *Room) viewLocked() protocol.RoomView {
	now := r.hub.cfg.Now()
	players := make([]protocol.PlayerView, 0, 2)
	for i, s := range r.seats {
		if s == nil {
			continue
		}
		ball := protocol.BallWhite
		if i == 1 {
			ball = protocol.BallYellow
		}
		if r.match != nil {
			ball = game.BallLabel(r.match.CueBallFor(s.ID))
		}
		players = append(players, protocol.PlayerView{
			ID:        s.ID,
			Name:      s.Name,
			Ball:      ball,
			Ready:     s.Ready,
			Connected: s.Connected,
			Wins:      s.Wins,
		})
	}
	discipline := r.discipline
	target := r.target
	if r.match != nil {
		discipline = r.match.Discipline()
		target = r.match.Target()
	}
	view := protocol.RoomView{
		Code:           r.code,
		Private:        r.private,
		Status:         r.status,
		Players:        players,
		Spectators:     len(r.spectators),
		Table:          r.hub.view,
		Discipline:     string(discipline),
		Target:         target,
		Practice:       r.practice,
		TurnDurationMS: r.hub.cfg.TurnTimeout.Milliseconds(),
		NowMS:          now.UnixMilli(),
	}
	if r.status == protocol.StatusPlaying && !r.turnDeadline.IsZero() {
		view.TurnDeadlineMS = r.turnDeadline.UnixMilli()
	}
	if r.match != nil {
		view.Game = buildGameView(r.match)
	}
	return view
}

func buildGameView(m *game.Match) *protocol.GameView {
	st := m.State()
	balls := make([]protocol.BallView, 0, len(st.Balls))
	for _, b := range st.Balls {
		balls = append(balls, ballView(b))
	}
	return &protocol.GameView{
		Balls:            balls,
		TurnPlayerID:     st.TurnPlayerID,
		Discipline:       string(st.Discipline),
		Target:           st.Target,
		Scores:           st.Scores,
		Innings:          st.Innings,
		HighRun:          st.HighRun,
		CurrentRun:       st.CurrentRun,
		ShotCount:        st.ShotCount,
		WinnerID:         st.WinnerID,
		Message:          st.Message,
		OpeningPending:   st.OpeningPending,
		InContact:        st.InContact,
		CanRetry:         st.CanRetry,
		RequiredCushions: st.RequiredCushions,
		Solo:             st.Solo,
	}
}

// orientArray serializes a ball orientation as a normalized [x,y,z,w]
// quaternion for the client's rotation rendering.
func orientArray(q physics.Quat) [4]float64 {
	if q.IsZero() {
		q = physics.QuatIdentity()
	} else {
		q = q.Norm()
	}
	return [4]float64{q.X, q.Y, q.Z, q.W}
}
