import { Check, X } from "lucide-react";
import { useEffect, useEffectEvent, useRef, type CSSProperties } from "react";
import { useDirector } from "../effects/director-context";
import { optionScale } from "../game/input";
import type { Miss } from "../game/session";
import { questionText } from "../game/words";
import type { AnswerProps } from "./questions";
import { usePress } from "./usePress";

type State = "open" | "taken" | "right" | "wrong" | "rest";

function stateOf(option: string, draft: string, miss: Miss | null): State {
  if (miss) return option === miss.expected ? "right" : option === miss.given ? "wrong" : "rest";
  return option === draft ? "taken" : "open";
}

function Option({ number, text, state, onPress }: { number: number; text: string; state: State; onPress: () => void }) {
  return (
    <button type="button" className="ar-key ar-option" data-key={number} data-state={state} aria-keyshortcuts={String(number)} {...usePress(onPress)}>
      <span>
        <kbd aria-hidden>{state === "right" ? <Check /> : state === "wrong" ? <X /> : number}</kbd>
        <b>{text}</b>
      </span>
    </button>
  );
}

/** Four slabs: one tap, or its number on the keyboard, is the answer. */
export function ChoiceAnswer({ question, draft, miss, ready, onSubmit }: AnswerProps) {
  const director = useDirector();
  const group = useRef<HTMLDivElement>(null);
  const { options } = question;

  // After a product the focus was in its field, which is gone.
  useEffect(() => {
    group.current?.focus({ preventScroll: true });
  }, []);

  const choose = (i: number) => {
    const option = options[i];
    if (option !== undefined && onSubmit(option)) director.choose(group.current?.querySelectorAll(".ar-option > span")[i] ?? null);
  };
  const onKey = useEffectEvent((e: KeyboardEvent) => {
    if (e.repeat || e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented) return;
    if (/^[1-4]$/.test(e.key)) choose(Number(e.key) - 1);
    else if (miss && e.key === "Enter" && e.target === group.current) onSubmit();
  });
  useEffect(() => {
    const listen = (e: KeyboardEvent) => { onKey(e); };
    window.addEventListener("keydown", listen);
    return () => { window.removeEventListener("keydown", listen); };
  }, []);

  return (
    <div
      ref={group}
      className="ar-answer ar-options"
      role="group"
      aria-label={questionText(question)}
      tabIndex={-1}
      data-ready={ready}
      style={{ "--ar-fit": optionScale(options) } as CSSProperties}
    >
      {options.map((text, i) => (
        // By place, so the keyboard focus stays where it is from question to question.
        <Option key={i} number={i + 1} text={text} state={stateOf(text, draft, miss)} onPress={() => { choose(i); }} />
      ))}
    </div>
  );
}
