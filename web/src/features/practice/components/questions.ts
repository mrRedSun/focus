import type { ComponentType, Ref } from "react";
import type { Round } from "../api";
import { NumberAnswer } from "./NumberAnswer";
import { NumberFace } from "./NumberFace";

/** What is written on the wall. Block texts and images in it break apart with the wall. */
export interface FaceProps {
  question: Round;
  /** The answer so far. */
  draft: string;
  /** The right answer, while a missed question is shown. */
  solution: string | null;
  /** Where the answer appears: the hammer hits here. */
  slotRef: Ref<HTMLDivElement>;
}

/** The control below or beside the wall. */
export interface AnswerProps {
  question: Round;
  draft: string;
  /** Changes the answer without sending it. */
  onDraft: (draft: string) => void;
  /** Sends the draft, or the given answer at once. */
  onSubmit: (answer?: string) => void;
}

export interface QuestionParts {
  Face: ComponentType<FaceProps>;
  Answer: ComponentType<AnswerProps>;
}

const typedNumber: QuestionParts = { Face: NumberFace, Answer: NumberAnswer };

/** The two exchangeable parts of the play screen, for each kind of question. */
const parts: Partial<Record<Round["kind"], QuestionParts>> = { number: typedNumber };

export function questionParts(question: Round): QuestionParts {
  return parts[question.kind] ?? typedNumber;
}
