import type { BallView, ClientMessage, Point, RoomView, ShotResult } from '../types';
import { angleBetween } from '../game/aim';
import { normalizeAngle } from '../game/geometry';
import { isOnCueStick, pullFromDrag, shouldReleaseShot } from '../game/cueControl';
import { buildShotPayload, HOUSE_CUE_STYLE } from '../game/sticks';
import type { SoundEngine } from '../audio/SoundEngine';
import type { TableRenderer } from '../render/TableRenderer';
import type { CueDock } from '../ui/CueDock';
import type { GameUI } from '../ui/GameUI';
import type { Toaster } from '../ui/Toast';
import type { TableViewport } from './TableViewport';
import {
  aimContextFor,
  aimForTurn,
  cueDockFor,
  overlayFor,
  type AimContext,
  type TurnFlags,
} from './playModel';

const WHEEL_POWER_STEP = 0.3;

interface CueDrag {
  startWorld: Point;
  startPull: number;
  /** Aim locked when the pull began, so dragging back never rotates the cue. */
  aimAngle: number;
  /** Furthest backwards travel along the aim line during this drag, in metres. */
  backDelta: number;
}

export interface TablePlayDeps {
  /** Latest room snapshot carried forward to local time, or null outside a room. */
  liveState: () => RoomView | null;
  myId: () => string;
  isOnline: () => boolean;
  hasRoom: () => boolean;
  send: (message: ClientMessage) => boolean;
  canvas: HTMLCanvasElement;
  viewport: TableViewport;
  renderer: TableRenderer;
  gameUI: GameUI;
  cueDock: CueDock;
  toast: Toaster;
  sound: SoundEngine;
}

/**
 * Owns the in-room table experience: aim state, shot playback, and the
 * overlay/dock/HUD synchronization that follows from it. Networking and room
 * membership stay in App; this class only reacts to the snapshots and shot
 * results App hands it.
 */
export class TablePlay {
  private readonly deps: TablePlayDeps;
  private activeShot: ShotResult | null = null;
  private shotQueue: ShotResult[] = [];
  private aimAngle = 0;
  private aimKey = '';
  private shotPending = false;
  private drag: CueDrag | null = null;

  constructor(deps: TablePlayDeps) {
    this.deps = deps;
    this.deps.renderer.setCueStyle(HOUSE_CUE_STYLE);
  }

  // ------------------------------------------------------------------ room lifecycle

  /** Drops all per-room state when leaving or switching tables. */
  resetRoom(): void {
    this.activeShot = null;
    this.shotQueue = [];
    this.aimKey = '';
    this.aimAngle = 0;
    this.shotPending = false;
    this.drag = null;
    this.setCursor('');
    this.deps.renderer.cancelPlayback();
  }

  /** Resets room state and clears the table surface for the lobby. */
  clear(): void {
    this.resetRoom();
    this.deps.renderer.setOverlay({ ownTurn: false, angle: 0, pull: 0, cueBallId: 0 });
    this.deps.renderer.applyRestingState(null);
  }

  /** Forgets any in-flight shot after a disconnect or error. */
  clearPending(): void {
    this.shotPending = false;
    this.drag = null;
    this.setCursor('');
  }

  /** A room snapshot is authoritative: cancel playback and redraw from it. */
  onRoomSnapshot(): void {
    this.clearPending();
    this.cancelPlayback();
    this.renderCurrent();
  }

  /** Queues a broadcast shot result; playback starts as soon as the table is idle. */
  enqueueShot(shot: ShotResult): void {
    this.shotPending = false;
    this.shotQueue.push(shot);
    if (!this.activeShot) this.beginNextShot();
  }

  // ------------------------------------------------------------------ rendering sync

  renderCurrent(): void {
    if (!this.deps.hasRoom()) return;
    const state = this.deps.liveState();
    if (!state) return;
    this.prepareAim(state);
    if (!this.activeShot && !this.deps.renderer.isPlayingBack()) {
      this.deps.renderer.applyRestingState(state);
    }
    this.syncOverlay();
    this.syncControls();
    const hudState = this.activeShot?.state ?? state;
    this.deps.gameUI.update(hudState, this.deps.myId(), this.activeShot);
  }

  syncOverlay(): void {
    if (!this.deps.hasRoom()) return;
    const state = this.deps.liveState();
    if (!state) return;
    if (!state.game) {
      this.deps.renderer.setOverlay({ ownTurn: false });
      return;
    }
    const overlay = overlayFor({
      state,
      myId: this.deps.myId(),
      flags: this.turnFlags(),
      angle: this.aimAngle,
      pull: this.deps.cueDock.pull,
    });
    this.deps.renderer.setOverlay(overlay);
    if (!this.drag) {
      if (overlay.ownTurn) this.setCursor('aim');
      else this.setCursor('');
    }
  }

  syncControls(): void {
    if (!this.deps.hasRoom()) return;
    if (this.drag && !this.aimContext()) {
      this.drag = null;
      this.setCursor('');
    }
    const state = this.deps.liveState();
    const copy = cueDockFor(state, this.deps.myId(), {
      online: this.deps.isOnline(),
      seated: !!state && state.players.some((p) => p.id === this.deps.myId()),
      shotPending: this.shotPending,
      rolling: !!this.activeShot || this.shotQueue.length > 0,
    });

    if (!copy.visible) {
      this.setCursor('');
      this.deps.cueDock.setVisible(false);
      this.deps.cueDock.setEnabled(false);
      this.deps.viewport.schedule();
      return;
    }

    const wasHidden = this.deps.cueDock.root.hidden;
    this.deps.cueDock.setVisible(true);
    if (wasHidden) this.deps.viewport.schedule();
    this.deps.cueDock.setEnabled(copy.enabled, copy.hint, copy.strikeLabel);
  }

  // ------------------------------------------------------------------ shot playback

  private cancelPlayback(): void {
    if (this.activeShot || this.shotQueue.length > 0 || this.deps.renderer.isPlayingBack()) {
      this.deps.renderer.cancelPlayback();
      this.activeShot = null;
      this.shotQueue = [];
    }
  }

  private beginNextShot(): void {
    const shot = this.shotQueue.shift();
    const state = this.deps.liveState();
    if (!shot || !state || !this.deps.hasRoom()) return;
    this.activeShot = shot;
    this.shotPending = false;
    this.aimKey = '';

    this.syncControls();
    this.deps.renderer.startShot(shot, () => this.onShotPlaybackDone(shot));
    this.syncOverlay();
    const hudState = shot.state ?? state;
    this.deps.gameUI.update(hudState, this.deps.myId(), shot);
  }

  private onShotPlaybackDone(finished: ShotResult): void {
    if (this.activeShot !== finished) return;
    this.activeShot = null;
    this.announceOutcome(finished);
    if (this.shotQueue.length > 0) {
      this.beginNextShot();
      return;
    }
    const state = this.deps.liveState();
    if (state) this.deps.renderer.applyRestingState(state);
    this.renderCurrent();
  }

  private announceOutcome(shot: ShotResult): void {
    const outcome = shot.outcome;
    const prefix = shot.by === this.deps.myId() ? '' : `${shot.byName}: `;
    if (outcome.foul) {
      this.deps.toast.show(prefix + (outcome.message || 'Foul.'), 'error', 4600);
      return;
    }
    if (outcome.winnerId) return;
    if (outcome.scored) {
      this.deps.toast.show(prefix + (outcome.message || 'Karambol — 1 poin.'), 'good', 2400);
      return;
    }
    if (outcome.miss) {
      this.deps.toast.show(
        prefix + (outcome.message || 'Meleset — tidak ada karambol.'),
        'info',
        3200,
      );
    }
  }

  // ------------------------------------------------------------------ interaction state

  canAim(): boolean {
    return this.aimContext() !== null;
  }

  private prepareAim(state: RoomView): void {
    const next = aimForTurn(state, this.deps.myId(), this.aimKey, this.aimAngle);
    this.aimKey = next.key;
    this.aimAngle = next.angle;
  }

  private turnFlags(): TurnFlags {
    return {
      online: this.deps.isOnline() && this.deps.hasRoom(),
      inputReady: !this.activeShot && this.shotQueue.length === 0 && !this.shotPending,
    };
  }

  private aimContext(): AimContext | null {
    return aimContextFor(this.deps.liveState(), this.deps.myId(), this.turnFlags());
  }

  private cueBall(ctx: AimContext): BallView | undefined {
    return ctx.game.balls.find((b) => b.id === ctx.cueBallId);
  }

  // ------------------------------------------------------------------ pointer input

  toWorld(clientX: number, clientY: number): Point {
    const rect = this.deps.canvas.getBoundingClientRect();
    return this.deps.renderer.screenToWorld(clientX - rect.left, clientY - rect.top);
  }

  onAimAt(world: Point): void {
    const ctx = this.aimContext();
    if (!ctx) return;
    const cue = this.cueBall(ctx);
    if (!cue) return;
    this.setCursor('aim');
    this.aimAtCue(cue, world);
  }

  /** Mouse/pen hover: aim, unless the pointer is over the cue stick. */
  onHover(world: Point): void {
    const ctx = this.aimContext();
    if (!ctx) return;
    const cue = this.cueBall(ctx);
    if (!cue) return;
    if (isOnCueStick(world, cue.pos, ctx.state.table.ballRadius, this.aimAngle)) {
      this.setCursor('grab');
      return;
    }
    this.setCursor('aim');
    this.aimAtCue(cue, world);
  }

  onHoverEnd(): void {
    if (!this.drag) this.setCursor('');
  }

  onCueDragStart(world: Point, pointerType = 'mouse'): boolean {
    const ctx = this.aimContext();
    if (!ctx) return false;
    const cue = this.cueBall(ctx);
    if (!cue) return false;
    // Hover aiming keeps the mouse in front of the cue ball, so the drawn
    // stick is always on the far side of the pointer. Mouse and pen presses
    // anywhere on the cloth therefore grab the pull, Miniclip style; touch
    // has no hover, so it aims by dragging the cloth and shoots by dragging
    // the cue stick itself.
    if (
      pointerType === 'touch' &&
      !isOnCueStick(world, cue.pos, ctx.state.table.ballRadius, this.aimAngle)
    ) {
      return false;
    }
    this.drag = {
      startWorld: { x: world.x, y: world.y },
      startPull: this.deps.cueDock.pull,
      aimAngle: this.aimAngle,
      backDelta: 0,
    };
    this.setCursor('grabbing');
    return true;
  }

  onCueDragMove(world: Point): void {
    if (!this.drag) return;
    if (!this.aimContext()) {
      this.drag = null;
      this.setCursor('');
      return;
    }
    const result = pullFromDrag(
      this.drag.startPull,
      this.drag.startWorld,
      world,
      this.drag.aimAngle,
    );
    this.drag.backDelta = result.backDelta;
    this.deps.cueDock.setPull(result.pull);
    this.syncOverlay();
  }

  onCueDragEnd(): void {
    const drag = this.drag;
    if (!drag) return;
    this.drag = null;
    this.setCursor('aim');
    if (shouldReleaseShot(this.deps.cueDock.pull, drag.backDelta)) {
      this.shoot();
      return;
    }
    // A click or a short/forward drag cancels: return the cue to where it sat
    // before the pointer went down.
    this.deps.cueDock.resetPull(drag.startPull);
    this.syncOverlay();
  }

  onCueDragCancel(): void {
    const drag = this.drag;
    if (!drag) return;
    this.drag = null;
    this.setCursor('aim');
    this.deps.cueDock.resetPull(drag.startPull);
    this.syncOverlay();
  }

  onWheel(deltaY: number): void {
    if (!this.aimContext()) return;
    this.deps.cueDock.adjustPower(deltaY < 0 ? WHEEL_POWER_STEP : -WHEEL_POWER_STEP);
  }

  private aimAtCue(cue: BallView, world: Point): void {
    const distance = Math.hypot(world.x - cue.pos.x, world.y - cue.pos.y);
    if (distance < 0.012) return;
    this.aimAngle = normalizeAngle(angleBetween(cue.pos, world));
    this.syncOverlay();
  }

  private setCursor(mode: '' | 'aim' | 'grab' | 'grabbing'): void {
    if (mode) this.deps.canvas.dataset.cursor = mode;
    else delete this.deps.canvas.dataset.cursor;
  }

  shoot(): void {
    const ctx = this.aimContext();
    if (!ctx) return;
    const dock = this.deps.cueDock;
    const shot = buildShotPayload({
      angle: this.aimAngle,
      pull: dock.pull,
      spinNX: dock.spinNX,
      spinNY: dock.spinNY,
      elevation: dock.elevationRadians,
    });
    const sent = this.deps.send({ type: 'shoot', shot });
    if (!sent) {
      this.deps.toast.show('Koneksi terputus — pukulan tidak terkirim.', 'error');
      return;
    }
    this.shotPending = true;
    this.deps.sound.unlock();
    // The cue relaxes back to rest and the tip contact recentres for the next
    // shot, so a fresh drag starts from zero pace and a true centre hit.
    this.deps.cueDock.resetForNextShot();
    this.syncControls();
    this.syncOverlay();
  }
}
