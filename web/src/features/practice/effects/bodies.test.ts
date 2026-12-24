import type { Material } from "../game/stages";
import { cutWall, stepParticle, swarm } from "./bodies";

/** A repeatable stand-in for Math.random. */
function seeded(seed = 1) {
  let s = seed;
  return () => {
    s = (s * 16807) % 2147483647;
    return s / 2147483647;
  };
}

function area(p: readonly (readonly [number, number])[]) {
  return Math.abs(p.reduce((sum, [x, y], i) => {
    const [nx, ny] = p[(i + 1) % p.length] ?? [0, 0];
    return sum + x * ny - nx * y;
  }, 0) / 2);
}

it.each<Material>(["brick", "concrete", "steel"])("cuts a %s wall without gaps or overlaps", (material) => {
  const pieces = cutWall(600, 400, material, seeded());
  expect(pieces.length).toBeGreaterThan(20);
  expect(pieces.reduce((sum, p) => sum + area(p), 0)).toBeCloseTo(600 * 400, 0);
});

it("brings every spark of a swarm to its target", () => {
  const target = { x: 500, y: 20 };
  for (const p of swarm({ x: 200, y: 400 }, target, 20, ["#fff"], seeded())) {
    while (stepParticle(p, 1 / 60));
    expect(Math.hypot(p.x - target.x, p.y - target.y)).toBeLessThan(40);
  }
});
