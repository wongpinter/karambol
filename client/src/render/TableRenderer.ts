import { Application, Container, FillGradient, Graphics } from 'pixi.js';
import type {
  BallView,
  PhysicsEvent,
  Point,
  RoomView,
  ShotResult,
  TableView,
} from '../types';
import { TableTransform, predictAim, type Insets } from '../game/geometry';
import { createBallVisual, createTableArt, UNITS_PER_METER } from './tableArt';
import type { BallMesh } from './ballMesh';
import { decodeFrameQuat, nlerpQuat } from '../game/quaternion';
import { cuePullUnits } from '../game/cueControl';
import { HOUSE_CUE_STYLE, type CueStyle } from '../game/sticks';

const FRAME_SCALE = 10000; // timeline coordinates are 0.1 mm integers

export interface OverlayState {
  ownTurn: boolean;
  angle: number;
  /** Drag pull fraction, 0 (rest) to 1 (full pull). */
  pull: number;
  /** Which cue ball the shooter strikes (0 white, 1 yellow). */
  cueBallId: number;
}

interface BallEntity {
  container: Container;
  ball: BallMesh;
  shadow: Graphics;
}

interface Playback {
  shot: ShotResult;
  wallStartMs: number;
  frameIndex: number;
  eventIndex: number;
  onComplete: () => void;
  // Wall-clock completion timer. The render ticker is not enough: browsers
  // throttle or stop requestAnimationFrame for hidden and occluded windows,
  // which used to leave an opponent stuck mid-replay while their clock ran.
  timer: number;
}

export class TableRenderer {
  readonly transform: TableTransform = new TableTransform();

  private readonly canvas: HTMLCanvasElement;
  private app: Application | null = null;
  private world = new Container();
  private tableLayer = new Container();
  private aimLayer = new Graphics();
  private cueLayer = new Container();
  private ballsLayer = new Container();
  private fxLayer = new Graphics();

  private table: TableView | null = null;
  private cueStyle: CueStyle = HOUSE_CUE_STYLE;
  private ballViews = new Map<number, BallView>();
  private entities = new Map<number, BallEntity>();

  private overlay: OverlayState = {
    ownTurn: false,
    angle: 0,
    pull: 0.35,
    cueBallId: 0,
  };

  private playback: Playback | null = null;
  private active = false;
  private ready = false;

  onShotComplete: (() => void) | null = null;
  onSoundEvent: ((ev: PhysicsEvent) => void) | null = null;

  constructor(canvas: HTMLCanvasElement) {
    this.canvas = canvas;
  }

  async init(): Promise<void> {
    if (this.ready) return;
    const app = new Application();
    await app.init({
      canvas: this.canvas,
      width: Math.max(1, this.canvas.clientWidth || window.innerWidth),
      height: Math.max(1, this.canvas.clientHeight || window.innerHeight),
      backgroundAlpha: 0,
      antialias: true,
      autoDensity: true,
      resolution: Math.min(window.devicePixelRatio || 1, 2),
    });
    this.app = app;
    this.app.ticker.stop();

    this.world.label = 'table-world';
    this.world.addChild(this.tableLayer);
    this.world.addChild(this.aimLayer);
    this.world.addChild(this.cueLayer);
    this.world.addChild(this.ballsLayer);
    this.world.addChild(this.fxLayer);
    this.aimLayer.label = 'aim-guide';
    this.cueLayer.label = 'cue-stick';
    this.ballsLayer.label = 'balls';
    app.stage.addChild(this.world);

    this.drawCueStick();
    this.ready = true;
    app.ticker.add((ticker) => this.tick(ticker.deltaMS));
  }

  setActive(active: boolean): void {
    this.active = active;
    if (!this.app) return;
    if (active) {
      this.app.ticker.start();
    } else {
      this.app.ticker.stop();
    }
  }

  setTable(table: TableView): void {
    const changed =
      !this.table ||
      this.table.length !== table.length ||
      this.table.width !== table.width;
    this.table = table;
    if (!changed) return;

    this.tableLayer.removeChildren().forEach((child) => child.destroy({ children: true }));
    this.ballsLayer.removeChildren().forEach((child) => child.destroy({ children: true }));
    this.entities.clear();
    this.ballViews.clear();

    this.tableLayer.addChild(createTableArt(table));

    for (const b of table.preview) {
      const entity = this.makeBallEntity(b.id, table.ballRadius);
      this.ballsLayer.addChild(entity.container);
      this.entities.set(b.id, entity);
      this.ballViews.set(b.id, { ...b, pos: { ...b.pos } });
    }

    this.syncEntitiesFromViews();
    this.drawOverlay();
  }

  private makeBallEntity(id: number, radius: number): BallEntity {
    const container = new Container();
    const rmm = radius * UNITS_PER_METER;
    const shadow = new Graphics()
      .ellipse(4, 13, rmm * 1.1, rmm * 0.94)
      .fill({ color: 0x000000, alpha: 0.34 });
    const ball = createBallVisual(id, radius);
    container.addChild(shadow);
    container.addChild(ball.node);
    return { container, ball, shadow };
  }

  resize(width: number, height: number, insets: Insets, portrait: boolean): void {
    if (!this.app || !this.table) return;
    this.transform.update(width, height, insets, this.table, portrait);
    this.app.renderer.resize(width, height);
    this.world.position.set(this.transform.cx, this.transform.cy);
    this.world.rotation = portrait ? -Math.PI / 2 : 0;
    this.world.scale.set(this.transform.scale / UNITS_PER_METER);
    this.drawOverlay();
  }

  screenToWorld(x: number, y: number): Point {
    return this.transform.screenToWorld(x, y);
  }

  /** Table-plane metres to canvas-local pixels (for DOM animations). */
  worldToScreen(world: Point): Point {
    return this.transform.worldToScreen(world);
  }

  /** Swaps the cue artwork if a different cue style is ever equipped. */
  setCueStyle(style: CueStyle): void {
    this.cueStyle = style;
    if (!this.ready) return;
    this.drawCueStick();
    if (!this.playback) this.drawOverlay();
  }

  applyRestingState(state: RoomView | null): void {
    if (!this.table || this.playback) return;
    const balls = state?.game?.balls ?? this.table.preview;
    const next = new Map<number, BallView>();
    for (const b of balls) {
      next.set(b.id, {
        id: b.id,
        label: b.label,
        pos: { x: b.pos.x, y: b.pos.y },
        orient: b.orient,
      });
    }
    this.ballViews = next;
    this.syncEntitiesFromViews();
    this.drawOverlay();
  }

  private syncEntitiesFromViews(): void {
    for (const [id, entity] of this.entities) {
      const view = this.ballViews.get(id);
      if (!view) {
        entity.container.visible = false;
        continue;
      }
      entity.container.position.set(
        view.pos.x * UNITS_PER_METER,
        view.pos.y * UNITS_PER_METER,
      );
      entity.container.alpha = 1;
      entity.container.scale.set(1);
      entity.ball.setOrientation(view.orient);
      entity.container.visible = true;
    }
  }

  setOverlay(next: Partial<OverlayState>): void {
    this.overlay = { ...this.overlay, ...next };
    if (!this.playback) this.syncEntitiesFromViews();
    this.drawOverlay();
  }

  isPlayingBack(): boolean {
    return this.playback !== null;
  }

  startShot(shot: ShotResult, onComplete: () => void): void {
    if (!this.table) {
      onComplete();
      return;
    }
    this.playback = {
      shot,
      wallStartMs: performance.now(),
      frameIndex: 0,
      eventIndex: 0,
      onComplete,
      timer: 0,
    };
    const pb = this.playback;
    pb.timer = window.setTimeout(
      () => this.finishPlayback(pb),
      Math.max(1, shot.durationMs) + 40,
    );
    this.aimLayer.clear();
    this.cueLayer.visible = false;
    this.fxLayer.clear();

    const first = shot.frames[0];
    if (first) {
      for (let i = 0; i < shot.ballIds.length; i++) {
        const id = shot.ballIds[i];
        const entity = this.entities.get(id);
        if (!entity) continue;
        const x = (first.p[i * 2] ?? 0) / FRAME_SCALE;
        const y = (first.p[i * 2 + 1] ?? 0) / FRAME_SCALE;
        entity.container.position.set(x * UNITS_PER_METER, y * UNITS_PER_METER);
        entity.container.alpha = 1;
        entity.container.scale.set(1);
        entity.container.visible = true;
        entity.ball.setOrientation(decodeFrameQuat(first.q, i));
      }
    }
  }

  /** Stops an in-flight playback; the caller then applies the latest snapshot. */
  cancelPlayback(): void {
    if (this.playback) window.clearTimeout(this.playback.timer);
    this.playback = null;
    this.fxLayer.clear();
    this.drawOverlay();
  }

  /**
   * Ends playback exactly once, either from the wall-clock timer or from the
   * last tick, whichever comes first.
   */
  private finishPlayback(pb: Playback): void {
    if (this.playback !== pb) return;
    window.clearTimeout(pb.timer);
    this.playback = null;
    this.fxLayer.clear();
    // Land on the authoritative final state before notifying the controller.
    if (pb.shot.state) this.applyRestingState(pb.shot.state);
    pb.onComplete();
  }

  private tick(deltaMS: number): void {
    if (!this.active && !this.playback) return;
    const pb = this.playback;
    if (!pb) return;

    const shot = pb.shot;
    const duration = Math.max(1, shot.durationMs);
    // Advance against the wall clock, not accumulated frame steps: software
    // WebGL or a slow GPU can drop below 10 fps, and a capped delta would
    // stretch a long roll into slow motion. A hidden tab wakes with the
    // table already at its authoritative resting state.
    const t = Math.min(duration, Math.max(0, performance.now() - pb.wallStartMs));
    void deltaMS;

    // Fire simulation events whose timestamp has passed.
    while (pb.eventIndex < shot.events.length) {
      const ev = shot.events[pb.eventIndex];
      if (ev.time * 1000 > t) break;
      pb.eventIndex++;
      this.onSoundEvent?.(ev);
    }

    // Advance and interpolate the 30 Hz keyframe timeline.
    const frames = shot.frames;
    if (frames.length > 0) {
      while (
        pb.frameIndex + 1 < frames.length &&
        frames[pb.frameIndex + 1].t <= t
      ) {
        pb.frameIndex++;
      }
      const a = frames[pb.frameIndex];
      const b = frames[Math.min(pb.frameIndex + 1, frames.length - 1)];
      const span = Math.max(1, b.t - a.t);
      const alpha =
        pb.frameIndex === frames.length - 1
          ? 1
          : Math.min(1, Math.max(0, (t - a.t) / span));

      for (let i = 0; i < shot.ballIds.length; i++) {
        const id = shot.ballIds[i];
        const entity = this.entities.get(id);
        if (!entity) continue;
        const ax = (a.p[i * 2] ?? 0) / FRAME_SCALE;
        const ay = (a.p[i * 2 + 1] ?? 0) / FRAME_SCALE;
        const bx = (b.p[i * 2] ?? 0) / FRAME_SCALE;
        const by = (b.p[i * 2 + 1] ?? 0) / FRAME_SCALE;
        entity.container.position.set(
          (ax + (bx - ax) * alpha) * UNITS_PER_METER,
          (ay + (by - ay) * alpha) * UNITS_PER_METER,
        );
        const qa = decodeFrameQuat(a.q, i);
        const qb = decodeFrameQuat(b.q, i);
        if (qa && qb) entity.ball.setOrientation(nlerpQuat(qa, qb, alpha));
        else if (qa) entity.ball.setOrientation(qa);
      }
    }

    if (t >= duration) this.finishPlayback(pb);
  }

  private drawCueStick(): void {
    this.cueLayer.removeChildren();
    const cue = new Graphics();
    // Local +X points toward the tip. Origin sits at the leather tip.
    const drawTaper = (
      x0: number,
      x1: number,
      h0: number,
      h1: number,
      style: { color: number | string; alpha?: number },
    ) => {
      // x0 is closer to the butt (more negative), x1 closer to the tip.
      cue.poly([x0, -h0, x1, -h1, x1, h1, x0, h0]).fill(style);
    };
    const skin = this.cueStyle;
    drawTaper(-12, 0, 6, 5.2, { color: skin.tip });
    drawTaper(-42, -12, 6.3, 6.3, { color: skin.ferrule });
    const maple = new FillGradient({
      type: 'linear',
      start: { x: 0, y: 0 },
      end: { x: 0, y: 1 },
      colorStops: [
        { offset: 0, color: skin.shaft[0] },
        { offset: 0.55, color: skin.shaft[1] },
        { offset: 1, color: skin.shaft[2] },
      ],
      textureSpace: 'local',
    });
    cue.poly([-720, -12.6, -42, -6.8, -42, 6.8, -720, 12.6]).fill(maple);
    cue.poly([-742, -13.4, -720, -12.6, -720, 12.6, -742, 13.4]).fill({
      color: skin.shaft[2],
    });
    // Carom cues carry a thick spliced butt and a short wrap band.
    const grip = new FillGradient({
      type: 'linear',
      start: { x: 0, y: 0 },
      end: { x: 0, y: 1 },
      colorStops: [
        { offset: 0, color: skin.grip[0] },
        { offset: 0.5, color: skin.grip[1] },
        { offset: 1, color: skin.grip[2] },
      ],
      textureSpace: 'local',
    });
    cue.poly([-1300, -18.4, -742, -13.4, -742, 13.4, -1300, 18.4]).fill(grip);
    cue.poly([-1340, -18.4, -1300, -18.4, -1300, 18.4, -1340, 18.4]).fill({
      color: skin.grip[2],
    });
    cue.poly([-1040, -16.2, -1024, -16, -1024, 16, -1040, 16.2]).fill({
      color: skin.band,
      alpha: 0.65,
    });
    cue
      .moveTo(-710, -6.6)
      .lineTo(-48, -2.6)
      .stroke({ width: 2, color: 0xfff4dc, alpha: 0.38 });
    cue
      .moveTo(-1290, -9)
      .lineTo(-752, -5.4)
      .stroke({ width: 2.5, color: 0xffffff, alpha: 0.13 });

    const holder = new Container();
    holder.addChild(cue);
    // A tiny soft shadow underneath the cue.
    const shadow = new Graphics();
    shadow.poly([-1330, 9, 0, 8, 0, 24, -1330, 31]).fill({ color: 0x000000, alpha: 0.2 });
    holder.addChildAt(shadow, 0);
    this.cueLayer.addChild(holder);
    this.cueLayer.visible = false;
  }

  private drawOverlay(): void {
    this.aimLayer.clear();
    this.cueLayer.visible = false;
    if (!this.table || this.playback || !this.overlay.ownTurn) return;

    const o = this.overlay;
    const r = this.table.ballRadius;
    const cueBall = this.ballViews.get(o.cueBallId);
    if (!cueBall) return;

    const rmm = r * UNITS_PER_METER;
    const cx = cueBall.pos.x * UNITS_PER_METER;
    const cy = cueBall.pos.y * UNITS_PER_METER;
    const preview = predictAim(
      this.table,
      [...this.ballViews.values()],
      cueBall.pos,
      o.cueBallId,
      o.angle,
    );
    const gx = preview.ghost.x * UNITS_PER_METER;
    const gy = preview.ghost.y * UNITS_PER_METER;
    const dx = Math.cos(o.angle);
    const dy = Math.sin(o.angle);

    // Dotted aim line, starting outside the cue ball.
    const startOffset = rmm + 20;
    const endOffset = rmm * 0.55;
    const total = Math.hypot(gx - cx, gy - cy);
    if (total > startOffset + endOffset) {
      const travel = total - startOffset - endOffset;
      const dotSpacing = 64;
      const count = Math.max(1, Math.floor(travel / dotSpacing));
      for (let i = 0; i <= count; i++) {
        const dist = startOffset + (travel * i) / count;
        const px = cx + dx * dist;
        const py = cy + dy * dist;
        const k = i / Math.max(1, count);
        this.aimLayer.circle(px, py, 5.4 - 2.2 * k).fill({
          color: 0xf6edd9,
          alpha: 0.76 - 0.36 * k,
        });
      }
    }

    if (preview.hitBallId !== null) {
      this.aimLayer
        .circle(gx, gy, rmm)
        .fill({ color: 0xffffff, alpha: 0.1 })
        .stroke({ width: 5, color: 0xfcf4e3, alpha: 0.72 });

      if (preview.targetDirection) {
        const target = preview.targetDirection;
        const startX = gx + target.x * rmm * 2;
        const startY = gy + target.y * rmm * 2;
        const len = 330;
        const ex = startX + target.x * len;
        const ey = startY + target.y * len;
        this.aimLayer
          .moveTo(startX, startY)
          .lineTo(ex, ey)
          .stroke({ width: 7, color: 0xf6edd9, alpha: 0.42, cap: 'round' });
        const tip = 30;
        const nx = -target.y;
        const ny = target.x;
        this.aimLayer
          .poly([
            ex + target.x * tip,
            ey + target.y * tip,
            ex + nx * tip * 0.55,
            ey + ny * tip * 0.55,
            ex - nx * tip * 0.55,
            ey - ny * tip * 0.55,
          ])
          .fill({ color: 0xf6edd9, alpha: 0.55 });
      }

      if (preview.cueDirection) {
        const cd = preview.cueDirection;
        const ex = gx + cd.x * 210;
        const ey = gy + cd.y * 210;
        this.aimLayer
          .moveTo(gx + cd.x * rmm * 0.5, gy + cd.y * rmm * 0.5)
          .lineTo(ex, ey)
          .stroke({ width: 5, color: 0xe8c77a, alpha: 0.48, cap: 'round' });
      }
    } else {
      // No ball in reach: show the bounce points along the predicted path
      // so the cushion count is readable before the shot.
      for (const bounce of preview.bounces) {
        this.aimLayer
          .circle(bounce.x * UNITS_PER_METER, bounce.y * UNITS_PER_METER, 12)
          .stroke({ width: 4, color: 0xe8c77a, alpha: 0.6 });
      }
      this.aimLayer
        .circle(gx, gy, 10)
        .fill({ color: 0xf6edd9, alpha: 0.45 });
    }

    const pullback = cuePullUnits(o.pull);
    const back = rmm + pullback;
    this.cueLayer.visible = true;
    this.cueLayer.position.set(cx - dx * back, cy - dy * back);
    this.cueLayer.rotation = o.angle;
  }
}
