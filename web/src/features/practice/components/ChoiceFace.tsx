import { BlockLines } from "./BlockLines";
import type { FaceProps } from "./questions";

/** The flag, hung on the wall. After a miss its country stands below it. */
function FlagFace({ image, solution, slotRef }: { image: string } & Pick<FaceProps, "solution" | "slotRef">) {
  return (
    <div className="ar-place" data-solved={solution !== null}>
      <div ref={slotRef} className="ar-flag" data-painted>
        <img src={image} alt="The flag in question" decoding="sync" draggable={false} />
      </div>
      {solution !== null && (
        <BlockLines className="ar-solution" width={94} height={22}>
          {solution}
        </BlockLines>
      )}
    </div>
  );
}

/** The country, with a slot below it that the capital is hammered into. */
function CapitalFace({ question, draft, solution, slotRef }: FaceProps) {
  const text = solution ?? draft;
  return (
    <div className="ar-place">
      <BlockLines width={90} height={42}>
        {question.prompt}
      </BlockLines>
      <div ref={slotRef} className="ar-slot" data-painted data-solved={solution !== null}>
        <BlockLines key={text} className={text ? "ar-solution" : "ar-slot-empty"} width={80} height={text ? 24 : 12}>
          {text || "Capital?"}
        </BlockLines>
      </div>
    </div>
  );
}

export function ChoiceFace(props: FaceProps) {
  const { image } = props.question;
  return image === null ? <CapitalFace {...props} /> : <FlagFace {...props} image={image} />;
}
