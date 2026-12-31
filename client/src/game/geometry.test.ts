import { describe, expect, it } from 'vitest';
import type { BallView, TableView } from '../types';
import {
  TableTransform,
  normalizeAngle,
  predictAim,
} from './geometry';

const L = 2.844;
const W = 1.422;

const table: TableView = {
  length: L,
  width: W,
  ballRadius: 0.03075,
  spots: {
    top: { x: 0, y: W / 2 - 0.71 },
    bottom: { x: 0, y: -W / 2 + 0.71 },
    centre: { x: 0, y: 0 },
    starts: [
      { x: -0.1825, y: 0 },
      { x: 0.1825, y: 0 },
    ],
  },
  preview: [],
};

function ball(id: number, x: number, y: number): BallView {
  return { id, label: String(id), pos: { x, y }, orient: [0, 0, 0, 1] };
}

describe('TableTransform', () => {
  it('round-trips points in landscape orientation', () => {
    const t = new TableTransform();
    t.update(1440, 900, { top: 120, right: 40, bottom: 150, left: 40 }, table, false);
    const world = { x: 0.42, y: -0.31 };
    const screen = t.worldToScreen(world);
    const back = t.screenToWorld(screen.x, screen.y);
    expect(back.x).toBeCloseTo(world.x, 9);
    expect(back.y).toBeCloseTo(world.y, 9);
  });

  it('round-trips points in portrait orientation', () => {
    const t = new TableTransform();
    t.update(390, 844, { top: 180, right: 12, bottom: 210, left: 12 }, table, true);
    for (const world of [
      { x: 0, y: 0 },
      { x: -0.8, y: 0.4 },
      { x: 0.8, y: -0.4 },
    ]) {
      const screen = t.worldToScreen(world);
      const back = t.screenToWorld(screen.x, screen.y);
      expect(back.x).toBeCloseTo(world.x, 9);
      expect(back.y).toBeCloseTo(world.y, 9);
    }
  });

  it('keeps the whole frame inside the free viewport area', () => {
    const insets = { top: 120, right: 40, bottom: 150, left: 40 };
    const t = new TableTransform();
    t.update(1440, 900, insets, table, false);
    const halfWidth = (L / 2 + 0.125) * t.scale;
    const halfHeight = (W / 2 + 0.125) * t.scale;
    expect(t.cx - halfWidth).toBeGreaterThanOrEqual(insets.left - 0.001);
    expect(t.cx + halfWidth).toBeLessThanOrEqual(1440 - insets.right + 0.001);
    expect(t.cy - halfHeight).toBeGreaterThanOrEqual(insets.top - 0.001);
    expect(t.cy + halfHeight).toBeLessThanOrEqual(900 - insets.bottom + 0.001);
  });

  it('rotates the long axis on portrait screens', () => {
    const t = new TableTransform();
    t.update(390, 844, { top: 180, right: 12, bottom: 210, left: 12 }, table, true);
    expect(t.portrait).toBe(true);
    const left = t.worldToScreen({ x: -1, y: 0 });
    const right = t.worldToScreen({ x: 1, y: 0 });
    // Long axis maps onto the screen's vertical axis.
    expect(Math.abs(right.y - left.y)).toBeGreaterThan(Math.abs(right.x - left.x));
  });
});

describe('predictAim', () => {
  it('stops on the cushion when nothing is in the way', () => {
    const preview = predictAim(
      table,
      [ball(0, -L / 2 + 0.1, 0)],
      { x: -L / 2 + 0.1, y: 0 },
      0,
      0,
    );
    expect(preview.hitBallId).toBeNull();
    expect(preview.ghost.x).toBeCloseTo(L / 2 - table.ballRadius, 9);
    expect(preview.targetDirection).toBeNull();
    expect(preview.cushions).toBeGreaterThan(0);
  });

  it('reports the first object ball contact and its target direction', () => {
    const balls = [ball(0, -0.6, 0), ball(2, 0, 0)];
    const preview = predictAim(table, balls, { x: -0.6, y: 0 }, 0, 0);
    expect(preview.hitBallId).toBe(2);
    expect(preview.ghost.x).toBeCloseTo(-2 * table.ballRadius, 9);
    expect(preview.targetDirection).toEqual({ x: 1, y: 0 });
    expect(preview.cueDirection).toBeNull();
    expect(preview.cushions).toBe(0);
  });

  it('produces a tangent cue direction on a cut shot', () => {
    const balls = [ball(0, -0.6, 0), ball(2, 0, 0.04)];
    const preview = predictAim(table, balls, { x: -0.6, y: 0 }, 0, 0);
    expect(preview.hitBallId).toBe(2);
    expect(preview.targetDirection).not.toBeNull();
    expect(preview.cueDirection).not.toBeNull();
    const dot =
      preview.targetDirection!.x * preview.cueDirection!.x +
      preview.targetDirection!.y * preview.cueDirection!.y;
    expect(Math.abs(dot)).toBeLessThan(1e-6);
  });

  it('counts cushion bounces before the first ball for a bank shot', () => {
    // Aim almost straight at the side cushion; the cue travels up, bounces off
    // the top cushion and only then reaches the red ball.
    const balls = [ball(0, 0, -0.3), ball(2, 0.25, 0.4)];
    const preview = predictAim(table, balls, { x: 0, y: -0.3 }, 0, Math.PI / 2);
    expect(preview.bounces.length).toBeGreaterThanOrEqual(1);
    expect(preview.cushions).toBe(preview.bounces.length);
  });

  it('ignores the cue ball itself as an obstacle', () => {
    const balls = [ball(0, -0.6, 0), ball(1, 0.6, 0)];
    const preview = predictAim(table, balls, { x: -0.6, y: 0 }, 0, 0);
    expect(preview.hitBallId).toBe(1);
  });
});

describe('normalizeAngle', () => {
  it('folds angles into (-pi, pi]', () => {
    expect(normalizeAngle(0)).toBe(0);
    expect(normalizeAngle(Math.PI * 3)).toBeCloseTo(Math.PI, 9);
    expect(normalizeAngle(-Math.PI * 2.5)).toBeCloseTo(-Math.PI / 2, 9);
  });
});
