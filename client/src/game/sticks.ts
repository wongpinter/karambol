import type { ShotPayload } from '../types';
import { normalizeAngle } from './geometry';

/**
 * Shot algebra for the carom cue. The player controls aim, pull (pace), tip
 * contact (spin) and elevation; the server's physics stays authoritative.
 *
 *   pace  -> cue-ball speed at tip impact, capped by the server's 15 m/s limit
 *   tip   -> offset from the ball centre as a fraction of the ball radius
 *   angle -> aim direction in radians from +X
 */

export const SERVER_MAX_CUE_SPEED = 15;
export const SERVER_MIN_CUE_SPEED = 0.2;
/** The server rejects tip offsets past half a radius (miscue). */
export const MISCUE_LIMIT = 0.5;
/** Safe tip-contact radius; keeps us clear of the miscue edge. */
export const SAFE_TIP_LIMIT = 0.42;
export const MAX_ELEVATION_RAD = Math.PI / 6;

/** House cue: a stiff carom shaft with a sensible pace range. */
export const CUE_MIN_SPEED = 0.35;
export const CUE_MAX_SPEED = 12.5;
/** Pull-to-pace curve exponent; >1 gives finer control at soft pace. */
export const PACE_EXPONENT = 1.25;

export interface CueStyle {
  tip: string;
  ferrule: string;
  /** Light, mid, dark shaft gradient stops. */
  shaft: [string, string, string];
  grip: [string, string, string];
  band: string;
}

export const HOUSE_CUE_STYLE: CueStyle = {
  tip: '#3f8fb9',
  ferrule: '#efe4cf',
  shaft: ['#e3c58d', '#c69c5e', '#9c743e'],
  grip: ['#4a3020', '#2a1a11', '#160d08'],
  band: '#e8c77a',
};

export function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

/** Cue-ball speed for a pull fraction, 0 at rest to 1 at full pull. */
export function paceForPull(pull: number): number {
  const p = clamp(pull, 0, 1);
  const shaped = Math.pow(p, PACE_EXPONENT);
  return clamp(
    CUE_MIN_SPEED + shaped * (CUE_MAX_SPEED - CUE_MIN_SPEED),
    SERVER_MIN_CUE_SPEED,
    SERVER_MAX_CUE_SPEED,
  );
}

/** Inverse of paceForPull: the pull fraction that delivers a given speed. */
export function pullForSpeed(speed: number): number {
  const span = CUE_MAX_SPEED - CUE_MIN_SPEED;
  if (span <= 0) return 0;
  const t = clamp((speed - CUE_MIN_SPEED) / span, 0, 1);
  return Math.pow(t, 1 / PACE_EXPONENT);
}

export interface ShotBuildInput {
  angle: number;
  /** Drag pull, 0 at rest to 1 at full pull. */
  pull: number;
  /** Normalised cue-tip contact, -1..1 (right / follow are positive). */
  spinNX: number;
  /** Screen-style vertical contact: positive is down (draw). */
  spinNY: number;
  elevation: number;
}

/** Turns aim and cue controls into the payload the server accepts. */
export function buildShotPayload(input: ShotBuildInput): ShotPayload {
  const cueSpeed = paceForPull(input.pull);
  const tipX = clamp(input.spinNX, -1, 1) * SAFE_TIP_LIMIT;
  const tipY = -clamp(input.spinNY, -1, 1) * SAFE_TIP_LIMIT;
  const offset = Math.hypot(tipX, tipY);
  const limit = Math.min(SAFE_TIP_LIMIT, MISCUE_LIMIT - 1e-4);
  let tx = tipX;
  let ty = tipY;
  if (offset > limit) {
    const k = limit / offset;
    tx *= k;
    ty *= k;
  }
  const elevation = clamp(input.elevation, 0, MAX_ELEVATION_RAD);
  // Normalise -0 so zero offsets compare cleanly.
  return {
    angle: normalizeAngle(input.angle),
    cueSpeed,
    tipX: tx || 0,
    tipY: ty || 0,
    elevation,
  };
}
