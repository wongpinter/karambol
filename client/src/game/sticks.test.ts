import { describe, expect, it } from 'vitest';
import {
  CUE_MAX_SPEED,
  CUE_MIN_SPEED,
  HOUSE_CUE_STYLE,
  MISCUE_LIMIT,
  SAFE_TIP_LIMIT,
  SERVER_MAX_CUE_SPEED,
  SERVER_MIN_CUE_SPEED,
  buildShotPayload,
  paceForPull,
  pullForSpeed,
} from './sticks';

describe('paceForPull', () => {
  it('spans the house cue pace range over the pull range', () => {
    expect(paceForPull(0)).toBeCloseTo(CUE_MIN_SPEED, 9);
    expect(paceForPull(1)).toBeCloseTo(CUE_MAX_SPEED, 9);
    // Clamped outside 0..1.
    expect(paceForPull(-1)).toBeCloseTo(CUE_MIN_SPEED, 9);
    expect(paceForPull(2)).toBeCloseTo(CUE_MAX_SPEED, 9);
  });

  it('stays inside the server speed limits', () => {
    expect(CUE_MIN_SPEED).toBeGreaterThanOrEqual(SERVER_MIN_CUE_SPEED);
    expect(CUE_MAX_SPEED).toBeLessThanOrEqual(SERVER_MAX_CUE_SPEED);
    for (let i = 0; i <= 20; i++) {
      const speed = paceForPull(i / 20);
      expect(speed).toBeGreaterThanOrEqual(SERVER_MIN_CUE_SPEED);
      expect(speed).toBeLessThanOrEqual(SERVER_MAX_CUE_SPEED);
    }
  });

  it('is monotonic and gives finer control at soft pace', () => {
    let prev = -1;
    for (let i = 0; i <= 20; i++) {
      const speed = paceForPull(i / 20);
      expect(speed).toBeGreaterThanOrEqual(prev);
      prev = speed;
    }
    // The curve is convex: half pull sits below the mid speed.
    const mid = (CUE_MIN_SPEED + CUE_MAX_SPEED) / 2;
    expect(paceForPull(0.5)).toBeLessThan(mid);
  });
});

describe('pullForSpeed', () => {
  it('inverts paceForPull', () => {
    for (const speed of [CUE_MIN_SPEED, 1, 2.5, 6, CUE_MAX_SPEED]) {
      expect(paceForPull(pullForSpeed(speed))).toBeCloseTo(speed, 6);
    }
    for (const pull of [0, 0.15, 0.5, 0.8, 1]) {
      expect(pullForSpeed(paceForPull(pull))).toBeCloseTo(pull, 6);
    }
  });

  it('clamps out-of-range speeds', () => {
    expect(pullForSpeed(0)).toBe(0);
    expect(pullForSpeed(100)).toBe(1);
  });
});

describe('buildShotPayload', () => {
  const base = {
    angle: 0.4,
    pull: 0.6,
    spinNX: 0,
    spinNY: 0,
    elevation: 0,
  };

  it('produces a valid shot payload matching paceForPull', () => {
    const shot = buildShotPayload(base);
    expect(shot.angle).toBeCloseTo(base.angle, 9);
    expect(shot.cueSpeed).toBeCloseTo(paceForPull(base.pull), 9);
    expect(shot.cueSpeed).toBeGreaterThan(0);
    expect(shot.cueSpeed).toBeLessThanOrEqual(SERVER_MAX_CUE_SPEED);
    expect(shot.tipX).toBe(0);
    expect(shot.tipY).toBe(0);
    expect(shot.elevation).toBe(0);
  });

  it('reaches the maximum pace at full pull', () => {
    const shot = buildShotPayload({ ...base, pull: 1 });
    expect(shot.cueSpeed).toBeCloseTo(CUE_MAX_SPEED, 6);
  });

  it('normalises the aim angle', () => {
    const shot = buildShotPayload({ ...base, angle: Math.PI * 3 });
    expect(shot.angle).toBeCloseTo(Math.PI, 9);
  });

  it('keeps tip offsets inside the miscue limit', () => {
    const shot = buildShotPayload({ ...base, spinNX: 1, spinNY: 1 });
    expect(Math.hypot(shot.tipX, shot.tipY)).toBeLessThanOrEqual(SAFE_TIP_LIMIT + 1e-12);
    expect(Math.hypot(shot.tipX, shot.tipY)).toBeLessThan(MISCUE_LIMIT);
    // The pad is a top-down face of the ball: dragging up (negative screen
    // spinY) is follow (+TipY); dragging down is draw (-TipY).
    const follow = buildShotPayload({ ...base, spinNY: -0.5 });
    expect(follow.tipY).toBeGreaterThan(0);
    const draw = buildShotPayload({ ...base, spinNY: 0.5 });
    expect(draw.tipY).toBeLessThan(0);
    const right = buildShotPayload({ ...base, spinNX: 0.5 });
    expect(right.tipX).toBeGreaterThan(0);
    const left = buildShotPayload({ ...base, spinNX: -0.5 });
    expect(left.tipX).toBeLessThan(0);
  });

  it('clamps elevation to the supported maximum', () => {
    expect(buildShotPayload({ ...base, elevation: 5 }).elevation).toBeCloseTo(Math.PI / 6, 9);
    expect(buildShotPayload({ ...base, elevation: -1 }).elevation).toBe(0);
  });

  it('normalises negative zero offsets', () => {
    const shot = buildShotPayload({ ...base, spinNX: -0, spinNY: -0 });
    expect(Object.is(shot.tipX, -0)).toBe(false);
    expect(Object.is(shot.tipY, -0)).toBe(false);
  });

  it('ships a complete house cue style', () => {
    expect(HOUSE_CUE_STYLE.shaft).toHaveLength(3);
    expect(HOUSE_CUE_STYLE.grip).toHaveLength(3);
    expect(HOUSE_CUE_STYLE.tip).toMatch(/^#/);
  });
});
