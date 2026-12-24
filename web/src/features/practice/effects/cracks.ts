/** A small repeatable random source, so a crack stays where it is between renders. */
function seeded(seed: number): () => number {
  let s = (seed * 7919 + 17) % 2147483647;
  return () => {
    s = (s * 16807) % 2147483647;
    return s / 2147483647;
  };
}

/**
 * Cracks that run outwards from the answer in a 100 × 100 box. Crack i is the
 * same for every count, so more digits add cracks and never move them.
 */
export function cracks(seed: number, count: number): string[] {
  const random = seeded(seed);
  return Array.from({ length: count }, (_, i) => {
    let angle = ((i * 0.38 + random() * 0.2) % 1) * Math.PI * 2;
    let x = 50 + Math.cos(angle) * 17;
    let y = 72 + Math.sin(angle) * 12;
    let d = `M${x.toFixed(1)} ${y.toFixed(1)}`;
    for (let step = 0; step < 5; step++) {
      angle += (random() - 0.5) * 1.5;
      const length = 6 + random() * 9;
      x += Math.cos(angle) * length;
      y += Math.sin(angle) * length;
      d += `L${x.toFixed(1)} ${y.toFixed(1)}`;
    }
    return d;
  });
}
