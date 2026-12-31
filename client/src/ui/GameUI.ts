import type { PlayerView, RoomView, ShotResult } from '../types';
import {
  clockTarget,
  disciplineLabel,
  isSoloRoom,
  modeLabel,
  soloSummary,
} from '../game/modes';
import { byId, el, formatSeconds, setText } from './dom';

export interface GameActions {
  onLeave: () => void;
  onReady: () => void;
  onRematch: () => void;
  onCopyCode: () => void;
  onToggleSound: () => void;
  onRetryShot: () => void;
  onResetTable: () => void;
}

/** Owns the in-table HUD: scoreboard, status pills, waiting banner, result. */
export class GameUI {
  readonly section = byId<HTMLElement>('game-view');

  private readonly roomCode = byId<HTMLSpanElement>('room-code-label');
  private readonly modeLabel = byId<HTMLSpanElement>('room-mode-label');
  private readonly statusPill = byId<HTMLDivElement>('status-pill');
  private readonly statusText = byId<HTMLSpanElement>('status-pill-text');
  private readonly soundBtn = byId<HTMLButtonElement>('btn-sound');
  private readonly copyBtn = byId<HTMLButtonElement>('btn-copy-code');
  private readonly leaveBtn = byId<HTMLButtonElement>('btn-leave');
  private readonly homeBtn = byId<HTMLButtonElement>('btn-home');

  private readonly scoreboard = byId<HTMLDivElement>('scoreboard');
  private readonly playerLeft = byId<HTMLElement>('player-left');
  private readonly playerRight = byId<HTMLElement>('player-right');
  private readonly centerStatus = byId<HTMLSpanElement>('center-status');
  private readonly clock = byId<HTMLDivElement>('clock');
  private readonly clockTime = byId<HTMLSpanElement>('turn-clock');
  private readonly clockFill = byId<HTMLDivElement>('turn-progress-fill');
  private readonly spectatorChip = byId<HTMLSpanElement>('spectator-chip');
  private readonly soloStatsChip = byId<HTMLSpanElement>('solo-stats-chip');
  private readonly gameStatusChip = byId<HTMLSpanElement>('game-status-chip');

  private readonly practiceBar = byId<HTMLDivElement>('practice-bar');
  private readonly retryBtn = byId<HTMLButtonElement>('btn-retry-shot');
  private readonly resetBtn = byId<HTMLButtonElement>('btn-reset-table');

  private readonly waitingBanner = byId<HTMLDivElement>('waiting-banner');
  private readonly waitingEyebrow = byId<HTMLParagraphElement>('waiting-eyebrow');
  private readonly waitingTitle = byId<HTMLHeadingElement>('waiting-title');
  private readonly waitingText = byId<HTMLParagraphElement>('waiting-text');
  private readonly waitingCode = byId<HTMLDivElement>('waiting-code');
  private readonly waitingActions = byId<HTMLDivElement>('waiting-actions');

  private readonly resultModal = byId<HTMLDivElement>('result-modal');
  private readonly resultEyebrow = byId<HTMLParagraphElement>('result-eyebrow');
  private readonly resultTitle = byId<HTMLHeadingElement>('result-title');
  private readonly resultText = byId<HTMLParagraphElement>('result-text');
  private readonly resultScore = byId<HTMLParagraphElement>('result-score');
  private readonly resultActions = byId<HTMLDivElement>('result-actions');

  private readonly connection = byId<HTMLDivElement>('connection-overlay');
  private readonly connectionTitle = byId<HTMLParagraphElement>('connection-title');
  private readonly connectionText = byId<HTMLParagraphElement>('connection-text');

  private readonly actions: GameActions;
  private state: RoomView | null = null;
  private myId = '';
  private activeShot: ShotResult | null = null;
  private lastStatus = '';
  private lastCode = '';
  private resultDismissed = false;

  private clockDeadlineLocal: number | null = null;
  private clockDurationMs = 1;

  constructor(actions: GameActions) {
    this.actions = actions;
    this.leaveBtn.addEventListener('click', () => this.actions.onLeave());
    this.homeBtn.addEventListener('click', () => this.actions.onLeave());
    this.copyBtn.addEventListener('click', () => this.actions.onCopyCode());
    this.soundBtn.addEventListener('click', () => this.actions.onToggleSound());
    this.retryBtn.addEventListener('click', () => this.actions.onRetryShot());
    this.resetBtn.addEventListener('click', () => this.actions.onResetTable());
    window.setInterval(() => this.tickClock(), 100);
  }

  show(): void {
    this.section.hidden = false;
  }

  hide(): void {
    this.section.hidden = true;
  }

  reset(): void {
    this.state = null;
    this.myId = '';
    this.activeShot = null;
    this.lastStatus = '';
    this.lastCode = '';
    this.resultDismissed = false;
    this.clockDeadlineLocal = null;
    this.clock.hidden = true;
    this.clock.classList.remove('is-urgent');
    this.waitingBanner.hidden = true;
    this.resultModal.hidden = true;
    this.waitingActions.replaceChildren();
    this.resultActions.replaceChildren();
    this.playerLeft.replaceChildren();
    this.playerRight.replaceChildren();
    this.practiceBar.hidden = true;
    setText(this.centerStatus, 'Menyiapkan meja');
    setText(this.spectatorChip, '');
    this.spectatorChip.hidden = true;
    setText(this.soloStatsChip, '');
    this.soloStatsChip.hidden = true;
    setText(this.gameStatusChip, '');
    this.scoreboard.classList.remove('scoreboard--solo');
    this.playerRight.hidden = false;
  }

  setSoundMuted(muted: boolean): void {
    this.soundBtn.setAttribute('aria-pressed', String(!muted));
    this.soundBtn.setAttribute('aria-label', muted ? 'Nyalakan suara' : 'Bisukan suara');
  }

  showConnection(title: string, text: string): void {
    setText(this.connectionTitle, title);
    setText(this.connectionText, text);
    this.connection.hidden = false;
  }

  hideConnection(): void {
    this.connection.hidden = true;
  }

  update(state: RoomView, myId: string, activeShot: ShotResult | null): void {
    const prevStatus = this.lastStatus;
    if (state.code !== this.lastCode) {
      this.lastCode = state.code;
      this.resultDismissed = false;
    }
    if (state.status === 'playing') this.resultDismissed = false;
    if (state.status === 'ended' && prevStatus !== 'ended') this.resultDismissed = false;

    this.state = state;
    this.myId = myId;
    this.activeShot = activeShot;
    this.lastStatus = state.status;

    const solo = isSoloRoom(state);
    setText(this.roomCode, state.code);
    setText(
      this.modeLabel,
      solo
        ? modeLabel(state)
        : `${disciplineLabel(state.discipline)} · ${state.private ? 'Privat' : 'Terbuka'}`,
    );

    this.renderPlayers(state, solo);
    this.renderCenter(state, myId, activeShot);
    this.renderMeta(state);
    this.renderPracticeBar(state, solo, activeShot);
    this.renderStatusPill(state, myId, activeShot);
    this.updateClockConfig(state, activeShot);
    this.renderWaiting(state, myId, activeShot);
    this.renderResult(state, myId, activeShot);

    if (activeShot) {
      this.roomCode.title = `Kode meja ${state.code}`;
    }
  }

  private renderPlayers(state: RoomView, solo: boolean): void {
    const selfSeated = state.players.some((p) => p.id === this.myId);
    const leftId = selfSeated ? this.myId : state.players[0]?.id;
    const left = state.players.find((p) => p.id === leftId);
    const right = solo ? undefined : state.players.find((p) => p.id !== leftId);

    this.scoreboard.classList.toggle('scoreboard--solo', solo);
    this.playerRight.hidden = solo;
    this.renderPlayerCard(this.playerLeft, left, state, solo);
    if (!solo) this.renderPlayerCard(this.playerRight, right, state, false);
  }

  private renderPlayerCard(
    root: HTMLElement,
    player: PlayerView | undefined,
    state: RoomView,
    solo: boolean,
  ): void {
    root.replaceChildren();
    const isLeft = root === this.playerLeft;
    root.classList.toggle('player--right', !isLeft);
    root.classList.toggle('player--left', isLeft);

    if (!player) {
      root.classList.remove('is-active');
      root.classList.add('is-vacant');
      const row = el('div', 'player__row');
      row.appendChild(el('span', 'player__name', 'Kursi kosong'));
      root.appendChild(row);
      const meta = el('div', 'player__meta');
      meta.appendChild(el('span', 'player__meta-item', 'Menunggu penantang'));
      root.appendChild(meta);
      return;
    }

    root.classList.remove('is-vacant');
    const game = state.game;
    const isTurn =
      state.status === 'playing' && game?.turnPlayerId === player.id && !game.winnerId;
    root.classList.toggle('is-active', isTurn);

    const row = el('div', 'player__row');
    row.appendChild(el('span', 'player__name', player.name));
    if (player.id === this.myId) {
      row.appendChild(el('span', 'player__tag', 'Anda'));
    }
    root.appendChild(row);

    const scoreRow = el('div', 'player__score-row');
    const score = game?.scores[player.id] ?? 0;
    scoreRow.appendChild(el('span', 'player__score', String(score)));
    scoreRow.appendChild(el('span', 'player__score-unit', 'poin'));
    root.appendChild(scoreRow);

    const meta = el('div', 'player__meta');
    const dot = el('span', `ball-dot ball-dot--${player.ball === 'yellow' ? 'yellow' : 'white'}`);
    dot.title = player.ball === 'yellow' ? 'Bola kuning' : 'Bola putih';
    meta.appendChild(dot);
    if (game) {
      const innings = game.innings[player.id] ?? 0;
      const best = game.highRun[player.id] ?? 0;
      meta.appendChild(el('span', 'player__meta-item', `Inning ${innings}`));
      if (best > 0) {
        meta.appendChild(el('span', 'player__meta-item', `Terbaik ${best}`));
      }
    }
    if (!solo && player.wins > 0) {
      meta.appendChild(el('span', 'player__wins', `${player.wins} menang`));
    }
    if (!player.connected) {
      meta.appendChild(el('span', 'player__offline', 'Pergi'));
    }
    root.appendChild(meta);
  }

  private renderCenter(state: RoomView, myId: string, activeShot: ShotResult | null): void {
    const game = state.game;
    let text = 'Menyiapkan meja';

    if (activeShot) {
      text = `${activeShot.byName} menembak`;
    } else if (state.status === 'ended' || game?.winnerId) {
      text = isSoloRoom(state) ? 'Sesi latihan' : 'Permainan selesai';
    } else if (state.status === 'playing' && game) {
      const turnPlayer = state.players.find((p) => p.id === game.turnPlayerId);
      const isMe = game.turnPlayerId === myId;
      if (isMe) {
        text = game.openingPending ? 'Pukulan pembuka' : 'Giliran Anda';
      } else if (turnPlayer && !turnPlayer.connected) {
        text = `${turnPlayer.name} sedang pergi`;
      } else if (turnPlayer) {
        text = `${turnPlayer.name} bermain`;
      } else {
        text = 'Berlangsung';
      }
    } else if (state.status === 'waiting') {
      if (state.players.length === 1) text = 'Kursi terbuka';
      else if (state.players.length >= 2) text = 'Siapkan diri';
    }
    setText(this.centerStatus, text);
  }

  private renderMeta(state: RoomView): void {
    if (state.spectators > 0) {
      setText(this.spectatorChip, `${state.spectators} menonton`);
      this.spectatorChip.hidden = false;
    } else {
      this.spectatorChip.hidden = true;
    }

    const summary = state.status === 'playing' ? soloSummary(state) : '';
    setText(this.soloStatsChip, summary);
    this.soloStatsChip.hidden = summary === '';

    const game = state.game;
    let chip = '';
    if (state.status === 'playing' && game) {
      chip = game.message || `${modeLabel(state)} · ${state.target} poin`;
    } else if (state.status === 'ended' && game) {
      chip = game.message || 'Permainan selesai';
    } else if (state.status === 'waiting') {
      const seconds = Math.max(1, Math.round((state.turnDurationMs ?? 40_000) / 1000));
      chip = state.private
        ? 'Meja privat · bagikan kodenya'
        : `${disciplineLabel(state.discipline)} · ${state.target} poin · jam ${seconds} detik`;
    }
    setText(this.gameStatusChip, chip);
    this.gameStatusChip.hidden = chip === '';
  }

  private renderPracticeBar(state: RoomView, solo: boolean, activeShot: ShotResult | null): void {
    this.practiceBar.hidden = !solo;
    if (!solo) return;
    const game = state.game;
    const busy = activeShot !== null;
    this.retryBtn.disabled = busy || !game?.canRetry;
    this.resetBtn.disabled = busy || state.status !== 'playing';
  }

  private renderStatusPill(state: RoomView, myId: string, activeShot: ShotResult | null): void {
    let tone = 'idle';
    let text = 'Menghubungkan';
    if (activeShot) {
      tone = 'live';
      text = 'Pukulan berjalan';
    } else if (state.status === 'waiting') {
      tone = 'warn';
      text = 'Meja terbuka';
    } else if (state.status === 'ended') {
      tone = 'idle';
      text = 'Selesai';
    } else if (state.status === 'playing') {
      const mine = state.game?.turnPlayerId === myId;
      if (mine) {
        tone = 'your';
        text = 'Giliran Anda';
      } else {
        tone = 'live';
        text = 'Berlangsung';
      }
    }
    this.statusPill.dataset.tone = tone;
    setText(this.statusText, text);
  }

  private renderWaiting(state: RoomView, myId: string, activeShot: ShotResult | null): void {
    const game = state.game;
    const modalOpen = state.status === 'ended' && !!game?.winnerId && !this.resultDismissed;
    const visible =
      !activeShot && (state.status === 'waiting' || (state.status === 'ended' && !modalOpen));
    this.waitingBanner.hidden = !visible;
    if (!visible) {
      this.waitingActions.replaceChildren();
      this.waitingCode.hidden = true;
      return;
    }

    const me = state.players.find((p) => p.id === myId);
    const others = state.players.filter((p) => p.id !== myId);
    const other = others[0];
    const actions = this.waitingActions;
    actions.replaceChildren();
    this.waitingCode.hidden = true;

    if (state.status === 'ended' && isSoloRoom(state)) {
      setText(this.waitingEyebrow, modeLabel(state));
      setText(this.waitingTitle, 'Sesi latihan selesai');
      setText(
        this.waitingText,
        'Atur ulang meja atau kembali ke aula. Statistik latihan dimulai dari nol setelah diatur ulang.',
      );
      actions.appendChild(
        this.actionButton('Atur ulang meja', 'btn btn--primary', () => this.actions.onResetTable()),
      );
      actions.appendChild(
        this.actionButton('Kembali ke lobi', 'btn btn--ghost', () => this.actions.onLeave()),
      );
      return;
    }

    if (state.status === 'ended') {
      setText(this.waitingEyebrow, 'Permainan selesai');
      if (!me) {
        setText(this.waitingTitle, 'Permainan sudah berakhir');
        setText(
          this.waitingText,
          'Pertandingan ini selesai. Para pemain belum meminta rematch — tunggu atau kembali ke lobi.',
        );
        actions.appendChild(
          this.actionButton('Kembali ke lobi', 'btn btn--primary', () => this.actions.onLeave()),
        );
        return;
      }
      if (state.players.length < 2) {
        setText(this.waitingTitle, 'Meja sepi');
        setText(
          this.waitingText,
          'Lawan sudah pergi. Kembali ke aula dan ambil meja terbuka berikutnya.',
        );
        actions.appendChild(
          this.actionButton('Kembali ke lobi', 'btn btn--primary', () => this.actions.onLeave()),
        );
        return;
      }
      if (me.ready) {
        setText(this.waitingTitle, 'Rematch diminta');
        setText(
          this.waitingText,
          `Menunggu ${other?.name ?? 'lawan'} menerima rematch.`,
        );
        actions.appendChild(
          this.actionButton('Rematch diminta', 'btn btn--primary', () => this.actions.onRematch(), true),
        );
      } else {
        setText(this.waitingTitle, 'Main lagi?');
        setText(
          this.waitingText,
          `${other?.name ?? 'Lawan'} masih di meja. Minta rematch bila siap untuk pertandingan baru.`,
        );
        actions.appendChild(
          this.actionButton('Rematch', 'btn btn--primary', () => this.actions.onRematch()),
        );
      }
      actions.appendChild(
        this.actionButton('Tinggalkan meja', 'btn btn--ghost', () => this.actions.onLeave()),
      );
      return;
    }

    if (!me) {
      setText(this.waitingEyebrow, 'Meja terbuka');
      setText(this.waitingTitle, 'Menonton meja ini');
      setText(
        this.waitingText,
        'Dibutuhkan dua pemain sebelum pukulan pembuka. Obrolan meja tetap terbuka sementara itu.',
      );
      actions.appendChild(
        this.actionButton('Kembali ke lobi', 'btn btn--primary', () => this.actions.onLeave()),
      );
      return;
    }

    if (state.players.length < 2) {
      setText(this.waitingEyebrow, state.private ? 'Meja privat' : 'Meja terbuka');
      setText(this.waitingTitle, 'Menunggu penantang');
      setText(
        this.waitingText,
        me.ready
          ? 'Anda sudah siap. Kirim kode ke teman atau biarkan main cepat mendatangkan lawan.'
          : 'Kirim kode ke teman atau tarik kursi dari daftar meja terbuka. Tandai siap bila sudah.',
      );
      this.waitingCode.hidden = false;
      setText(this.waitingCode, state.code);
      actions.appendChild(
        this.actionButton(
          me.ready ? 'Batalkan siap' : 'Siap',
          me.ready ? 'btn btn--ghost' : 'btn btn--primary',
          () => this.actions.onReady(),
        ),
      );
      actions.appendChild(
        this.actionButton('Salin kode', 'btn btn--outline', () => this.actions.onCopyCode()),
      );
      actions.appendChild(
        this.actionButton('Tinggalkan meja', 'btn btn--ghost', () => this.actions.onLeave()),
      );
      return;
    }

    if (me.ready) {
      setText(this.waitingEyebrow, 'Satu kursi siap');
      setText(this.waitingTitle, `Menunggu ${other?.name ?? 'lawan'}`);
      setText(
        this.waitingText,
        other && !other.connected
          ? `${other.name} sedang pergi. Kursinya ditahan selama ia menyambung kembali.`
          : `Anda sudah siap. ${other?.name ?? 'Lawan'} masih perlu menyatakan siap sebelum pukulan pembuka.`,
      );
      actions.appendChild(
        this.actionButton('Batalkan siap', 'btn btn--ghost', () => this.actions.onReady()),
      );
    } else {
      setText(this.waitingEyebrow, other?.ready ? 'Lawan siap' : 'Siap bila Anda siap');
      setText(this.waitingTitle, 'Kursi Anda siap');
      setText(
        this.waitingText,
        other && !other.connected
          ? `${other.name} sedang pergi. Kursinya ditahan selama ia menyambung kembali.`
          : `${other?.name ?? 'Lawan'} sudah di meja. Tandai siap untuk memulai pertandingan.`,
      );
      actions.appendChild(
        this.actionButton('Siap', 'btn btn--primary', () => this.actions.onReady()),
      );
    }
    actions.appendChild(
      this.actionButton('Tinggalkan meja', 'btn btn--ghost', () => this.actions.onLeave()),
    );
  }

  private renderResult(state: RoomView, myId: string, activeShot: ShotResult | null): void {
    const game = state.game;
    const winnerId = game?.winnerId;
    if (activeShot || state.status !== 'ended' || !winnerId || this.resultDismissed) {
      this.resultModal.hidden = true;
      return;
    }

    const winner = state.players.find((p) => p.id === winnerId);
    const seated = state.players.some((p) => p.id === myId);
    const iWon = winnerId === myId;
    const winnerName = winner?.name ?? 'Pemenang';

    this.resultModal.hidden = false;
    if (isSoloRoom(state)) {
      this.renderSoloResult(state, seated);
      return;
    }
    setText(this.resultEyebrow, iWon ? 'Kemenangan' : seated ? 'Kalah' : 'Permainan selesai');
    setText(
      this.resultTitle,
      iWon ? 'Anda menang.' : seated ? 'Anda kalah.' : `${winnerName} menang.`,
    );
    setText(
      this.resultText,
      game?.message ||
        (iWon
          ? 'Meja milik Anda. Minta rematch saat lawan siap.'
          : `${winnerName} mencapai target lebih dulu.`),
    );

    const parts: string[] = [];
    for (const p of state.players) {
      parts.push(`${p.name} ${game?.scores[p.id] ?? 0}`);
    }
    setText(this.resultScore, parts.join(' — '));
    this.resultScore.hidden = parts.length === 0;

    const actions = this.resultActions;
    actions.replaceChildren();
    if (seated && state.players.length >= 2) {
      actions.appendChild(
        this.actionButton('Rematch', 'btn btn--primary', () => this.rematchFromResult()),
      );
      actions.appendChild(
        this.actionButton('Tinggalkan meja', 'btn btn--outline', () => this.actions.onLeave()),
      );
    } else {
      actions.appendChild(
        this.actionButton('Kembali ke lobi', 'btn btn--primary', () => this.actions.onLeave()),
      );
    }
  }

  private renderSoloResult(state: RoomView, seated: boolean): void {
    const game = state.game;
    setText(this.resultEyebrow, modeLabel(state));
    setText(this.resultTitle, 'Sesi latihan selesai.');
    setText(this.resultText, game?.message || 'Sesi latihan ini berakhir.');
    const summary = soloSummary(state);
    setText(this.resultScore, summary);
    this.resultScore.hidden = summary === '';

    const actions = this.resultActions;
    actions.replaceChildren();
    if (seated) {
      actions.appendChild(
        this.actionButton('Atur ulang meja', 'btn btn--primary', () => this.actions.onResetTable()),
      );
    }
    actions.appendChild(
      this.actionButton('Kembali ke lobi', 'btn btn--outline', () => this.actions.onLeave()),
    );
  }

  private rematchFromResult(): void {
    this.resultDismissed = true;
    this.resultModal.hidden = true;
    if (this.state) this.update(this.state, this.myId, this.activeShot);
    this.actions.onRematch();
  }

  private actionButton(
    label: string,
    className: string,
    onClick: () => void,
    disabled = false,
  ): HTMLButtonElement {
    const button = el('button', className, label);
    button.type = 'button';
    button.disabled = disabled;
    button.addEventListener('click', onClick);
    return button;
  }

  private updateClockConfig(state: RoomView, activeShot: ShotResult | null): void {
    const target = activeShot ? null : clockTarget(state);
    if (!target) {
      this.clockDeadlineLocal = null;
      this.clock.hidden = true;
      this.clock.classList.remove('is-urgent');
      return;
    }
    const remaining = Math.max(0, target.deadlineMs - state.nowMs);
    this.clockDeadlineLocal = performance.now() + remaining;
    this.clockDurationMs = Math.max(1, target.durationMs);
    this.clock.title = target.label;
    this.clock.hidden = false;
    this.tickClock();
  }

  private tickClock(): void {
    if (this.clockDeadlineLocal === null) return;
    const remaining = Math.max(0, this.clockDeadlineLocal - performance.now());
    setText(this.clockTime, formatSeconds(remaining / 1000));
    const fraction = Math.min(1, Math.max(0, remaining / this.clockDurationMs));
    this.clockFill.style.transform = `scaleX(${fraction})`;
    this.clock.classList.toggle('is-urgent', remaining <= 10_000);
  }
}
