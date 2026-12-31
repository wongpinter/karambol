/** Wire types shared with the Go protocol package. */

export interface Point {
  x: number;
  y: number;
}

export type DisciplineId = 'bebas' | 'satu-bantalan' | 'tiga-bantalan';

export interface BallView {
  id: number;
  label: string;
  pos: Point;
  /** Unit quaternion [x, y, z, w] from physics. */
  orient: [number, number, number, number];
}

/** UMB table markings in metres. */
export interface SpotsView {
  top: Point;
  bottom: Point;
  centre: Point;
  starts: [Point, Point];
}

export interface TableView {
  length: number;
  width: number;
  ballRadius: number;
  spots: SpotsView;
  preview: BallView[];
}

export interface PlayerView {
  id: string;
  name: string;
  /** Cue ball owned by the seat: "white" or "yellow". */
  ball: string;
  ready: boolean;
  connected: boolean;
  wins: number;
}

export interface GameView {
  balls: BallView[];
  turnPlayerId: string;
  discipline: DisciplineId | string;
  target: number;
  scores: Record<string, number>;
  innings: Record<string, number>;
  highRun: Record<string, number>;
  currentRun: number;
  shotCount: number;
  winnerId?: string;
  message?: string;
  openingPending: boolean;
  inContact: boolean;
  canRetry: boolean;
  requiredCushions: number;
  solo: boolean;
}

export interface RoomView {
  code: string;
  private: boolean;
  status: 'waiting' | 'playing' | 'ended';
  players: PlayerView[];
  spectators: number;
  table: TableView;
  game?: GameView;
  discipline: DisciplineId | string;
  target: number;
  practice: boolean;
  turnDeadlineMs?: number;
  turnDurationMs?: number;
  nowMs: number;
}

export interface RoomSummary {
  code: string;
  hostName: string;
  playerCount: number;
  status: string;
  discipline: DisciplineId | string;
  target: number;
}

export interface You {
  playerId: string;
  role: '' | 'player' | 'spectator';
  token?: string;
  name: string;
}

export interface ChatMessage {
  id: string;
  from: string;
  fromId: string;
  role: 'player' | 'spectator' | 'system' | string;
  text: string;
  atMs: number;
}

export interface ShotPayload {
  angle: number;
  cueSpeed: number;
  tipX: number;
  tipY: number;
  elevation: number;
}

export interface ShotOutcomeView {
  outcome: string;
  foul: boolean;
  miss: boolean;
  scored: boolean;
  points: number;
  required: number;
  cushions: number;
  contacts: number[];
  firstContact: number;
  nextPlayerId?: string;
  continueTurn: boolean;
  winnerId?: string;
  message?: string;
}

export interface TimelineFrame {
  t: number;
  p: number[];
  /** Flat int16 quaternions per ball, scaled by 32767, in ballIds order. */
  q?: number[];
}

export interface PhysicsEvent {
  time: number;
  type:
    | 'cue_strike'
    | 'ball_collision'
    | 'cushion_hit'
    | 'sliding_to_rolling'
    | 'balls_stopped'
    | string;
  ballId: number;
  otherBallId: number;
  pocketId?: number;
  cushionId: number;
  impulse: number;
  pos: Point;
}

export interface ShotResult {
  shotId: number;
  by: string;
  byName: string;
  input: ShotPayload;
  durationMs: number;
  ballIds: number[];
  frames: TimelineFrame[];
  events: PhysicsEvent[];
  outcome: ShotOutcomeView;
  state?: RoomView;
}

export type ClientMessage =
  | { type: 'hello'; name: string; token?: string }
  | { type: 'set_name'; name: string }
  | {
      type: 'create_room';
      private?: boolean;
      practice?: boolean;
      discipline?: DisciplineId | string;
      target?: number;
    }
  | { type: 'join_room'; roomCode: string }
  | { type: 'quick_match'; discipline?: DisciplineId | string; target?: number }
  | { type: 'leave_room' }
  | { type: 'ready' }
  | { type: 'rematch' }
  | { type: 'shoot'; shot: ShotPayload }
  | { type: 'retry_shot' }
  | { type: 'reset_table' }
  | { type: 'chat'; text: string }
  | { type: 'get_lobby' }
  | { type: 'ping' };

export interface ServerMessage {
  type:
    | 'welcome'
    | 'lobby'
    | 'room_state'
    | 'shot_result'
    | 'error'
    | 'room_closed'
    | 'pong'
    | string;
  lobby?: RoomSummary[];
  table?: TableView;
  you?: You;
  state?: RoomView;
  chat?: ChatMessage[];
  chatMessage?: ChatMessage;
  shot?: ShotResult;
  code?: string;
  message?: string;
}
