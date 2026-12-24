import type { Round } from "../api";
import { BlockText } from "./BlockText";

/** What was missed, still in sight while the next question is played. */
export function Reminder({ question, expected }: { question: Round; expected: string }) {
  if (question.kind === "number") {
    return (
      <div className="ar-reminder">
        <BlockText>{`${question.prompt} = ${expected}`}</BlockText>
      </div>
    );
  }
  return (
    <p className="ar-reminder ar-reminder-names">
      {question.image ? <img src={question.image} alt="" /> : <span>{question.prompt}</span>}
      <b>{expected}</b>
    </p>
  );
}
