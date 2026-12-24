import { useEffect, useRef, type CSSProperties, type ReactNode, type Ref } from "react";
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
  /** How large it is at the far end; a picture has to be seen from there. */
  farScale?: number;
  cracked: number;
  last: boolean;
  /** The part that is hit and shakes. */
  hitRef: Ref<HTMLDivElement>;
}

/** How much it has grown when the speed points start to fall. */
const creep = 0.05;

/**
 * A wall in the tunnel. Its distance is the clock: it creeps while speed pays
 * in full, then charges, and at zero it reaches the player.
 */
export function Wall({ children, top, material, seq, clock, stand, farScale = 0.76, cracked, last, hitRef }: Props) {
  const approach = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = approach.current;
    if (!clock || !el || typeof el.animate !== "function" || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const drop = dropAt(clock);
    const drive = el.animate([
      ...(drop > 0 ? [{ transform: `scale(${String(farScale)})` }] : []),
      { transform: `scale(${String(farScale + (drop > 0 ? creep : 0))})`, offset: drop, easing: "cubic-bezier(.4,.2,.8,.7)" },
      { transform: "scale(1)" },
    ], {
      duration: clock.limitMs,
      fill: "both",
    });
    drive.currentTime = clock.limitMs - remaining(clock, performance.now());
    return () => { drive.cancel(); };
  }, [clock, farScale]);

  return (
    <div ref={approach} className="ar-approach" data-stand={stand} style={{ "--ar-far": farScale } as CSSProperties}>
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
