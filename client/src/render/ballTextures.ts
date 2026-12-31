import { Texture } from 'pixi.js';

/**
 * Cube-face atlases for the rotating carom ball shader.
 *
 * Each ball (0 white cue, 1 yellow cue, 2 red object) gets six 128x128
 * gnomonic faces laid out in a 3x2 atlas. Carom balls are plain polished
 * phenolic, so the surface is a solid colour with a tiny deterministic
 * speckle and two pale pole dots: enough texture to read rolling spin
 * without turning the balls into pool balls.
 *
 * Local +Z is the "top" of every ball: at identity orientation the +Z face
 * points at the camera.
 */
const FACE = 128;
const ATLAS_COLS = 3;
const ATLAS_ROWS = 2;
const ATLAS_W = FACE * ATLAS_COLS;
const ATLAS_H = FACE * ATLAS_ROWS;

type Rgb = [number, number, number];
type Face = { n: Rgb; t1: Rgb; t2: Rgb };

/** Must match the face table in ballMesh.ts's fragment shader. */
const FACES: Face[] = [
  { n: [0, 0, 1], t1: [1, 0, 0], t2: [0, 1, 0] }, // +Z
  { n: [0, 0, -1], t1: [1, 0, 0], t2: [0, -1, 0] }, // -Z
  { n: [1, 0, 0], t1: [0, 0, -1], t2: [0, 1, 0] }, // +X
  { n: [-1, 0, 0], t1: [0, 0, 1], t2: [0, 1, 0] }, // -X
  { n: [0, 1, 0], t1: [1, 0, 0], t2: [0, 0, -1] }, // +Y
  { n: [0, -1, 0], t1: [1, 0, 0], t2: [0, 0, 1] }, // -Y
];

/** UMB carom set: white cue ball, yellow cue ball, red object ball. */
const PALETTE: Record<number, Rgb> = {
  0: [242, 235, 220], // ivory white
  1: [236, 193, 58], // traditional carom yellow
  2: [204, 58, 44], // carom red
};

const POLE_DOT: Rgb = [250, 244, 228];
const cache = new Map<number, Texture>();

function baseColor(id: number): Rgb {
  return PALETTE[id] ?? PALETTE[0];
}

/** Stable pseudo-random value in [-1, 1] from a quantised direction. */
function speckle(dx: number, dy: number, dz: number, seed: number): number {
  const x = Math.round(dx * 46);
  const y = Math.round(dy * 46);
  const z = Math.round(dz * 46);
  const h = Math.sin(x * 12.9898 + y * 78.233 + z * 37.719 + seed * 4.141) * 43758.5453;
  return (h - Math.floor(h)) * 2 - 1;
}

function smoothstep(edge0: number, edge1: number, x: number): number {
  const t = Math.min(1, Math.max(0, (x - edge0) / (edge1 - edge0)));
  return t * t * (3 - 2 * t);
}

function buildBallAtlas(id: number): HTMLCanvasElement {
  const canvas = document.createElement('canvas');
  canvas.width = ATLAS_W;
  canvas.height = ATLAS_H;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('2D canvas unavailable for ball surface atlas');

  const image = ctx.createImageData(ATLAS_W, ATLAS_H);
  const out = image.data;
  const base = baseColor(id);
  const seed = id + 1;
  // Pale pole dots on the ±Z axis, like the small marks on carom sets.
  const poleSolid = Math.cos(0.085);
  const poleEdge = Math.cos(0.11);

  for (let f = 0; f < FACES.length; f++) {
    const face = FACES[f];
    const col = f % ATLAS_COLS;
    const row = Math.floor(f / ATLAS_COLS);
    for (let y = 0; y < FACE; y++) {
      const b = ((y + 0.5) / FACE) * 2 - 1;
      for (let x = 0; x < FACE; x++) {
        const a = ((x + 0.5) / FACE) * 2 - 1;
        let dx = face.n[0] + a * face.t1[0] + b * face.t2[0];
        let dy = face.n[1] + a * face.t1[1] + b * face.t2[1];
        let dz = face.n[2] + a * face.t1[2] + b * face.t2[2];
        const inv = 1 / Math.hypot(dx, dy, dz);
        dx *= inv;
        dy *= inv;
        dz *= inv;

        // Subtle phenolic speckle so rolling spin is visible.
        const grain = speckle(dx, dy, dz, seed) * 5;
        let r = base[0] + grain;
        let g = base[1] + grain;
        let bl = base[2] + grain;

        const pole = smoothstep(poleSolid, poleEdge, Math.abs(dz));
        if (pole > 0) {
          const strength = id === 2 ? 0.55 : 0.65;
          const t = pole * strength;
          r = r * (1 - t) + POLE_DOT[0] * t;
          g = g * (1 - t) + POLE_DOT[1] * t;
          bl = bl * (1 - t) + POLE_DOT[2] * t;
        }

        const di = ((row * FACE + y) * ATLAS_W + col * FACE + x) * 4;
        out[di] = r < 0 ? 0 : r > 255 ? 255 : r;
        out[di + 1] = g < 0 ? 0 : g > 255 ? 255 : g;
        out[di + 2] = bl < 0 ? 0 : bl > 255 ? 255 : bl;
        out[di + 3] = 255;
      }
    }
  }
  ctx.putImageData(image, 0, 0);
  return canvas;
}

export function ballSurfaceTexture(id: number): Texture {
  const existing = cache.get(id);
  if (existing) return existing;
  const texture = Texture.from(buildBallAtlas(id));
  cache.set(id, texture);
  return texture;
}

// ------------------------------------------------------------------ HUD ball icons

const iconCache = new Map<number, string>();

function cssColor(id: number): string {
  const [r, g, b] = baseColor(id);
  return `rgb(${r}, ${g}, ${b})`;
}

/** A small 2D ball icon (data URL) for DOM chrome such as player badges. */
export function ballIconDataUrl(id: number): string {
  const existing = iconCache.get(id);
  if (existing) return existing;

  const size = 96;
  const canvas = document.createElement('canvas');
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext('2d');
  if (!ctx) return '';

  const c = size / 2;
  const r = size * 0.46;
  ctx.save();
  ctx.beginPath();
  ctx.arc(c, c, r, 0, Math.PI * 2);
  ctx.clip();
  ctx.fillStyle = cssColor(id);
  ctx.fillRect(0, 0, size, size);

  // Soft spherical shading: light from top-left, shadow around the rim.
  const shade = ctx.createRadialGradient(c - r * 0.35, c - r * 0.4, r * 0.1, c, c, r * 1.05);
  shade.addColorStop(0, 'rgba(255,255,255,0.38)');
  shade.addColorStop(0.45, 'rgba(255,255,255,0)');
  shade.addColorStop(0.82, 'rgba(0,0,0,0.12)');
  shade.addColorStop(1, 'rgba(0,0,0,0.42)');
  ctx.fillStyle = shade;
  ctx.fillRect(0, 0, size, size);
  ctx.restore();

  ctx.strokeStyle = 'rgba(0,0,0,0.35)';
  ctx.lineWidth = 1.5;
  ctx.beginPath();
  ctx.arc(c, c, r - 0.5, 0, Math.PI * 2);
  ctx.stroke();

  const url = canvas.toDataURL('image/png');
  iconCache.set(id, url);
  return url;
}
