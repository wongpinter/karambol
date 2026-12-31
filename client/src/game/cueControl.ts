import type { Point } from '../types';

/**
 * Geometry for the drag-the-cue control. World units here match the Pixi
 * renderer's table plane: millimetres (1 m = 1000 units).
 */

/** Resting gap between cue tip and cue ball, past the ball surface. */
export const CUE_PULL_BASE_UNITS = 32;
/** Extra slide the cue gets from no pull to full pull. */
export const CUE_PULL_TRAVEL_UNITS = 420;
export const CUE_LENGTH_M = 1.41;
/** Backwards drag (metres) before releasing the cue counts as a shot. */
export const CUE_RELEASE_DRAG_M = 0.008;
/** Minimum pull fraction on release for a shot to fire. */
export const CUE_RELEASE_MIN_PULL = 0.02;

export function clampUnit(value: number): number {
  return Math.min(1, Math.max(0, value));
}

/** Distance in world units from the cue ball centre back to the cue tip. */
export function cuePullUnits(pull: number): number {
  return CUE_PULL_BASE_UNITS + clampUnit(pull) * CUE_PULL_TRAVEL_UNITS;
}

/**
 * True when a table-plane point lies on the cue stick drawn behind the cue
 * ball: the corridor along the aim line from the ball out to the butt.
 */
export function isOnCueStick(
  world: Point,
  cuePos: Point,
  ballRadius: number,
  aimAngle: number,
): boolean {
  const dx = Math.cos(aimAngle);
  const dy = Math.sin(aimAngle);
  const rx = world.x - cuePos.x;
  const ry = world.y - cuePos.y;
  // Distance behind the cue ball along the aim line (positive behind it).
  const back = -(rx * dx + ry * dy);
  if (back < ballRadius * 0.5) return false;
  const maxBack =
    ballRadius + CUE_LENGTH_M + CUE_PULL_TRAVEL_UNITS / 1000 + 0.05;
  if (back > maxBack) return false;
  // Perpendicular distance from the aim line.
  const side = Math.abs(ry * dx - rx * dy);
  const tolerance = Math.max(0.05, ballRadius * 1.7);
  return side <= tolerance;
}

export interface DragPullResult {
  /** New pull fraction, clamped to 0..1. */
  pull: number;
  /** How far the pointer moved backwards along the aim line, in metres. */
  backDelta: number;
}

/**
 * Converts a pointer drag on the cue into a pull fraction. Dragging away from
 * the cue ball (along -aim) pulls the cue back; pushing forward eases off.
 */
export function pullFromDrag(
  startPull: number,
  startWorld: Point,
  world: Point,
  aimAngle: number,
): DragPullResult {
  const dx = Math.cos(aimAngle);
  const dy = Math.sin(aimAngle);
  const backDelta = -((world.x - startWorld.x) * dx + (world.y - startWorld.y) * dy);
  const pull = clampUnit(startPull + (backDelta * 1000) / CUE_PULL_TRAVEL_UNITS);
  return { pull, backDelta };
}

/**
 * True when releasing the pointer should fire the shot. A click, or a drag
 * that eased forward instead of pulling back, cancels and leaves the cue at
 * its starting pull instead of striking.
 */
export function shouldReleaseShot(pull: number, backDelta: number): boolean {
  return backDelta > CUE_RELEASE_DRAG_M && pull >= CUE_RELEASE_MIN_PULL;
}
