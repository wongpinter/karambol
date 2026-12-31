package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/wongpinter/karambol/internal/protocol"
)

const (
	clientSendBuffer = 96
	writeTimeout     = 10 * time.Second
	maxClientMessage = 8 << 10
)

// Client owns one WebSocket connection. A single writer goroutine drains the
// buffered send channel, so all other goroutines only ever enqueue bytes and
// never block on network IO.
type Client struct {
	hub  *Hub
	conn *websocket.Conn
	send chan []byte
	done chan struct{}
	once sync.Once
	log  *slog.Logger

	mu    sync.Mutex
	id    string
	name  string
	token string
	room  *Room
	role  string
}

func newClient(hub *Hub, conn *websocket.Conn) *Client {
	return &Client{
		hub:  hub,
		conn: conn,
		send: make(chan []byte, clientSendBuffer),
		done: make(chan struct{}),
		log:  hub.log,
	}
}

// start runs the read and write pumps until the connection closes. It blocks.
func (c *Client) start() {
	go c.writePump()
	defer func() {
		c.hub.disconnect(c)
		c.shutdown()
	}()
	for {
		typ, data, err := c.conn.Read(context.Background())
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		c.hub.handleMessage(c, data)
	}
}

func (c *Client) writePump() {
	for {
		select {
		case msg := <-c.send:
			ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
			err := c.conn.Write(ctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				c.shutdown()
				return
			}
		case <-c.done:
			return
		}
	}
}

func (c *Client) shutdown() {
	c.once.Do(func() {
		close(c.done)
		_ = c.conn.CloseNow()
	})
}

// enqueue delivers already-encoded JSON without blocking. A client that
// cannot keep up is disconnected rather than allowed to stall a room.
func (c *Client) enqueue(data []byte) bool {
	select {
	case <-c.done:
		return false
	default:
	}
	select {
	case c.send <- data:
		return true
	case <-c.done:
		return false
	default:
		c.log.Warn("dropping slow websocket client", "playerId", c.playerID())
		c.shutdown()
		return false
	}
}

func (c *Client) sendMessage(msg protocol.ServerMessage) {
	raw, err := json.Marshal(msg)
	if err != nil {
		c.log.Error("marshal server message", "type", msg.Type, "err", err)
		return
	}
	c.enqueue(raw)
}

func (c *Client) sendError(code, message string) {
	c.sendMessage(protocol.ServerMessage{Type: protocol.MsgError, Code: code, Message: message})
}

func (c *Client) setIdentity(id, name, token string) {
	c.mu.Lock()
	c.id, c.name, c.token = id, name, token
	c.mu.Unlock()
}

func (c *Client) rename(name string) {
	c.mu.Lock()
	c.name = name
	c.mu.Unlock()
}

func (c *Client) identified() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.id != ""
}

func (c *Client) identity() (id, name, token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.id, c.name, c.token
}

func (c *Client) playerID() string {
	id, _, _ := c.identity()
	return id
}

func (c *Client) displayName() string {
	_, name, _ := c.identity()
	return name
}

func (c *Client) setRoom(r *Room, role string) {
	c.mu.Lock()
	c.room, c.role = r, role
	c.mu.Unlock()
}

// clearRoom detaches the client only if it currently points at r.
func (c *Client) clearRoom(r *Room) {
	c.mu.Lock()
	if c.room == r {
		c.room, c.role = nil, ""
	}
	c.mu.Unlock()
}

func (c *Client) currentRoom() (*Room, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.room, c.role
}
