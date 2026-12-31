package server

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/wongpinter/karambol/internal/game"
	"github.com/wongpinter/karambol/internal/protocol"
	"github.com/wongpinter/karambol/internal/timeline"
	"github.com/wongpinter/karambol/physics"
)

const chatTextLimit = 240

// scheduleTurnClockLocked starts a fresh shot clock for whoever is up next.
// Bumping turnToken invalidates any timer callback already queued on r.mu.
func (r *Room) scheduleTurnClockLocked() {
	r.scheduleTurnClockAfterLocked(0)
}

// scheduleTurnClockAfterLocked keeps the next player's full thinking time
// after the shot animation finishes. Without the delay, a long roll would
// consume most of the opponent's clock while the broadcast is still playing.
func (r *Room) scheduleTurnClockAfterLocked(delay time.Duration) {
	r.stopTurnTimerLocked()
	if r.practice || r.closed || r.status != protocol.StatusPlaying || r.match == nil || r.match.WinnerID() != "" {
		return
	}
	timeout := r.hub.cfg.TurnTimeout
	if timeout <= 0 {
		return
	}
	if delay < 0 {
		delay = 0
	}
	token := r.turnToken
	r.turnDeadline = r.hub.cfg.Now().Add(delay + timeout)
	r.turnTimer = time.AfterFunc(delay+timeout, func() {
		r.turnExpired(token)
	})
}

func (r *Room) turnExpired(token int) {
	r.mu.Lock()
	if r.closed || r.status != protocol.StatusPlaying || r.turnToken != token || r.match == nil || r.match.WinnerID() != "" {
		r.mu.Unlock()
		return
	}
	timedOut := r.match.TurnPlayerID()
	expiredName := ""
	if s := r.seatByID(timedOut); s != nil {
		expiredName = s.Name
	}
	if expiredName == "" {
		expiredName = "Pemain"
	}
	r.match.TurnTimeout("Waktu tembak habis — giliran berpindah tanpa penalti poin.")
	chat := r.appendChatLocked("Meja", "", "system", expiredName+" kehabisan waktu — giliran berpindah.")
	r.scheduleTurnClockLocked()
	stateRaw := r.stateMessageLocked()
	recipients := r.recipientsLocked()
	r.mu.Unlock()

	broadcast(recipients, stateRaw)
	broadcastChat(recipients, chat)
}

func (r *Room) shoot(c *Client, payload protocol.ShotPayload) {
	input, reason := toShotInput(payload)
	if reason != "" {
		c.sendError("invalid_shot", reason)
		return
	}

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
	if r.status != protocol.StatusPlaying || r.match == nil {
		r.mu.Unlock()
		c.sendError("not_playing", "Tidak ada pertandingan aktif.")
		return
	}
	outcome, err := r.match.ApplyShot(seat.ID, input)
	if err != nil {
		r.mu.Unlock()
		code, message := shotError(err)
		c.sendError(code, message)
		return
	}

	r.shotSeq++
	ids, frames := timeline.Build(outcome.Result)
	events := outcome.Result.Events
	if events == nil {
		events = []physics.Event{}
	}
	durationMS := int64(math.Round(outcome.Result.Duration * 1000))
	if durationMS < 1 {
		durationMS = 1
	}
	// Bound the grace credited to playback so a pathological (or extremely
	// slow) roll cannot postpone the shot clock indefinitely.
	playbackGrace := min(time.Duration(durationMS)*time.Millisecond, 30*time.Second)
	normalized := payload
	normalized.Angle = input.Angle
	verdict := outcome.Verdict
	contacts := verdict.Contacts
	if contacts == nil {
		contacts = []int{}
	}
	result := protocol.ShotResult{
		ShotID:     r.shotSeq,
		By:         seat.ID,
		ByName:     seat.Name,
		Input:      normalized,
		DurationMS: durationMS,
		BallIDs:    ids,
		Frames:     frames,
		Events:     events,
		Outcome: protocol.ShotOutcomeView{
			Outcome:      string(verdict.Outcome),
			Foul:         verdict.Foul,
			Miss:         verdict.Miss,
			Scored:       verdict.Scored,
			Points:       verdict.Points,
			Required:     verdict.Required,
			Cushions:     verdict.Cushions,
			Contacts:     contacts,
			FirstContact: verdict.FirstContact,
			NextPlayerID: verdict.NextPlayerID,
			ContinueTurn: verdict.ContinueTurn,
			WinnerID:     verdict.WinnerID,
			Message:      verdict.Message,
		},
	}

	ended := false
	var winChat *protocol.ChatMessage
	if verdict.WinnerID != "" && r.status != protocol.StatusEnded {
		r.status = protocol.StatusEnded
		r.stopTurnTimerLocked()
		line := seat.Name + " memenangkan pertandingan."
		if s := r.seatByID(verdict.WinnerID); s != nil {
			s.Wins++
		}
		ended = true
		msg := r.appendChatLocked("Meja", "", "system", line)
		winChat = &msg
	} else {
		r.scheduleTurnClockAfterLocked(playbackGrace)
	}

	state := r.viewLocked()
	result.State = &state
	raw, err := json.Marshal(protocol.ServerMessage{Type: protocol.MsgShotResult, Shot: &result})
	if err != nil {
		r.mu.Unlock()
		r.log.Error("marshal shot result", "code", r.code, "err", err)
		return
	}
	recipients := r.recipientsLocked()
	r.mu.Unlock()

	broadcast(recipients, raw)
	if winChat != nil {
		broadcastChat(recipients, *winChat)
	}
	if ended {
		r.hub.broadcastLobby()
	}
}

// retryShot restores the table to just before the last shot in solo practice.
func (r *Room) retryShot(c *Client) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	if r.seatByClient(c) == nil {
		r.mu.Unlock()
		c.sendError("not_seated", "Anda tidak duduk di meja ini.")
		return
	}
	if r.match == nil || !r.practice {
		r.mu.Unlock()
		c.sendError("not_practice", "Mengulang tembakan hanya tersedia di latihan.")
		return
	}
	if err := r.match.RetryLastShot(); err != nil {
		r.mu.Unlock()
		c.sendError("no_retry", "Belum ada tembakan untuk diulang.")
		return
	}
	stateRaw := r.stateMessageLocked()
	recipients := r.recipientsLocked()
	r.mu.Unlock()

	broadcast(recipients, stateRaw)
}

// resetTable restores the opening layout in solo practice and clears stats.
func (r *Room) resetTable(c *Client) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	if r.seatByClient(c) == nil {
		r.mu.Unlock()
		c.sendError("not_seated", "Anda tidak duduk di meja ini.")
		return
	}
	if r.match == nil || !r.practice {
		r.mu.Unlock()
		c.sendError("not_practice", "Mengatur ulang meja hanya tersedia di latihan.")
		return
	}
	if err := r.match.ResetTable(); err != nil {
		r.mu.Unlock()
		c.sendError("not_practice", "Meja tidak dapat diatur ulang.")
		return
	}
	stateRaw := r.stateMessageLocked()
	recipients := r.recipientsLocked()
	r.mu.Unlock()

	broadcast(recipients, stateRaw)
}

func (r *Room) sendChat(c *Client, rawText, role string) {
	text := sanitizeChat(rawText)
	if text == "" {
		return
	}
	if role != protocol.RolePlayer && role != protocol.RoleSpectator {
		role = protocol.RoleSpectator
	}
	id, name, _ := c.identity()
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	msg := r.appendChatLocked(name, id, role, text)
	recipients := r.recipientsLocked()
	r.mu.Unlock()

	broadcastChat(recipients, msg)
}

func sanitizeChat(raw string) string {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.TrimSpace(raw))
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	runes := []rune(cleaned)
	if len(runes) > chatTextLimit {
		runes = runes[:chatTextLimit]
	}
	return string(runes)
}

func toShotInput(p protocol.ShotPayload) (physics.ShotInput, string) {
	values := []float64{p.Angle, p.CueSpeed, p.TipX, p.TipY, p.Elevation}
	for _, v := range values {
		if !finite(v) {
			return physics.ShotInput{}, "Tembakan memuat angka tidak valid."
		}
	}
	if p.CueSpeed < 0.2 || p.CueSpeed > 15 {
		return physics.ShotInput{}, "Kecepatan bola pukul harus antara 0,2 dan 15 m/s."
	}
	if p.Elevation < 0 || p.Elevation > 0.6 {
		return physics.ShotInput{}, "Elevasi stik harus antara 0 dan 0,6 radian."
	}
	if math.Hypot(p.TipX, p.TipY) > physics.MiscueLimit {
		return physics.ShotInput{}, game.InvalidShotReason(physics.ErrMiscue)
	}
	return physics.ShotInput{
		CueBallID: 0,
		Angle:     math.Remainder(p.Angle, 2*math.Pi),
		CueSpeed:  p.CueSpeed,
		TipX:      p.TipX,
		TipY:      p.TipY,
		Elevation: p.Elevation,
	}, ""
}

func shotError(err error) (code, message string) {
	switch {
	case errors.Is(err, game.ErrNotYourTurn):
		return "not_your_turn", "Bukan giliran Anda."
	case errors.Is(err, game.ErrMatchOver):
		return "match_over", "Pertandingan ini sudah selesai."
	case errors.Is(err, physics.ErrMiscue), errors.Is(err, physics.ErrInvalidShot), errors.Is(err, physics.ErrCueBallAbsent):
		return "invalid_shot", game.InvalidShotReason(err)
	default:
		return "shot_failed", "Tembakan tidak dapat disimulasikan. Coba lagi."
	}
}

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
