import { describe, expect, it } from 'vitest';
import type { BallView, GameView, PlayerView, RoomView, TableView } from '../types';
import {
  aimContextFor,
  aimForTurn,
  cueBallOnTable,
  cueDockFor,
  myTurnGame,
  overlayFor,
  type TurnFlags,
} from './playModel';

const ADA = 'p-ada';
const BOB = 'p-bob';

const READY: TurnFlags = { online: true, inputReady: true };

function table(): TableView {
  return {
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
}

function ball(id: number, x: number, y: number): BallView {
  return { id, label: String(id), pos: { x, y }, orient: [0, 0, 0, 1] };
}

function rack(): BallView[] {
  return [ball(0, -0.6, 0), ball(1, 0.4, 0.3), ball(2, 0.5, -0.1)];
}

function players(): PlayerView[] {
  return [
    { id: ADA, name: 'Ada', ball: 'white', ready: false, connected: true, wins: 0 },
    { id: BOB, name: 'Bob', ball: 'yellow', ready: false, connected: true, wins: 0 },
  ];
}

function makeGame(overrides: Partial<GameView> = {}): GameView {
  return {
    balls: rack(),
    turnPlayerId: ADA,
    discipline: 'tiga-bantalan',
    target: 30,
    scores: { [ADA]: 0, [BOB]: 0 },
    innings: { [ADA]: 0, [BOB]: 0 },
    highRun: { [ADA]: 0, [BOB]: 0 },
    currentRun: 0,
    shotCount: 1,
    openingPending: false,
    inContact: false,
    canRetry: false,
    requiredCushions: 3,
    solo: false,
    ...overrides,
  };
}

function makeRoom(game: GameView | undefined, overrides: Partial<RoomView> = {}): RoomView {
  return {
    code: 'ABCD',
    private: false,
    status: game ? 'playing' : 'waiting',
    players: players(),
    spectators: 0,
    table: table(),
    game,
    discipline: 'tiga-bantalan',
    target: 30,
    practice: false,
    nowMs: 1000,
    ...overrides,
  };
}

describe('turn selectors', () => {
  it('returns the game only on this player’s live turn', () => {
    const mine = makeRoom(makeGame());
    expect(myTurnGame(mine, ADA)?.turnPlayerId).toBe(ADA);
    expect(myTurnGame(mine, BOB)).toBeNull();
    expect(myTurnGame(mine, '')).toBeNull();
    expect(myTurnGame(null, ADA)).toBeNull();
    expect(myTurnGame(makeRoom(makeGame(), { status: 'ended' }), ADA)).toBeNull();
    expect(myTurnGame(makeRoom(makeGame({ winnerId: ADA })), ADA)).toBeNull();
    expect(myTurnGame(makeRoom(undefined), ADA)).toBeNull();
  });

  it('knows whether the cue ball is resting on the table', () => {
    const game = makeGame();
    expect(cueBallOnTable(game, 0)).toBe(true);
    expect(cueBallOnTable(game, 1)).toBe(true);
    // Red is not a cue ball and may be missing from the rack.
    expect(cueBallOnTable(makeGame({ balls: [ball(0, 0, 0), ball(1, 0.4, 0)] }), 2)).toBe(false);
  });
});

describe('aimContextFor', () => {
  it('allows aiming on my turn with my cue ball', () => {
    const room = makeRoom(makeGame());
    const ctx = aimContextFor(room, ADA, READY);
    expect(ctx?.game.turnPlayerId).toBe(ADA);
    expect(ctx?.cueBallId).toBe(0);
    expect(aimContextFor(room, BOB, READY)).toBeNull();
  });

  it('resolves the yellow cue ball for the second seat', () => {
    const room = makeRoom(makeGame({ turnPlayerId: BOB }));
    expect(aimContextFor(room, BOB, READY)?.cueBallId).toBe(1);
  });

  it('requires online input readiness', () => {
    const room = makeRoom(makeGame());
    expect(aimContextFor(room, ADA, { online: false, inputReady: true })).toBeNull();
    expect(aimContextFor(room, ADA, { online: true, inputReady: false })).toBeNull();
  });

  it('blocks aiming when the cue ball is missing from the rack', () => {
    const balls = [ball(1, 0.4, 0.3), ball(2, 0.5, -0.1)];
    const room = makeRoom(makeGame({ balls }));
    expect(aimContextFor(room, ADA, READY)).toBeNull();
    // Bob's yellow ball is still on the table.
    expect(aimContextFor(makeRoom(makeGame({ balls, turnPlayerId: BOB })), BOB, READY)).not.toBeNull();
  });

  it('blocks aim outside a live turn', () => {
    const room = makeRoom(makeGame({ winnerId: BOB }));
    expect(aimContextFor(room, ADA, READY)).toBeNull();
    expect(aimContextFor(null, ADA, READY)).toBeNull();
  });
});

describe('aimForTurn', () => {
  it('snaps to the nearest object ball on a fresh turn', () => {
    const room = makeRoom(makeGame());
    const start = aimForTurn(room, ADA, '', 0);
    expect(start.key).toBe(`ABCD|playing|1|${ADA}|0|0`);
    // White cue at (-0.6, 0), nearest object ball yellow at (0.4, 0.3).
    expect(start.angle).toBeCloseTo(Math.atan2(0.3, 1.0), 9);
  });

  it('lines up on red for the opening shot', () => {
    const room = makeRoom(makeGame({ openingPending: true }));
    const start = aimForTurn(room, ADA, '', 0);
    expect(start.key).toBe(`ABCD|playing|1|${ADA}|0|1`);
    // Red sits at (0.5, -0.1) from the cue at (-0.6, 0).
    expect(start.angle).toBeCloseTo(Math.atan2(-0.1, 1.1), 9);
  });

  it('keeps a stored angle while the key is unchanged', () => {
    const room = makeRoom(makeGame());
    const first = aimForTurn(room, ADA, '', 0);
    const second = aimForTurn(room, ADA, first.key, 1.234);
    expect(second.key).toBe(first.key);
    expect(second.angle).toBe(1.234);
  });

  it('resets the key and keeps the angle when it is not my turn', () => {
    const room = makeRoom(makeGame({ turnPlayerId: BOB }));
    const next = aimForTurn(room, ADA, 'stale', 0.5);
    expect(next.key).toBe('');
    expect(next.angle).toBe(0.5);
  });

  it('resets when the shot count changes', () => {
    const room = makeRoom(makeGame({ shotCount: 2 }));
    const next = aimForTurn(room, ADA, `ABCD|playing|1|${ADA}|0|0`, 0.4);
    expect(next.key).toBe(`ABCD|playing|2|${ADA}|0|0`);
    expect(next.angle).toBeCloseTo(Math.atan2(0.3, 1.0), 9);
  });

  it('resets when the opening flag clears', () => {
    const opening = makeRoom(makeGame({ openingPending: true }));
    const first = aimForTurn(opening, ADA, '', 0);
    const next = aimForTurn(makeRoom(makeGame({ openingPending: false })), ADA, first.key, 0.2);
    expect(next.key).toBe(`ABCD|playing|1|${ADA}|0|0`);
    expect(next.angle).toBeCloseTo(Math.atan2(0.3, 1.0), 9);
  });
});

describe('overlayFor', () => {
  it('shows my aim line on my turn', () => {
    const room = makeRoom(makeGame());
    expect(
      overlayFor({
        state: room,
        myId: ADA,
        flags: READY,
        angle: 0.5,
        pull: 0.55,
      }),
    ).toEqual({ ownTurn: true, angle: 0.5, pull: 0.55, cueBallId: 0 });
  });

  it('uses the yellow cue ball for the yellow seat', () => {
    const room = makeRoom(makeGame({ turnPlayerId: BOB }));
    const result = overlayFor({ state: room, myId: BOB, flags: READY, angle: 1, pull: 0.2 });
    expect(result.ownTurn).toBe(true);
    expect(result.cueBallId).toBe(1);
  });

  it('hides the aim line for the opponent, spectators, and while input is busy', () => {
    const room = makeRoom(makeGame());
    const waiting = overlayFor({ state: room, myId: BOB, flags: READY, angle: 0, pull: 0.3 });
    expect(waiting).toEqual({ ownTurn: false, angle: 0, pull: 0.3, cueBallId: 1 });
    const busy = overlayFor({
      state: room,
      myId: ADA,
      flags: { online: true, inputReady: false },
      angle: 0,
      pull: 0.3,
    });
    expect(busy.ownTurn).toBe(false);
  });
});

describe('cueDockFor', () => {
  const base = {
    online: true,
    seated: true,
    shotPending: false,
    rolling: false,
  };

  it('hides outside an active game', () => {
    expect(cueDockFor(null, ADA, base).visible).toBe(false);
    expect(cueDockFor(makeRoom(undefined), ADA, base).visible).toBe(false);
    expect(cueDockFor(makeRoom(makeGame(), { status: 'ended' }), ADA, base).visible).toBe(false);
    expect(cueDockFor(makeRoom(makeGame({ winnerId: BOB })), ADA, base).visible).toBe(false);
  });

  it('prioritises offline, spectator, and playback states', () => {
    const room = makeRoom(makeGame());
    expect(cueDockFor(room, ADA, { ...base, online: false })).toMatchObject({
      visible: true,
      enabled: false,
      strikeLabel: 'Luring',
    });
    expect(cueDockFor(room, 'watcher', { ...base, seated: false })).toMatchObject({
      visible: true,
      enabled: false,
      hint: 'Anda menonton meja ini.',
    });
    expect(
      cueDockFor(room, ADA, { ...base, rolling: true, shotPending: true }),
    ).toMatchObject({ enabled: false, hint: 'Bola masih menggelinding…', strikeLabel: 'Menggelinding' });
    expect(cueDockFor(room, ADA, { ...base, shotPending: true })).toMatchObject({
      enabled: false,
      strikeLabel: 'Memukul',
    });
  });

  it('names whose turn it is when I am waiting', () => {
    const room = makeRoom(makeGame({ turnPlayerId: BOB }));
    const copy = cueDockFor(room, ADA, base);
    expect(copy.enabled).toBe(false);
    expect(copy.hint).toBe('Bob sedang bermain.');
  });

  it('enables the dock on my turn', () => {
    const room = makeRoom(makeGame());
    expect(cueDockFor(room, ADA, base)).toMatchObject({
      visible: true,
      enabled: true,
      strikeLabel: 'Pukul',
    });
  });

  it('explains the opening shot and contact rules in the hint', () => {
    const opening = makeRoom(makeGame({ openingPending: true }));
    const openingCopy = cueDockFor(opening, ADA, base);
    expect(openingCopy.enabled).toBe(true);
    expect(openingCopy.hint).toMatch(/merah/);

    const contact = makeRoom(makeGame({ inContact: true }));
    expect(cueDockFor(contact, ADA, base).hint).toMatch(/bersentuhan/);
  });

  it('asks the seated player to wait out solo practice playback', () => {
    const practice = makeRoom(makeGame({ solo: true }), { practice: true });
    expect(cueDockFor(practice, ADA, { ...base, rolling: true })).toMatchObject({
      visible: true,
      enabled: false,
    });
  });
});
