import type { GameView, RoomView } from '../types';
import { cueBallIdFor, defaultAimAngle } from '../game/aim';
import type { OverlayState } from '../render/TableRenderer';

/** Connection and input readiness shared by aim and dock rules. */
export interface TurnFlags {
  /** Socket is open, the seat is identified, and a room is joined. */
  online: boolean;
  /** No playback or pending shot is in flight. */
  inputReady: boolean;
}

export interface AimContext {
  state: RoomView;
  game: GameView;
  /** Ball ID this player strikes: 0 white or 1 yellow. */
  cueBallId: number;
}

/** The live game when it is this player's turn to act, otherwise null. */
export function myTurnGame(state: RoomView | null, myId: string): GameView | null {
  if (!state || !myId) return null;
  const game = state.game;
  if (!game || state.status !== 'playing' || game.winnerId) return null;
  if (game.turnPlayerId !== myId) return null;
  return game;
}

/** True when the cue ball is still resting on the table. */
export function cueBallOnTable(game: GameView, cueBallId: number): boolean {
  return game.balls.some((b) => b.id === cueBallId);
}

/** Aiming is legal when the player is up and their cue ball is live. */
export function aimContextFor(
  state: RoomView | null,
  myId: string,
  flags: TurnFlags,
): AimContext | null {
  if (!flags.online || !flags.inputReady) return null;
  const game = myTurnGame(state, myId);
  if (!state || !game) return null;
  const cueBallId = cueBallIdFor(state.players, myId);
  if (!cueBallOnTable(game, cueBallId)) return null;
  return { state, game, cueBallId };
}

/**
 * Keeps a stored aim angle valid for the current turn. A new turn, shot, or
 * cue ball snaps the cue back to the red ball on the opening shot, and to the
 * nearest object ball afterwards.
 */
export function aimForTurn(
  state: RoomView,
  myId: string,
  previousKey: string,
  previousAngle: number,
): { key: string; angle: number } {
  const game = myTurnGame(state, myId);
  if (!game) return { key: '', angle: previousAngle };
  const cueBallId = cueBallIdFor(state.players, myId);
  const key = [
    state.code,
    state.status,
    game.shotCount,
    game.turnPlayerId,
    cueBallId,
    game.openingPending ? 1 : 0,
  ].join('|');
  if (key === previousKey) return { key, angle: previousAngle };
  return { key, angle: defaultAimAngle(game.balls, cueBallId, game.openingPending) };
}

export interface OverlayInput {
  state: RoomView;
  myId: string;
  flags: TurnFlags;
  angle: number;
  /** Drag pull fraction, 0 (rest) to 1 (full pull). */
  pull: number;
}

/** Computes everything the Pixi overlay draws from the room snapshot. */
export function overlayFor(input: OverlayInput): OverlayState {
  const { state, myId, flags, angle, pull } = input;
  const ctx = aimContextFor(state, myId, flags);
  const cueBallId = cueBallIdFor(state.players, myId);
  return {
    ownTurn: ctx !== null,
    angle,
    pull,
    cueBallId,
  };
}

export interface CueDockDecisions {
  online: boolean;
  seated: boolean;
  /** Shot awaiting the server. */
  shotPending: boolean;
  /** A playback is running or queued, so the table is not yet still. */
  rolling: boolean;
}

export interface CueDockCopy {
  visible: boolean;
  enabled: boolean;
  hint: string;
  strikeLabel: string;
}

/** Pure rules for the cue dock: visible during play, enabled only for the shooter. */
export function cueDockFor(
  state: RoomView | null,
  myId: string,
  flags: CueDockDecisions,
): CueDockCopy {
  const game = state?.game;
  if (!state || state.status !== 'playing' || !game || game.winnerId) {
    return { visible: false, enabled: false, hint: '', strikeLabel: 'Pukul' };
  }
  const myTurn = flags.online && flags.seated && myTurnGame(state, myId) !== null;

  if (!flags.online) {
    return {
      visible: true,
      enabled: false,
      hint: 'Sambungkan kembali untuk mengambil pukulan.',
      strikeLabel: 'Luring',
    };
  }
  if (!flags.seated) {
    return {
      visible: true,
      enabled: false,
      hint: 'Anda menonton meja ini.',
      strikeLabel: 'Pukul',
    };
  }
  if (flags.rolling) {
    return {
      visible: true,
      enabled: false,
      hint: 'Bola masih menggelinding…',
      strikeLabel: 'Menggelinding',
    };
  }
  if (flags.shotPending) {
    return {
      visible: true,
      enabled: false,
      hint: 'Pukulan terkirim — menunggu meja.',
      strikeLabel: 'Memukul',
    };
  }
  if (!myTurn) {
    const turnPlayer = state.players.find((p) => p.id === game.turnPlayerId);
    return {
      visible: true,
      enabled: false,
      hint: turnPlayer ? `${turnPlayer.name} sedang bermain.` : 'Menunggu giliran berikutnya.',
      strikeLabel: 'Pukul',
    };
  }
  if (game.openingPending) {
    return {
      visible: true,
      enabled: true,
      hint: 'Pukulan pembuka — bola merah harus kena lebih dulu. Tarik ke belakang, lepas untuk memukul.',
      strikeLabel: 'Pukul',
    };
  }
  if (game.inContact) {
    return {
      visible: true,
      enabled: true,
      hint: 'Bola pukul bersentuhan — mainkan menjauh dari bola objek. Tarik dan lepas untuk memukul.',
      strikeLabel: 'Pukul',
    };
  }
  return {
    visible: true,
    enabled: true,
    hint: 'Tekan dan tarik ke belakang pada meja, lepas untuk memukul · gulir mengatur kekuatan · Spasi',
    strikeLabel: 'Pukul',
  };
}
