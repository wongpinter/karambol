package server

import (
	"time"

	"github.com/wongpinter/karambol/internal/game"
	"github.com/wongpinter/karambol/internal/protocol"
)

// Join attaches a client as a reconnecting player, a new seated player, or a
// spectator, in that order of preference.
func (r *Room) Join(c *Client) {
	id, name, token := c.identity()
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		c.sendError("room_not_found", "Meja itu sudah ditutup.")
		return
	}
	if r.practice && (token == "" || (r.seatByToken(id, token) == nil && r.playerCountLocked() > 0)) {
		r.mu.Unlock()
		c.sendError("room_not_found", "Meja itu adalah sesi latihan pribadi.")
		return
	}
	role := protocol.RoleSpectator
	seated := false
	if seat := r.seatByToken(id, token); seat != nil && token != "" {
		delete(r.spectators, c)
		if seat.client != nil && seat.client != c {
			seat.client.clearRoom(r)
		}
		seat.client = c
		seat.Connected = true
		if seat.grace != nil {
			seat.grace.Stop()
			seat.grace = nil
		}
		role = protocol.RolePlayer
		seated = true
	} else if idx := r.freeSeatIndexLocked(); idx >= 0 && r.status != protocol.StatusPlaying {
		delete(r.spectators, c)
		r.seats[idx] = &Seat{
			ID: id, Name: name, Token: token,
			Connected: true, client: c,
		}
		role = protocol.RolePlayer
		seated = true
	} else {
		r.spectators[c] = struct{}{}
	}
	var startChat *protocol.ChatMessage
	if seated && r.practice && r.match == nil {
		startChat = r.startMatchLocked()
	}
	c.setRoom(r, role)
	stateRaw := r.stateMessageLocked()
	historyRaw := r.chatHistoryLocked()
	recipients := r.recipientsLocked()
	r.mu.Unlock()

	c.enqueue(stateRaw)
	if historyRaw != nil {
		c.enqueue(historyRaw)
	}
	broadcastExcept(recipients, stateRaw, c)
	if startChat != nil {
		broadcastChat(recipients, *startChat)
	}
	if seated {
		r.hub.broadcastLobby()
	}
}

// TryQuickJoin is the race-safe quick-match join. It refuses rooms that are
// private, practice, active, full, or set up for different rules.
func (r *Room) TryQuickJoin(c *Client, d game.Discipline, target int) bool {
	id, name, token := c.identity()
	r.mu.Lock()
	if r.closed || r.private || r.practice || r.status != protocol.StatusWaiting ||
		r.discipline != d || r.target != target {
		r.mu.Unlock()
		return false
	}
	idx := r.freeSeatIndexLocked()
	if idx < 0 {
		r.mu.Unlock()
		return false
	}
	delete(r.spectators, c)
	r.seats[idx] = &Seat{ID: id, Name: name, Token: token, Connected: true, client: c, Ready: true}
	c.setRoom(r, protocol.RolePlayer)
	var systemChat *protocol.ChatMessage
	var started bool
	if r.bothReadyLocked() {
		started = true
		systemChat = r.startMatchLocked()
	}
	stateRaw := r.stateMessageLocked()
	historyRaw := r.chatHistoryLocked()
	recipients := r.recipientsLocked()
	r.mu.Unlock()

	c.enqueue(stateRaw)
	if historyRaw != nil {
		c.enqueue(historyRaw)
	}
	broadcastExcept(recipients, stateRaw, c)
	if systemChat != nil {
		broadcastChat(recipients, *systemChat)
	}
	if started {
		r.hub.broadcastLobby()
	}
	return true
}

func broadcastExcept(recipients []*Client, raw []byte, skip *Client) {
	if len(raw) == 0 {
		return
	}
	for _, rcpt := range recipients {
		if rcpt == skip {
			continue
		}
		rcpt.enqueue(raw)
	}
}

// setReady either toggles the player's ready flag (toggle=true) or forces it
// on (toggle=false, used by rematch).
func (r *Room) setReady(c *Client, toggle bool) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	seat := r.seatByClient(c)
	if seat == nil {
		r.mu.Unlock()
		c.sendError("not_seated", "Anda tidak duduk di meja ini.")
		return
	}
	if r.practice {
		if toggle {
			r.mu.Unlock()
			c.sendError("practice_session", "Sesi latihan tidak memerlukan status siap.")
			return
		}
		var systemChat *protocol.ChatMessage
		if r.match == nil {
			systemChat = r.startMatchLocked()
		}
		stateRaw := r.stateMessageLocked()
		recipients := r.recipientsLocked()
		r.mu.Unlock()
		broadcast(recipients, stateRaw)
		if systemChat != nil {
			broadcastChat(recipients, *systemChat)
		}
		return
	}
	if r.status == protocol.StatusPlaying {
		r.mu.Unlock()
		c.sendError("match_in_progress", "Pertandingan sedang berlangsung.")
		return
	}
	if toggle {
		seat.Ready = !seat.Ready
	} else {
		seat.Ready = true
	}

	var systemChat *protocol.ChatMessage
	started := false
	if r.bothReadyLocked() {
		started = true
		systemChat = r.startMatchLocked()
	}
	stateRaw := r.stateMessageLocked()
	recipients := r.recipientsLocked()
	r.mu.Unlock()

	broadcast(recipients, stateRaw)
	if systemChat != nil {
		broadcastChat(recipients, *systemChat)
	}
	if started {
		r.hub.broadcastLobby()
	}
}

func (r *Room) bothReadyLocked() bool {
	for _, s := range r.seats {
		if s == nil || !s.Ready || !s.Connected {
			return false
		}
	}
	return r.status == protocol.StatusWaiting || r.status == protocol.StatusEnded
}

func (r *Room) startMatchLocked() *protocol.ChatMessage {
	if r.practice {
		seat := r.seats[0]
		r.matchNumber++
		r.match = game.NewSoloMatch(r.discipline, seat.ID)
		r.status = protocol.StatusPlaying
		seat.Ready = false
		r.stopTurnTimerLocked()
		msg := r.appendChatLocked("Meja", "", "system", seat.Name+" memulai latihan "+r.discipline.Label()+".")
		return &msg
	}
	breakerIdx := r.matchNumber % 2
	breaker := r.seats[breakerIdx]
	opponent := r.seats[1-breakerIdx]
	r.matchNumber++
	r.match = game.NewMatch(r.discipline, r.target, breaker.ID, opponent.ID)
	r.status = protocol.StatusPlaying
	r.seats[0].Ready = false
	r.seats[1].Ready = false
	r.scheduleTurnClockLocked()
	msg := r.appendChatLocked("Meja", "", "system",
		breaker.Name+" memulai "+r.discipline.Label()+" "+itoa(r.target)+" poin melawan "+opponent.Name+".")
	return &msg
}

// leave removes a client from the table. Leaving an active match forfeits it
// immediately; waiting rooms simply free the seat.
func (r *Room) leave(c *Client) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	var chat *protocol.ChatMessage
	seat := r.seatByClient(c)
	if seat != nil {
		r.removeSeatClientLocked(seat)
		if r.status == protocol.StatusPlaying && r.match != nil && r.match.WinnerID() == "" && !r.practice {
			opponentID := r.match.Opponent(seat.ID)
			chat = r.finishForfeitLocked(opponentID, seat.Name+" keluar dari pertandingan.")
		}
		r.setSeatLocked(seat, nil)
		if r.status != protocol.StatusEnded {
			msg := r.appendChatLocked("Meja", "", "system", seat.Name+" meninggalkan meja.")
			chat = &msg
		}
	} else if _, ok := r.spectators[c]; ok {
		delete(r.spectators, c)
	}
	c.clearRoom(r)

	var closedRecipients []*Client
	closedNow := false
	var stateRaw []byte
	var recipients []*Client
	if r.playerCountLocked() == 0 {
		closedRecipients = r.markClosedLocked()
		closedNow = true
	} else {
		stateRaw = r.stateMessageLocked()
		recipients = r.recipientsLocked()
	}
	r.mu.Unlock()

	if closedNow {
		r.finishClose(closedRecipients)
	} else {
		broadcast(recipients, stateRaw)
		if chat != nil {
			broadcastChat(recipients, *chat)
		}
		r.hub.broadcastLobby()
	}
	// The leaver lands in the lobby.
	c.sendMessage(protocol.ServerMessage{Type: protocol.MsgLobby, Lobby: r.hub.lobbySnapshot()})
}

// removeSeatClientLocked detaches a seat's connection and stops its grace timer.
func (r *Room) removeSeatClientLocked(seat *Seat) {
	if seat.grace != nil {
		seat.grace.Stop()
		seat.grace = nil
	}
	if seat.client != nil {
		seat.client.clearRoom(r)
	}
	seat.client = nil
	seat.Connected = false
}

func (r *Room) setSeatLocked(seat *Seat, replacement *Seat) {
	for i, s := range r.seats {
		if s == seat {
			r.seats[i] = replacement
			return
		}
	}
}

// disconnect handles a transport loss. Active matches reserve the seat for a
// reconnect grace period; waiting and finished rooms release it right away.
func (r *Room) disconnect(c *Client) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	if _, ok := r.spectators[c]; ok {
		delete(r.spectators, c)
		stateRaw := r.stateMessageLocked()
		recipients := r.recipientsLocked()
		r.mu.Unlock()
		broadcast(recipients, stateRaw)
		return
	}
	seat := r.seatByClient(c)
	if seat == nil {
		r.mu.Unlock()
		return
	}
	seat.client = nil
	seat.Connected = false
	seat.Ready = false

	var closedRecipients []*Client
	closedNow := false
	var stateRaw []byte
	var recipients []*Client
	var chat *protocol.ChatMessage

	switch {
	case r.status == protocol.StatusPlaying && r.match != nil && r.match.WinnerID() == "":
		if seat.grace != nil {
			seat.grace.Stop()
		}
		playerID, token := seat.ID, seat.Token
		seat.grace = time.AfterFunc(r.hub.cfg.DisconnectGrace, func() {
			r.graceExpired(playerID, token)
		})
		stateRaw = r.stateMessageLocked()
		recipients = r.recipientsLocked()
	default:
		name := seat.Name
		r.removeSeatClientLocked(seat)
		r.setSeatLocked(seat, nil)
		if r.playerCountLocked() == 0 {
			closedRecipients = r.markClosedLocked()
			closedNow = true
		} else {
			stateRaw = r.stateMessageLocked()
			recipients = r.recipientsLocked()
			msg := r.appendChatLocked("Meja", "", "system", name+" meninggalkan meja.")
			chat = &msg
		}
	}
	r.mu.Unlock()

	if closedNow {
		r.finishClose(closedRecipients)
		return
	}
	broadcast(recipients, stateRaw)
	if chat != nil {
		broadcastChat(recipients, *chat)
	}
	r.hub.broadcastLobby()
}

func (r *Room) graceExpired(playerID, token string) {
	r.mu.Lock()
	if r.closed || r.match == nil {
		r.mu.Unlock()
		return
	}
	seat := r.seatByToken(playerID, token)
	if seat == nil || seat.Connected || seat.client != nil {
		r.mu.Unlock()
		return
	}
	seat.grace = nil
	name := seat.Name
	var chat *protocol.ChatMessage
	if r.status == protocol.StatusPlaying && r.match.WinnerID() == "" && !r.practice {
		opponentID := r.match.Opponent(playerID)
		chat = r.finishForfeitLocked(opponentID, name+" terputus — lawan menang.")
	}
	r.removeSeatClientLocked(seat)
	r.setSeatLocked(seat, nil)
	var closedRecipients []*Client
	closedNow := false
	var stateRaw []byte
	var recipients []*Client
	if r.playerCountLocked() == 0 {
		closedRecipients = r.markClosedLocked()
		closedNow = true
	} else {
		stateRaw = r.stateMessageLocked()
		recipients = r.recipientsLocked()
		if chat == nil {
			msg := r.appendChatLocked("Meja", "", "system", name+" meninggalkan meja.")
			chat = &msg
		}
	}
	r.mu.Unlock()

	if closedNow {
		r.finishClose(closedRecipients)
		return
	}
	broadcast(recipients, stateRaw)
	if chat != nil {
		broadcastChat(recipients, *chat)
	}
	r.hub.broadcastLobby()
}

// finishForfeitLocked ends an active match in favour of winnerID and records
// the win once. Caller broadcasts the returned chat message and state.
func (r *Room) finishForfeitLocked(winnerID, message string) *protocol.ChatMessage {
	if r.match == nil || winnerID == "" || r.match.WinnerID() != "" {
		return nil
	}
	r.match.Forfeit(winnerID, message)
	if r.match.WinnerID() == "" {
		return nil
	}
	r.status = protocol.StatusEnded
	r.stopTurnTimerLocked()
	if s := r.seatByID(winnerID); s != nil {
		s.Wins++
	}
	msg := r.appendChatLocked("Meja", "", "system", message)
	return &msg
}
