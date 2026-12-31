// Package server hosts authoritative multiplayer carom rooms over WebSockets
// and serves the built PixiJS client. Physics and rules stay in internal/game;
// this package owns connections, rooms, clocks, and wire framing.
package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"math/big"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/wongpinter/karambol/internal/game"
	"github.com/wongpinter/karambol/internal/protocol"
)

const (
	defaultTurnTimeout     = 40 * time.Second
	defaultDisconnectGrace = 60 * time.Second
	defaultTarget          = 20
	roomCodeAlphabet       = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	roomCodeLength         = 4
	maxChatHistory         = 60
)

// Config controls room clocks and WebSocket origin policy.
type Config struct {
	TurnTimeout     time.Duration
	DisconnectGrace time.Duration
	OriginPatterns  []string
	Logger          *slog.Logger
	Now             func() time.Time
}

// DefaultConfig returns production defaults.
func DefaultConfig() Config {
	return Config{
		TurnTimeout:     defaultTurnTimeout,
		DisconnectGrace: defaultDisconnectGrace,
		Logger:          slog.Default(),
		Now:             time.Now,
	}
}

// Hub is the registry of connected identities and rooms. hub.mu only guards
// maps; it is never held while calling room methods, which keep lock order
// one-directional (client -> room, never room -> hub).
type Hub struct {
	cfg   Config
	log   *slog.Logger
	table *game.Table
	view  protocol.TableView

	mu      sync.Mutex
	clients map[*Client]struct{}
	tokens  map[string]*Client
	rooms   map[string]*Room
}

// NewHub constructs a hub with the 10 ft UMB carom table.
func NewHub(cfg Config) *Hub {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.TurnTimeout <= 0 {
		cfg.TurnTimeout = defaultTurnTimeout
	}
	if cfg.DisconnectGrace <= 0 {
		cfg.DisconnectGrace = defaultDisconnectGrace
	}
	t := game.NewCaromTable()
	return &Hub{
		cfg:     cfg,
		log:     cfg.Logger,
		table:   t,
		view:    buildTableView(t),
		clients: make(map[*Client]struct{}),
		tokens:  make(map[string]*Client),
		rooms:   make(map[string]*Room),
	}
}

// Close shuts down every room and client. Safe to call more than once.
func (h *Hub) Close() {
	h.mu.Lock()
	clients := make([]*Client, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
	}
	rooms := make([]*Room, 0, len(h.rooms))
	for _, r := range h.rooms {
		rooms = append(rooms, r)
	}
	h.clients = make(map[*Client]struct{})
	h.tokens = make(map[string]*Client)
	h.rooms = make(map[string]*Room)
	h.mu.Unlock()

	for _, r := range rooms {
		r.forceClose()
	}
	for _, c := range clients {
		c.shutdown()
	}
}

// RoomCount reports live rooms, used by health checks and tests.
func (h *Hub) RoomCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms)
}

func (h *Hub) handleMessage(c *Client, raw []byte) {
	var msg protocol.ClientMessage
	if err := json.Unmarshal(raw, &msg); err != nil {
		c.sendError("bad_json", "Pesan bukan JSON yang valid.")
		return
	}
	if msg.Type != protocol.MsgHello && msg.Type != protocol.MsgPing && !c.identified() {
		c.sendError("not_ready", "Kirim hello sebelum bergabung ke meja.")
		return
	}
	switch msg.Type {
	case protocol.MsgHello:
		h.handleHello(c, msg)
	case protocol.MsgSetName:
		if room, _ := c.currentRoom(); room != nil {
			c.sendError("in_room", "Tinggalkan meja sebelum mengganti nama.")
			return
		}
		c.rename(sanitizeName(msg.Name))
	case protocol.MsgGetLobby:
		c.sendMessage(protocol.ServerMessage{Type: protocol.MsgLobby, Lobby: h.lobbySnapshot()})
	case protocol.MsgPing:
		c.sendMessage(protocol.ServerMessage{Type: protocol.MsgPong})
	case protocol.MsgCreate:
		h.handleCreate(c, msg)
	case protocol.MsgQuick:
		h.handleQuickMatch(c, msg)
	case protocol.MsgJoin:
		h.handleJoin(c, msg)
	case protocol.MsgLeave:
		h.handleLeave(c)
	case protocol.MsgReady:
		h.withRoom(c, func(r *Room, role string) {
			if role != protocol.RolePlayer {
				c.sendError("spectator", "Penonton tidak dapat menyatakan siap.")
				return
			}
			r.setReady(c, true)
		})
	case protocol.MsgRematch:
		h.withRoom(c, func(r *Room, role string) {
			if role != protocol.RolePlayer {
				c.sendError("spectator", "Penonton tidak dapat memulai pertandingan baru.")
				return
			}
			r.setReady(c, false)
		})
	case protocol.MsgShoot:
		h.withRoom(c, func(r *Room, role string) {
			if role != protocol.RolePlayer {
				c.sendError("spectator", "Penonton tidak dapat menembak.")
				return
			}
			if msg.Shot == nil {
				c.sendError("bad_shot", "Data tembakan tidak ada.")
				return
			}
			r.shoot(c, *msg.Shot)
		})
	case protocol.MsgRetryShot:
		h.withRoom(c, func(r *Room, role string) {
			if role != protocol.RolePlayer {
				c.sendError("spectator", "Penonton tidak dapat mengulang tembakan.")
				return
			}
			r.retryShot(c)
		})
	case protocol.MsgResetTable:
		h.withRoom(c, func(r *Room, role string) {
			if role != protocol.RolePlayer {
				c.sendError("spectator", "Penonton tidak dapat mengatur ulang meja.")
				return
			}
			r.resetTable(c)
		})
	case protocol.MsgChat:
		h.withRoom(c, func(r *Room, role string) {
			r.sendChat(c, msg.Text, role)
		})
	default:
		c.sendError("unknown_type", "Jenis pesan tidak dikenal.")
	}
}

func (h *Hub) withRoom(c *Client, fn func(r *Room, role string)) {
	room, role := c.currentRoom()
	if room == nil {
		c.sendError("not_in_room", "Bergabung ke meja terlebih dahulu.")
		return
	}
	fn(room, role)
}

func (h *Hub) handleHello(c *Client, msg protocol.ClientMessage) {
	if c.identified() {
		c.sendError("already_hello", "Koneksi ini sudah memiliki identitas.")
		return
	}
	name := sanitizeName(msg.Name)
	token := strings.TrimSpace(msg.Token)
	if !validToken(token) {
		token = newToken()
	}
	old := h.register(c, token)
	id := playerIDForToken(token)
	c.setIdentity(id, name, token)
	if old != nil && old != c {
		old.shutdown()
	}
	c.sendMessage(protocol.ServerMessage{
		Type:  protocol.MsgWelcome,
		You:   &protocol.You{PlayerID: id, Role: "", Token: token, Name: name},
		Table: &h.view,
		Lobby: h.lobbySnapshot(),
	})
}

// register binds a connection to a token, returning any previous connection
// using that token so the caller can close it after releasing the lock.
func (h *Hub) register(c *Client, token string) *Client {
	h.mu.Lock()
	defer h.mu.Unlock()
	old := h.tokens[token]
	if old != nil {
		delete(h.clients, old)
	}
	h.tokens[token] = c
	h.clients[c] = struct{}{}
	return old
}

func (h *Hub) disconnect(c *Client) {
	_, _, token := c.identity()
	h.mu.Lock()
	if _, ok := h.clients[c]; !ok {
		h.mu.Unlock()
		return
	}
	delete(h.clients, c)
	if token != "" && h.tokens[token] == c {
		delete(h.tokens, token)
	}
	h.mu.Unlock()

	room, _ := c.currentRoom()
	if room != nil {
		room.disconnect(c)
	}
	c.setRoom(nil, "")
}

// parseSettings validates the discipline and target from a create/quick
// request, defaulting to three-cushion, 20 points.
func parseSettings(msg protocol.ClientMessage) (game.Discipline, int, bool) {
	d, ok := game.ParseDiscipline(msg.Discipline)
	if !ok {
		return game.DisciplineTiga, 0, false
	}
	target := msg.Target
	if target <= 0 {
		target = defaultTarget
	}
	if target > game.MaxTarget {
		target = game.MaxTarget
	}
	return d, target, true
}

func (h *Hub) handleCreate(c *Client, msg protocol.ClientMessage) {
	d, target, ok := parseSettings(msg)
	if !ok {
		c.sendError("bad_discipline", "Disiplin tidak dikenal. Pilih bebas, satu-bantalan, atau tiga-bantalan.")
		return
	}
	practice := msg.Practice
	if practice {
		target = 0
	}
	h.leaveIfInRoom(c)
	room, ok := h.createRoom(msg.Private || practice, practice, d, target)
	if !ok {
		c.sendError("room_code_exhausted", "Tidak dapat membuat kode meja. Coba lagi.")
		return
	}
	room.Join(c)
	h.broadcastLobby()
}

func (h *Hub) handleQuickMatch(c *Client, msg protocol.ClientMessage) {
	d, target, ok := parseSettings(msg)
	if !ok {
		c.sendError("bad_discipline", "Disiplin tidak dikenal. Pilih bebas, satu-bantalan, atau tiga-bantalan.")
		return
	}
	h.leaveIfInRoom(c)
	for _, room := range h.publicRooms() {
		if room.TryQuickJoin(c, d, target) {
			h.broadcastLobby()
			return
		}
	}
	room, ok := h.createRoom(false, false, d, target)
	if !ok {
		c.sendError("room_code_exhausted", "Tidak dapat membuat kode meja. Coba lagi.")
		return
	}
	room.Join(c)
	room.setReady(c, true)
	h.broadcastLobby()
}

func (h *Hub) handleJoin(c *Client, msg protocol.ClientMessage) {
	code := strings.ToUpper(strings.TrimSpace(msg.RoomCode))
	if len(code) != roomCodeLength {
		c.sendError("bad_room_code", "Kode meja terdiri dari empat karakter.")
		return
	}
	h.mu.Lock()
	room := h.rooms[code]
	h.mu.Unlock()
	if room == nil {
		c.sendError("room_not_found", "Tidak ada meja dengan kode itu.")
		return
	}
	current, _ := c.currentRoom()
	if current != room {
		h.leaveIfInRoom(c)
	}
	room.Join(c)
	h.broadcastLobby()
}

func (h *Hub) handleLeave(c *Client) {
	room, _ := c.currentRoom()
	if room == nil {
		c.sendMessage(protocol.ServerMessage{Type: protocol.MsgLobby, Lobby: h.lobbySnapshot()})
		return
	}
	room.leave(c)
}

func (h *Hub) leaveIfInRoom(c *Client) {
	room, _ := c.currentRoom()
	if room == nil {
		return
	}
	room.leave(c)
}

func (h *Hub) createRoom(private, practice bool, d game.Discipline, target int) (*Room, bool) {
	for attempt := 0; attempt < 8; attempt++ {
		code, ok := newRoomCode()
		if !ok {
			continue
		}
		h.mu.Lock()
		if _, exists := h.rooms[code]; exists {
			h.mu.Unlock()
			continue
		}
		room := newRoom(h, code, private, practice, d, target)
		h.rooms[code] = room
		h.mu.Unlock()
		return room, true
	}
	return nil, false
}

func (h *Hub) publicRooms() []*Room {
	h.mu.Lock()
	out := make([]*Room, 0, len(h.rooms))
	for _, r := range h.rooms {
		out = append(out, r)
	}
	h.mu.Unlock()
	return out
}

func (h *Hub) removeRoom(code string) {
	h.mu.Lock()
	delete(h.rooms, code)
	h.mu.Unlock()
}

func (h *Hub) lobbySnapshot() []protocol.RoomSummary {
	rooms := h.publicRooms()
	out := make([]protocol.RoomSummary, 0, len(rooms))
	for _, r := range rooms {
		if s, ok := r.openSummary(); ok {
			out = append(out, s)
		}
	}
	return out
}

func (h *Hub) broadcastLobby() {
	lobby := h.lobbySnapshot()
	raw, err := json.Marshal(protocol.ServerMessage{Type: protocol.MsgLobby, Lobby: lobby})
	if err != nil {
		h.log.Error("marshal lobby", "err", err)
		return
	}
	h.mu.Lock()
	clients := make([]*Client, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
	}
	h.mu.Unlock()
	for _, c := range clients {
		c.enqueue(raw)
	}
}

func sanitizeName(raw string) string {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(raw))
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	runes := []rune(cleaned)
	if len(runes) > 20 {
		runes = runes[:20]
	}
	if len(runes) == 0 {
		return "Pemain"
	}
	return string(runes)
}

func validToken(token string) bool {
	if len(token) < 16 || len(token) > 96 {
		return false
	}
	for _, r := range token {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

func newToken() string {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return hex.EncodeToString(buf)
}

func playerIDForToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "p_" + hex.EncodeToString(sum[:6])
}

func newRoomCode() (string, bool) {
	buf := make([]byte, roomCodeLength)
	max := big.NewInt(int64(len(roomCodeAlphabet)))
	for i := range buf {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", false
		}
		buf[i] = roomCodeAlphabet[n.Int64()]
	}
	return string(buf), true
}
