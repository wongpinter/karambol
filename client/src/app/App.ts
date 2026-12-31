import type { DisciplineId, RoomView, ServerMessage, ShotResult } from '../types';
import { SocketClient, type SocketStatus } from '../net/socket';
import { TableRenderer } from '../render/TableRenderer';
import { LobbyScene } from '../render/LobbyScene';
import { SoundEngine } from '../audio/SoundEngine';
import { TableInput } from '../input/TableInput';
import { TableViewport } from './TableViewport';
import { TablePlay } from './TablePlay';
import { copyText } from '../ui/clipboard';
import { LobbyUI } from '../ui/LobbyUI';
import { GameUI } from '../ui/GameUI';
import { ChatUI } from '../ui/ChatUI';
import { CueDock } from '../ui/CueDock';
import { Toaster } from '../ui/Toast';
import { byId } from '../ui/dom';
import {
  clearRoomCode,
  loadMuted,
  loadName,
  loadRoomCode,
  loadToken,
  saveMuted,
  saveName,
  saveRoomCode,
  saveToken,
} from './session';

const NAME_DEBOUNCE_MS = 180;

/** Top-level browser controller: owns transport, room membership, and UI wiring. */
export class App {
  private readonly lobbyScene: LobbyScene;
  private readonly renderer: TableRenderer;
  private readonly sound = new SoundEngine();
  private readonly toast = new Toaster();
  private readonly lobbyUI: LobbyUI;
  private readonly gameUI: GameUI;
  private readonly chatUI: ChatUI;
  private readonly cueDock: CueDock;
  private readonly viewport: TableViewport;
  private readonly socket: SocketClient;
  private readonly play: TablePlay;

  private playerName = loadName().slice(0, 20);
  private myId = '';
  private identified = false;
  private connectionStatus: SocketStatus = 'connecting';
  private connectionNoticeShown = false;

  private currentCode = '';
  private pendingResumeCode = '';
  private lobbyBusy = false;
  private inGame = false;

  private latestState: RoomView | null = null;
  private latestStateAt = 0;

  private nameTimer: number | null = null;

  constructor() {
    const lobbyCanvas = byId<HTMLCanvasElement>('lobby-canvas');
    const tableCanvas = byId<HTMLCanvasElement>('table-canvas');
    this.lobbyScene = new LobbyScene(lobbyCanvas);
    this.renderer = new TableRenderer(tableCanvas);

    this.lobbyUI = new LobbyUI({
      onQuick: (discipline, target) => this.quickMatch(discipline, target),
      onCreate: (privateRoom, discipline, target) =>
        this.createRoom(privateRoom, discipline, target),
      onSolo: (discipline) => this.startSolo(discipline),
      onJoin: (code) => this.joinRoom(code),
      onName: (name) => this.onName(name),
    });
    this.gameUI = new GameUI({
      onLeave: () => this.leaveGame(),
      onReady: () => this.toggleReady(),
      onRematch: () => this.requestRematch(),
      onCopyCode: () => this.copyCode(),
      onToggleSound: () => this.toggleSound(),
      onRetryShot: () => this.retryShot(),
      onResetTable: () => this.resetTable(),
    });
    this.chatUI = new ChatUI((text) => this.sendChat(text));
    this.cueDock = new CueDock({
      onChange: () => this.play.syncOverlay(),
      onShoot: () => this.play.shoot(),
    });
    this.viewport = new TableViewport(
      tableCanvas,
      this.renderer,
      byId<HTMLElement>('scoreboard-wrap'),
      byId<HTMLElement>('cue-dock'),
      byId<HTMLElement>('chat-panel'),
    );
    this.socket = new SocketClient(
      () => ({ name: this.playerName, token: loadToken() }),
      (message) => this.handleMessage(message),
      (status, attempt) => this.handleStatus(status, attempt),
    );
    this.play = new TablePlay({
      liveState: () => this.liveState(),
      myId: () => this.myId,
      isOnline: () => this.connectionStatus === 'online' && this.identified,
      hasRoom: () => !!this.currentCode,
      send: (message) => this.socket.send(message),
      canvas: tableCanvas,
      viewport: this.viewport,
      renderer: this.renderer,
      gameUI: this.gameUI,
      cueDock: this.cueDock,
      toast: this.toast,
      sound: this.sound,
    });
    new TableInput(tableCanvas, {
      toWorld: (clientX, clientY) => this.play.toWorld(clientX, clientY),
      isAimEnabled: () => this.play.canAim(),
      onHover: (world) => this.play.onHover(world),
      onHoverEnd: () => this.play.onHoverEnd(),
      onAimAt: (world) => this.play.onAimAt(world),
      onCueDragStart: (world) => this.play.onCueDragStart(world),
      onCueDragMove: (world) => this.play.onCueDragMove(world),
      onCueDragEnd: () => this.play.onCueDragEnd(),
      onCueDragCancel: () => this.play.onCueDragCancel(),
      onWheel: (deltaY) => this.play.onWheel(deltaY),
    });

    this.lobbyUI.setIdentityName(this.playerName);
    this.lobbyUI.setLobby([]);
    this.lobbyUI.setReady(false);
    this.cueDock.setVisible(false);
    this.cueDock.setEnabled(false);
    this.sound.setMuted(loadMuted());
    this.gameUI.setSoundMuted(loadMuted());
    this.renderer.onSoundEvent = (event) => this.sound.play(event);

    window.addEventListener(
      'pointerdown',
      () => {
        this.sound.unlock();
      },
      { passive: true },
    );
    window.addEventListener('keydown', (event) => this.onKeyDown(event));
  }

  async boot(): Promise<void> {
    try {
      await Promise.all([this.lobbyScene.init(), this.renderer.init()]);
    } catch (error) {
      console.error('PixiJS initialization failed', error);
      this.toast.show('Perender meja tidak dapat dimulai di peramban ini.', 'error', 8000);
      return;
    }
    this.viewport.start();
    this.socket.connect();
  }

  // ------------------------------------------------------------------ transport

  private handleMessage(msg: ServerMessage): void {
    switch (msg.type) {
      case 'welcome':
        this.onWelcome(msg);
        break;
      case 'lobby':
        if (Array.isArray(msg.lobby)) this.lobbyUI.setLobby(msg.lobby);
        break;
      case 'room_state':
        if (msg.state) this.onRoomState(msg.state);
        break;
      case 'shot_result':
        if (msg.shot) this.onShotResult(msg.shot);
        break;
      case 'chat':
        if (Array.isArray(msg.chat)) this.chatUI.setHistory(msg.chat);
        if (msg.chatMessage) this.chatUI.append(msg.chatMessage, this.myId);
        break;
      case 'room_closed':
        if (this.currentCode && (!msg.code || msg.code === this.currentCode)) {
          this.clearRoomToLobby();
          this.updateLobbyReady();
          this.toast.show(msg.message || 'Meja itu ditutup.', 'info');
        }
        break;
      case 'error':
        this.onError(msg.code ?? '', msg.message ?? 'Terjadi kesalahan.');
        break;
      default:
        break;
    }
  }

  private onWelcome(msg: ServerMessage): void {
    const firstWelcome = !this.identified;
    if (msg.you?.playerId) this.myId = msg.you.playerId;
    if (msg.you?.token) saveToken(msg.you.token);
    this.identified = true;
    this.connectionStatus = 'online';

    if (msg.table) {
      this.renderer.setTable(msg.table);
      this.lobbyScene.setTable(msg.table);
      this.viewport.schedule();
    }
    if (Array.isArray(msg.lobby)) this.lobbyUI.setLobby(msg.lobby);

    const wasNoticed = this.connectionNoticeShown;
    this.connectionNoticeShown = false;
    if (wasNoticed && !this.currentCode && this.gameUI.section.hidden) {
      this.toast.show('Kembali ke meja.', 'good', 2200);
    }

    const resume = this.currentCode || loadRoomCode();
    if (resume) {
      if (!this.currentCode) {
        this.pendingResumeCode = resume;
        this.lobbyBusy = true;
      }
      this.socket.send({ type: 'join_room', roomCode: resume });
    } else if (firstWelcome) {
      // A fresh connection with no seat to reclaim is ready for the lobby.
      this.updateLobbyReady();
    }
    this.updateLobbyReady();
  }

  private handleStatus(status: SocketStatus, attempt: number): void {
    const previous = this.connectionStatus;
    this.connectionStatus = status;
    if (status !== 'online') {
      this.identified = false;
      this.play.clearPending();
      this.lobbyBusy = false;
    }

    if (status === 'reconnecting') {
      if (!this.connectionNoticeShown) {
        this.connectionNoticeShown = true;
        if (previous === 'online') {
          this.toast.show('Koneksi putus. Bergabung kembali ke aula…', 'error', 3600);
        } else {
          this.toast.show('Tidak dapat menjangkau server meja. Mencoba lagi…', 'error', 3600);
        }
      }
      if (this.currentCode) {
        this.gameUI.showConnection(
          'Menyambung kembali ke aula',
          'Menjaga kursi Anda di meja…',
        );
      }
    } else if (status === 'connecting' && this.currentCode) {
      this.gameUI.showConnection('Menyambung ke aula', 'Menjaga kursi Anda di meja…');
    }

    if (attempt > 0 && !this.currentCode) {
      this.updateLobbyReady();
    } else {
      this.updateLobbyReady();
    }
    if (this.inGame) {
      this.play.syncControls();
      this.play.syncOverlay();
    }
  }

  private onError(code: string, message: string): void {
    this.play.clearPending();
    this.lobbyBusy = false;

    if (code === 'room_not_found' && (this.currentCode || this.pendingResumeCode)) {
      if (this.currentCode) {
        this.clearRoomToLobby();
      } else {
        this.pendingResumeCode = '';
        clearRoomCode();
      }
    }
    this.toast.show(message, 'error');
    if (this.currentCode) {
      this.play.renderCurrent();
    } else {
      this.updateLobbyReady();
    }
  }

  // ------------------------------------------------------------------ room state

  private onRoomState(state: RoomView): void {
    this.enterGameView(state);
    this.latestState = state;
    this.latestStateAt = performance.now();
    this.pendingResumeCode = '';
    this.lobbyBusy = false;
    this.identified = true;

    // A room snapshot supersedes any in-flight playback (forfeit, timeout,
    // placement, ready toggle). The latest state is always authoritative.
    this.play.onRoomSnapshot();
  }

  private onShotResult(shot: ShotResult): void {
    const state = shot.state;
    if (state) {
      this.enterGameView(state);
      this.latestState = state;
      this.latestStateAt = performance.now();
    } else if (!this.currentCode) {
      return;
    }
    this.play.enqueueShot(shot);
  }

  private enterGameView(state: RoomView): void {
    const switchingRoom = state.code !== this.currentCode;
    if (switchingRoom) {
      this.currentCode = state.code;
      saveRoomCode(state.code);
      this.latestState = null;
      this.latestStateAt = 0;
      this.play.resetRoom();
      this.chatUI.clear();
      this.chatUI.close();
    }

    this.inGame = true;
    this.lobbyUI.hide();
    this.gameUI.show();
    this.gameUI.hideConnection();
    this.lobbyScene.setActive(false);
    this.renderer.setActive(true);
    this.renderer.setTable(state.table);
    this.viewport.schedule();
  }

  private clearRoomToLobby(): void {
    if (this.currentCode && this.socket.isOpen && this.identified) {
      this.socket.send({ type: 'leave_room' });
    }
    this.currentCode = '';
    this.pendingResumeCode = '';
    this.lobbyBusy = false;
    clearRoomCode();
    this.inGame = false;

    this.latestState = null;
    this.latestStateAt = 0;
    this.play.clear();
    this.renderer.setActive(false);
    this.lobbyScene.setActive(true);

    this.cueDock.setVisible(false);
    this.cueDock.setEnabled(false);
    this.chatUI.clear();
    this.chatUI.close();
    this.gameUI.reset();
    this.gameUI.hideConnection();
    this.gameUI.hide();
    this.lobbyUI.show();
  }

  private liveState(): RoomView | null {
    const state = this.latestState;
    if (!state) return null;
    // Server timestamps are UTC milliseconds. Carry them forward by the local
    // time elapsed since receipt so clocks and deadlines stay honest after
    // an animation finishes.
    const elapsed = Math.max(0, Math.round(performance.now() - this.latestStateAt));
    if (elapsed === 0) return state;
    return { ...state, nowMs: state.nowMs + elapsed };
  }

  // ------------------------------------------------------------------ lobby actions

  private onName(name: string): void {
    this.playerName = name.slice(0, 20);
    saveName(this.playerName);
    if (this.nameTimer !== null) window.clearTimeout(this.nameTimer);
    this.nameTimer = window.setTimeout(() => {
      this.nameTimer = null;
      this.sendName();
    }, NAME_DEBOUNCE_MS);
  }

  private flushName(): void {
    if (this.nameTimer !== null) {
      window.clearTimeout(this.nameTimer);
      this.nameTimer = null;
    }
    this.sendName();
  }

  private sendName(): void {
    if (!this.socket.isOpen || !this.identified || this.currentCode) return;
    this.socket.send({ type: 'set_name', name: this.playerName });
  }

  private requireLobbyOnline(): boolean {
    if (!this.socket.isOpen || !this.identified) {
      this.toast.show('Belum tersambung — tunggu sebentar.', 'error', 2600);
      return false;
    }
    if (this.lobbyBusy) return false;
    return true;
  }

  private quickMatch(discipline: DisciplineId, target: number): void {
    if (!this.requireLobbyOnline()) return;
    this.flushName();
    if (!this.socket.send({ type: 'quick_match', discipline, target })) {
      this.toast.show('Tidak dapat menjangkau server meja.', 'error');
      return;
    }
    this.lobbyBusy = true;
    this.updateLobbyReady();
  }

  private createRoom(privateRoom: boolean, discipline: DisciplineId, target: number): void {
    if (!this.requireLobbyOnline()) return;
    this.flushName();
    if (!this.socket.send({ type: 'create_room', private: privateRoom, discipline, target })) {
      this.toast.show('Tidak dapat menjangkau server meja.', 'error');
      return;
    }
    this.lobbyBusy = true;
    this.updateLobbyReady();
  }

  private startSolo(discipline: DisciplineId): void {
    if (!this.requireLobbyOnline()) return;
    this.flushName();
    if (!this.socket.send({ type: 'create_room', practice: true, discipline })) {
      this.toast.show('Tidak dapat menjangkau server meja.', 'error');
      return;
    }
    this.lobbyBusy = true;
    this.updateLobbyReady();
  }

  private joinRoom(rawCode: string): void {
    if (!this.requireLobbyOnline()) return;
    const code = rawCode.trim().toUpperCase();
    if (!/^[A-Z0-9]{4}$/.test(code)) {
      this.toast.show('Masukkan kode meja empat karakter.', 'error', 2800);
      return;
    }
    this.flushName();
    if (!this.socket.send({ type: 'join_room', roomCode: code })) {
      this.toast.show('Tidak dapat menjangkau server meja.', 'error');
      return;
    }
    this.lobbyBusy = true;
    this.updateLobbyReady();
  }

  private updateLobbyReady(): void {
    const ready =
      this.connectionStatus === 'online' &&
      this.identified &&
      !this.lobbyBusy &&
      !this.pendingResumeCode &&
      !this.currentCode;
    this.lobbyUI.setReady(ready);
  }

  // ------------------------------------------------------------------ game actions

  private leaveGame(): void {
    if (this.currentCode && this.socket.isOpen && this.identified) {
      this.socket.send({ type: 'leave_room' });
    }
    this.clearRoomToLobby();
    this.updateLobbyReady();
  }

  private toggleReady(): void {
    if (!this.socket.isOpen || !this.identified || !this.currentCode) return;
    this.socket.send({ type: 'ready' });
  }

  private requestRematch(): void {
    if (!this.socket.isOpen || !this.identified || !this.currentCode) return;
    this.socket.send({ type: 'rematch' });
  }

  private retryShot(): void {
    if (!this.socket.isOpen || !this.identified || !this.currentCode) return;
    if (!this.socket.send({ type: 'retry_shot' })) {
      this.toast.show('Tidak dapat menjangkau server meja.', 'error');
    }
  }

  private resetTable(): void {
    if (!this.socket.isOpen || !this.identified || !this.currentCode) return;
    if (!this.socket.send({ type: 'reset_table' })) {
      this.toast.show('Tidak dapat menjangkau server meja.', 'error');
    }
  }

  private sendChat(text: string): void {
    const clean = text.trim();
    if (!clean) return;
    if (!this.socket.isOpen || !this.identified || !this.currentCode) {
      this.toast.show('Obrolan meja tidak tersedia saat terputus.', 'error', 2600);
      return;
    }
    this.socket.send({ type: 'chat', text: clean });
  }

  private copyCode(): void {
    const code = this.currentCode;
    if (!code) return;
    copyText(code).then((ok) => {
      if (ok) this.toast.show(`Kode meja ${code} disalin.`, 'good', 2400);
      else this.toast.show(`Salin kode meja ${code} dari header.`, 'info', 3600);
    });
  }

  private toggleSound(): void {
    const muted = !this.sound.isMuted;
    this.sound.unlock();
    this.sound.setMuted(muted);
    saveMuted(muted);
    this.gameUI.setSoundMuted(muted);
  }

  private onKeyDown(event: KeyboardEvent): void {
    this.sound.unlock();
    if (event.key === 'Escape' && this.chatUI.isOpen) {
      event.preventDefault();
      this.chatUI.close();
      return;
    }
    if (event.repeat) return;
    if (event.code !== 'Space' && event.key !== ' ') return;
    const target = event.target as HTMLElement | null;
    if (
      target &&
      (target.closest('input, textarea, select, button, a, [contenteditable="true"]') ||
        target.isContentEditable)
    ) {
      return;
    }
    if (this.chatUI.isOpen) return;
    if (!this.play.canAim()) return;
    event.preventDefault();
    this.play.shoot();
  }
}
