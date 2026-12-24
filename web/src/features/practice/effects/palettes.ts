import type { GameName } from "../api";
import type { SceneLevel } from "../game/run";

export type Theme = "light" | "dark";

/**
 * The colours of one scene. The two tunnel tones are close in luminance on
 * purpose, and never a saturated red: they pass the eye quickly and would
 * flash otherwise.
 */
export interface Palette {
  tunnel: readonly [string, string];
  /** Text placed straight on the tunnel. */
  text: string;
  /** The face of the wall, and what is written on it. */
  wall: string;
  ink: string;
  /** The typed answer on the wall. */
  accent: string;
  /** Streaks, sparks and confetti. */
  sparks: readonly string[];
}

const ink = "#17130d";
const cream = "#fff1d0";

const light: readonly Palette[] = [
  { tunnel: ["#5fa3ff", "#5096f8"], text: ink, wall: "#ffd23f", ink, accent: "#1a3fc4", sparks: ["#ffffff", "#ffd23f", "#1a3fc4"] },
  { tunnel: ["#34d39c", "#29c48e"], text: ink, wall: "#fff3d6", ink, accent: "#00614a", sparks: ["#ffffff", "#fff3d6", "#ffd23f"] },
  { tunnel: ["#ff9a3a", "#f68c26"], text: ink, wall: "#fff06a", ink, accent: "#b23500", sparks: ["#ffffff", "#fff06a", "#d7380f"] },
  { tunnel: ["#ff7480", "#f76571"], text: ink, wall: "#d2fff2", ink, accent: "#b00f3f", sparks: ["#ffffff", "#d2fff2", "#ffe045"] },
  { tunnel: ["#ffdd33", "#f7d01c"], text: ink, wall: ink, ink: "#ffe34f", accent: "#ff8a5c", sparks: ["#ffffff", "#ff4d2e", ink] },
];

const dark: readonly Palette[] = [
  { tunnel: ["#163a86", "#1b4295"], text: cream, wall: "#ffc933", ink, accent: "#1a3fc4", sparks: ["#8fb8ff", "#ffc933", cream] },
  { tunnel: ["#065647", "#086353"], text: cream, wall: "#ffe9b8", ink, accent: "#00614a", sparks: ["#4be0b0", "#ffe9b8", "#ffc933"] },
  { tunnel: ["#7d4610", "#8a4e13"], text: cream, wall: "#ffd84a", ink, accent: "#a82f00", sparks: ["#ffa14d", "#ffd84a", cream] },
  { tunnel: ["#801d52", "#8e225c"], text: cream, wall: "#c4f7e8", ink, accent: "#b00f3f", sparks: ["#ff8093", "#c4f7e8", "#ffd84a"] },
  { tunnel: ["#1d170c", "#2b2110"], text: cream, wall: "#ffe045", ink, accent: "#b32600", sparks: ["#ffe045", "#ff6a3d", cream] },
];

const outside: Record<Theme, Palette> = {
  light: { tunnel: ["#ffd84a", "#ffe071"], text: ink, wall: "#fffaf0", ink, accent: "#b23500", sparks: ["#ff4d2e", "#1a3fc4", "#00a37a", "#ffffff", "#ff8f95"] },
  dark: { tunnel: ["#864a0c", "#96550f"], text: cream, wall: "#ffe045", ink, accent: "#a82f00", sparks: ["#ffe045", "#ff8093", "#4be0b0", "#8fb8ff", cream] },
};

/** The wall of each game in the picker, and its sign in a mixed game. */
export const gameColors: Record<GameName, string> = { multiplication: "#ffd23f", flags: "#ffa08f", capitals: "#7df0c0", mixed: "#fff3d6" };

/** The tunnel at a combo level. */
export function tunnelPalette(theme: Theme, level: SceneLevel): Palette {
  return (theme === "dark" ? dark : light)[level] as Palette;
}

/** The daylight behind the last wall. */
export function outsidePalette(theme: Theme): Palette {
  return outside[theme];
}
