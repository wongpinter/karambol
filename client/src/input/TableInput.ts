import type { Point } from '../types';

export interface TableInputHandlers {
  /** Converts viewport client coordinates into table-plane metres. */
  toWorld: (clientX: number, clientY: number) => Point;
  isAimEnabled: () => boolean;
  /** Mouse/pen hover with no button held: aim unless it is over the cue. */
  onHover: (world: Point) => void;
  onHoverEnd: () => void;
  onAimAt: (world: Point) => void;
  /**
   * Returns true when pressing here starts a cue pull. Mouse/pen presses
   * anywhere on the cloth pull the cue; touch must land on the drawn stick.
   */
  onCueDragStart: (world: Point, pointerType: string) => boolean;
  onCueDragMove: (world: Point) => void;
  onCueDragEnd: () => void;
  onCueDragCancel: () => void;
  onWheel: (deltaY: number) => void;
}

type Gesture = 'none' | 'aim' | 'cue';

/** Routes pointer and wheel gestures on the Pixi canvas to the controller. */
export class TableInput {
  private readonly canvas: HTMLCanvasElement;
  private readonly handlers: TableInputHandlers;
  private gesture: Gesture = 'none';
  private activePointer: number | null = null;

  constructor(canvas: HTMLCanvasElement, handlers: TableInputHandlers) {
    this.canvas = canvas;
    this.handlers = handlers;
    this.canvas.addEventListener('pointerdown', (event) => this.onPointerDown(event));
    this.canvas.addEventListener('pointermove', (event) => this.onPointerMove(event));
    this.canvas.addEventListener('pointerup', (event) => this.onPointerUp(event));
    this.canvas.addEventListener('pointercancel', (event) => this.onPointerCancel(event));
    this.canvas.addEventListener('lostpointercapture', (event) => {
      if (this.activePointer === event.pointerId && this.gesture !== 'none') {
        this.onPointerCancel(event);
      }
    });
    this.canvas.addEventListener('pointerleave', () => {
      if (this.gesture === 'none') this.handlers.onHoverEnd();
    });
    this.canvas.addEventListener(
      'wheel',
      (event) => {
        if (!this.handlers.isAimEnabled()) return;
        event.preventDefault();
        this.handlers.onWheel(event.deltaY);
      },
      { passive: false },
    );
    this.canvas.addEventListener('contextmenu', (event) => event.preventDefault());
  }

  private toWorld(event: PointerEvent): Point {
    return this.handlers.toWorld(event.clientX, event.clientY);
  }

  private onPointerDown(event: PointerEvent): void {
    if (this.gesture !== 'none') return;
    if (event.pointerType === 'mouse' && event.button !== 0) return;
    if (!this.handlers.isAimEnabled()) return;
    const world = this.toWorld(event);
    if (this.handlers.onCueDragStart(world, event.pointerType || 'mouse')) {
      this.begin(event, 'cue');
      return;
    }
    this.begin(event, 'aim');
    this.handlers.onAimAt(world);
  }

  private onPointerMove(event: PointerEvent): void {
    const world = this.toWorld(event);
    if (this.gesture === 'cue') {
      if (event.pointerId === this.activePointer) this.handlers.onCueDragMove(world);
      return;
    }
    if (this.gesture === 'aim') {
      if (event.pointerId === this.activePointer) this.handlers.onAimAt(world);
      return;
    }
    if (event.pointerType !== 'touch' && this.handlers.isAimEnabled()) {
      this.handlers.onHover(world);
    }
  }

  private onPointerUp(event: PointerEvent): void {
    if (this.gesture === 'none' || event.pointerId !== this.activePointer) return;
    const gesture = this.gesture;
    this.endGesture(event.pointerId);
    if (gesture === 'cue') this.handlers.onCueDragEnd();
  }

  private onPointerCancel(event: PointerEvent): void {
    if (this.gesture === 'none' || event.pointerId !== this.activePointer) return;
    const gesture = this.gesture;
    this.endGesture(event.pointerId);
    if (gesture === 'cue') this.handlers.onCueDragCancel();
  }

  private begin(event: PointerEvent, gesture: Gesture): void {
    this.gesture = gesture;
    this.activePointer = event.pointerId;
    try {
      this.canvas.setPointerCapture(event.pointerId);
    } catch {
      // Capture is best-effort; drags still work inside the canvas.
    }
  }

  private endGesture(pointerId: number): void {
    this.gesture = 'none';
    this.activePointer = null;
    try {
      if (this.canvas.hasPointerCapture(pointerId)) {
        this.canvas.releasePointerCapture(pointerId);
      }
    } catch {
      // ignore
    }
  }
}
