import { useEffect, useRef, useState } from "react";
import { FieldError } from "@/components/form/FieldError";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import { ApiError } from "@/lib/api/client";
import type { AnswerResult, Round } from "../api";
import { useAbandon, useAnswer } from "../queries";
import { Keypad } from "./Keypad";

interface Props {
  round: Round;
  /** Called with the final answer once the round is won. */
  onWon: (res: AnswerResult) => void;
  /** Called when the round can no longer be played here (expired, answered elsewhere, abandoned). */
  onLost: (message: string) => void;
}

interface Feedback {
  correct: boolean;
  prompt: string;
  expected: number;
}

/** One round: a question at a time, typed or tapped answers, no timer. */
export function RoundPlay({ round: initial, onWon, onLost }: Props) {
  const [round, setRound] = useState(initial);
  const [typed, setTyped] = useState("");
  const [feedback, setFeedback] = useState<Feedback | null>(null);
  const [error, setError] = useState<string | undefined>();
  const answer = useAnswer();
  const abandon = useAbandon();
  const input = useRef<HTMLInputElement>(null);

  useEffect(() => {
    input.current?.focus();
  }, [round.seq]);

  const submit = async () => {
    if (typed === "" || answer.isPending) return;
    setError(undefined);
    try {
      const res = await answer.mutateAsync({ id: round.id, seq: round.seq, answer: typed });
      setTyped("");
      setFeedback({ correct: res.correct, prompt: res.prompt, expected: res.expected });
      if (res.won) {
        onWon(res);
        return;
      }
      setRound(res.round);
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        onLost(err.message);
        return;
      }
      setError(err instanceof Error ? err.message : "Could not send the answer");
    }
  };

  const digit = (d: string) => {
    setTyped((t) => (t.length < 4 ? t + d : t));
    input.current?.focus();
  };

  return (
    <div className="space-y-5">
      <div className="space-y-1.5">
        <div className="flex justify-between text-sm text-muted-foreground">
          <span>
            {round.correct} of {round.total} right
          </span>
          {round.retry > 0 && <span>{round.retry} to try again</span>}
        </div>
        <Progress value={(round.correct / round.total) * 100} aria-label="Round progress" />
        <p className="text-xs text-muted-foreground">{round.rewarded ? "Winning this round earns a break." : "Practice round: no break to earn."}</p>
      </div>

      <div aria-live="polite" className="min-h-6 text-center text-sm">
        {feedback &&
          (feedback.correct ? (
            <span className="font-medium text-emerald-700 dark:text-emerald-400">Right!</span>
          ) : (
            <span className="font-medium text-red-700 dark:text-red-400">
              {feedback.prompt} = {feedback.expected}. It comes back later.
            </span>
          ))}
      </div>

      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <label htmlFor="answer" className="block text-center text-5xl font-semibold tracking-tight tabular-nums sm:text-6xl">
          {round.prompt} =
        </label>
        <input
          ref={input}
          id="answer"
          name="answer"
          value={typed}
          onChange={(e) => { setTyped(e.target.value.replace(/\D/g, "").slice(0, 4)); }}
          inputMode="none"
          autoComplete="off"
          aria-label={`Answer to ${round.prompt}`}
          className="mx-auto block h-16 w-40 rounded-md border bg-background text-center text-4xl font-semibold tabular-nums outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
        />
        <FieldError message={error} />
      </form>
      <Keypad onDigit={digit} onBackspace={() => { setTyped((t) => t.slice(0, -1)); }} onSubmit={() => void submit()} disabled={answer.isPending} />
      <div className="text-center">
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            void abandon.mutateAsync(round.id).finally(() => { onLost("Round given up."); });
          }}
        >
          Give up this round
        </Button>
      </div>
    </div>
  );
}
