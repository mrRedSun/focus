import { BlockText } from "./BlockText";
import type { FaceProps } from "./questions";

/** "7 × 8" with a slot below it that the digits are hammered into. */
export function NumberFace({ question, draft, solution, slotRef }: FaceProps) {
  const text = solution ?? draft;
  return (
    <div className="ar-sum">
      <BlockText className="ar-sum-prompt">{question.prompt}</BlockText>
      <div ref={slotRef} className="ar-sum-slot" data-painted data-solved={solution !== null}>
        {/* Each digit lands on its own, so only the new one moves. */}
        {Array.from(text, (d, i) => (
          <BlockText key={solution === null ? i : `solution-${String(i)}`} className="ar-digit">
            {d}
          </BlockText>
        ))}
      </div>
    </div>
  );
}
