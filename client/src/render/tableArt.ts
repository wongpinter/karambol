import { Container, FillGradient, Graphics } from 'pixi.js';
import type { Point, TableView } from '../types';
import {
  CUSHION_WIDTH_M,
  RAIL_WIDTH_M,
  SIGHT_FROM_NOSE_M,
} from '../game/geometry';
import { createBallMesh, type BallMesh } from './ballMesh';

/** Local art units are millimetres of a real table. */
export const UNITS_PER_METER = 1000;

export function createBallVisual(ballId: number, ballRadiusM: number): BallMesh {
  return createBallMesh(ballId, ballRadiusM * UNITS_PER_METER);
}

/** mm-space centre of a wire point. */
function mm(p: Point): Point {
  return { x: p.x * UNITS_PER_METER, y: p.y * UNITS_PER_METER };
}

/** An inlaid rail sight: a cream diamond with a drop shadow. */
function drawSight(g: Graphics, x: number, y: number, alongX: boolean): void {
  const halfLong = 16;
  const halfShort = 8.5;
  const rx = alongX ? halfLong : halfShort;
  const ry = alongX ? halfShort : halfLong;
  const diamond = (ox: number, oy: number): number[] => [
    x + ox, y + oy - ry,
    x + ox + rx, y + oy,
    x + ox, y + oy + ry,
    x + ox - rx, y + oy,
  ];
  g.poly(diamond(1.8, 2.6)).fill({ color: 0x160a04, alpha: 0.55 });
  g.poly(diamond(0, 0)).fill({ color: 0xf3e2bd });
  g.poly([
    x, y - ry + 2.2,
    x + rx - 2.2, y,
    x, y + 1.2,
    x - rx + 2.2, y,
  ]).fill({ color: 0xffffff, alpha: 0.28 });
}

/** A chalk spot: a faint ring with a pin-prick centre, kept low contrast. */
function drawSpot(g: Graphics, x: number, y: number): void {
  g.circle(x + 1.6, y + 2.2, 13).fill({ color: 0x06182e, alpha: 0.28 });
  g.circle(x, y, 11.5).stroke({ width: 2.6, color: 0xf4ecd8, alpha: 0.3 });
  g.circle(x, y, 4.2).fill({ color: 0xf4ecd8, alpha: 0.38 });
  // A tiny cross tick, like chalk on the cloth.
  g.moveTo(x - 20, y).lineTo(x + 20, y).stroke({ width: 2, color: 0xf4ecd8, alpha: 0.12 });
  g.moveTo(x, y - 20).lineTo(x, y + 20).stroke({ width: 2, color: 0xf4ecd8, alpha: 0.12 });
}

/**
 * Builds the static UMB carom table in local millimetre space: 2844 x 1422
 * mm bed, 12.5 cm mahogany rails, 4.8 cm cloth-covered cushions, no pockets,
 * cream sight diamonds (7 per long rail, 3 per short rail) and the five
 * chalk spots from the server geometry.
 */
export function createTableArt(table: TableView): Container {
  const root = new Container();
  root.label = 'table-art';

  const L = table.length * UNITS_PER_METER;
  const W = table.width * UNITS_PER_METER;
  const rail = RAIL_WIDTH_M * UNITS_PER_METER;
  const cushion = CUSHION_WIDTH_M * UNITS_PER_METER;
  const outerW = L + 2 * rail;
  const outerH = W + 2 * rail;
  const hl = L / 2;
  const hw = W / 2;

  const g = new Graphics();
  root.addChild(g);

  // ------------------------------------------------------------------
  // Drop shadow and cabinet.
  // ------------------------------------------------------------------
  for (const [dx, dy, radius, alpha] of [
    [10, 76, 116, 0.14],
    [12, 52, 104, 0.2],
    [14, 32, 92, 0.28],
  ] as const) {
    g.roundRect(-outerW / 2 + dx, -outerH / 2 + dy, outerW, outerH, radius).fill({
      color: 0x000000,
      alpha,
    });
  }

  const cabinet = new FillGradient({
    type: 'linear',
    start: { x: 0, y: 0 },
    end: { x: 0, y: 1 },
    colorStops: [
      { offset: 0, color: '#2a160b' },
      { offset: 0.5, color: '#3a1f10' },
      { offset: 1, color: '#190c05' },
    ],
    textureSpace: 'local',
  });
  g.roundRect(-outerW / 2, -outerH / 2, outerW, outerH, 82).fill(cabinet);
  g.roundRect(-outerW / 2, -outerH / 2, outerW, outerH, 82).stroke({
    width: 6,
    color: 0x120804,
    alpha: 0.85,
  });

  // ------------------------------------------------------------------
  // Rail cap: a wide mahogany frame with a soft moulded bevel and grain.
  // ------------------------------------------------------------------
  const capInset = 10;
  const capW = outerW - 2 * capInset;
  const capH = outerH - 2 * capInset;
  const mahogany = new FillGradient({
    type: 'linear',
    start: { x: 0.02, y: 0 },
    end: { x: 0.98, y: 1 },
    colorStops: [
      { offset: 0, color: '#8a4f2c' },
      { offset: 0.28, color: '#5f341b' },
      { offset: 0.62, color: '#6d4a2c' },
      { offset: 1, color: '#3a1d0e' },
    ],
    textureSpace: 'local',
  });
  g.roundRect(-capW / 2, -capH / 2, capW, capH, 70).fill(mahogany);
  g.roundRect(-capW / 2, -capH / 2, capW, capH, 70).stroke({
    width: 4,
    color: 0xf4cfa4,
    alpha: 0.22,
  });
  g.roundRect(-capW / 2 + 11, -capH / 2 + 11, capW - 22, capH - 22, 60).stroke({
    width: 3,
    color: 0x1e0e06,
    alpha: 0.42,
  });

  // Subtle mahogany grain running around the frame.
  for (let i = 0; i < 5; i++) {
    const d = 14 + i * 13;
    const alpha = 0.045 + (i % 2) * 0.025;
    g.moveTo(-hl - rail + 12, -hw - rail + 12 + d)
      .lineTo(hl + rail - 12, -hw - rail + 12 + d + 3)
      .stroke({ width: 2, color: 0x1e0e06, alpha });
    g.moveTo(-hl - rail + 12, hw + rail - 12 - d)
      .lineTo(hl + rail - 12, hw + rail - 12 - d - 3)
      .stroke({ width: 2, color: 0x1e0e06, alpha });
    g.moveTo(-hl - rail + 12 + d, -hw - rail + 12)
      .lineTo(-hl - rail + 12 + d + 3, hw + rail - 12)
      .stroke({ width: 2, color: 0x1e0e06, alpha });
    g.moveTo(hl + rail - 12 - d, -hw - rail + 12)
      .lineTo(hl + rail - 12 - d - 3, hw + rail - 12)
      .stroke({ width: 2, color: 0x1e0e06, alpha });
  }

  // ------------------------------------------------------------------
  // Cushions: one continuous cloth-covered ring around the bed.
  // ------------------------------------------------------------------
  const cushionFill = new FillGradient({
    type: 'linear',
    start: { x: 0, y: 0 },
    end: { x: 0, y: 1 },
    colorStops: [
      { offset: 0, color: '#245c98' },
      { offset: 0.45, color: '#1a4a7c' },
      { offset: 1, color: '#123759' },
    ],
    textureSpace: 'local',
  });
  g.roundRect(-hl - cushion, -hw - cushion, L + 2 * cushion, W + 2 * cushion, 14).fill(
    cushionFill,
  );
  // Seam where the cushion meets the wooden rail.
  g.roundRect(-hl - cushion, -hw - cushion, L + 2 * cushion, W + 2 * cushion, 14).stroke({
    width: 3,
    color: 0x0a2338,
    alpha: 0.75,
  });

  // ------------------------------------------------------------------
  // Playing surface (blue tournament baize), with sheen, weave and edge.
  // ------------------------------------------------------------------
  const baize = new FillGradient({
    type: 'radial',
    center: { x: 0.42, y: 0.38 },
    innerRadius: 0.02,
    outerCenter: { x: 0.5, y: 0.5 },
    outerRadius: 0.85,
    colorStops: [
      { offset: 0, color: '#2f6fb5' },
      { offset: 0.5, color: '#20558f' },
      { offset: 1, color: '#153867' },
    ],
    textureSpace: 'local',
  });
  g.roundRect(-hl, -hw, L, W, 4).fill(baize);
  // Worsted weave lines.
  for (let y = -hw + 30; y < hw - 22; y += 38) {
    g.moveTo(-hl + 8, y)
      .lineTo(hl - 8, y)
      .stroke({ width: 1.4, color: 0xffffff, alpha: 0.024 });
  }
  // Cushion shadow falling onto the bed, plus a fine bright nose line.
  g.roundRect(-hl, -hw, L, W, 4).stroke({ width: 34, color: 0x041426, alpha: 0.36 });
  g.roundRect(-hl + 20, -hw + 20, L - 40, W - 40, 4).stroke({
    width: 3,
    color: 0x9fd2ff,
    alpha: 0.06,
  });

  // ------------------------------------------------------------------
  // UMB markings: starting line through the bottom spot, five spots.
  // ------------------------------------------------------------------
  const bottom = mm(table.spots.bottom);
  g.moveTo(bottom.x, -hw + 12)
    .lineTo(bottom.x, hw - 12)
    .stroke({ width: 4, color: 0xf4ecd8, alpha: 0.11 });

  const spots = [
    table.spots.top,
    table.spots.bottom,
    table.spots.centre,
    table.spots.starts[0],
    table.spots.starts[1],
  ];
  for (const spot of spots) {
    const p = mm(spot);
    drawSpot(g, p.x, p.y);
  }

  // ------------------------------------------------------------------
  // Rail sights: 7 diamonds per long rail at L/8 spacing, 3 per short
  // rail at W/4..3W/4, each inlaid 72 mm from the cushion nose.
  // ------------------------------------------------------------------
  const sightFromNose = SIGHT_FROM_NOSE_M * UNITS_PER_METER;
  const sightX = hl + sightFromNose;
  const sightY = hw + sightFromNose;
  for (const sy of [-1, 1]) {
    for (const k of [-3, -2, -1, 0, 1, 2, 3]) {
      drawSight(g, (k * L) / 8, sy * sightY, true);
    }
  }
  for (const sx of [-1, 1]) {
    for (const k of [-1, 0, 1]) {
      drawSight(g, sx * sightX, (k * W) / 4, false);
    }
  }

  return root;
}

export function addPreviewBalls(parent: Container, table: TableView): BallMesh[] {
  const balls: BallMesh[] = [];
  for (const b of table.preview) {
    const ball = createBallVisual(b.id, table.ballRadius);
    ball.node.position.set(b.pos.x * UNITS_PER_METER, b.pos.y * UNITS_PER_METER);
    ball.setOrientation(b.orient);
    parent.addChild(ball.node);
    balls.push(ball);
  }
  return balls;
}
