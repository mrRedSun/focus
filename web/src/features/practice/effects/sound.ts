// Short effects made with Web Audio; no files to load. The pitch of a hit
// climbs a pentatonic scale with the combo, so a run of answers is a tune.

const storageKey = "focus.practice.sound";

export function readSoundOn(): boolean {
  try {
    return localStorage.getItem(storageKey) === "on";
  } catch {
    return false;
  }
}

export function storeSoundOn(on: boolean): void {
  try {
    localStorage.setItem(storageKey, on ? "on" : "off");
  } catch {
    // Storage may be unavailable (private mode); the choice then lasts for the visit.
  }
}

const pentatonic = [0, 2, 4, 7, 9];

/** The note of a hit: one step up the scale for every answer in the combo. */
export function hitFrequency(combo: number): number {
  const step = Math.min(Math.max(combo, 1), 15) - 1;
  const semitones = 12 * Math.floor(step / pentatonic.length) + (pentatonic[step % pentatonic.length] ?? 0);
  return 261.63 * 2 ** (semitones / 12);
}

interface Tone {
  at?: number;
  for: number;
  gain: number;
  type?: OscillatorType;
  slideTo?: number;
}

export class SoundBoard {
  private ctx: AudioContext | null = null;
  private out: AudioNode | null = null;
  private noise: AudioBuffer | null = null;
  private on: boolean;

  constructor(on: boolean) {
    this.on = on;
  }

  isOn(): boolean {
    return this.on;
  }

  setOn(on: boolean): void {
    this.on = on;
    if (on) this.hit(1);
  }

  key(): void {
    this.tone(170, { for: 0.05, gain: 0.25, type: "triangle", slideTo: 90 });
    this.crunch(0.03, 0.12, 2600);
  }

  hit(combo: number): void {
    const f = hitFrequency(combo);
    this.crunch(0.28, 0.5, 900 + combo * 180);
    this.tone(110, { for: 0.22, gain: 0.6, type: "sine", slideTo: 45 });
    this.tone(f, { for: 0.22, gain: 0.22, type: "square" });
    this.tone(f * 1.5, { at: 0.06, for: 0.26, gain: 0.16, type: "square" });
  }

  levelUp(combo: number): void {
    const f = hitFrequency(combo);
    [1, 1.26, 1.5, 2].forEach((r, i) => {
      this.tone(f * r, { at: 0.1 + i * 0.06, for: 0.16, gain: 0.15, type: "square" });
    });
  }

  miss(): void {
    this.tone(150, { for: 0.32, gain: 0.5, type: "triangle", slideTo: 62 });
    this.crunch(0.1, 0.25, 420);
  }

  /** Another kind of question. */
  turn(): void {
    this.tone(330, { for: 0.12, gain: 0.16, type: "square" });
    this.tone(494, { at: 0.08, for: 0.2, gain: 0.16, type: "square" });
  }

  lastWall(): void {
    this.tone(65, { for: 0.8, gain: 0.45, type: "sawtooth", slideTo: 130 });
  }

  count(step: number): void {
    this.tone(hitFrequency(step + 5), { for: 0.14, gain: 0.25, type: "square" });
  }

  win(): void {
    [0, 4, 7, 12, 16].forEach((n, i) => {
      this.tone(392 * 2 ** (n / 12), { at: i * 0.09, for: 0.4, gain: 0.18, type: "square" });
    });
    this.crunch(0.7, 0.45, 1500);
  }

  close(): void {
    void this.ctx?.close();
    this.ctx = null;
  }

  /** The context is made on first use, which always follows a key press or a tap. */
  private ready(): { ctx: AudioContext; out: AudioNode } | null {
    if (!this.on || typeof AudioContext === "undefined") return null;
    if (!this.ctx || !this.out) {
      this.ctx = new AudioContext();
      const limiter = this.ctx.createDynamicsCompressor();
      const master = this.ctx.createGain();
      master.gain.value = 0.35;
      limiter.connect(master).connect(this.ctx.destination);
      this.out = limiter;
    }
    if (this.ctx.state === "suspended") void this.ctx.resume();
    return { ctx: this.ctx, out: this.out };
  }

  private envelope(ctx: AudioContext, out: AudioNode, start: number, length: number, gain: number): GainNode {
    const g = ctx.createGain();
    g.gain.setValueAtTime(gain, start);
    g.gain.exponentialRampToValueAtTime(0.001, start + length);
    g.connect(out);
    return g;
  }

  private tone(freq: number, t: Tone): void {
    const a = this.ready();
    if (!a) return;
    const start = a.ctx.currentTime + (t.at ?? 0);
    const osc = a.ctx.createOscillator();
    osc.type = t.type ?? "sine";
    osc.frequency.setValueAtTime(freq, start);
    if (t.slideTo) osc.frequency.exponentialRampToValueAtTime(t.slideTo, start + t.for);
    osc.connect(this.envelope(a.ctx, a.out, start, t.for, t.gain));
    osc.start(start);
    osc.stop(start + t.for);
  }

  private crunch(length: number, gain: number, cutoff: number): void {
    const a = this.ready();
    if (!a) return;
    if (!this.noise) {
      this.noise = a.ctx.createBuffer(1, a.ctx.sampleRate, a.ctx.sampleRate);
      const data = this.noise.getChannelData(0);
      for (let i = 0; i < data.length; i++) data[i] = Math.random() * 2 - 1;
    }
    const start = a.ctx.currentTime;
    const src = a.ctx.createBufferSource();
    src.buffer = this.noise;
    const filter = a.ctx.createBiquadFilter();
    filter.type = "lowpass";
    filter.frequency.setValueAtTime(cutoff, start);
    filter.frequency.exponentialRampToValueAtTime(Math.max(80, cutoff / 6), start + length);
    src.connect(filter).connect(this.envelope(a.ctx, a.out, start, length, gain));
    src.start(start, Math.random() * 0.2, length);
  }
}
