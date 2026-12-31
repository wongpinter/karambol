import type { BallView, Point, TableView } from '../types';

export interface Insets {
  top: number;
  right: number;
  bottom: number;
  left: number;
}

/** UMB frame width (rail cap from the cushion nose outward), 12.5 cm. */
export const RAIL_WIDTH_M = 0.125;
/** Covered cushion depth drawn on the bed surround. */
export const CUSHION_WIDTH_M = 0.048;
/** Sight centre from the cushion nose, in metres. */
export const SIGHT_FROM_NOSE_M = 0.072;

/** Maps the server's metre-centred table plane onto CSS pixels. */
export class TableTransform {
  width = 1;
  height = 1;
  portrait = false;
  scale = 1;
  cx = 0;
  cy = 0;

  update(
    viewportWidth: number,
    viewportHeight: number,
    insets: Insets,
    table: TableView,
    portrait: boolean,
  ): void {
    this.width = viewportWidth;
    this.height = viewportHeight;
    this.portrait = portrait;
    const freeW = Math.max(160, viewportWidth - insets.left - insets.right);
    const freeH = Math.max(120, viewportHeight - insets.top - insets.bottom);
    this.cx = insets.left + freeW / 2;
    this.cy = insets.top + freeH / 2;

    const outerW = table.length + 2 * RAIL_WIDTH_M;
    const outerH = table.width + 2 * RAIL_WIDTH_M;
    const screenW = portrait ? outerH : outerW;
    const screenH = portrait ? outerW : outerH;
    this.scale = Math.min(freeW / screenW, freeH / screenH) * 0.985;
  }

  worldToScreen(p: Point): Point {
    const dx = p.x * this.scale;
    const dy = p.y * this.scale;
    if (this.portrait) {
      // -90° rotation lays the long table down a portrait screen.
      return { x: this.cx + dy, y: this.cy - dx };
    }
    return { x: this.cx + dx, y: this.cy + dy };
  }

  screenToWorld(x: number, y: number): Point {
    const sx = (x - this.cx) / this.scale;
    const sy = (y - this.cy) / this.scale;
    if (this.portrait) {
      return { x: -sy, y: sx };
    }
    return { x: sx, y: sy };
  }
}

export interface AimSegment {
  from: Point;
  to: Point;
}

export interface AimPreview {
  /** Initial unit aim direction. */
  direction: Point;
  /** Straight legs of the predicted path, including cushion bounces. */
  segments: AimSegment[];
  /** Cushion contact points, in order. */
  bounces: Point[];
  /** Where the guide ends: ghost ball centre or final bounce point. */
  ghost: Point;
  /** First object ball the cue ball would strike, if any. */
  hitBallId: number | null;
  /** Object-ball departure direction at first contact. */
  targetDirection: Point | null;
  /** Cue-ball deflection direction at first contact (tangent line). */
  cueDirection: Point | null;
  /** Cushions contacted before the first ball (or before the guide ends). */
  cushions: number;
}

const MAX_BOUNCE_GUIDE = 6;

/**
 * Purely visual prediction of the cue ball's path: straight legs with
 * specular cushion reflections until it meets an object ball, up to six
 * cushions. Spin and speed are ignored, so it is a line guide rather than a
 * promise — the server's simulation is authoritative.
 */
export function predictAim(
  table: TableView,
  balls: BallView[],
  cue: Point,
  cueBallId: number,
  angle: number,
): AimPreview {
  const r = table.ballRadius;
  const limX = table.length / 2 - r;
  const limY = table.width / 2 - r;
  const contact = 2 * r;

  let dir = { x: Math.cos(angle), y: Math.sin(angle) };
  let pos = { x: cue.x, y: cue.y };
  const segments: AimSegment[] = [];
  const bounces: Point[] = [];
  let hitBall: BallView | null = null;
  let ghost: Point = pos;

  for (let bounce = 0; bounce <= MAX_BOUNCE_GUIDE; bounce++) {
    // Nearest wall along the ray.
    let wallT = Number.POSITIVE_INFINITY;
    let wallAxis: 'x' | 'y' = 'x';
    if (dir.x > 1e-9) {
      const t = (limX - pos.x) / dir.x;
      if (t >= 0 && t < wallT) {
        wallT = t;
        wallAxis = 'x';
      }
    } else if (dir.x < -1e-9) {
      const t = (-limX - pos.x) / dir.x;
      if (t >= 0 && t < wallT) {
        wallT = t;
        wallAxis = 'x';
      }
    }
    if (dir.y > 1e-9) {
      const t = (limY - pos.y) / dir.y;
      if (t >= 0 && t < wallT) {
        wallT = t;
        wallAxis = 'y';
      }
    } else if (dir.y < -1e-9) {
      const t = (-limY - pos.y) / dir.y;
      if (t >= 0 && t < wallT) {
        wallT = t;
        wallAxis = 'y';
      }
    }

    // Nearest object ball along the same ray.
    let bestT = wallT;
    hitBall = null;
    for (const b of balls) {
      if (b.id === cueBallId) continue;
      const ox = b.pos.x - pos.x;
      const oy = b.pos.y - pos.y;
      const along = ox * dir.x + oy * dir.y;
      if (along <= 0) continue;
      const perp2 = ox * ox + oy * oy - along * along;
      const rr = contact * contact;
      if (perp2 > rr) continue;
      const t = along - Math.sqrt(rr - perp2);
      if (t >= 0 && t < bestT) {
        bestT = t;
        hitBall = b;
      }
    }

    ghost = { x: pos.x + dir.x * bestT, y: pos.y + dir.y * bestT };
    segments.push({ from: { ...pos }, to: { ...ghost } });
    pos = ghost;

    if (hitBall) break;

    // No ball: reflect off the cushion and keep tracing.
    bounces.push({ ...ghost });
    if (bounce === MAX_BOUNCE_GUIDE) break;
    if (wallAxis === 'x') dir = { x: -dir.x, y: dir.y };
    else dir = { x: dir.x, y: -dir.y };
  }

  const direction = { x: Math.cos(angle), y: Math.sin(angle) };
  if (!hitBall) {
    return {
      direction,
      segments,
      bounces,
      ghost,
      hitBallId: null,
      targetDirection: null,
      cueDirection: null,
      cushions: bounces.length,
    };
  }

  const nx = hitBall.pos.x - ghost.x;
  const ny = hitBall.pos.y - ghost.y;
  const nLen = Math.hypot(nx, ny) || 1;
  const normal = { x: nx / nLen, y: ny / nLen };
  const dot = dir.x * normal.x + dir.y * normal.y;
  const tangent = { x: dir.x - normal.x * dot, y: dir.y - normal.y * dot };
  const tLen = Math.hypot(tangent.x, tangent.y);
  return {
    direction,
    segments,
    bounces,
    ghost,
    hitBallId: hitBall.id,
    targetDirection: normal,
    cueDirection: tLen > 0.02 ? { x: tangent.x / tLen, y: tangent.y / tLen } : null,
    cushions: bounces.length,
  };
}

export function normalizeAngle(angle: number): number {
  let a = angle % (Math.PI * 2);
  if (a > Math.PI) a -= Math.PI * 2;
  if (a < -Math.PI) a += Math.PI * 2;
  return a;
}

export function clamp(v: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, v));
}
