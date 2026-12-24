import { useEffect, useRef } from "react";
import { useDirector } from "../effects/director-context";
import { Keypad } from "./Keypad";
import type { AnswerProps } from "./questions";

const maxDigits = 4;

/** Typed digits: a hidden field for the keyboard and a number pad for fingers. */
export function NumberAnswer({ question, draft, onDraft, onSubmit }: AnswerProps) {
  const director = useDirector();
  const input = useRef<HTMLInputElement>(null);
  const pad = useRef<HTMLDivElement>(null);

  useEffect(() => {
    input.current?.focus({ preventScroll: true });
  }, [question.seq]);

  // A click beside the keys takes the focus away; the next key brings it back.
  useEffect(() => {
    const refocus = () => {
      if (document.activeElement === document.body) input.current?.focus({ preventScroll: true });
    };
    window.addEventListener("keydown", refocus);
    return () => { window.removeEventListener("keydown", refocus); };
  }, []);

  const change = (text: string) => {
    const digits = text.replace(/\D/g, "").slice(0, maxDigits);
    if (digits !== draft) onDraft(digits);
  };

  const keyNames: Partial<Record<string, string>> = { Enter: "OK", Backspace: "Delete" };

  return (
    <form
      className="ar-answer"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit();
      }}
    >
      <input
        ref={input}
        className="ar-input"
        name="answer"
        value={draft}
        onChange={(e) => { change(e.target.value); }}
        onKeyDown={(e) => {
          director.press(pad.current?.querySelector(`[data-key="${CSS.escape(keyNames[e.key] ?? e.key)}"] span`) ?? null);
        }}
        inputMode="none"
        enterKeyHint="go"
        autoComplete="off"
        aria-label={`Answer to ${question.prompt}`}
      />
      <Keypad
        ref={pad}
        onDigit={(d) => { change(draft + d); }}
        onBackspace={() => { change(draft.slice(0, -1)); }}
        onSubmit={() => { onSubmit(); }}
      />
    </form>
  );
}
