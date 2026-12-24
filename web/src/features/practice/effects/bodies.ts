// Things that fly: pieces of a broken wall, sparks, confetti and points on
// their way to the score. Each has a step (physics) and a draw function.
import type { Material } from "../game/stages";

export type Random = () => number;

export interface Rect {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface Chunk {
  x: number;
  y: number;
  vx: number;
  vy: number;
  /** Growth per second: the piece comes towards the player. */
  zoom: number;
  scale: number;
  angle: number;
  spin: number;
  tumble: number;
  tumbleSpeed: number;
  age: number;
  life: number;
  /** Corners around the middle of the piece. */
  shape: readonly (readonly [number, number])[];
  /** The middle of the piece on the wall. */
  origin: readonly [number, number];
  texture: HTMLCanvasElement;
  side: string;
  outline: string;
}

/** Cuts a wall into pieces of its material, as corner lists in wall coordinates. */
export function cutWall(width: number, height: number, material: Material, random: Random): [number, number][][] {
  const pieces: [number, number][][] = [];
  if (material === "brick") {
    const rows = 7;
    const h = height / rows;
    const w = width / 5;
    for (let r = 0; r < rows; r++) {
      for (let x = r % 2 === 0 ? 0 : -w / 2; x < width - 1; x += w) {
        const [l, right] = [Math.max(0, x), Math.min(width, x + w)];
        pieces.push([[l, r * h], [right, r * h], [right, (r + 1) * h], [l, (r + 1) * h]]);
      }
    }
    return pieces;
  }
  // Concrete breaks into irregular blocks, steel tears into triangles: a
  // grid with moved inner corners, for steel cut along the diagonals.
  const [cols, rows] = material === "concrete" ? [6, 4] : [5, 4];
  const grid = Array.from({ length: rows + 1 }, (_, r) =>
    Array.from({ length: cols + 1 }, (_, c): [number, number] => [
      (c / cols) * width + (c > 0 && c < cols ? ((random() - 0.5) * 0.7 * width) / cols : 0),
      (r / rows) * height + (r > 0 && r < rows ? ((random() - 0.5) * 0.7 * height) / rows : 0),
    ]),
  );
  for (let r = 0; r < rows; r++) {
    for (let c = 0; c < cols; c++) {
      const corner = (dr: number, dc: number) => grid[r + dr]?.[c + dc] as [number, number];
      const quad = [corner(0, 0), corner(0, 1), corner(1, 1), corner(1, 0)] as const;
      if (material === "concrete") pieces.push([...quad]);
      else if ((r + c) % 2 === 0) pieces.push([quad[0], quad[1], quad[2]], [quad[0], quad[2], quad[3]]);
      else pieces.push([quad[0], quad[1], quad[3]], [quad[1], quad[2], quad[3]]);
    }
  }
  return pieces;
}

export interface Blast {
  rect: Rect;
  texture: HTMLCanvasElement;
  /** Where the answer hit, on the canvas. */
  from: { x: number; y: number };
  material: Material;
  side: string;
  /** 1 for a plain hit, more for a long combo or the last wall. */
  power: number;
}

export function blastWall(b: Blast, random: Random): Chunk[] {
  const kx = b.rect.width / b.texture.width;
  const ky = b.rect.height / b.texture.height;
  const force = Math.max(b.rect.width, 320) * (1.5 + b.power * 0.55);
  return cutWall(b.texture.width, b.texture.height, b.material, random).map((corners) => {
    const cx = corners.reduce((sum, p) => sum + p[0], 0) / corners.length;
    const cy = corners.reduce((sum, p) => sum + p[1], 0) / corners.length;
    const x = b.rect.x + cx * kx;
    const y = b.rect.y + cy * ky;
    const dx = x - b.from.x;
    const dy = y - b.from.y;
    const dist = Math.hypot(dx, dy) || 1;
    // Pieces near the impact leave fastest.
    const speed = force * (0.55 + 0.75 / (1 + (dist / b.rect.width) * 3)) * (0.75 + random() * 0.5);
    return {
      x,
      y,
      vx: (dx / dist) * speed,
      vy: (dy / dist) * speed - force * 0.12,
      zoom: 0.4 + random() * 1.5,
      scale: kx,
      angle: 0,
      spin: (random() - 0.5) * 9,
      tumble: 0,
      tumbleSpeed: (random() - 0.5) * 16,
      age: 0,
      life: 0.6 + random() * 0.35,
      shape: corners.map((p) => [p[0] - cx, p[1] - cy] as const),
      origin: [cx, cy],
      texture: b.texture,
      side: b.side,
      outline: b.side === "transparent" ? "transparent" : "#17130d",
    };
  });
}

/** The pressure wave of a hit: the outline of the wall, running outwards. */
export interface Ring {
  rect: Rect;
  color: string;
  age: number;
}

const ringLife = 0.38;

export function stepRing(r: Ring, dt: number): boolean {
  r.age += dt;
  return r.age < ringLife;
}

export function drawRing(ctx: CanvasRenderingContext2D, r: Ring): void {
  const p = r.age / ringLife;
  const grow = 1 + (1 - (1 - p) ** 3) * 1.3;
  const { x, y, width, height } = r.rect;
  ctx.save();
  ctx.globalAlpha = 1 - p;
  ctx.strokeStyle = r.color;
  ctx.lineWidth = 4 + (1 - p) * Math.min(width, height) * 0.09;
  ctx.strokeRect(x + (width * (1 - grow)) / 2, y + (height * (1 - grow)) / 2, width * grow, height * grow);
  ctx.restore();
}

/** Moves a piece; false once it is gone. */
export function stepChunk(c: Chunk, dt: number): boolean {
  c.age += dt;
  c.vy += 1500 * dt;
  c.x += c.vx * dt;
  c.y += c.vy * dt;
  c.scale *= 1 + c.zoom * dt;
  c.angle += c.spin * dt;
  c.tumble += c.tumbleSpeed * dt;
  return c.age < c.life;
}

function trace(ctx: CanvasRenderingContext2D, shape: Chunk["shape"], dx = 0, dy = 0): void {
  ctx.beginPath();
  shape.forEach(([x, y], i) => {
    if (i === 0) ctx.moveTo(x + dx, y + dy);
    else ctx.lineTo(x + dx, y + dy);
  });
  ctx.closePath();
}

export function drawChunk(ctx: CanvasRenderingContext2D, c: Chunk): void {
  ctx.save();
  ctx.globalAlpha = Math.min(1, ((c.life - c.age) / c.life) * 3);
  ctx.translate(c.x, c.y);
  ctx.rotate(c.angle);
  const facing = Math.cos(c.tumble);
  ctx.scale(c.scale, c.scale * (Math.abs(facing) < 0.12 ? 0.12 : facing));
  ctx.fillStyle = c.side;
  trace(ctx, c.shape, 5, 9);
  ctx.fill();
  trace(ctx, c.shape);
  ctx.fill();
  if (facing > 0) {
    ctx.save();
    ctx.clip();
    ctx.drawImage(c.texture, -c.origin[0], -c.origin[1]);
    ctx.restore();
  }
  ctx.strokeStyle = c.outline;
  ctx.lineWidth = 3;
  ctx.stroke();
  ctx.restore();
}

export interface Particle {
  x: number;
  y: number;
  vx: number;
  vy: number;
  gravity: number;
  /** Share of the speed kept after a second. */
  drag: number;
  size: number;
  /** Height as a share of the width: strips for confetti, squares for sparks. */
  flat: number;
  angle: number;
  spin: number;
  flip: number;
  color: string;
  age: number;
  life: number;
  /** Flies here instead of falling. */
  target?: { x: number; y: number };
}

export function burst(at: { x: number; y: number }, count: number, speed: number, colors: readonly string[], random: Random): Particle[] {
  return Array.from({ length: count }, () => {
    const a = random() * Math.PI * 2;
    const v = speed * (0.3 + random() * 0.9);
    return {
      x: at.x,
      y: at.y,
      vx: Math.cos(a) * v,
      vy: Math.sin(a) * v,
      gravity: 1100,
      drag: 0.12,
      size: 4 + random() * 9,
      flat: 1,
      angle: a,
      spin: (random() - 0.5) * 14,
      flip: 0,
      color: colors[Math.floor(random() * colors.length)] ?? "#fff",
      age: 0,
      life: 0.45 + random() * 0.4,
    };
  });
}

/** A cannon of paper strips from one lower corner. */
export function confetti(from: { x: number; y: number }, direction: 1 | -1, reach: number, count: number, colors: readonly string[], random: Random): Particle[] {
  return Array.from({ length: count }, () => {
    const a = -Math.PI / 2 + direction * (0.12 + random() * 0.75);
    const v = reach * (1.1 + random() * 1.7);
    return {
      x: from.x,
      y: from.y,
      vx: Math.cos(a) * v,
      vy: Math.sin(a) * v,
      gravity: reach * 0.9,
      drag: 0.16,
      size: 9 + random() * 10,
      flat: 0.55,
      angle: random() * Math.PI,
      spin: (random() - 0.5) * 7,
      flip: 5 + random() * 9,
      color: colors[Math.floor(random() * colors.length)] ?? "#fff",
      age: 0,
      life: 2.4 + random() * 1.4,
    };
  });
}

/** Sparks that swarm out and then into a target. */
export function swarm(from: { x: number; y: number }, target: { x: number; y: number }, count: number, colors: readonly string[], random: Random): Particle[] {
  const speed = Math.hypot(target.x - from.x, target.y - from.y);
  return burst(from, count, speed * 1.1 + 200, colors, random).map((p) => ({ ...p, gravity: 0, target, life: 0.42 + random() * 0.22 }));
}

export function stepParticle(p: Particle, dt: number): boolean {
  p.age += dt;
  if (p.target) {
    // Arrive exactly at the end of the life: steer harder the closer it is.
    const left = Math.max(dt, p.life - p.age);
    const pull = Math.min(1, (p.age / p.life) ** 2 * 1.4);
    p.vx += ((p.target.x - p.x) / left - p.vx) * pull;
    p.vy += ((p.target.y - p.y) / left - p.vy) * pull;
  } else {
    p.vy += p.gravity * dt;
    const keep = p.drag ** dt;
    p.vx *= keep;
    p.vy *= keep;
  }
  p.x += p.vx * dt;
  p.y += p.vy * dt;
  p.angle += p.spin * dt;
  return p.age < p.life;
}

export function drawParticle(ctx: CanvasRenderingContext2D, p: Particle): void {
  ctx.save();
  ctx.globalAlpha = Math.min(1, ((p.life - p.age) / p.life) * 3);
  ctx.translate(p.x, p.y);
  ctx.rotate(p.angle);
  const turn = p.flip === 0 ? 1 : Math.cos(p.age * p.flip);
  const height = p.size * p.flat * Math.max(0.1, Math.abs(turn));
  ctx.fillStyle = p.color;
  ctx.fillRect(-p.size / 2, -height / 2, p.size, height);
  ctx.restore();
}
