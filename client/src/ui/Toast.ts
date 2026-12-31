import { byId, el } from './dom';

export type ToastTone = 'info' | 'good' | 'error';

export class Toaster {
  private readonly root = byId<HTMLDivElement>('toasts');
  private readonly active = new Set<HTMLElement>();

  show(message: string, tone: ToastTone = 'info', duration = 3600): void {
    const text = message.trim();
    if (!text) return;
    // Collapse an identical message already on screen.
    for (const node of this.active) {
      if (node.textContent === text) return;
    }
    const node = el('div', 'toast', text);
    node.dataset.tone = tone;
    node.setAttribute('role', tone === 'error' ? 'alert' : 'status');
    this.root.appendChild(node);
    this.active.add(node);
    while (this.active.size > 3) {
      const first = this.active.values().next().value as HTMLElement | undefined;
      if (!first) break;
      this.dismiss(first);
    }
    window.setTimeout(() => {
      node.classList.add('is-leaving');
      window.setTimeout(() => this.dismiss(node), 230);
    }, duration);
  }

  private dismiss(node: HTMLElement): void {
    if (!this.active.has(node)) return;
    this.active.delete(node);
    node.remove();
  }
}
