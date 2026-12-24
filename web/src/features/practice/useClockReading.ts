import { useEffect, useState } from "react";
import { useDirector } from "./effects/director-context";
import { remaining, type Clock } from "./game/clock";
import { tension, worth } from "./game/score";

interface Reading {
  worth: number;
  /** The speed points still have their full value. */
  full: boolean;
  /** Whole seconds left. */
  seconds: number;
}

/** Reads the clock with every frame that is painted, so a hidden page costs nothing. */
export function useClockReading(clock: Clock | null): Reading | null {
  const director = useDirector();
  const [reading, setReading] = useState<Reading | null>(null);
  useEffect(() => {
    if (!clock) return;
    let frame = 0;
    const read = () => {
      const left = remaining(clock, performance.now());
      const next = { worth: worth(clock, left), full: left > clock.limitMs - clock.fullSpeedMs, seconds: Math.ceil(left / 1000) };
      setReading((old) => (old?.worth === next.worth && old.full === next.full && old.seconds === next.seconds ? old : next));
      director.setTension(tension(clock.limitMs, left));
      if (left > 0) frame = requestAnimationFrame(read);
    };
    frame = requestAnimationFrame(read);
    return () => {
      cancelAnimationFrame(frame);
      director.setTension(0);
    };
  }, [clock, director]);
  return clock ? reading : null;
}
