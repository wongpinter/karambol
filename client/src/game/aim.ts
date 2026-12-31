import type { BallView, PlayerView, Point } from '../types';
import { normalizeAngle } from './geometry';

export { normalizeAngle } from './geometry';

/** Ball IDs on a carom table: white and yellow are the two cue balls. */
export const BALL_WHITE = 0;
export const BALL_YELLOW = 1;
export const BALL_RED = 2;

/** Angle from `from` toward `to`, normalised to (-pi, pi]. */
export function angleBetween(from: Point, to: Point): number {
  return normalizeAngle(Math.atan2(to.y - from.y, to.x - from.x));
}

/** Which cue ball a seat strikes, read from the room's player list. */
export function cueBallIdFor(players: PlayerView[], playerId: string): number {
  const me = players.find((p) => p.id === playerId);
  return me?.ball === 'yellow' ? BALL_YELLOW : BALL_WHITE;
}

/** Nearest object ball to the cue ball by centre distance. */
export function nearestObjectBall(balls: BallView[], cueBallId: number): BallView | null {
  const cue = balls.find((b) => b.id === cueBallId);
  if (!cue) return null;
  let best: BallView | null = null;
  let bestDistance = Number.POSITIVE_INFINITY;
  for (const b of balls) {
    if (b.id === cueBallId) continue;
    const distance = Math.hypot(b.pos.x - cue.pos.x, b.pos.y - cue.pos.y);
    if (distance < bestDistance) {
      bestDistance = distance;
      best = b;
    }
  }
  return best;
}

/**
 * Initial aim for a fresh turn. On the opening shot the red ball must be hit
 * first, so the cue is lined up on red; afterwards it snaps to the nearest
 * object ball.
 */
export function defaultAimAngle(
  balls: BallView[],
  cueBallId: number,
  opening = false,
): number {
  const cue = balls.find((b) => b.id === cueBallId);
  if (!cue) return 0;
  let target: BallView | null = null;
  if (opening) {
    target = balls.find((b) => b.id === BALL_RED) ?? null;
  }
  if (!target) target = nearestObjectBall(balls, cueBallId);
  if (!target) return 0;
  return angleBetween(cue.pos, target.pos);
}
