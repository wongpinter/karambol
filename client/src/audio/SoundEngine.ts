import type { PhysicsEvent } from '../types';

/** Tiny procedural WebAudio mixer — no sample files to load or license. */
export class SoundEngine {
  private ctx: AudioContext | null = null;
  private noise: AudioBuffer | null = null;
  private muted = false;
  private master: GainNode | null = null;

  get isMuted(): boolean {
    return this.muted;
  }

  setMuted(muted: boolean): void {
    this.muted = muted;
    if (this.master && this.ctx) {
      this.master.gain.setTargetAtTime(muted ? 0 : 0.72, this.ctx.currentTime, 0.02);
    }
  }

  /** Call from a pointer/key handler to satisfy autoplay policies. */
  unlock(): void {
    const ctx = this.ensureContext();
    if (ctx && ctx.state === 'suspended') {
      void ctx.resume();
    }
  }

  private ensureContext(): AudioContext | null {
    if (this.ctx) return this.ctx;
    const Ctor =
      window.AudioContext ??
      (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!Ctor) return null;
    try {
      const ctx = new Ctor();
      this.ctx = ctx;
      const master = ctx.createGain();
      master.gain.value = this.muted ? 0 : 0.72;
      master.connect(ctx.destination);
      this.master = master;

      const length = Math.floor(ctx.sampleRate * 0.6);
      const buffer = ctx.createBuffer(1, length, ctx.sampleRate);
      const data = buffer.getChannelData(0);
      for (let i = 0; i < length; i++) {
        data[i] = Math.random() * 2 - 1;
      }
      this.noise = buffer;
    } catch {
      this.ctx = null;
    }
    return this.ctx;
  }

  play(ev: PhysicsEvent): void {
    if (this.muted) return;
    const ctx = this.ensureContext();
    if (!ctx || ctx.state !== 'running') return;
    const impulse = Number.isFinite(ev.impulse) ? Math.abs(ev.impulse) : 0.2;

    switch (ev.type) {
      case 'cue_strike': {
        const level = Math.min(0.34, 0.12 + Math.sqrt(Math.max(impulse, 0.05)) * 0.1);
        this.tone(ctx, 760, 180, level, 0.055, 'triangle');
        this.burst(ctx, 1500, level * 0.55, 0.03, 'highpass');
        break;
      }
      case 'ball_collision': {
        const level = Math.min(0.42, 0.06 + Math.sqrt(Math.max(impulse, 0.02)) * 0.18);
        const pitch = 980 + Math.min(460, impulse * 520) + (Math.abs(ev.ballId * 53 + ev.otherBallId * 97) % 130);
        this.tone(ctx, pitch, pitch * 0.62, level, 0.06, 'sine');
        this.tone(ctx, pitch * 2.36, pitch * 1.2, level * 0.32, 0.028, 'triangle');
        this.burst(ctx, 3200, level * 0.4, 0.022, 'highpass');
        break;
      }
      case 'cushion_hit': {
        const level = Math.min(0.3, 0.05 + Math.sqrt(Math.max(impulse, 0.03)) * 0.13);
        this.tone(ctx, 148 + (ev.ballId % 4) * 12, 68, level, 0.085, 'sine');
        this.burst(ctx, 420, level * 0.5, 0.06, 'lowpass');
        break;
      }
      default:
        break;
    }
  }

  private tone(
    ctx: AudioContext,
    fromHz: number,
    toHz: number,
    level: number,
    duration: number,
    type: OscillatorType,
  ): void {
    const now = ctx.currentTime;
    const osc = ctx.createOscillator();
    const gain = ctx.createGain();
    osc.type = type;
    osc.frequency.setValueAtTime(Math.max(20, fromHz), now);
    osc.frequency.exponentialRampToValueAtTime(Math.max(20, toHz), now + duration);
    gain.gain.setValueAtTime(0.0001, now);
    gain.gain.exponentialRampToValueAtTime(Math.max(0.0002, level), now + 0.004);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + duration);
    osc.connect(gain);
    if (this.master) gain.connect(this.master);
    osc.start(now);
    osc.stop(now + duration + 0.02);
  }

  private burst(
    ctx: AudioContext,
    cutoffHz: number,
    level: number,
    duration: number,
    mode: 'highpass' | 'lowpass',
  ): void {
    if (!this.noise || !this.master) return;
    const now = ctx.currentTime;
    const src = ctx.createBufferSource();
    src.buffer = this.noise;
    const filter = ctx.createBiquadFilter();
    filter.type = mode;
    filter.frequency.value = cutoffHz;
    const gain = ctx.createGain();
    gain.gain.setValueAtTime(Math.max(0.0002, level), now);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + duration);
    src.connect(filter);
    filter.connect(gain);
    gain.connect(this.master);
    src.start(now, Math.random() * 0.2, duration + 0.01);
  }
}
