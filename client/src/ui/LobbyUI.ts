import type { DisciplineId, RoomSummary } from '../types';
import {
  DISCIPLINES,
  DISCIPLINE_TARGETS,
  disciplineInfo,
  disciplineLabel,
  type DisciplineInfo,
} from '../game/modes';
import { byId, el, setText } from './dom';

export interface LobbyActions {
  onQuick: (discipline: DisciplineId, target: number) => void;
  onCreate: (privateRoom: boolean, discipline: DisciplineId, target: number) => void;
  onSolo: (discipline: DisciplineId) => void;
  onJoin: (code: string) => void;
  onName: (name: string) => void;
}

/** Owns the lobby DOM only; networking decisions belong to the controller. */
export class LobbyUI {
  private readonly section = byId<HTMLElement>('lobby-view');
  private readonly nameInput = byId<HTMLInputElement>('name-input');
  private readonly joinForm = byId<HTMLFormElement>('join-form');
  private readonly joinCode = byId<HTMLInputElement>('join-code');
  private readonly openList = byId<HTMLUListElement>('open-tables');
  private readonly openCount = byId<HTMLSpanElement>('lobby-count');
  private readonly openEmpty = byId<HTMLParagraphElement>('lobby-empty');
  private readonly quickBtn = byId<HTMLButtonElement>('btn-quick');
  private readonly quickSub = byId<HTMLSpanElement>('quick-sub');
  private readonly openBtn = byId<HTMLButtonElement>('btn-create-open');
  private readonly privateBtn = byId<HTMLButtonElement>('btn-create-private');
  private readonly soloBtn = byId<HTMLButtonElement>('btn-solo-practice');
  private readonly soloLabel = byId<HTMLSpanElement>('solo-discipline-label');
  private readonly disciplineGroup = byId<HTMLDivElement>('discipline-group');
  private readonly targetGroup = byId<HTMLDivElement>('target-group');
  private readonly disciplineButtons: HTMLButtonElement[];
  private readonly targetButtons: HTMLButtonElement[];
  private readonly actions: LobbyActions;
  private ready = false;
  private discipline: DisciplineId = 'tiga-bantalan';
  private target = 30;

  constructor(actions: LobbyActions) {
    this.actions = actions;
    this.nameInput.addEventListener('input', () => {
      const name = this.nameInput.value.slice(0, 20);
      this.actions.onName(name);
    });
    this.nameInput.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        this.quick();
      }
    });
    this.quickBtn.addEventListener('click', () => this.quick());
    this.openBtn.addEventListener('click', () =>
      this.actions.onCreate(false, this.discipline, this.target),
    );
    this.privateBtn.addEventListener('click', () =>
      this.actions.onCreate(true, this.discipline, this.target),
    );
    this.soloBtn.addEventListener('click', () => this.actions.onSolo(this.discipline));

    this.disciplineButtons = Array.from(
      this.disciplineGroup.querySelectorAll<HTMLButtonElement>('button[data-discipline]'),
    );
    this.targetButtons = Array.from(
      this.targetGroup.querySelectorAll<HTMLButtonElement>('button[data-target]'),
    );
    for (const button of this.disciplineButtons) {
      button.addEventListener('click', () => {
        const id = button.dataset.discipline as DisciplineId | undefined;
        if (!id) return;
        this.selectDiscipline(id);
      });
    }
    for (const button of this.targetButtons) {
      button.addEventListener('click', () => {
        const value = Number(button.dataset.target);
        if (!Number.isFinite(value) || value <= 0) return;
        this.selectTarget(value);
      });
    }

    this.joinCode.addEventListener('input', () => {
      const clean = this.joinCode.value.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 4);
      if (clean !== this.joinCode.value) this.joinCode.value = clean;
    });
    this.joinForm.addEventListener('submit', (e) => {
      e.preventDefault();
      this.actions.onJoin(this.joinCode.value.trim().toUpperCase());
    });

    this.selectDiscipline(this.discipline, true);
    this.selectTarget(this.target);
  }

  get isVisible(): boolean {
    return !this.section.hidden;
  }

  show(): void {
    this.section.hidden = false;
  }

  hide(): void {
    this.section.hidden = true;
  }

  setIdentityName(name: string): void {
    if (document.activeElement === this.nameInput) return;
    this.nameInput.value = name;
  }

  getName(): string {
    return this.nameInput.value.trim();
  }

  setReady(ready: boolean): void {
    this.ready = ready;
    this.quickBtn.disabled = !ready;
    this.openBtn.disabled = !ready;
    this.privateBtn.disabled = !ready;
    this.soloBtn.disabled = !ready;
    for (const button of this.openList.querySelectorAll<HTMLButtonElement>('button')) {
      button.disabled = !ready;
    }
  }

  setLobby(rooms: RoomSummary[]): void {
    this.openList.replaceChildren();
    const visible = rooms.slice().sort((a, b) => a.code.localeCompare(b.code));
    setText(this.openCount, `${visible.length} menunggu`);
    this.openEmpty.hidden = visible.length > 0;

    for (const room of visible) {
      const row = el('li', 'table-row');
      const who = el('div', 'table-row__who');
      who.appendChild(el('span', 'table-row__name', room.hostName || 'Meja terbuka'));
      const meta = el('span', 'table-row__meta');
      meta.textContent = `${disciplineLabel(room.discipline)} · ${room.target} poin · kode `;
      const code = el('span', 'table-row__code', room.code);
      meta.appendChild(code);
      who.appendChild(meta);
      row.appendChild(who);
      const join = el('button', 'btn btn--outline', 'Gabung');
      join.type = 'button';
      join.setAttribute(
        'aria-label',
        `Gabung ke meja ${room.hostName || 'terbuka'} (${room.code})`,
      );
      join.disabled = !this.ready;
      join.addEventListener('click', () => this.actions.onJoin(room.code));
      row.appendChild(join);
      this.openList.appendChild(row);
    }
  }

  private quick(): void {
    if (!this.ready) return;
    this.actions.onQuick(this.discipline, this.target);
  }

  private selectDiscipline(id: DisciplineId, initial = false): void {
    const info = disciplineInfo(id);
    this.discipline = info.id;
    for (const button of this.disciplineButtons) {
      const active = button.dataset.discipline === info.id;
      button.setAttribute('aria-checked', String(active));
      button.classList.toggle('is-selected', active);
    }
    // Moving to a discipline with a different natural match distance carries
    // the target chips along, so Bebas does not start at 30 points by accident.
    if (!initial || !DISCIPLINE_TARGETS.includes(this.target)) {
      this.selectTarget(info.defaultTarget);
    }
    this.renderSummary();
  }

  private selectTarget(value: number): void {
    this.target = value;
    for (const button of this.targetButtons) {
      const active = Number(button.dataset.target) === value;
      button.setAttribute('aria-checked', String(active));
      button.classList.toggle('is-selected', active);
    }
    this.renderSummary();
  }

  private renderSummary(): void {
    const info: DisciplineInfo = disciplineInfo(this.discipline);
    setText(this.quickSub, `${info.label} · ${this.target} poin · cari lawan di meja terbuka`);
    setText(this.soloLabel, info.label);
    this.soloBtn.title = `Meja latihan ${info.label} tanpa jam dan tanpa target`;
    this.quickBtn.title = `Main cepat ${info.label} ${this.target} poin`;
  }

  /** Exposed for tests: the current chip selection. */
  get selection(): { discipline: DisciplineId; target: number } {
    return { discipline: this.discipline, target: this.target };
  }
}

/** Disciplines are exported for tests and menus that need the full list. */
export { DISCIPLINES };
