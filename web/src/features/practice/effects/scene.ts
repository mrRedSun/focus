// The one canvas of the game: owns the loop, the camera speed and everything
// that flies. It sleeps when nothing moves, when the page is hidden and when
// motion is reduced (it then draws a still picture for every change).
import type { SceneLevel } from "../game/run";
import type { Material } from "../game/stages";
import { blastWall, burst, confetti, drawChunk, drawParticle, stepChunk, stepParticle, swarm, type Blast, type Chunk, type Particle } from "./bodies";
import { css, mix, parseHex, type Rgb } from "./color";
import type { Palette, Theme } from "./palettes";
import { drawBlades, drawGate, drawStreaks, drawTunnel, gateEnd, gateStart, newStreak, shapes, type Streak, type TunnelView } from "./tunnel";

/** What the scene looks like now; changes glide, they do not jump. */
export interface Mood {
  theme: Theme;
  palette: Palette;
  outside: Palette;
  level: SceneLevel;
  material: Material;
  /** Stars earned so far: beams of daylight in the tunnel. */
  stars: number;
  /** Moving through the tunnel. Otherwise the scene comes to rest. */
  running: boolean;
  /** A question without a clock: slower and quieter. */
  calm: boolean;
  /** Out of the tunnel, in the open. */
  open: boolean;
}

interface Point {
  x: number;
  y: number;
}

const maxParticles = 420;
const maxPixels = 2_600_000;

export class Scene {
  private readonly ctx: CanvasRenderingContext2D | null;
  private readonly observer: ResizeObserver | null;
  private width = 0;
  private height = 0;
  private ratio = 1;
  private focus: Point | null = null;
  private frame = 0;
  private lastTime = 0;

  private tones: [Rgb, Rgb];
  private streakColor: Rgb;
  private travel = 0;
  private speed = 0;
  private boost = 0;
  private twist = 0;
  private roll = 0;
  private beams = 0;
  private beamAngle = 0;
  private open = 0;
  private squeeze = 0;
  private tension = 0;
  private time = 0;
  private chunks: Chunk[] = [];
  private particles: Particle[] = [];
  private gate: { z: number; color: Rgb } | null = null;
  private readonly streaks: Streak[] = Array.from({ length: 70 }, () => newStreak(Math.random, Math.random() * 11));

  constructor(
    private readonly canvas: HTMLCanvasElement,
    private mood: Mood,
    private readonly still: boolean,
  ) {
    this.ctx = canvas.getContext("2d", { alpha: false });
    this.tones = [parseHex(mood.palette.tunnel[0]), parseHex(mood.palette.tunnel[1])];
    this.streakColor = parseHex(mood.palette.sparks[0] ?? "#ffffff");
    this.boost = 2.5;
    this.observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(() => { this.resize(); });
    this.observer?.observe(canvas);
    document.addEventListener("visibilitychange", this.onVisibility);
    this.resize();
  }

  destroy(): void {
    cancelAnimationFrame(this.frame);
    this.observer?.disconnect();
    document.removeEventListener("visibilitychange", this.onVisibility);
  }

  /** Where the canvas is on the page, to turn page positions into its own. */
  origin(): DOMRect {
    return this.canvas.getBoundingClientRect();
  }

  setMood(mood: Mood): void {
    this.mood = mood;
    this.wake();
  }

  /** Where the tunnel leads to, in canvas coordinates. */
  setFocus(p: Point): void {
    if (this.focus && Math.abs(this.focus.x - p.x) < 1 && Math.abs(this.focus.y - p.y) < 1) return;
    this.focus = p;
    this.wake();
  }

  /** 0 to 1 in the last seconds of the clock. */
  setTension(t: number): void {
    this.tension = t;
  }

  blast(b: Blast): void {
    if (this.still) return;
    this.chunks.push(...blastWall(b, Math.random));
    this.sparks(b.from, 26 + b.power * 16, 700 + b.power * 260);
    this.boost = 2 + b.power * 1.2;
    this.wake();
  }

  /** A frame in this colour rushes past: something new begins. */
  passGate(color: string): void {
    if (this.still) return;
    this.gate = { z: gateStart, color: parseHex(color) };
    this.wake();
  }

  /** The wall holds and throws the player back. */
  recoil(): void {
    if (this.still) return;
    this.boost = -5;
    this.wake();
  }

  sparks(at: Point, count: number, speed: number, colors: readonly string[] = this.mood.palette.sparks): void {
    if (this.still) return;
    this.add(burst(at, count, speed, colors, Math.random));
  }

  fly(from: Point, to: Point, count: number): void {
    if (this.still) return;
    this.add(swarm(from, to, count, this.mood.palette.sparks, Math.random));
  }

  /** Paper from both lower corners; amount from 0 to 1. */
  celebrate(amount: number): void {
    if (this.still) return;
    // As dense on a phone as on a wide screen; more would flicker.
    const n = Math.round(150 * amount * Math.min(1, this.width / 1100));
    const reach = this.height * 0.95;
    this.add(confetti({ x: 0, y: this.height }, 1, reach, n, this.mood.outside.sparks, Math.random));
    this.add(confetti({ x: this.width, y: this.height }, -1, reach, n, this.mood.outside.sparks, Math.random));
  }

  private add(particles: Particle[]): void {
    this.particles = [...this.particles, ...particles].slice(-maxParticles);
    this.wake();
  }

  private readonly onVisibility = (): void => {
    if (document.hidden) {
      cancelAnimationFrame(this.frame);
      this.frame = 0;
    } else {
      this.wake();
    }
  };

  private resize(): void {
    this.width = this.canvas.clientWidth;
    this.height = this.canvas.clientHeight;
    const wanted = Math.min(2, window.devicePixelRatio || 1);
    this.ratio = Math.min(wanted, Math.sqrt(maxPixels / Math.max(1, this.width * this.height)));
    this.canvas.width = Math.round(this.width * this.ratio);
    this.canvas.height = Math.round(this.height * this.ratio);
    // Resizing clears the canvas, so draw at once instead of on the next frame.
    if (this.still) this.settle();
    this.draw();
    this.wake();
  }

  private wake(): void {
    if (this.frame !== 0 || document.hidden || !this.ctx) return;
    this.lastTime = 0;
    this.frame = requestAnimationFrame(this.tick);
  }

  private readonly tick = (now: number): void => {
    this.frame = 0;
    if (this.still) {
      this.settle();
      this.draw();
      return;
    }
    const dt = this.lastTime === 0 ? 1 / 60 : Math.min(0.05, (now - this.lastTime) / 1000);
    this.step(dt);
    this.draw();
    if (this.moving()) {
      this.lastTime = now;
      this.frame = requestAnimationFrame(this.tick);
    }
  };

  private targets() {
    const { mood } = this;
    const shape = shapes[mood.material];
    return {
      tones: [parseHex(mood.palette.tunnel[0]), parseHex(mood.palette.tunnel[1])] as const,
      streak: parseHex(mood.palette.sparks[0] ?? "#ffffff"),
      speed: mood.running ? (shape.speed + mood.level * 0.2) * (mood.calm ? 0.35 : 1) : 0,
      twist: shape.twist * (mood.calm ? 0.4 : 1) * (1 + mood.level * 0.15),
      beams: mood.stars,
      open: mood.open ? 1 : 0,
    };
  }

  /** Jumps to where the glide would end. */
  private settle(): void {
    const t = this.targets();
    this.tones = [t.tones[0], t.tones[1]];
    this.streakColor = t.streak;
    this.twist = t.twist;
    this.beams = t.beams;
    this.open = t.open;
    this.squeeze = 0;
  }

  private step(dt: number): void {
    const t = this.targets();
    const glide = 1 - Math.exp(-7 * dt);
    this.time += dt;
    this.tones = [mix(this.tones[0], t.tones[0], glide), mix(this.tones[1], t.tones[1], glide)];
    this.streakColor = mix(this.streakColor, t.streak, glide);
    this.speed += (t.speed - this.speed) * glide;
    this.twist += (t.twist - this.twist) * glide * 0.4;
    this.beams += (t.beams - this.beams) * glide * 0.6;
    this.open = t.open > this.open ? Math.min(1, this.open + dt / 0.55) : t.open;
    this.boost *= Math.exp(-3.6 * dt);
    if (Math.abs(this.boost) < 0.02) this.boost = 0;
    this.squeeze += (this.tension - this.squeeze) * glide;

    const moved = (this.speed + this.boost) * dt;
    this.travel += moved;
    if (this.mood.running) {
      this.roll = Math.sin(this.time * 0.5) * this.twist * 0.9;
      this.beamAngle += dt * 0.07;
    } else if (this.particles.length > 0 && this.mood.open) {
      this.beamAngle += dt * 0.12;
    }
    this.streaks.forEach((s, i) => {
      s.z -= moved * 1.7;
      if (s.z < -1.2) this.streaks[i] = newStreak(Math.random);
      else if (s.z > 12) this.streaks[i] = newStreak(Math.random, -0.8);
    });
    if (this.gate) {
      this.gate.z -= 15 * dt;
      if (this.gate.z < gateEnd) this.gate = null;
    }
    this.chunks = this.chunks.filter((c) => stepChunk(c, dt));
    this.particles = this.particles.filter((p) => stepParticle(p, dt));
  }

  private moving(): boolean {
    const t = this.targets();
    return (
      this.mood.running ||
      this.chunks.length > 0 ||
      this.particles.length > 0 ||
      this.gate !== null ||
      Math.abs(this.speed) + Math.abs(this.boost) > 0.02 ||
      Math.abs(this.open - t.open) > 0.001 ||
      Math.abs(this.beams - t.beams) > 0.02 ||
      Math.abs(this.squeeze) > 0.02 ||
      this.tones.some((tone, i) => tone.some((v, c) => Math.abs(v - (t.tones[i as 0 | 1][c as 0 | 1 | 2])) > 1))
    );
  }

  private draw(): void {
    const { ctx, mood } = this;
    if (!ctx || this.width === 0) return;
    const shape = shapes[mood.material];
    const focus = this.focus ?? { x: this.width / 2, y: this.height / 2 };
    // The squeeze beats like a heart, once a second at most.
    const beat = 0.75 + 0.25 * Math.sin(this.time * Math.PI * 2);
    const view: TunnelView = {
      width: this.width,
      height: this.height,
      x: focus.x,
      y: focus.y,
      dark: mood.theme === "dark",
      tones: this.tones,
      streak: this.streakColor,
      travel: this.travel,
      roll: this.roll,
      twist: this.twist,
      ribs: shape.ribs,
      beams: this.beams,
      beamAngle: this.beamAngle,
      open: this.open,
      outside: [parseHex(mood.outside.tunnel[0]), parseHex(mood.outside.tunnel[1])],
      squeeze: this.squeeze * beat,
    };
    ctx.setTransform(this.ratio, 0, 0, this.ratio, 0, 0);
    ctx.fillStyle = css(this.tones[0]);
    ctx.fillRect(0, 0, this.width, this.height);
    drawTunnel(ctx, view);
    if (!this.still && this.open < 0.5) {
      drawStreaks(ctx, view, this.streaks, Math.round((shape.streaks + mood.level * 9) * (mood.calm ? 0.4 : 1)));
    }
    if (this.gate) drawGate(ctx, view, this.gate.z, this.gate.color);
    drawBlades(ctx, view);
    for (const p of this.particles) drawParticle(ctx, p);
    for (const c of this.chunks) drawChunk(ctx, c);
  }
}
