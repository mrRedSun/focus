import { useEffect, useState } from "react";

/** From 0 to 1 over the given time, for numbers that count up; 1 at once when motion is reduced. */
export function useReveal(durationMs: number, reduced: boolean): number {
  const [progress, setProgress] = useState(0);
  useEffect(() => {
    if (reduced) return;
    let frame = 0;
    let start: number | null = null;
    const step = (now: number) => {
      start ??= now;
      const p = Math.min(1, (now - start) / durationMs);
      setProgress(p);
      if (p < 1) frame = requestAnimationFrame(step);
    };
    frame = requestAnimationFrame(step);
    return () => { cancelAnimationFrame(frame); };
  }, [durationMs, reduced]);
  return reduced ? 1 : progress;
}
