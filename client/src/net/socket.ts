import type { ClientMessage, ServerMessage } from '../types';

export type SocketStatus = 'connecting' | 'online' | 'reconnecting';

type MessageHandler = (msg: ServerMessage) => void;
type StatusHandler = (status: SocketStatus, attempt: number) => void;

const RETRY_MS = [500, 1000, 2000, 4000, 5000];

/** Reconnecting JSON WebSocket transport with app-level keepalive. */
export class SocketClient {
  private socket: WebSocket | null = null;
  private retryTimer: number | null = null;
  private pingTimer: number | null = null;
  private attempt = 0;
  private stopped = false;
  private openedOnce = false;
  private readonly getHello: () => { name: string; token: string };
  private readonly onMessage: MessageHandler;
  private readonly onStatus: StatusHandler;

  constructor(
    getHello: () => { name: string; token: string },
    onMessage: MessageHandler,
    onStatus: StatusHandler,
  ) {
    this.getHello = getHello;
    this.onMessage = onMessage;
    this.onStatus = onStatus;
  }

  get isOpen(): boolean {
    return this.socket?.readyState === WebSocket.OPEN;
  }

  connect(): void {
    this.stopped = false;
    this.open();
  }

  private open(): void {
    if (this.stopped) return;
    this.clearRetry();
    this.onStatus(this.openedOnce ? 'reconnecting' : 'connecting', this.attempt);

    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const url = `${proto}//${window.location.host}/ws`;
    let ws: WebSocket;
    try {
      ws = new WebSocket(url);
    } catch {
      this.scheduleRetry();
      return;
    }
    this.socket = ws;

    ws.addEventListener('open', () => {
      if (this.socket !== ws) return;
      this.openedOnce = true;
      this.attempt = 0;
      const { name, token } = this.getHello();
      this.rawSend({ type: 'hello', name, token });
      this.startPing();
      this.onStatus('online', 0);
    });

    ws.addEventListener('message', (event) => {
      if (this.socket !== ws) return;
      try {
        const parsed = JSON.parse(String(event.data)) as ServerMessage;
        if (parsed && typeof parsed.type === 'string') this.onMessage(parsed);
      } catch {
        // Ignore malformed frames; the server is the source of truth.
      }
    });

    ws.addEventListener('close', () => {
      if (this.socket !== ws) return;
      this.socket = null;
      this.stopPing();
      if (!this.stopped) this.scheduleRetry();
    });

    ws.addEventListener('error', () => {
      // The close event follows and owns reconnection.
    });
  }

  private scheduleRetry(): void {
    this.clearRetry();
    const delay = RETRY_MS[Math.min(this.attempt, RETRY_MS.length - 1)];
    this.attempt++;
    this.onStatus('reconnecting', this.attempt);
    this.retryTimer = window.setTimeout(() => this.open(), delay);
  }

  private clearRetry(): void {
    if (this.retryTimer !== null) {
      window.clearTimeout(this.retryTimer);
      this.retryTimer = null;
    }
  }

  private startPing(): void {
    this.stopPing();
    this.pingTimer = window.setInterval(() => {
      if (this.isOpen) this.rawSend({ type: 'ping' });
    }, 20_000);
  }

  private stopPing(): void {
    if (this.pingTimer !== null) {
      window.clearInterval(this.pingTimer);
      this.pingTimer = null;
    }
  }

  private rawSend(msg: ClientMessage): boolean {
    if (!this.socket || this.socket.readyState !== WebSocket.OPEN) return false;
    try {
      this.socket.send(JSON.stringify(msg));
      return true;
    } catch {
      return false;
    }
  }

  send(msg: ClientMessage): boolean {
    return this.rawSend(msg);
  }

  close(): void {
    this.stopped = true;
    this.clearRetry();
    this.stopPing();
    if (this.socket) {
      this.socket.close();
      this.socket = null;
    }
  }
}
