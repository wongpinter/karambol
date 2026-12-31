import type { Insets } from '../game/geometry';
import type { TableRenderer } from '../render/TableRenderer';

/**
 * Keeps the PixiJS table fitted inside the free space between the HTML HUD
 * overlays. Listens to overlay size changes as well as viewport resizes so
 * the table never hides under the scoreboard or cue dock.
 */
export class TableViewport {
  private readonly stage: HTMLElement;
  private readonly renderer: TableRenderer;
  private readonly scoreboard: HTMLElement;
  private readonly cueDock: HTMLElement;
  private readonly chatPanel: HTMLElement;
  private frame = 0;
  private observer: ResizeObserver | null = null;
  private started = false;
  private readonly onResize = () => this.schedule();

  constructor(
    canvas: HTMLCanvasElement,
    renderer: TableRenderer,
    scoreboard: HTMLElement,
    cueDock: HTMLElement,
    chatPanel: HTMLElement,
  ) {
    // Pixi's renderer.resize writes the pixel size onto the canvas as inline
    // CSS, so the canvas itself stops tracking the window after the first
    // resize. Measure the stage container instead, which always fills the
    // game view, so the table re-fits on every window or orientation change.
    this.stage = canvas.parentElement ?? canvas;
    this.renderer = renderer;
    this.scoreboard = scoreboard;
    this.cueDock = cueDock;
    this.chatPanel = chatPanel;
  }

  start(): void {
    if (this.started) return;
    this.started = true;
    window.addEventListener('resize', this.onResize);
    window.addEventListener('orientationchange', this.onResize);
    window.visualViewport?.addEventListener('resize', this.onResize);
    if (typeof ResizeObserver !== 'undefined') {
      this.observer = new ResizeObserver(() => this.schedule());
      this.observer.observe(this.stage);
      this.observer.observe(this.scoreboard);
      this.observer.observe(this.cueDock);
      this.observer.observe(this.chatPanel);
    }
    this.schedule();
  }

  schedule(): void {
    if (this.frame) return;
    this.frame = window.requestAnimationFrame(() => {
      this.frame = 0;
      this.apply();
    });
  }

  private apply(): void {
    const rect = this.stage.getBoundingClientRect();
    const width = Math.round(rect.width);
    const height = Math.round(rect.height);
    if (width < 2 || height < 2) return;

    const scoreRect = this.scoreboard.getBoundingClientRect();
    const top =
      scoreRect.height > 0
        ? Math.max(0, scoreRect.bottom - rect.top) + 10
        : 12;

    let bottom = 14;
    if (!this.cueDock.hidden) {
      const dockRect = this.cueDock.getBoundingClientRect();
      if (dockRect.height > 0) {
        bottom = Math.max(10, rect.bottom - dockRect.top) + 10;
      }
    }

    let right = 0;
    if (!this.chatPanel.hidden && width >= 980) {
      const chatRect = this.chatPanel.getBoundingClientRect();
      if (chatRect.width > 0) {
        right = Math.max(0, rect.right - chatRect.left) + 8;
      }
    }

    const insets: Insets = { top, right, bottom, left: 0 };
    const portrait = height > width * 1.08;
    this.renderer.resize(width, height, insets, portrait);
  }
}
