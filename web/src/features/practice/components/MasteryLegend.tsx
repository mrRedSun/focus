import { cn } from "@/lib/utils";
import { levels } from "../game/mastery";
import { levelLabels, levelStyles } from "./levels";

export function MasteryLegend() {
  return (
    <ul className="flex flex-wrap justify-center gap-3 text-xs text-muted-foreground" aria-label="Legend">
      {levels.toReversed().map((l) => (
        <li key={l} className="flex items-center gap-1.5">
          <span className={cn("inline-block size-3 rounded-sm", levelStyles[l])} aria-hidden />
          {levelLabels[l]}
        </li>
      ))}
    </ul>
  );
}
