import type { DisciplineId, RoomView } from '../types';

export interface DisciplineInfo {
  id: DisciplineId;
  label: string;
  english: string;
  /** One-line rule reminder shown in the lobby. */
  note: string;
  cushions: number;
  /** Recommended match distance in points. */
  defaultTarget: number;
}

export const DISCIPLINES: DisciplineInfo[] = [
  {
    id: 'tiga-bantalan',
    label: 'Tiga Bantalan',
    english: 'Three-cushion',
    note: 'Bola pukul harus menyentuh tiga bantalan sebelum bola objek kedua.',
    cushions: 3,
    defaultTarget: 30,
  },
  {
    id: 'satu-bantalan',
    label: 'Satu Bantalan',
    english: 'One-cushion',
    note: 'Cukup satu bantalan sebelum bola objek kedua.',
    cushions: 1,
    defaultTarget: 40,
  },
  {
    id: 'bebas',
    label: 'Bebas',
    english: 'Free game',
    note: 'Tanpa syarat bantalan — setiap karambol bernilai satu poin.',
    cushions: 0,
    defaultTarget: 50,
  },
];

export const DISCIPLINE_TARGETS = [20, 30, 40, 50];

export function disciplineInfo(id: string | undefined): DisciplineInfo {
  return DISCIPLINES.find((d) => d.id === id) ?? DISCIPLINES[0];
}

export function disciplineLabel(id: string | undefined): string {
  return disciplineInfo(id).label;
}

export function disciplineNote(id: string | undefined): string {
  return disciplineInfo(id).note;
}

export function isSoloRoom(state: RoomView | null): boolean {
  return !!state && (state.practice || !!state.game?.solo);
}

/** Header label: discipline name, plus solo marker when practising. */
export function modeLabel(state: RoomView | null): string {
  const label = disciplineLabel(state?.discipline ?? state?.game?.discipline);
  return isSoloRoom(state) ? `Latihan ${label}` : label;
}

/** Compact solo practice line, empty for match rooms. */
export function soloSummary(state: RoomView | null): string {
  const game = state?.game;
  if (!state || !game || !isSoloRoom(state)) return '';
  const shots = game.shotCount;
  const innings = game.innings[game.turnPlayerId] ?? 0;
  return `Tembakan ${shots} · Inning ${innings} · Run ${game.currentRun}`;
}

/** Cushion requirement wording for the dock and status chips. */
export function cushionRequirement(cushions: number): string {
  if (cushions <= 0) return 'Bebas bantalan';
  return `Butuh ${cushions} bantalan`;
}

export interface ClockTarget {
  deadlineMs: number;
  durationMs: number;
  label: string;
}

/** Which countdown the HUD clock should show for this snapshot. */
export function clockTarget(state: RoomView | null): ClockTarget | null {
  if (!state || state.status !== 'playing' || state.game?.winnerId) return null;
  if (state.turnDeadlineMs && state.turnDurationMs) {
    return {
      deadlineMs: state.turnDeadlineMs,
      durationMs: state.turnDurationMs,
      label: 'Jam pukul',
    };
  }
  return null;
}
