import type { ChatMessage } from '../types';
import { byId, el, setText } from './dom';

const MAX_MESSAGES = 60;

/** Table talk panel, unread badge, and composer. */
export class ChatUI {
  private readonly panel = byId<HTMLElement>('chat-panel');
  private readonly toggleBtn = byId<HTMLButtonElement>('btn-chat-toggle');
  private readonly closeBtn = byId<HTMLButtonElement>('chat-close');
  private readonly list = byId<HTMLOListElement>('chat-messages');
  private readonly form = byId<HTMLFormElement>('chat-form');
  private readonly input = byId<HTMLInputElement>('chat-input');
  private readonly unreadBadge = byId<HTMLSpanElement>('chat-unread');
  private readonly subtitle = byId<HTMLParagraphElement>('chat-subtitle');

  private readonly onSend: (text: string) => void;
  private messages: ChatMessage[] = [];
  private unread = 0;

  constructor(onSend: (text: string) => void) {
    this.onSend = onSend;
    this.toggleBtn.addEventListener('click', () => this.toggle());
    this.closeBtn.addEventListener('click', () => this.close());
    this.form.addEventListener('submit', (event) => {
      event.preventDefault();
      const text = this.input.value.trim();
      if (!text) return;
      this.onSend(text);
      this.input.value = '';
      this.input.focus();
    });
    this.input.addEventListener('keydown', (event) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        this.close();
      }
    });
  }

  get isOpen(): boolean {
    return !this.panel.hidden;
  }

  setSubtitle(text: string): void {
    setText(this.subtitle, text);
  }

  toggle(): void {
    if (this.panel.hidden) this.open();
    else this.close();
  }

  open(): void {
    this.panel.hidden = false;
    this.toggleBtn.setAttribute('aria-expanded', 'true');
    this.unread = 0;
    this.renderUnread();
    this.scrollToEnd();
    window.setTimeout(() => this.input.focus(), 0);
  }

  close(): void {
    this.panel.hidden = true;
    this.toggleBtn.setAttribute('aria-expanded', 'false');
  }

  clear(): void {
    this.messages = [];
    this.list.replaceChildren();
    this.unread = 0;
    this.renderUnread();
    this.renderPlaceholder();
  }

  setHistory(history: ChatMessage[]): void {
    this.messages = [];
    this.list.replaceChildren();
    for (const msg of history.slice(-MAX_MESSAGES)) {
      this.messages.push(msg);
      this.list.appendChild(this.lineNode(msg, ''));
    }
    if (this.messages.length === 0) this.renderPlaceholder();
    this.scrollToEnd();
  }

  append(msg: ChatMessage, myId: string): void {
    if (this.messages.some((m) => m.id === msg.id)) return;
    this.messages.push(msg);
    const empty = this.list.querySelector('.chat-empty');
    if (empty) empty.remove();
    this.list.appendChild(this.lineNode(msg, myId));
    if (this.messages.length > MAX_MESSAGES * 2) {
      this.messages = this.messages.slice(-MAX_MESSAGES);
      this.list.replaceChildren();
      for (const m of this.messages) this.list.appendChild(this.lineNode(m, myId));
    }
    if (this.panel.hidden && msg.fromId !== myId) {
      this.unread++;
      this.renderUnread();
    }
    this.scrollToEnd();
  }

  private lineNode(msg: ChatMessage, myId: string): HTMLLIElement {
    const isSystem = msg.role === 'system' || msg.fromId === '';
    const isMine = !isSystem && msg.fromId === myId;
    const li = el('li', 'chat-line');
    if (isSystem) li.classList.add('chat-line--system');
    if (isMine) li.classList.add('chat-line--mine');
    if (!isSystem) {
      li.appendChild(el('span', 'chat-line__from', msg.from));
    }
    li.appendChild(el('span', 'chat-line__text', msg.text));
    return li;
  }

  private renderPlaceholder(): void {
    this.list.appendChild(
      el('li', 'chat-empty', 'No table talk yet. Say hello across the felt.'),
    );
  }

  private renderUnread(): void {
    this.unreadBadge.hidden = this.unread === 0;
    setText(this.unreadBadge, String(Math.min(this.unread, 99)));
  }

  private scrollToEnd(): void {
    this.list.scrollTop = this.list.scrollHeight;
  }
}
