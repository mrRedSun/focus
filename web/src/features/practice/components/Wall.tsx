import { useEffect, useRef, type ReactNode, type Ref } from "react";
import { cracks } from "../effects/cracks";
import { dropAt, remaining, type Clock } from "../game/clock";
import type { Material } from "../game/stages";

interface Props {
  children: ReactNode;
  /** The band across the top. */
  top: ReactNode;
  material: Material;
  /** The number of the question: a new wall arrives when it changes. */
  seq: number;
  clock: Clock | null;
  /** Where the wall stands without a running clock. */
  stand: "far" | "middle" | "near";
  cracked: number;
  last: boolean;
  /** The part that is hit and shakes. */
  hitRef: Ref<HTMLDivElement>;
}

const farScale = 0.76;
/** Where it has crept to when the speed points start to fall. */
const chargeScale = 0.81;

/**
 * A wall in the tunnel. Its distance is the clock: it creeps while speed pays
 * in full, then charges, and at zero it reaches the player.
 */
export function Wall({ children, top, material, seq, clock, stand, cracked, last, hitRef }: Props) {
  const approach = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = approach.current;
    if (!clock || !el || typeof el.animate !== "function" || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const drive = el.animate([
      { transform: `scale(${String(farScale)})` },
      { transform: `scale(${String(chargeScale)})`, offset: dropAt(clock), easing: "cubic-bezier(.4,.2,.8,.7)" },
      { transform: "scale(1)" },
    ], {
      duration: clock.limitMs,
      fill: "both",
    });
    drive.currentTime = clock.limitMs - remaining(clock, performance.now());
    return () => { drive.cancel(); };
  }, [clock]);

  return (
    <div ref={approach} className="ar-approach" data-stand={stand}>
      <div ref={hitRef} className="ar-hit">
        <div key={seq} className="ar-wall" data-material={material} data-last={last}>
          <svg className="ar-cracks" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden>
            {cracks(seq, cracked * 3).map((d) => (
              <path key={d} d={d} />
            ))}
          </svg>
          {top}
          <div className="ar-face">{children}</div>
        </div>
      </div>
    </div>
  );
}
