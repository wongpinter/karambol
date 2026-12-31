import { describe, expect, it } from 'vitest';
import type { GameView, RoomView, TableView } from '../types';
import {
  DISCIPLINES,
  DISCIPLINE_TARGETS,
  clockTarget,
  cushionRequirement,
  disciplineInfo,
  disciplineLabel,
  disciplineNote,
  isSoloRoom,
  modeLabel,
  soloSummary,
} from './modes';

const TABLE: TableView = {
  length: 2.844,
  width: 1.422,
  ballRadius: 0.03075,
  spots: {
    top: { x: 0, y: 0.001 },
    bottom: { x: 0, y: -0.001 },
    centre: { x: 0, y: 0 },
    starts: [
      { x: -0.1825, y: 0 },
      { x: 0.1825, y: 0 },
    ],
  },
  preview: [],
};

function game(overrides: Partial<GameView> = {}): GameView {
  return {
    balls: [],
    turnPlayerId: 'p-ada',
    discipline: 'tiga-bantalan',
    target: 30,
    scores: {},
    innings: {},
    highRun: {},
    currentRun: 0,
    shotCount: 0,
    openingPending: true,
    inContact: false,
    canRetry: false,
    requiredCushions: 3,
    solo: false,
    ...overrides,
  };
}

function room(overrides: Partial<RoomView> = {}): RoomView {
  return {
    code: 'ABCD',
    private: true,
    status: 'playing',
    players: [],
    spectators: 0,
    table: TABLE,
    game: game(),
    discipline: 'tiga-bantalan',
    target: 30,
    practice: false,
    nowMs: 1000,
    ...overrides,
  };
}

describe('disciplines', () => {
  it('offers the three carom games with their cushion requirements', () => {
    expect(DISCIPLINES.map((d) => d.id)).toEqual(['tiga-bantalan', 'satu-bantalan', 'bebas']);
    expect(disciplineInfo('tiga-bantalan').cushions).toBe(3);
    expect(disciplineInfo('satu-bantalan').cushions).toBe(1);
    expect(disciplineInfo('bebas').cushions).toBe(0);
    expect(DISCIPLINE_TARGETS).toEqual([20, 30, 40, 50]);
  });

  it('falls back to three-cushion for unknown ids', () => {
    expect(disciplineInfo('nope').id).toBe('tiga-bantalan');
    expect(disciplineInfo(undefined).id).toBe('tiga-bantalan');
    expect(disciplineLabel('bebas')).toBe('Bebas');
    expect(disciplineNote('satu-bantalan')).toMatch(/satu bantalan/i);
  });
});

describe('room modes', () => {
  it('detects solo practice rooms', () => {
    expect(isSoloRoom(null)).toBe(false);
    expect(isSoloRoom(room())).toBe(false);
    expect(isSoloRoom(room({ practice: true }))).toBe(true);
    expect(isSoloRoom(room({ game: game({ solo: true }) }))).toBe(true);
  });

  it('labels the header with discipline and practice marker', () => {
    expect(modeLabel(room())).toBe('Tiga Bantalan');
    expect(modeLabel(room({ discipline: 'bebas' }))).toBe('Bebas');
    expect(modeLabel(room({ discipline: 'satu-bantalan', practice: true }))).toBe(
      'Latihan Satu Bantalan',
    );
    expect(modeLabel(null)).toBe('Tiga Bantalan');
  });

  it('summarises solo practice and stays empty for matches', () => {
    const practice = room({
      practice: true,
      game: game({ solo: true, shotCount: 7, innings: { 'p-ada': 4 }, currentRun: 2 }),
    });
    expect(soloSummary(practice)).toBe('Tembakan 7 · Inning 4 · Run 2');
    expect(soloSummary(room())).toBe('');
    expect(soloSummary(null)).toBe('');
  });

  it('words the cushion requirement', () => {
    expect(cushionRequirement(0)).toBe('Bebas bantalan');
    expect(cushionRequirement(1)).toBe('Butuh 1 bantalan');
    expect(cushionRequirement(3)).toBe('Butuh 3 bantalan');
  });
});

describe('clockTarget', () => {
  it('uses the turn clock while playing', () => {
    const state = room({ turnDeadlineMs: 145_000, turnDurationMs: 40_000 });
    expect(clockTarget(state)).toEqual({
      deadlineMs: 145_000,
      durationMs: 40_000,
      label: 'Jam pukul',
    });
  });

  it('hides the clock when not playing or after a winner', () => {
    expect(clockTarget(room({ practice: true }))).toBeNull();
    expect(clockTarget(room({ status: 'ended' }))).toBeNull();
    expect(clockTarget(room({ game: game({ winnerId: 'p-ada' }) }))).toBeNull();
    expect(clockTarget(room({ turnDurationMs: 40_000 }))).toBeNull();
    expect(clockTarget(null)).toBeNull();
  });
});
