import { Application, Container, Graphics } from 'pixi.js';
import type { TableView } from '../types';
import { addPreviewBalls, createTableArt, UNITS_PER_METER } from './tableArt';
import { RAIL_WIDTH_M } from '../game/geometry';

interface Dust {
  sprite: Graphics;
  x: number;
  y: number;
  vx: number;
  vy: number;
  phase: number;
}

/** Ambient PixiJS table in the lobby background. No game logic lives here. */
export class LobbyScene {
  private readonly canvas: HTMLCanvasElement;
  private app: Application | null = null;
  private scene = new Container();
  private dustLayer = new Container();
  private dust: Dust[] = [];
  private table: TableView | null = null;
  private ready = false;
  private active = true;
  private elapsed = 0;
  private baseScale = 1;
  private baseX = 0;
  private baseY = 0;
  private viewportW = 1;
  private viewportH = 1;
  private resizeObserver: ResizeObserver | null = null;

  constructor(canvas: HTMLCanvasElement) {
    this.canvas = canvas;
  }

  async init(): Promise<void> {
    if (this.ready) return;
    const app = new Application();
    await app.init({
      canvas: this.canvas,
      width: Math.max(1, this.canvas.clientWidth || window.innerWidth),
      height: Math.max(1, this.canvas.clientHeight || window.innerHeight),
      backgroundAlpha: 0,
      antialias: true,
      autoDensity: true,
      resolution: Math.min(window.devicePixelRatio || 1, 2),
    });
    this.app = app;
    app.stage.addChild(this.scene);
    app.stage.addChild(this.dustLayer);
    app.ticker.add((ticker) => this.tick(ticker.deltaMS));
    this.ready = true;

    if (typeof ResizeObserver !== 'undefined') {
      this.resizeObserver = new ResizeObserver(() => this.resize());
      this.resizeObserver.observe(this.canvas);
    }
    this.resize();
  }

  setActive(active: boolean): void {
    this.active = active;
    if (!this.app) return;
    if (active) {
      this.app.ticker.start();
      this.resize();
    } else {
      this.app.ticker.stop();
    }
  }

  setTable(table: TableView): void {
    if (!this.table || this.table.preview.length !== table.preview.length) {
      this.table = table;
      this.scene.removeChildren().forEach((child) => child.destroy({ children: true }));
      const art = createTableArt(table);
      this.scene.addChild(art);
      addPreviewBalls(art, table);
      this.layout();
    }
  }

  private resize(): void {
    if (!this.app) return;
    const bounds = this.canvas.getBoundingClientRect();
    const w = Math.max(1, Math.round(bounds.width || window.innerWidth));
    const h = Math.max(1, Math.round(bounds.height || window.innerHeight));
    if (w === this.viewportW && h === this.viewportH) return;
    this.viewportW = w;
    this.viewportH = h;
    this.app.renderer.resize(w, h);
    this.rebuildDust();
    this.layout();
  }

  private layout(): void {
    if (!this.table) return;
    const w = this.viewportW;
    const h = this.viewportH;
    const outerW = (this.table.length + 2 * RAIL_WIDTH_M) * UNITS_PER_METER;
    const outerH = (this.table.width + 2 * RAIL_WIDTH_M) * UNITS_PER_METER;

    if (w >= 1020) {
      this.baseScale = Math.min((w * 0.7) / outerW, (h * 0.86) / outerH);
      this.baseX = w * 0.75;
      this.baseY = h * 0.5;
    } else if (w > h) {
      this.baseScale = Math.min((w * 0.62) / outerW, (h * 0.64) / outerH);
      this.baseX = w * 0.5;
      this.baseY = h * 0.28;
    } else {
      this.baseScale = Math.min((w * 1.05) / outerW, (h * 0.5) / outerH);
      this.baseX = w * 0.55;
      this.baseY = h * 0.27;
    }
    this.scene.position.set(this.baseX, this.baseY);
    this.scene.scale.set(this.baseScale / UNITS_PER_METER);
    this.scene.rotation = w >= 1020 ? -0.23 : -0.13;
  }

  private rebuildDust(): void {
    this.dust.forEach((d) => d.sprite.destroy());
    this.dust = [];
    this.dustLayer.removeChildren();
    const count = this.viewportW < 700 ? 10 : 18;
    for (let i = 0; i < count; i++) {
      const radius = 1 + (i % 3) * 0.6;
      const sprite = new Graphics()
        .circle(0, 0, radius)
        .fill({ color: 0xf8dfae, alpha: 0.2 + (i % 4) * 0.08 });
      const x = (Math.sin(i * 91.7) * 0.5 + 0.5) * this.viewportW;
      const y = (Math.cos(i * 37.3) * 0.5 + 0.5) * this.viewportH;
      sprite.position.set(x, y);
      this.dustLayer.addChild(sprite);
      this.dust.push({
        sprite,
        x,
        y,
        vx: 3 + (i % 5) * 1.3,
        vy: -4 - (i % 3) * 1.6,
        phase: i * 1.7,
      });
    }
  }

  private tick(deltaMS: number): void {
    if (!this.active) return;
    const dt = Math.min(deltaMS, 50);
    this.elapsed += dt;
    if (this.table) {
      this.scene.position.y = this.baseY + Math.sin(this.elapsed * 0.00042) * 7;
      this.scene.rotation =
        (this.viewportW >= 1020 ? -0.23 : -0.13) +
        Math.sin(this.elapsed * 0.00027) * 0.008;
    }
    for (const d of this.dust) {
      d.x += d.vx * (dt / 1000);
      d.y += d.vy * (dt / 1000);
      if (d.y < -8) d.y = this.viewportH + 8;
      if (d.x > this.viewportW + 8) d.x = -8;
      d.sprite.position.set(
        d.x + Math.sin(this.elapsed * 0.0008 + d.phase) * 6,
        d.y,
      );
      d.sprite.alpha = 0.55 + 0.45 * Math.sin(this.elapsed * 0.0011 + d.phase);
    }
  }
}
