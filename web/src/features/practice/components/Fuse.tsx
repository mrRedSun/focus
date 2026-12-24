import { useEffect, useRef } from "react";
import { dropAt, remaining, type Clock } from "../game/clock";
import { BlockText } from "./BlockText";

interface Props {
  clock: Clock | null;
  limitMs: number;
  fullSpeedMs: number;
  points: number;
  /** The speed points have not started to fall. */
  full: boolean;
}

/**
 * The top of the wall: what it is worth right now, burning down with the
 * clock. It burns from the right; the first part is marked: until the fire
 * has passed it, speed pays in full, then the worth starts to fall.
 */
export function Fuse({ clock, limitMs, fullSpeedMs, points, full }: Props) {
  const drop = 1 - dropAt({ limitMs, fullSpeedMs });
  const burnt = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = burnt.current;
    if (!clock || !el || typeof el.animate !== "function") return;
    const burn = el.animate([{ transform: "translateX(100%)" }, { transform: "none" }], { duration: clock.limitMs, fill: "both" });
    burn.currentTime = clock.limitMs - remaining(clock, performance.now());
    return () => { burn.cancel(); };
  }, [clock]);
  return (
    <div className="ar-fuse" data-painted data-full={full} role="timer" aria-label={`${String(limitMs / 1000)} seconds, up to 100 points`}>
      <div className="ar-fuse-track">
        {fullSpeedMs > 0 && (
          <div className="ar-fuse-full" style={{ left: `${String(drop * 100)}%` }}>
            Full bonus
          </div>
        )}
        <div ref={burnt} className="ar-fuse-burnt" />
      </div>
      <BlockText className="ar-fuse-worth">{`+${String(points)}`}</BlockText>
    </div>
  );
}
