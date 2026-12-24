import { useEffect, useLayoutEffect, useMemo, useRef, type CSSProperties, type ReactNode } from "react";
import type { SceneLevel } from "../game/run";
import type { Material } from "../game/stages";
import type { Director } from "../effects/director";
import { DirectorContext } from "../effects/director-context";
import { outsidePalette, tunnelPalette } from "../effects/palettes";
import { Scene, type Mood } from "../effects/scene";
import { useMedia } from "../effects/useMedia";

export interface StageProps {
  director: Director;
  reduced: boolean;
  level: SceneLevel;
  material: Material;
  stars: number;
  running: boolean;
  calm: boolean;
  open: boolean;
  children: ReactNode;
}

/** The coloured, moving space every screen of the game stands in. */
export function ArcadeStage({ director, reduced, level, material, stars, running, calm, open, children }: StageProps) {
  const theme = useMedia("(prefers-color-scheme: dark)") ? "dark" : "light";
  const canvas = useRef<HTMLCanvasElement>(null);
  const shaking = useRef<HTMLDivElement>(null);
  const mood = useMemo((): Mood => {
    const outside = outsidePalette(theme);
    return { theme, palette: open ? outside : tunnelPalette(theme, level), outside, level, material, stars, running, calm, open };
  }, [theme, level, material, stars, running, calm, open]);

  const firstMood = useRef(mood);
  useLayoutEffect(() => {
    if (!canvas.current || !shaking.current) return;
    return director.attach(new Scene(canvas.current, firstMood.current, reduced), shaking.current);
  }, [director, reduced]);

  useEffect(() => {
    firstMood.current = mood;
    director.setMood(mood);
  }, [director, mood]);

  const { palette } = mood;
  const colors = {
    "--ar-tunnel": palette.tunnel[0],
    "--ar-text": palette.text,
    "--ar-wall": palette.wall,
    "--ar-ink": palette.ink,
    "--ar-accent": palette.accent,
  } as CSSProperties;

  return (
    <DirectorContext value={director}>
      <div className="arcade" style={colors} data-theme={theme} data-level={level} data-calm={calm} data-open={open}>
        <div ref={shaking} className="ar-shaking">
          <canvas ref={canvas} className="ar-canvas" aria-hidden />
          {children}
        </div>
      </div>
    </DirectorContext>
  );
}
