/** Unit quaternion for ball orientation, stored [x, y, z, w]. */
export type Quat = [number, number, number, number];

/** Must match timeline.QuatScale in the Go server. */
export const QUAT_SCALE = 32767;

export function quatIdentity(): Quat {
  return [0, 0, 0, 1];
}

export function normalizeQuat(q: readonly number[]): Quat {
  const x = q[0] ?? 0;
  const y = q[1] ?? 0;
  const z = q[2] ?? 0;
  const w = q[3] ?? 1;
  const len = Math.hypot(x, y, z, w);
  if (!Number.isFinite(len) || len < 1e-9) return quatIdentity();
  return [x / len, y / len, z / len, w / len];
}

/** Reads a resting-state orientation from the protocol, defaulting to identity. */
export function quatFromArray(q: readonly number[] | null | undefined): Quat {
  if (!q || q.length < 4) return quatIdentity();
  return normalizeQuat(q);
}

/**
 * Decodes one ball's quaternion from a timeline frame's flat int16 list.
 * Ball order matches ShotResult.ballIds. Returns null when a frame carries
 * no orientation data (an older server).
 */
export function decodeFrameQuat(
  q: readonly number[] | null | undefined,
  ballIndex: number,
): Quat | null {
  if (!q || ballIndex < 0) return null;
  const base = ballIndex * 4;
  if (q.length < base + 4) return null;
  return normalizeQuat([
    q[base] / QUAT_SCALE,
    q[base + 1] / QUAT_SCALE,
    q[base + 2] / QUAT_SCALE,
    q[base + 3] / QUAT_SCALE,
  ]);
}

/**
 * Normalized linear interpolation between two unit quaternions.
 *
 * Deliberately does NOT flip b to the shortest path: physics keyframes
 * advance the quaternion continuously (no hemisphere canonicalization),
 * so raw-sign interpolation follows fast spins that turn more than 180
 * degrees between two 30 Hz keys. Flipping the sign would make a fast
 * rolling ball appear to reverse direction every other frame.
 */
export function nlerpQuat(a: Quat, b: Quat, t: number): Quat {
  const k = t <= 0 ? 0 : t >= 1 ? 1 : t;
  const x = a[0] + (b[0] - a[0]) * k;
  const y = a[1] + (b[1] - a[1]) * k;
  const z = a[2] + (b[2] - a[2]) * k;
  const w = a[3] + (b[3] - a[3]) * k;
  const len = Math.hypot(x, y, z, w);
  if (len < 1e-6) return normalizeQuat(b);
  return [x / len, y / len, z / len, w / len];
}
