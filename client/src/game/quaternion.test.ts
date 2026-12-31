import { describe, expect, it } from 'vitest';
import {
  QUAT_SCALE,
  decodeFrameQuat,
  nlerpQuat,
  normalizeQuat,
  quatFromArray,
  quatIdentity,
} from './quaternion';

function approxQuat(
  actual: readonly number[],
  expected: readonly number[],
  tolerance = 5e-7,
) {
  for (let i = 0; i < 4; i++) {
    expect(Math.abs(actual[i] - expected[i])).toBeLessThanOrEqual(tolerance);
  }
}

describe('ball orientation quaternions', () => {
  it('normalizes arrays and falls back to identity when missing', () => {
    approxQuat(normalizeQuat([0, 0, 0, 2]), [0, 0, 0, 1]);
    approxQuat(quatFromArray(undefined), quatIdentity());
    approxQuat(quatFromArray([0, 0, 0, 0]), quatIdentity());
  });

  it('decodes each ball from the flat timeline int16 frame list', () => {
    const angle = Math.PI / 4; // 45 degrees about +Y
    const q = [0, Math.sin(angle / 2), 0, Math.cos(angle / 2)];
    const flat = [
      0, 0, 0, QUAT_SCALE,
      ...q.map((v) => Math.round(v * QUAT_SCALE)),
    ];
    const ball1 = decodeFrameQuat(flat, 1);
    expect(ball1).not.toBeNull();
    // Int16 quantization is 1/32767, so decoded components are accurate to ~4e-5.
    approxQuat(ball1!, q, 1e-4);
    approxQuat(decodeFrameQuat(flat, 0)!, [0, 0, 0, 1], 1e-4);
    expect(decodeFrameQuat(flat, 2)).toBeNull();
    expect(decodeFrameQuat([], 0)).toBeNull();
  });

  it('interpolates smoothly between orientations', () => {
    const ninety = Math.PI / 2;
    const b: [number, number, number, number] = [
      0,
      Math.sin(ninety / 2),
      0,
      Math.cos(ninety / 2),
    ];
    approxQuat(nlerpQuat(quatIdentity(), b, 0), quatIdentity());
    approxQuat(nlerpQuat(quatIdentity(), b, 1), b);
    const mid = nlerpQuat(quatIdentity(), b, 0.5);
    approxQuat(mid, [0, Math.sin(Math.PI / 8), 0, Math.cos(Math.PI / 8)]);
  });

  it('keeps raw quaternion sign for large per-frame spins (>180 degrees)', () => {
    // 200 degrees about +Y: half-angle 100 degrees, so w is negative.
    const half = (100 * Math.PI) / 180;
    const b: [number, number, number, number] = [0, Math.sin(half), 0, Math.cos(half)];
    expect(b[3]).toBeLessThan(0);
    const mid = nlerpQuat(quatIdentity(), b, 0.5);
    // Midpoint should be 100 degrees of rotation, half-angle 50 degrees.
    expect(mid[1]).toBeCloseTo(Math.sin((50 * Math.PI) / 180), 6);
    expect(mid[3]).toBeCloseTo(Math.cos((50 * Math.PI) / 180), 6);
    expect(mid[1]).toBeGreaterThan(0);
  });
});
