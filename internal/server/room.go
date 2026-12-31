package server

import (
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/wongpinter/karambol/internal/game"
	"github.com/wongpinter/karambol/internal/protocol"
)

// Seat is one of the two player slots at a table. It survives disconnects
// during an active match so the same identity can reclaim it.
type Seat struct {
	ID        string
	Name      string
	Token     string
	Ready     bool
	Connected bool
	Wins      int
	client    *Client
	grace     *time.Timer
}

// Room is one carom table. r.mu serializes every state transition, including
// shot simulation, so rules never observe concurrent mutations.
type Room struct {
	mu           sync.Mutex
	hub          *Hub
	log          *slog.Logger
	code         string
	private      bool
	practice     bool
	discipline   game.Discipline
	target       int
	seats        [2]*Seat
	spectators   map[*Client]struct{}
	match        *game.Match
	status       string
	matchNumber  int
	turnDeadline time.Time
	turnToken    int
	turnTimer    *time.Timer
	chatLog      []protocol.ChatMessage
	chatSeq      int
	shotSeq      int
	closed       bool
}

func newRoom(hub *Hub, code string, private, practice bool, discipline game.Discipline, target int) *Room {
	return &Room{
		hub:        hub,
		log:        hub.log,
		code:       code,
		private:    private,
		practice:   practice,
		discipline: discipline,
		target:     target,
		spectators: make(map[*Client]struct{}),
		status:     protocol.StatusWaiting,
	}
}

func (r *Room) seatByID(id string) *Seat {
	for _, s := range r.seats {
		if s != nil && s.ID == id {
			return s
		}
	}
	return nil
}

func (r *Room) seatByClient(c *Client) *Seat {
	for _, s := range r.seats {
		if s != nil && s.client == c {
			return s
		}
	}
	return nil
}

func (r *Room) seatByToken(id, token string) *Seat {
	for _, s := range r.seats {
		if s != nil && s.ID == id && s.Token == token {
			return s
		}
	}
	return nil
}

func (r *Room) recipientsLocked() []*Client {
	out := make([]*Client, 0, len(r.spectators)+2)
	for _, s := range r.seats {
		if s != nil && s.Connected && s.client != nil {
			out = append(out, s.client)
		}
	}
	for c := range r.spectators {
		out = append(out, c)
	}
	return out
}

func (r *Room) playerCountLocked() int {
	n := 0
	for _, s := range r.seats {
		if s != nil {
			n++
		}
	}
	return n
}

func (r *Room) freeSeatIndexLocked() int {
	limit := len(r.seats)
	if r.practice {
		limit = 1
	}
	for i := 0; i < limit; i++ {
		if r.seats[i] == nil {
			return i
		}
	}
	return -1
}

func (r *Room) openSummary() (protocol.RoomSummary, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.private || r.practice || r.status != protocol.StatusWaiting {
		return protocol.RoomSummary{}, false
	}
	if r.playerCountLocked() >= 2 {
		return protocol.RoomSummary{}, false
	}
	host := ""
	for _, s := range r.seats {
		if s != nil {
			host = s.Name
			break
		}
	}
	return protocol.RoomSummary{
		Code:        r.code,
		HostName:    host,
		PlayerCount: r.playerCountLocked(),
		Status:      r.status,
		Discipline:  string(r.discipline),
		Target:      r.target,
	}, true
}

func (r *Room) stateMessageLocked() []byte {
	view := r.viewLocked()
	raw, err := json.Marshal(protocol.ServerMessage{
		Type:  protocol.MsgRoomState,
		State: &view,
	})
	if err != nil {
		r.log.Error("marshal room state", "code", r.code, "err", err)
		return nil
	}
	return raw
}

func (r *Room) chatHistoryLocked() []byte {
	if len(r.chatLog) == 0 {
		return nil
	}
	raw, err := json.Marshal(protocol.ServerMessage{Type: protocol.MsgChat, Chat: append([]protocol.ChatMessage(nil), r.chatLog...)})
	if err != nil {
		r.log.Error("marshal chat history", "code", r.code, "err", err)
		return nil
	}
	return raw
}

func (r *Room) appendChatLocked(from, fromID, role, text string) protocol.ChatMessage {
	r.chatSeq++
	msg := protocol.ChatMessage{
		ID:     r.code + "-" + itoa(r.chatSeq),
		From:   from,
		FromID: fromID,
		Role:   role,
		Text:   text,
		AtMS:   r.hub.cfg.Now().UnixMilli(),
	}
	r.chatLog = append(r.chatLog, msg)
	if len(r.chatLog) > maxChatHistory {
		r.chatLog = r.chatLog[len(r.chatLog)-maxChatHistory:]
	}
	return msg
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func (r *Room) stopTurnTimerLocked() {
	if r.turnTimer != nil {
		r.turnTimer.Stop()
		r.turnTimer = nil
	}
	r.turnToken++
	r.turnDeadline = time.Time{}
}

func (r *Room) stopAllTimersLocked() {
	r.stopTurnTimerLocked()
	for _, s := range r.seats {
		if s != nil && s.grace != nil {
			s.grace.Stop()
			s.grace = nil
		}
	}
}

// markClosedLocked stops clocks, detaches every attached client, and returns
// the clients that should be told the room is gone. Caller must unlock before
// touching the hub or network.
func (r *Room) markClosedLocked() []*Client {
	if r.closed {
		return nil
	}
	r.closed = true
	r.stopAllTimersLocked()
	recipients := r.recipientsLocked()
	for _, s := range r.seats {
		if s != nil && s.client != nil {
			s.client.clearRoom(r)
			s.client = nil
		}
	}
	r.seats = [2]*Seat{}
	for c := range r.spectators {
		c.clearRoom(r)
	}
	r.spectators = make(map[*Client]struct{})
	return recipients
}

func (r *Room) finishClose(recipients []*Client) {
	r.hub.removeRoom(r.code)
	raw, err := json.Marshal(protocol.ServerMessage{
		Type:    protocol.MsgRoomClosed,
		Code:    r.code,
		Message: "Meja ditutup.",
	})
	if err != nil {
		r.log.Error("marshal room_closed", "err", err)
		return
	}
	for _, c := range recipients {
		c.enqueue(raw)
	}
	r.hub.broadcastLobby()
}

// forceClose is used by Hub.Close during shutdown.
func (r *Room) forceClose() {
	r.mu.Lock()
	recipients := r.markClosedLocked()
	r.mu.Unlock()
	r.finishClose(recipients)
}

func broadcast(recipients []*Client, raw []byte) {
	if len(raw) == 0 {
		return
	}
	for _, c := range recipients {
		c.enqueue(raw)
	}
}

func broadcastChat(recipients []*Client, msg protocol.ChatMessage) {
	raw, err := json.Marshal(protocol.ServerMessage{Type: protocol.MsgChat, ChatMessage: &msg})
	if err != nil {
		return
	}
	broadcast(recipients, raw)
}
