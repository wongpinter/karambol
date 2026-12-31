import { byId, setText } from './dom';
import { CUE_MAX_SPEED, CUE_MIN_SPEED, SAFE_TIP_LIMIT, paceForPull } from '../game/sticks';

export interface CueDockOptions {
  onChange: () => void;
  onShoot: () => void;
}

/** Clamp to a unit disc so the centre of the ball stays reachable radially. */
const SPIN_MAX = SAFE_TIP_LIMIT;

/**
 * Cue controls docked under the table: drag-driven pace gauge, tip contact
 * and cue elevation. Pace itself is calibrated by dragging the cue stick on
 * the table; the gauge mirrors that pull (wheel nudges it).
 */
export class CueDock {
  readonly root = byId<HTMLElement>('cue-dock');

  private readonly powerGauge = byId<HTMLDivElement>('power-gauge');
  private readonly powerFill = byId<HTMLDivElement>('power-gauge-fill');
  private readonly powerValue = byId<HTMLOutputElement>('power-value');
  private readonly spinPad = byId<HTMLDivElement>('spin-pad');
  private readonly spinDot = byId<HTMLSpanElement>('spin-dot');
  private readonly spinValue = byId<HTMLOutputElement>('spin-value');
  private readonly spinReset = byId<HTMLButtonElement>('btn-spin-reset');
  private readonly spinZoom = byId<HTMLDivElement>('spin-zoom');
  private readonly spinZoomBall = byId<HTMLDivElement>('spin-zoom-ball');
  private readonly spinZoomDot = byId<HTMLSpanElement>('spin-zoom-dot');
  private readonly spinZoomRing = byId<HTMLSpanElement>('spin-zoom-ring');
  private readonly spinZoomReadout = byId<HTMLSpanElement>('spin-zoom-readout');
  private readonly spinZoomLimit = byId<HTMLSpanElement>('spin-zoom-limit');
  private readonly spinZoomReset = byId<HTMLButtonElement>('btn-spin-zoom-reset');
  private readonly elevationSlider = byId<HTMLInputElement>('elevation-slider');
  private readonly elevationValue = byId<HTMLOutputElement>('elevation-value');
  private readonly strikeBtn = byId<HTMLButtonElement>('btn-strike');
  private readonly strikeLabel = byId<HTMLSpanElement>('strike-label');
  private readonly hint = byId<HTMLParagraphElement>('strike-hint');

  private readonly options: CueDockOptions;
  // Start "dirty" so the first setEnabled(false) applies to the DOM, which
  // ships enabled in markup. Without this the dock looks ready on the
  // opponent's turn even though click handlers correctly ignore input.
  private enabled = true;
  private pullValue = 0;
  private tipNX = 0;
  private tipNY = 0;
  private draggingSpin = false;
  private draggingZoom = false;
  private zoomCloseTimer: number | null = null;

  constructor(options: CueDockOptions) {
    this.options = options;
    this.bindSpin();
    this.bindSpinZoom();
    this.bindElevation();
    this.strikeBtn.addEventListener('click', () => {
      if (this.enabled) this.options.onShoot();
    });
    this.renderPower();
    this.renderSpin();
    this.renderElevation();
    this.setEnabled(false);
  }

  /** Drag pull fraction, 0 at rest to 1 at full pull. */
  get pull(): number {
    return this.pullValue;
  }

  get spinNX(): number {
    return this.tipNX;
  }

  get spinNY(): number {
    return this.tipNY;
  }

  get elevationRadians(): number {
    return (this.elevationDegrees * Math.PI) / 180;
  }

  get elevationDegrees(): number {
    return Math.min(30, Math.max(0, parseFloat(this.elevationSlider.value) || 0));
  }

  setVisible(visible: boolean): void {
    this.root.hidden = !visible;
  }

  setEnabled(enabled: boolean, hint?: string, strikeText = 'Pukul'): void {
    if (this.enabled !== enabled) {
      this.enabled = enabled;
      this.root.classList.toggle('is-disabled', !enabled);
      this.elevationSlider.disabled = !enabled;
      this.spinPad.tabIndex = enabled ? 0 : -1;
      this.spinPad.setAttribute('aria-disabled', String(!enabled));
      this.spinReset.disabled = !enabled;
      this.strikeBtn.disabled = !enabled;
      if (!enabled) {
        this.draggingSpin = false;
        this.draggingZoom = false;
        this.closeSpinZoom();
      }
      this.renderSpin();
    }
    setText(this.strikeLabel, strikeText);
    if (hint !== undefined) setText(this.hint, hint);
  }

  setHint(hint: string): void {
    setText(this.hint, hint);
  }

  /** Sets the pull fraction shown in the gauge (called while dragging). */
  setPull(value: number, notify = false): void {
    const next = Math.min(1, Math.max(0, value));
    const changed = Math.abs(next - this.pullValue) > 1e-6;
    this.pullValue = next;
    this.renderPower();
    if (changed && notify) this.options.onChange();
  }

  /** Nudges pace from the wheel in metres per second. */
  adjustPower(delta: number): void {
    if (!this.enabled) return;
    const span = Math.max(0.01, CUE_MAX_SPEED - CUE_MIN_SPEED);
    this.setPull(this.pullValue + delta / span, true);
  }

  /** Returns the cue to its resting pull after a shot has been released. */
  resetPull(value = 0): void {
    this.setPull(value, true);
  }

  /**
   * Resets the shot controls after a shot: the cue rests at zero pull, the
   * tip contact returns to the centre of the cue ball, and the cue-ball
   * navigator closes so the next shot starts clean.
   */
  resetForNextShot(): void {
    this.pullValue = 0;
    this.renderPower();
    this.tipNX = 0;
    this.tipNY = 0;
    this.draggingSpin = false;
    this.draggingZoom = false;
    this.closeSpinZoom();
    this.renderSpin();
    this.options.onChange();
  }

  adjustPull(delta: number): void {
    if (!this.enabled) return;
    this.setPull(this.pullValue + delta, true);
  }

  resetSpin(): void {
    this.tipNX = 0;
    this.tipNY = 0;
    this.renderSpin();
    this.options.onChange();
  }

  private bindElevation(): void {
    this.elevationSlider.addEventListener('input', () => {
      this.renderElevation();
      this.options.onChange();
    });
  }

  private bindSpin(): void {
    this.spinPad.addEventListener('pointerdown', (event) => {
      if (!this.enabled) return;
      event.preventDefault();
      this.draggingSpin = true;
      this.openSpinZoom();
      this.spinPad.setPointerCapture(event.pointerId);
      this.updateSpinFromPointer(event, this.spinPad);
    });
    this.spinPad.addEventListener('pointermove', (event) => {
      if (!this.enabled || !this.draggingSpin) return;
      event.preventDefault();
      this.updateSpinFromPointer(event, this.spinPad);
    });
    const finish = (event: PointerEvent) => {
      if (!this.draggingSpin) return;
      this.draggingSpin = false;
      if (this.spinPad.hasPointerCapture(event.pointerId)) {
        this.spinPad.releasePointerCapture(event.pointerId);
      }
    };
    this.spinPad.addEventListener('pointerup', finish);
    this.spinPad.addEventListener('pointercancel', finish);
    this.spinPad.addEventListener('keydown', (event) => {
      if (!this.enabled) return;
      if (event.key === 'Escape') {
        this.closeSpinZoom();
        this.spinPad.blur();
        return;
      }
      const step = 0.16;
      let nx = this.tipNX;
      let ny = this.tipNY;
      switch (event.key) {
        case 'ArrowLeft':
          nx -= step;
          break;
        case 'ArrowRight':
          nx += step;
          break;
        case 'ArrowUp':
          ny -= step;
          break;
        case 'ArrowDown':
          ny += step;
          break;
        case 'Home':
        case '0':
          nx = 0;
          ny = 0;
          break;
        default:
          return;
      }
      event.preventDefault();
      event.stopPropagation();
      const length = Math.hypot(nx, ny);
      if (length > 1) {
        nx /= length;
        ny /= length;
      }
      this.tipNX = nx;
      this.tipNY = ny;
      this.openSpinZoom();
      this.renderSpin();
      this.options.onChange();
    });
    this.spinReset.addEventListener('click', () => {
      if (this.enabled) this.resetSpin();
    });
  }

  private bindSpinZoom(): void {
    const cancel = () => this.cancelZoomClose();
    this.spinPad.addEventListener('pointerenter', () => this.openSpinZoom());
    this.spinPad.addEventListener('focusin', () => this.openSpinZoom());
    this.spinPad.addEventListener('pointerleave', () => this.scheduleZoomClose(220));
    this.spinPad.addEventListener('focusout', () => this.scheduleZoomClose(200));
    this.spinZoom.addEventListener('pointerenter', () => {
      cancel();
      this.openSpinZoom();
    });
    this.spinZoom.addEventListener('pointerleave', () => this.scheduleZoomClose(220));
    this.spinZoomBall.addEventListener('pointerdown', (event) => {
      if (!this.enabled) return;
      event.preventDefault();
      this.draggingZoom = true;
      this.openSpinZoom();
      this.spinZoomBall.setPointerCapture(event.pointerId);
      this.updateSpinFromPointer(event, this.spinZoomBall);
    });
    this.spinZoomBall.addEventListener('pointermove', (event) => {
      if (!this.enabled || !this.draggingZoom) return;
      event.preventDefault();
      this.updateSpinFromPointer(event, this.spinZoomBall);
    });
    const finish = (event: PointerEvent) => {
      if (!this.draggingZoom) return;
      this.draggingZoom = false;
      if (this.spinZoomBall.hasPointerCapture(event.pointerId)) {
        this.spinZoomBall.releasePointerCapture(event.pointerId);
      }
      if (event.pointerType !== 'mouse') this.scheduleZoomClose(160);
    };
    this.spinZoomBall.addEventListener('pointerup', finish);
    this.spinZoomBall.addEventListener('pointercancel', finish);
    this.spinZoomReset.addEventListener('click', () => {
      if (this.enabled) this.resetSpin();
    });
    document.addEventListener(
      'pointerdown',
      (event) => {
        if (this.spinZoom.hidden) return;
        const target = event.target as Node | null;
        if (target && (this.spinZoom.contains(target) || this.spinPad.contains(target))) return;
        this.closeSpinZoom();
      },
      true,
    );
  }

  private openSpinZoom(): void {
    this.cancelZoomClose();
    if (this.spinZoom.hidden) this.spinZoom.hidden = false;
    this.renderSpin();
  }

  private closeSpinZoom(): void {
    this.cancelZoomClose();
    this.spinZoom.hidden = true;
  }

  private scheduleZoomClose(delay: number): void {
    if (this.draggingSpin || this.draggingZoom) return;
    this.cancelZoomClose();
    this.zoomCloseTimer = window.setTimeout(() => {
      this.zoomCloseTimer = null;
      if (this.draggingSpin || this.draggingZoom) return;
      if (
        !this.spinPad.matches(':hover') &&
        !this.spinZoom.matches(':hover') &&
        document.activeElement !== this.spinPad
      ) {
        this.closeSpinZoom();
      }
    }, delay);
  }

  private cancelZoomClose(): void {
    if (this.zoomCloseTimer !== null) {
      window.clearTimeout(this.zoomCloseTimer);
      this.zoomCloseTimer = null;
    }
  }

  private updateSpinFromPointer(event: PointerEvent, surface: HTMLElement): void {
    const rect = surface.getBoundingClientRect();
    const isZoom = surface === this.spinZoomBall;
    // The small pad maps its full face; the zoom navigator maps to the
    // tip-effect ring so the tip marker tracks the pointer.
    const radius = isZoom
      ? Math.max(8, (rect.width / 2) * SPIN_MAX)
      : Math.max(8, rect.width * 0.42);
    let nx = (event.clientX - (rect.left + rect.width / 2)) / radius;
    let ny = (event.clientY - (rect.top + rect.height / 2)) / radius;
    const length = Math.hypot(nx, ny);
    if (length > 1) {
      nx /= length;
      ny /= length;
    }
    this.tipNX = nx;
    this.tipNY = ny;
    this.renderSpin();
    this.options.onChange();
  }

  private renderPower(): void {
    const speed = paceForPull(this.pullValue);
    const percent = Math.round(this.pullValue * 100);
    this.powerFill.style.width = `${percent}%`;
    this.powerGauge.setAttribute('aria-valuenow', String(percent));
    this.powerGauge.setAttribute('aria-valuetext', `${speed.toFixed(1)} m/s`);
    this.powerGauge.classList.toggle('is-hot', this.pullValue > 0.78);
    setText(this.powerValue, `${speed.toFixed(1)} m/s`);
  }

  private renderElevation(): void {
    const deg = this.elevationDegrees;
    setText(this.elevationValue, deg === 0 ? 'Datar' : `${Math.round(deg)}° diangkat`);
  }

  private renderSpin(): void {
    const limit = SPIN_MAX;
    const size = this.spinPad.clientWidth || 58;
    const radius = Math.max(8, size * 0.34);
    this.spinDot.style.transform = `translate(${this.tipNX * radius}px, ${this.tipNY * radius}px)`;

    const tipY = -this.tipNY * SPIN_MAX;
    const parts: string[] = [];
    if (this.tipNY < -0.12) parts.push('Maju');
    else if (this.tipNY > 0.12) parts.push('Mundur');
    if (this.tipNX > 0.12) parts.push('Kanan');
    else if (this.tipNX < -0.12) parts.push('Kiri');
    const label = parts.length > 0 ? parts.join(' · ') : 'Tengah';
    setText(this.spinValue, label);
    setText(this.spinZoomReadout, label);
    setText(this.spinZoomLimit, `Batas efek ${Math.round(limit * 100)}% R`);
    this.spinDot.dataset.label = label;
    this.spinPad.setAttribute('aria-valuetext', label);
    this.spinPad.setAttribute('aria-valuenow', tipY.toFixed(2));
    this.spinPad.setAttribute('aria-valuemin', (-SPIN_MAX).toFixed(2));
    this.spinPad.setAttribute('aria-valuemax', SPIN_MAX.toFixed(2));
    const centered = Math.hypot(this.tipNX, this.tipNY) < 0.02;
    this.spinReset.hidden = centered;
    this.spinZoomReset.disabled = centered || !this.enabled;

    // Zoomed cue-ball navigator: the 42% R tip-effect ring, the 50% R miscue
    // edge drawn in markup, and the tip marker at its real offset.
    const zoomSize = this.spinZoomBall.clientWidth || 212;
    const zoomRadius = zoomSize / 2;
    const limitPx = zoomRadius * limit;
    this.spinZoomRing.style.width = `${(limitPx * 2).toFixed(1)}px`;
    this.spinZoomRing.style.height = `${(limitPx * 2).toFixed(1)}px`;
    const dx = this.tipNX * limitPx;
    const dy = this.tipNY * limitPx;
    this.spinZoomDot.style.transform = `translate(${dx.toFixed(1)}px, ${dy.toFixed(1)}px)`;
  }
}
