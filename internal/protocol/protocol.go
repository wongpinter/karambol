// Package protocol defines the JSON wire contract shared by the Go server
// and the browser client. It is a leaf package: it imports only the physics
// event types and the compact timeline frame type.
package protocol

import (
	"github.com/wongpinter/karambol/internal/timeline"
	"github.com/wongpinter/karambol/physics"
)

// Client -> server message types.
const (
	MsgHello      = "hello"
	MsgSetName    = "set_name"
	MsgCreate     = "create_room"
	MsgJoin       = "join_room"
	MsgQuick      = "quick_match"
	MsgLeave      = "leave_room"
	MsgReady      = "ready"
	MsgRematch    = "rematch"
	MsgShoot      = "shoot"
	MsgRetryShot  = "retry_shot"
	MsgResetTable = "reset_table"
	MsgChat       = "chat"
	MsgGetLobby   = "get_lobby"
	MsgPing       = "ping"
)

// Server -> client message types.
const (
	MsgWelcome    = "welcome"
	MsgLobby      = "lobby"
	MsgRoomState  = "room_state"
	MsgShotResult = "shot_result"
	MsgError      = "error"
	MsgRoomClosed = "room_closed"
	MsgPong       = "pong"
)

// Player roles inside a room.
const (
	RolePlayer    = "player"
	RoleSpectator = "spectator"
)

// Room statuses.
const (
	StatusWaiting = "waiting"
	StatusPlaying = "playing"
	StatusEnded   = "ended"
)

// Room modes.
const (
	ModeMatch    = "match"
	ModePractice = "practice"
)

// Ball colour labels on the wire.
const (
	BallWhite  = "white"
	BallYellow = "yellow"
	BallRed    = "red"
)

// ClientMessage is the single inbound envelope. Fields are optional and
// interpreted according to Type.
type ClientMessage struct {
	Type     string `json:"type"`
	Name     string `json:"name,omitempty"`
	Token    string `json:"token,omitempty"`
	RoomCode string `json:"roomCode,omitempty"`
	Private  bool   `json:"private,omitempty"`
	// Discipline selects the carom game on create_room / quick_match.
	Discipline string `json:"discipline,omitempty"`
	// Target is the match distance in points.
	Target int `json:"target,omitempty"`
	// Practice creates an untimed solo practice table.
	Practice bool         `json:"practice,omitempty"`
	Shot     *ShotPayload `json:"shot,omitempty"`
	Text     string       `json:"text,omitempty"`
}

// ShotPayload is the only outcome-affecting input a client may send.
type ShotPayload struct {
	Angle     float64 `json:"angle"`
	CueSpeed  float64 `json:"cueSpeed"`
	TipX      float64 `json:"tipX"`
	TipY      float64 `json:"tipY"`
	Elevation float64 `json:"elevation"`
}

// Point is a table-plane coordinate in meters.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// ServerMessage is the single outbound envelope. Fields are optional and
// interpreted according to Type.
type ServerMessage struct {
	Type        string        `json:"type"`
	Lobby       []RoomSummary `json:"lobby,omitempty"`
	Table       *TableView    `json:"table,omitempty"`
	You         *You          `json:"you,omitempty"`
	State       *RoomView     `json:"state,omitempty"`
	Chat        []ChatMessage `json:"chat,omitempty"`
	ChatMessage *ChatMessage  `json:"chatMessage,omitempty"`
	Shot        *ShotResult   `json:"shot,omitempty"`
	Code        string        `json:"code,omitempty"`
	Message     string        `json:"message,omitempty"`
}

// You is the private identity assigned to the receiving connection.
type You struct {
	PlayerID string `json:"playerId"`
	Role     string `json:"role"`
	Token    string `json:"token,omitempty"`
	Name     string `json:"name"`
}

// RoomSummary is a public open table in the lobby.
type RoomSummary struct {
	Code        string `json:"code"`
	HostName    string `json:"hostName"`
	PlayerCount int    `json:"playerCount"`
	Status      string `json:"status"`
	Discipline  string `json:"discipline"`
	Target      int    `json:"target"`
}

// SpotsView carries the UMB table markings in meters.
type SpotsView struct {
	Top    Point    `json:"top"`
	Bottom Point    `json:"bottom"`
	Centre Point    `json:"centre"`
	Starts [2]Point `json:"starts"`
}

// TableView carries the static geometry and the default layout so the client
// can draw the table before a match exists.
type TableView struct {
	Length     float64    `json:"length"`
	Width      float64    `json:"width"`
	BallRadius float64    `json:"ballRadius"`
	Spots      SpotsView  `json:"spots"`
	Preview    []BallView `json:"preview"`
}

// BallView is the resting state of a ball.
type BallView struct {
	ID     int        `json:"id"`
	Label  string     `json:"label"`
	Pos    Point      `json:"pos"`
	Orient [4]float64 `json:"orient"` // unit quaternion [x, y, z, w]
}

// RoomView is the complete public snapshot of a room and its match.
type RoomView struct {
	Code           string       `json:"code"`
	Private        bool         `json:"private"`
	Status         string       `json:"status"`
	Players        []PlayerView `json:"players"`
	Spectators     int          `json:"spectators"`
	Table          TableView    `json:"table"`
	Game           *GameView    `json:"game,omitempty"`
	Discipline     string       `json:"discipline"`
	Target         int          `json:"target"`
	Practice       bool         `json:"practice"`
	TurnDeadlineMS int64        `json:"turnDeadlineMs,omitempty"`
	TurnDurationMS int64        `json:"turnDurationMs,omitempty"`
	NowMS          int64        `json:"nowMs"`
}

// PlayerView is one seated player.
type PlayerView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Ball      string `json:"ball"`
	Ready     bool   `json:"ready"`
	Connected bool   `json:"connected"`
	Wins      int    `json:"wins"`
}

// GameView is the authoritative resting state of the current match.
type GameView struct {
	Balls            []BallView     `json:"balls"`
	TurnPlayerID     string         `json:"turnPlayerId"`
	Discipline       string         `json:"discipline"`
	Target           int            `json:"target"`
	Scores           map[string]int `json:"scores"`
	Innings          map[string]int `json:"innings"`
	HighRun          map[string]int `json:"highRun"`
	CurrentRun       int            `json:"currentRun"`
	ShotCount        int            `json:"shotCount"`
	WinnerID         string         `json:"winnerId,omitempty"`
	Message          string         `json:"message,omitempty"`
	OpeningPending   bool           `json:"openingPending"`
	InContact        bool           `json:"inContact"`
	CanRetry         bool           `json:"canRetry"`
	RequiredCushions int            `json:"requiredCushions"`
	Solo             bool           `json:"solo"`
}

// ChatMessage is one chat line in a room.
type ChatMessage struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	FromID string `json:"fromId"`
	Role   string `json:"role"`
	Text   string `json:"text"`
	AtMS   int64  `json:"atMs"`
}

// ShotOutcomeView summarises the rules verdict for a shot.
type ShotOutcomeView struct {
	Outcome      string `json:"outcome"`
	Foul         bool   `json:"foul"`
	Miss         bool   `json:"miss"`
	Scored       bool   `json:"scored"`
	Points       int    `json:"points"`
	Required     int    `json:"required"`
	Cushions     int    `json:"cushions"`
	Contacts     []int  `json:"contacts"`
	FirstContact int    `json:"firstContact"`
	NextPlayerID string `json:"nextPlayerId,omitempty"`
	ContinueTurn bool   `json:"continueTurn"`
	WinnerID     string `json:"winnerId,omitempty"`
	Message      string `json:"message,omitempty"`
}

// ShotResult is broadcast after every shot. Frames are interpolated by the
// client; Events drive sound and cushion animations; State is the post-rules
// resting state to apply when playback ends.
type ShotResult struct {
	ShotID     int              `json:"shotId"`
	By         string           `json:"by"`
	ByName     string           `json:"byName"`
	Input      ShotPayload      `json:"input"`
	DurationMS int64            `json:"durationMs"`
	BallIDs    []int            `json:"ballIds"`
	Frames     []timeline.Frame `json:"frames"`
	Events     []physics.Event  `json:"events"`
	Outcome    ShotOutcomeView  `json:"outcome"`
	State      *RoomView        `json:"state,omitempty"`
}
