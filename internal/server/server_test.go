package server

import (
	"context"
	"encoding/json"
	"math"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/wongpinter/karambol/internal/protocol"
)

// testClient is a minimal WebSocket client that records every server message
// so tests can wait for a specific message type after a point in time.
type testClient struct {
	t    *testing.T
	conn *websocket.Conn

	mu     sync.Mutex
	msgs   []protocol.ServerMessage
	notify chan struct{}
}

func newTestClient(t *testing.T, url string) *testClient {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", url, err)
	}
	c := &testClient{t: t, conn: conn, notify: make(chan struct{}, 1)}
	go c.readLoop()
	t.Cleanup(func() { _ = conn.Close(websocket.StatusNormalClosure, "test done") })
	return c
}

func (c *testClient) readLoop() {
	for {
		_, data, err := c.conn.Read(context.Background())
		if err != nil {
			return
		}
		var msg protocol.ServerMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		c.mu.Lock()
		c.msgs = append(c.msgs, msg)
		c.mu.Unlock()
		select {
		case c.notify <- struct{}{}:
		default:
		}
	}
}

func (c *testClient) send(msg protocol.ClientMessage) {
	c.t.Helper()
	raw, err := json.Marshal(msg)
	if err != nil {
		c.t.Fatalf("marshal: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := c.conn.Write(ctx, websocket.MessageText, raw); err != nil {
		c.t.Fatalf("write: %v", err)
	}
}

// waitFor returns the first message at or after index start that matches pred.
// It returns the message and its index. If deadline passes it fails the test.
func (c *testClient) waitFor(start int, timeout time.Duration, pred func(protocol.ServerMessage) bool, label string) (protocol.ServerMessage, int) {
	c.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		c.mu.Lock()
		for i := start; i < len(c.msgs); i++ {
			if pred(c.msgs[i]) {
				msg := c.msgs[i]
				c.mu.Unlock()
				return msg, i
			}
		}
		c.mu.Unlock()
		remaining := time.Until(deadline)
		if remaining <= 0 {
			c.t.Fatalf("timeout waiting for %s", label)
		}
		select {
		case <-c.notify:
		case <-time.After(remaining):
		}
	}
}

func (c *testClient) shutdown() {
	_ = c.conn.Close(websocket.StatusNormalClosure, "bye")
}

func (c *testClient) hello(name string) (protocol.ServerMessage, int) {
	c.send(protocol.ClientMessage{Type: protocol.MsgHello, Name: name})
	return c.waitFor(0, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgWelcome
	}, "welcome")
}

func (c *testClient) waitType(start int, typ string) (protocol.ServerMessage, int) {
	return c.waitFor(start, 4*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == typ
	}, typ)
}

func newTestServer(t *testing.T, cfg Config) (*Hub, string) {
	t.Helper()
	hub := NewHub(cfg)
	t.Cleanup(func() { hub.Close() })
	srv := httptest.NewServer(NewHandler(hub, t.TempDir(), hub.log))
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	return hub, wsURL
}

// aimAt returns the angle from one point to another.
func aimAt(from, to protocol.Point) float64 {
	return math.Atan2(to.Y-from.Y, to.X-from.X)
}

func TestPracticeSessionFlow(t *testing.T) {
	hub, url := newTestServer(t, Config{TurnTimeout: time.Minute, DisconnectGrace: time.Minute})
	c := newTestClient(t, url)
	welcome, idx := c.hello("Latihan")
	if welcome.You == nil || welcome.You.Name != "Latihan" {
		t.Fatalf("welcome identity: %+v", welcome.You)
	}
	spots := welcome.Table.Spots
	if spots.Top.X <= 0 || spots.Bottom.X >= 0 || spots.Centre.X != 0 {
		t.Fatalf("table spots wrong: %+v", spots)
	}
	if len(welcome.Table.Preview) != 3 {
		t.Fatalf("preview balls = %d, want 3", len(welcome.Table.Preview))
	}

	c.send(protocol.ClientMessage{Type: protocol.MsgCreate, Practice: true, Discipline: "bebas"})
	state, idx := c.waitType(idx, protocol.MsgRoomState)
	if !state.State.Practice || state.State.Discipline != "bebas" || state.State.Game == nil || !state.State.Game.Solo {
		t.Fatalf("practice room state wrong: %+v", state.State)
	}
	if state.State.Game.OpeningPending != true || len(state.State.Game.Balls) != 3 {
		t.Fatalf("practice opening wrong: %+v", state.State.Game)
	}
	code := state.State.Code

	// Opening shot straight at red from a start spot.
	white := state.State.Game.Balls[0].Pos
	red := state.State.Game.Balls[2].Pos
	angle := aimAt(white, red)
	c.send(protocol.ClientMessage{Type: protocol.MsgShoot, Shot: &protocol.ShotPayload{
		Angle: angle, CueSpeed: 2.4, TipX: 0, TipY: 0, Elevation: 0,
	}})
	res, idx := c.waitType(idx, protocol.MsgShotResult)
	if res.Shot == nil {
		t.Fatal("shot result empty")
	}
	if len(res.Shot.Frames) == 0 || res.Shot.DurationMS <= 0 {
		t.Fatalf("timeline missing: frames=%d duration=%d", len(res.Shot.Frames), res.Shot.DurationMS)
	}
	if res.Shot.Outcome.Outcome == "foul_opening" {
		t.Fatalf("opening must hit red first: %+v", res.Shot.Outcome)
	}
	if res.Shot.State == nil || res.Shot.State.Game.ShotCount != 1 || res.Shot.State.Game.OpeningPending {
		t.Fatalf("post-shot state wrong: %+v", res.Shot.State)
	}
	if res.Shot.State.Game.CanRetry != true {
		t.Fatal("practice should allow retry after a shot")
	}

	// Retry restores the pre-shot table.
	c.send(protocol.ClientMessage{Type: protocol.MsgRetryShot})
	retry, idx := c.waitFor(idx+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgRoomState && m.State != nil && m.State.Code == code
	}, "room_state after retry")
	if retry.State.Game.ShotCount != 0 || !retry.State.Game.OpeningPending {
		t.Fatalf("retry did not restore: %+v", retry.State.Game)
	}

	// Second shot then reset table.
	c.send(protocol.ClientMessage{Type: protocol.MsgShoot, Shot: &protocol.ShotPayload{
		Angle: angle + 0.5, CueSpeed: 2.0, TipX: 0, TipY: 0, Elevation: 0,
	}})
	_, idx = c.waitType(idx+1, protocol.MsgShotResult)
	c.send(protocol.ClientMessage{Type: protocol.MsgResetTable})
	reset, idx := c.waitFor(idx+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgRoomState && m.State != nil && m.State.Code == code
	}, "room_state after reset")
	if reset.State.Game.ShotCount != 0 || reset.State.Game.Scores[reset.State.Game.TurnPlayerID] != 0 || reset.State.Game.CanRetry {
		t.Fatalf("reset did not clear session: %+v", reset.State.Game)
	}

	// A spectator cannot join a private practice table.
	other := newTestClient(t, url)
	other.hello("Pengintip")
	other.send(protocol.ClientMessage{Type: protocol.MsgJoin, RoomCode: code})
	_, _ = other.waitFor(0, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgError && m.Code == "room_not_found"
	}, "practice join denied")

	// Leaving the last seat closes the room and drops the client in the lobby.
	c.send(protocol.ClientMessage{Type: protocol.MsgLeave})
	c.waitType(idx, protocol.MsgLobby)
	deadline := time.Now().Add(2 * time.Second)
	for hub.RoomCount() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("room count = %d, want 0", hub.RoomCount())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestOnlineMatchRulesAndForfeit(t *testing.T) {
	hub, url := newTestServer(t, Config{TurnTimeout: time.Minute, DisconnectGrace: 80 * time.Millisecond})
	a := newTestClient(t, url)
	b := newTestClient(t, url)
	welcomeA, idxA := a.hello("Andi")
	_, idxB := b.hello("Budi")

	// Private room, straight rail, target 1 point.
	a.send(protocol.ClientMessage{Type: protocol.MsgCreate, Private: true, Discipline: "bebas", Target: 1})
	created, idxA := a.waitType(idxA, protocol.MsgRoomState)
	code := created.State.Code
	if created.State.Status != protocol.StatusWaiting || created.State.Target != 1 {
		t.Fatalf("created state: %+v", created.State)
	}

	b.send(protocol.ClientMessage{Type: protocol.MsgJoin, RoomCode: code})
	joined, idxB := b.waitType(idxB, protocol.MsgRoomState)
	if len(joined.State.Players) != 2 {
		t.Fatalf("players = %d, want 2", len(joined.State.Players))
	}
	seatA := joined.State.Players[0]
	seatB := joined.State.Players[1]
	if seatA.Ball != protocol.BallWhite || seatB.Ball != protocol.BallYellow {
		t.Fatalf("seat balls wrong: %s / %s", seatA.Ball, seatB.Ball)
	}
	if seatA.ID == seatB.ID {
		t.Fatal("distinct player IDs expected")
	}
	// Private rooms never appear in the lobby.
	for _, r := range welcomeA.Lobby {
		if r.Code == code {
			t.Fatal("private room listed in lobby")
		}
	}

	// Both ready starts the match; seat 0 (white) opens.
	a.send(protocol.ClientMessage{Type: protocol.MsgReady})
	b.send(protocol.ClientMessage{Type: protocol.MsgReady})
	playA, idxA := a.waitFor(idxA+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgRoomState && m.State != nil && m.State.Status == protocol.StatusPlaying
	}, "playing state for A")
	_, idxB = b.waitFor(idxB+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgRoomState && m.State != nil && m.State.Status == protocol.StatusPlaying
	}, "playing state for B")
	if playA.State.TurnDeadlineMS == 0 || playA.State.TurnDurationMS == 0 {
		t.Fatalf("turn clock missing: %+v", playA.State)
	}
	game := playA.State.Game
	if game == nil || game.TurnPlayerID != seatA.ID || !game.OpeningPending {
		t.Fatalf("game start wrong: %+v", game)
	}

	// Budi (yellow) cannot shoot out of turn.
	b.send(protocol.ClientMessage{Type: protocol.MsgShoot, Shot: &protocol.ShotPayload{Angle: 0, CueSpeed: 2, TipX: 0, TipY: 0}})
	_, idxB = b.waitFor(idxB+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgError && m.Code == "not_your_turn"
	}, "not_your_turn error")

	// Andi aims at red for a legal opening: white -> red -> yellow on a
	// straightish line is not guaranteed, but hitting red first is.
	white := game.Balls[0].Pos
	red := game.Balls[2].Pos
	a.send(protocol.ClientMessage{Type: protocol.MsgShoot, Shot: &protocol.ShotPayload{
		Angle: aimAt(white, red), CueSpeed: 2.4, TipX: 0, TipY: 0, Elevation: 0,
	}})
	shotA, idxA := a.waitType(idxA, protocol.MsgShotResult)
	shotB, idxB := b.waitType(idxB, protocol.MsgShotResult)
	if shotA.Shot.ShotID != shotB.Shot.ShotID || shotA.Shot.By != seatA.ID {
		t.Fatalf("shot broadcast mismatch: %+v vs %+v", shotA.Shot.ShotID, shotB.Shot.ShotID)
	}
	if shotA.Shot.Outcome.Outcome == "foul_opening" {
		t.Fatalf("opening must hit red first: %+v", shotA.Shot.Outcome)
	}
	if shotA.Shot.State == nil || shotA.Shot.State.Game.ShotCount != 1 {
		t.Fatalf("post-shot state missing: %+v", shotA.Shot.State)
	}
	// The client sees the exact input echoed back with the normalized angle.
	if shotA.Shot.Input.CueSpeed != 2.4 {
		t.Fatalf("input echo wrong: %+v", shotA.Shot.Input)
	}

	// Chat relays with sender identity.
	a.send(protocol.ClientMessage{Type: protocol.MsgChat, Text: "  halo   meja  "})
	chat, idxB := b.waitFor(idxB+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgChat && m.ChatMessage != nil
	}, "chat message")
	if chat.ChatMessage.From != "Andi" || chat.ChatMessage.Text != "halo meja" || chat.ChatMessage.FromID != seatA.ID {
		t.Fatalf("chat wrong: %+v", chat.ChatMessage)
	}

	// Blank chat is ignored (no echo).
	a.send(protocol.ClientMessage{Type: protocol.MsgChat, Text: "   "})
	time.Sleep(80 * time.Millisecond)
	b.mu.Lock()
	for _, m := range b.msgs[idxB+1:] {
		if m.Type == protocol.MsgChat && m.ChatMessage != nil && strings.TrimSpace(m.ChatMessage.Text) == "" {
			b.mu.Unlock()
			t.Fatal("blank chat must not be relayed")
		}
	}
	b.mu.Unlock()

	// After one turn passes, or if the shot scored (turn continues), the
	// active player can act. Test chat plus ready/rematch doesn't break.
	// Andi disconnects mid-match: Budi wins after the grace period.
	a.shutdown()
	ended, _ := b.waitFor(idxB+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgRoomState && m.State != nil &&
			m.State.Status == protocol.StatusEnded && m.State.Game != nil && m.State.Game.WinnerID == seatB.ID
	}, "forfeit ended state")
	if len(ended.State.Players) != 1 || ended.State.Players[0].Wins != 1 {
		t.Fatalf("forfeit seats wrong: %+v", ended.State.Players)
	}
	if hub.RoomCount() == 0 {
		t.Fatal("room should remain until the survivor leaves")
	}
}

func TestRematchSwapsBreaker(t *testing.T) {
	_, url := newTestServer(t, Config{TurnTimeout: time.Minute, DisconnectGrace: time.Minute})
	a := newTestClient(t, url)
	b := newTestClient(t, url)
	_, idxA := a.hello("Andi")
	_, idxB := b.hello("Budi")
	a.send(protocol.ClientMessage{Type: protocol.MsgCreate, Discipline: "satu-bantalan", Target: 5})
	created, idxA := a.waitType(idxA, protocol.MsgRoomState)
	b.send(protocol.ClientMessage{Type: protocol.MsgJoin, RoomCode: created.State.Code})
	joined, idxB := b.waitType(idxB, protocol.MsgRoomState)
	budiID := ""
	for _, p := range joined.State.Players {
		if p.Name == "Budi" {
			budiID = p.ID
		}
	}
	if created.State.Discipline != "satu-bantalan" || created.State.Game != nil {
		t.Fatalf("waiting room must expose discipline without game: %+v", created.State)
	}
	a.send(protocol.ClientMessage{Type: protocol.MsgReady})
	b.send(protocol.ClientMessage{Type: protocol.MsgReady})
	first, idxA := a.waitFor(idxA+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgRoomState && m.State != nil && m.State.Status == protocol.StatusPlaying
	}, "first match playing")
	_, idxB = b.waitFor(idxB+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgRoomState && m.State != nil && m.State.Status == protocol.StatusPlaying
	}, "B playing")
	if first.State.Game.RequiredCushions != 1 {
		t.Fatalf("one-cushion required = %d", first.State.Game.RequiredCushions)
	}

	// Budi leaves the active match -> Andi wins, then Budi rejoins as a new
	// seat and the rematch switches the breaker to seat 1.
	b.send(protocol.ClientMessage{Type: protocol.MsgLeave})
	ended, idxA := a.waitFor(idxA+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgRoomState && m.State != nil && m.State.Status == protocol.StatusEnded
	}, "ended after leave")
	if ended.State.Game.WinnerID == "" {
		t.Fatal("leaving must forfeit the match")
	}
	// Rematch flow: both ready again. Budi is still connected? He left, so
	// let him rejoin the room by code, then both ready.
	b.send(protocol.ClientMessage{Type: protocol.MsgJoin, RoomCode: created.State.Code})
	joined2, idxB := b.waitFor(idxB+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgRoomState && m.State != nil && m.State.Code == created.State.Code
	}, "rejoin room_state")
	if joined2.State.Status != protocol.StatusEnded || len(joined2.State.Players) != 2 {
		t.Fatalf("rejoin state: status=%s players=%d", joined2.State.Status, len(joined2.State.Players))
	}
	a.send(protocol.ClientMessage{Type: protocol.MsgRematch})
	b.send(protocol.ClientMessage{Type: protocol.MsgRematch})
	second, _ := a.waitFor(idxA+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgRoomState && m.State != nil && m.State.Status == protocol.StatusPlaying && m.State.Game != nil && m.State.Game.ShotCount == 0
	}, "second match playing")
	// The breaker alternates after a completed match and always owns white.
	white := ""
	for _, p := range second.State.Players {
		if p.Ball == protocol.BallWhite {
			white = p.ID
		}
	}
	if second.State.Game.TurnPlayerID != white {
		t.Fatalf("rematch breaker = %q, want white owner %q", second.State.Game.TurnPlayerID, white)
	}
	if white != budiID {
		t.Fatalf("rematch breaker = %q, want previous non-breaker %q", white, budiID)
	}
}

func TestSettingsValidation(t *testing.T) {
	_, url := newTestServer(t, DefaultConfig())
	c := newTestClient(t, url)
	_, idx := c.hello("Validasi")
	c.send(protocol.ClientMessage{Type: protocol.MsgCreate, Discipline: "sembilan-bola"})
	_, idx = c.waitFor(idx, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgError && m.Code == "bad_discipline"
	}, "bad_discipline")
	c.send(protocol.ClientMessage{Type: protocol.MsgJoin, RoomCode: "ZZZZ"})
	_, idx = c.waitFor(idx+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgError && m.Code == "room_not_found"
	}, "room_not_found")
	c.send(protocol.ClientMessage{Type: protocol.MsgJoin, RoomCode: "ABC"})
	_, idx = c.waitFor(idx+1, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgError && m.Code == "bad_room_code"
	}, "bad_room_code")
	// Missing hello is rejected.
	raw := newTestClient(t, url)
	raw.send(protocol.ClientMessage{Type: protocol.MsgGetLobby})
	raw.waitFor(0, 3*time.Second, func(m protocol.ServerMessage) bool {
		return m.Type == protocol.MsgError && m.Code == "not_ready"
	}, "not_ready")
}

func TestQuickMatchPairsTwoStrangers(t *testing.T) {
	_, url := newTestServer(t, DefaultConfig())
	a := newTestClient(t, url)
	b := newTestClient(t, url)
	_, idxA := a.hello("Pemain A")
	_, idxB := b.hello("Pemain B")
	a.send(protocol.ClientMessage{Type: protocol.MsgQuick, Discipline: "tiga-bantalan", Target: 10})
	created, idxA := a.waitType(idxA, protocol.MsgRoomState)
	if created.State.Status != protocol.StatusWaiting || created.State.Private {
		t.Fatalf("quick host room: %+v", created.State)
	}
	b.send(protocol.ClientMessage{Type: protocol.MsgQuick, Discipline: "tiga-bantalan", Target: 10})
	joined, idxB := b.waitType(idxB, protocol.MsgRoomState)
	if joined.State.Code != created.State.Code || len(joined.State.Players) != 2 {
		t.Fatalf("quick match should fill the open table: code=%s players=%d", joined.State.Code, len(joined.State.Players))
	}
	if joined.State.Status != protocol.StatusPlaying {
		t.Fatalf("quick join with both ready should start: %s", joined.State.Status)
	}
}
