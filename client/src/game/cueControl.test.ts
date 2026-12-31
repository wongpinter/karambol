import { describe, expect, it } from 'vitest';
import {
  CUE_LENGTH_M,
  CUE_PULL_BASE_UNITS,
  CUE_PULL_TRAVEL_UNITS,
  clampUnit,
  cuePullUnits,
  isOnCueStick,
  pullFromDrag,
  shouldReleaseShot,
} from './cueControl';

const BALL_RADIUS = 0.028575;

describe('cuePullUnits', () => {
  it('moves the cue back proportionally to the pull', () => {
    expect(cuePullUnits(0)).toBeCloseTo(CUE_PULL_BASE_UNITS, 6);
    expect(cuePullUnits(1)).toBeCloseTo(CUE_PULL_BASE_UNITS + CUE_PULL_TRAVEL_UNITS, 6);
    expect(cuePullUnits(0.5)).toBeGreaterThan(cuePullUnits(0.25));
    expect(cuePullUnits(2)).toBe(cuePullUnits(1));
    expect(cuePullUnits(-1)).toBe(cuePullUnits(0));
  });
});

describe('clampUnit', () => {
  it('clamps to the unit interval', () => {
    expect(clampUnit(-0.4)).toBe(0);
    expect(clampUnit(0.4)).toBe(0.4);
    expect(clampUnit(1.4)).toBe(1);
  });
});

describe('isOnCueStick', () => {
  const cue = { x: 0, y: 0 };

  it('hits the corridor behind the cue ball along the aim line', () => {
    // Aiming at +X, so the cue sits behind at -X.
    expect(isOnCueStick({ x: -0.4, y: 0 }, cue, BALL_RADIUS, 0)).toBe(true);
    expect(isOnCueStick({ x: -1.2, y: 0.05 }, cue, BALL_RADIUS, 0)).toBe(true);
  });

  it('misses in front of the ball, far to the side, and beyond the butt', () => {
    expect(isOnCueStick({ x: 0.4, y: 0 }, cue, BALL_RADIUS, 0)).toBe(false);
    expect(isOnCueStick({ x: -0.4, y: 0.4 }, cue, BALL_RADIUS, 0)).toBe(false);
    expect(
      isOnCueStick({ x: -(CUE_LENGTH_M + 1.5), y: 0 }, cue, BALL_RADIUS, 0),
    ).toBe(false);
  });

  it('follows the aim direction', () => {
    // Aiming at +Y brings the cue to -Y.
    const half = Math.PI / 2;
    expect(isOnCueStick({ x: 0, y: -0.5 }, cue, BALL_RADIUS, half)).toBe(true);
    expect(isOnCueStick({ x: -0.5, y: 0 }, cue, BALL_RADIUS, half)).toBe(false);
  });
});

describe('pullFromDrag', () => {
  // Aiming at +X; "back" is -X.
  const origin = { x: 0, y: 0 };

  it('pulls the cue back when dragging away from the ball', () => {
    const result = pullFromDrag(0.2, origin, { x: -0.21, y: 0 }, 0);
    expect(result.backDelta).toBeCloseTo(0.21, 9);
    expect(result.pull).toBeCloseTo(0.7, 6);
  });

  it('eases off when pushing forward and clamps at 0', () => {
    const eased = pullFromDrag(0.5, origin, { x: 0.1, y: 0 }, 0);
    expect(eased.backDelta).toBeCloseTo(-0.1, 9);
    expect(eased.pull).toBeLessThan(0.5);
    expect(pullFromDrag(0.1, origin, { x: 0.5, y: 0 }, 0).pull).toBe(0);
  });

  it('never exceeds full pull', () => {
    const result = pullFromDrag(0.9, origin, { x: -5, y: 0 }, 0);
    expect(result.pull).toBe(1);
  });

  it('ignores motion perpendicular to the aim line', () => {
    const result = pullFromDrag(0.3, origin, { x: 0, y: 0.6 }, 0);
    expect(result.backDelta).toBeCloseTo(0, 9);
    expect(result.pull).toBeCloseTo(0.3, 9);
  });

  it('projects drags along an angled aim line', () => {
    const angle = Math.PI / 2; // aiming +Y, back is -Y
    const result = pullFromDrag(0.1, origin, { x: 0.2, y: -0.105 }, angle);
    expect(result.backDelta).toBeCloseTo(0.105, 9);
    expect(result.pull).toBeCloseTo(0.35, 6);
  });
});

describe('shouldReleaseShot', () => {
  it('fires when the pointer pulled back far enough for a real shot', () => {
    expect(shouldReleaseShot(0.1, 0.05)).toBe(true);
    expect(shouldReleaseShot(1, 0.42)).toBe(true);
  });

  it('cancels a click, a sideways push, and a tiny pull', () => {
    expect(shouldReleaseShot(0, 0)).toBe(false);
    expect(shouldReleaseShot(0.4, -0.02)).toBe(false);
    expect(shouldReleaseShot(0.1, 0.004)).toBe(false);
    expect(shouldReleaseShot(0.005, 0.05)).toBe(false);
  });
});
