import type { Level } from "../api";

export const levelStyles: Record<Level, string> = {
  new: "bg-muted text-muted-foreground",
  learning: "bg-red-200 text-red-950 dark:bg-red-900/70 dark:text-red-50",
  good: "bg-amber-200 text-amber-950 dark:bg-amber-800/70 dark:text-amber-50",
  mastered: "bg-emerald-300 text-emerald-950 dark:bg-emerald-700 dark:text-emerald-50",
};

export const levelLabels: Record<Level, string> = { new: "Not asked yet", learning: "Learning", good: "Good", mastered: "Mastered" };
