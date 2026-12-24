import type { ComponentType, Ref } from "react";
import type { QuestionKind, Round } from "../api";
import type { Miss } from "../game/session";
import { ChoiceAnswer } from "./ChoiceAnswer";
import { ChoiceFace } from "./ChoiceFace";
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
  /** Sends the draft, or the given answer at once. False when it is not taken: nothing should react. */
  onSubmit: (answer?: string) => boolean;
  /** Set while this question, just missed, is shown with its right answer. */
  miss: Miss | null;
  /** The question is on the wall; before that nothing may give it away. */
  ready: boolean;
}

export interface QuestionParts {
  Face: ComponentType<FaceProps>;
  Answer: ComponentType<AnswerProps>;
  /** How large the wall is at the far end of the tunnel. */
  farScale: number;
  /** How long a missed wall stays to be read; any key or tap goes on. */
  readMs: number;
}

/** What is exchangeable on the play screen, for each kind of question. */
const parts: Record<QuestionKind, QuestionParts> = {
  number: { Face: NumberFace, Answer: NumberAnswer, farScale: 0.76, readMs: 2000 },
  // Its clocks are short, so it starts close enough to see a flag at once.
  choice: { Face: ChoiceFace, Answer: ChoiceAnswer, farScale: 0.86, readMs: 2800 },
};

export function questionParts(question: Round): QuestionParts {
  return parts[question.kind || "number"];
}
