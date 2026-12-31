import { describe, expect, it } from 'vitest';
import type { BallView, PlayerView } from '../types';
import {
  BALL_RED,
  BALL_WHITE,
  BALL_YELLOW,
  angleBetween,
  cueBallIdFor,
  defaultAimAngle,
  nearestObjectBall,
} from './aim';

function ball(id: number, x: number, y: number): BallView {
  return { id, label: String(id), pos: { x, y }, orient: [0, 0, 0, 1] };
}

function player(id: string, ballName: string): PlayerView {
  return { id, name: id, ball: ballName, ready: false, connected: true, wins: 0 };
}

describe('angleBetween', () => {
  it('measures direction in table coordinates', () => {
    expect(angleBetween({ x: 0, y: 0 }, { x: 1, y: 0 })).toBeCloseTo(0, 12);
    expect(angleBetween({ x: 0, y: 0 }, { x: 0, y: 1 })).toBeCloseTo(Math.PI / 2, 12);
    expect(angleBetween({ x: 0, y: 0 }, { x: -1, y: 0 })).toBeCloseTo(Math.PI, 12);
  });

  it('folds angles into (-pi, pi]', () => {
    expect(angleBetween({ x: 0, y: 0 }, { x: -1, y: -1 })).toBeCloseTo(-Math.PI * 0.75, 12);
  });
});

describe('cueBallIdFor', () => {
  it('maps the white and yellow seats to their ball ids', () => {
    const players = [player('p1', 'white'), player('p2', 'yellow')];
    expect(cueBallIdFor(players, 'p1')).toBe(BALL_WHITE);
    expect(cueBallIdFor(players, 'p2')).toBe(BALL_YELLOW);
  });

  it('falls back to white for spectators and unknown seats', () => {
    expect(cueBallIdFor([player('p1', 'yellow')], 'watcher')).toBe(BALL_WHITE);
    expect(cueBallIdFor([], 'p1')).toBe(BALL_WHITE);
  });
});

describe('nearestObjectBall', () => {
  it('returns the closest other ball to the cue ball', () => {
    const balls = [ball(BALL_WHITE, -0.5, 0), ball(BALL_YELLOW, 0.4, 0), ball(BALL_RED, -0.2, 0.1)];
    expect(nearestObjectBall(balls, BALL_WHITE)?.id).toBe(BALL_RED);
    // From the yellow seat the white ball is nearest.
    expect(nearestObjectBall(balls, BALL_YELLOW)?.id).toBe(BALL_RED);
  });

  it('ignores the cue ball itself and returns null without it', () => {
    expect(nearestObjectBall([ball(BALL_WHITE, -0.5, 0)], BALL_WHITE)).toBeNull();
    expect(nearestObjectBall([ball(BALL_RED, 0.4, 0)], BALL_WHITE)).toBeNull();
  });
});

describe('defaultAimAngle', () => {
  it('points straight at the nearest object ball', () => {
    const balls = [ball(BALL_WHITE, -0.5, 0), ball(BALL_RED, -0.5, 0.3)];
    expect(defaultAimAngle(balls, BALL_WHITE)).toBeCloseTo(Math.PI / 2, 12);
  });

  it('lines up on red for the opening shot', () => {
    // Yellow sits closer to white, but red must be struck first.
    const balls = [
      ball(BALL_WHITE, -0.5, 0),
      ball(BALL_YELLOW, -0.2, 0),
      ball(BALL_RED, 0.5, 0.5),
    ];
    expect(defaultAimAngle(balls, BALL_WHITE, true)).toBeCloseTo(
      Math.atan2(0.5, 1.0),
      12,
    );
    expect(defaultAimAngle(balls, BALL_WHITE, false)).toBeCloseTo(0, 12);
  });

  it('falls back to straight ahead when the table has no target', () => {
    expect(defaultAimAngle([ball(BALL_WHITE, -0.5, 0)], BALL_WHITE)).toBe(0);
    expect(defaultAimAngle([], BALL_WHITE)).toBe(0);
  });
});
