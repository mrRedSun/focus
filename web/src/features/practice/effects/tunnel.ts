// The tunnel: a rectangular corridor that runs towards its vanishing point,
// drawn as flat bands. Everything is a function of the state passed in.
import type { Material } from "../game/stages";
import { css, mix, type Rgb } from "./color";

export interface TunnelView {
  width: number;
  height: number;
  /** The vanishing point, behind the middle of the wall. */
  x: number;
  y: number;
  dark: boolean;
  tones: readonly [Rgb, Rgb];
  streak: Rgb;
  /** Distance travelled, in bands. */
  travel: number;
  roll: number;
  /** Turn per band, in radians. */
  twist: number;
  ribs: boolean;
  /** Beams of daylight from the end of the tunnel, one per star. */
  beams: number;
  beamAngle: number;
  /** 0 inside the tunnel, 1 outside in the open. */
  open: number;
  outside: readonly [Rgb, Rgb];
  /** 0 to 1: the sides close in. */
  squeeze: number;
}

const ink: Rgb = [23, 19, 13];
const white: Rgb = [255, 255, 255];
const depth = 11;
const focal = 1.5;

type Point = readonly [number, number];

function scaleAt(z: number): number {
  return focal / (focal + z);
}

function polygon(ctx: CanvasRenderingContext2D, points: readonly Point[]): void {
  ctx.beginPath();
  points.forEach(([x, y], i) => {
    if (i === 0) ctx.moveTo(x, y);
    else ctx.lineTo(x, y);
  });
  ctx.closePath();
}

/** The four corners of the corridor at a depth: top left, top right, bottom right, bottom left. */
function cornersAt(v: TunnelView, z: number): Point[] {
  const k = scaleAt(z) * (1.06 + Math.min(1, Math.abs(v.twist) * 9 + Math.abs(v.roll) * 4) * 0.5);
  const a = v.roll + v.twist * z;
  const cos = Math.cos(a) * k;
  const sin = Math.sin(a) * k;
  const at = (x: number, y: number): Point => [v.x + x * cos - y * sin, v.y + x * sin + y * cos];
  return [at(-v.x, -v.y), at(v.width - v.x, -v.y), at(v.width - v.x, v.height - v.y), at(-v.x, v.height - v.y)];
}

// The ceiling is darker and the floor lighter, so the corridor reads as a room.
const faceShade = [0.17, 0.07, -0.06, 0.07];

function toneAt(v: TunnelView, band: number, face: number, z: number): Rgb {
  const shade = faceShade[face] ?? 0;
  const base = v.tones[((band % 2) + 2) % 2 === 0 ? 0 : 1];
  const lit = shade < 0 ? mix(base, white, -shade) : mix(base, ink, shade);
  return mix(lit, ink, Math.min(1, z / depth) ** 0.8 * (v.dark ? 0.78 : 0.4));
}

function drawCorridor(ctx: CanvasRenderingContext2D, v: TunnelView): void {
  const step = Math.floor(v.travel);
  const offset = v.travel - step;
  let near = cornersAt(v, -offset);
  for (let i = 0; i < depth; i++) {
    const z = i - offset;
    const far = cornersAt(v, z + 1);
    for (let f = 0; f < 4; f++) {
      const g = (f + 1) % 4;
      polygon(ctx, [near[f] as Point, near[g] as Point, far[g] as Point, far[f] as Point]);
      const tone = css(toneAt(v, i + step, f, Math.max(0, z)));
      ctx.fillStyle = tone;
      ctx.fill();
      // The same colour on the outline closes the hairline gaps between faces.
      ctx.strokeStyle = tone;
      ctx.lineWidth = 1;
      ctx.stroke();
    }
    if (v.ribs) {
      polygon(ctx, far);
      ctx.strokeStyle = css(ink, 0.2);
      ctx.lineWidth = 26 * scaleAt(z + 1);
      ctx.stroke();
    }
    near = far;
  }
  polygon(ctx, near);
  ctx.fillStyle = css(mix(mix(v.tones[0], ink, v.dark ? 0.8 : 0.42), v.outside[1], Math.min(1, v.beams / 3)));
  ctx.fill();
}

/** Wedges of light from the vanishing point. */
function drawBeams(ctx: CanvasRenderingContext2D, v: TunnelView, count: number, color: string, share: number): void {
  const reach = Math.hypot(v.width, v.height);
  ctx.fillStyle = color;
  for (let i = 0; i < count; i++) {
    const a = v.beamAngle + (i / count) * Math.PI * 2;
    const half = (Math.PI / count) * share;
    polygon(ctx, [
      [v.x, v.y],
      [v.x + Math.cos(a - half) * reach, v.y + Math.sin(a - half) * reach],
      [v.x + Math.cos(a + half) * reach, v.y + Math.sin(a + half) * reach],
    ]);
    ctx.fill();
  }
}

function drawOutside(ctx: CanvasRenderingContext2D, v: TunnelView): void {
  // The hole at the end of the tunnel grows past the edges of the screen.
  const far = cornersAt(v, depth);
  const k = 1 + (v.open ** 2 * 1.3) / scaleAt(depth);
  ctx.save();
  polygon(ctx, far.map(([x, y]): Point => [v.x + (x - v.x) * k, v.y + (y - v.y) * k]));
  ctx.clip();
  ctx.fillStyle = css(v.outside[0]);
  ctx.fillRect(0, 0, v.width, v.height);
  drawBeams(ctx, v, 14, css(v.outside[1]), 0.5);
  ctx.restore();
}

function drawSqueeze(ctx: CanvasRenderingContext2D, v: TunnelView): void {
  const wide = v.squeeze * Math.min(v.width, v.height) * 0.15;
  ctx.fillStyle = css(ink, 0.85);
  ctx.beginPath();
  ctx.rect(0, 0, v.width, v.height);
  // Four blades with a slant, like a gate that shuts.
  const slant = wide * 0.7;
  ctx.moveTo(wide, wide + slant);
  ctx.lineTo(wide + slant, v.height - wide);
  ctx.lineTo(v.width - wide, v.height - wide - slant);
  ctx.lineTo(v.width - wide - slant, wide);
  ctx.closePath();
  ctx.fill("evenodd");
}

export function drawTunnel(ctx: CanvasRenderingContext2D, v: TunnelView): void {
  if (v.open < 1) {
    drawCorridor(ctx, v);
    if (v.beams > 0) drawBeams(ctx, v, Math.round(v.beams) * 2, v.dark ? css(v.outside[1], 0.2) : css(white, 0.26), 0.34);
  }
  if (v.open > 0) drawOutside(ctx, v);
}

export function drawBlades(ctx: CanvasRenderingContext2D, v: TunnelView): void {
  if (v.squeeze > 0.01) drawSqueeze(ctx, v);
}

/** The depth at which a gate appears; it is gone once it has passed the player. */
export const gateStart = 6;
export const gateEnd = -1.1;

/** A coloured frame around the whole corridor that the player flies through. */
export function drawGate(ctx: CanvasRenderingContext2D, v: TunnelView, z: number, color: Rgb): void {
  const outer = cornersAt(v, z);
  const inner = outer.map(([x, y]): Point => [v.x + (x - v.x) * 0.84, v.y + (y - v.y) * 0.84]);
  ctx.beginPath();
  for (const frame of [outer, inner]) {
    frame.forEach(([x, y], i) => {
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    });
    ctx.closePath();
  }
  ctx.fillStyle = css(color, 0.85);
  ctx.fill("evenodd");
}

export interface Streak {
  face: number;
  /** Position across the face, 0 to 1. */
  u: number;
  z: number;
  length: number;
}

export function newStreak(random: () => number, z = depth): Streak {
  return { face: Math.floor(random() * 4), u: random(), z, length: 0.4 + random() * 0.9 };
}

/** Lines along the walls of the corridor that make the speed visible. */
export function drawStreaks(ctx: CanvasRenderingContext2D, v: TunnelView, streaks: readonly Streak[], count: number): void {
  ctx.fillStyle = css(v.streak, v.dark ? 0.5 : 0.65);
  for (const s of streaks.slice(0, count)) {
    const on = (z: number, u: number): Point => {
      const c = cornersAt(v, z);
      const [a, b] = [c[s.face] as Point, c[(s.face + 1) % 4] as Point];
      return [a[0] + (b[0] - a[0]) * u, a[1] + (b[1] - a[1]) * u];
    };
    const width = 0.0045;
    polygon(ctx, [on(s.z, s.u - width), on(s.z, s.u + width), on(s.z + s.length, s.u + width), on(s.z + s.length, s.u - width)]);
    ctx.fill();
  }
}

/** The tunnel of each round: straight, ribbed and bent, spinning. */
export const shapes: Record<Material, { twist: number; ribs: boolean; speed: number; streaks: number }> = {
  brick: { twist: 0, ribs: false, speed: 0.5, streaks: 6 },
  concrete: { twist: 0.045, ribs: true, speed: 0.75, streaks: 14 },
  steel: { twist: 0.12, ribs: true, speed: 1, streaks: 26 },
};
