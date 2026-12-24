import type { AnswerResult, Round } from "../api";
import { advance, callout, newRun, type Callout, type Run } from "./run";

/** The question that was just missed, kept on screen until the next answer. */
export interface Miss {
  prompt: string;
  given: string;
  expected: string;
  /** The combo this mistake ended. */
  endedCombo: number;
  /** The same question is asked again right away (it was the last one left). */
  again: boolean;
}

export interface PlaySession {
  phase: "play";
  round: Round;
  run: Run;
  /** When the round started here; null for one continued from earlier. */
  startedAt: number | null;
  callout: Callout | null;
  miss: Miss | null;
}

export interface WinSession {
  phase: "win";
  result: AnswerResult;
  bestCombo: number;
  misses: number;
  /** Null when the start was not seen, so the time would be wrong. */
  tookMs: number | null;
}

export type Session = PlaySession | WinSession;

export function startSession(round: Round, now: number): PlaySession {
  return { phase: "play", round, run: newRun, startedAt: now, callout: null, miss: null };
}

/** Continues a round that was started earlier or on another screen. */
export function resumeSession(round: Round): PlaySession {
  return { phase: "play", round, run: newRun, startedAt: null, callout: null, miss: null };
}

export function answerSession(s: PlaySession, result: AnswerResult, given: string, tookMs: number, now: number): Session {
  const run = advance(s.run, result);
  if (result.won) {
    return {
      phase: "win",
      result,
      bestCombo: run.best,
      misses: result.round.wrong,
      tookMs: s.startedAt === null ? null : now - s.startedAt,
    };
  }
  return {
    ...s,
    round: result.round,
    run,
    callout: result.correct ? callout(s.run, run, result.prompt, tookMs) : null,
    miss: result.correct
      ? null
      : {
          prompt: result.prompt,
          given,
          expected: String(result.expected),
          endedCombo: s.run.combo,
          again: result.round.prompt === result.prompt,
        },
  };
}

/** One question short of the win. */
export function isLast(round: Round): boolean {
  return round.correct === round.total - 1;
}

/** The current question was missed before in this round. */
export function isSecondChance(s: PlaySession): boolean {
  return s.run.toFix.includes(s.round.prompt);
}

export function missNote(miss: Miss): string {
  return miss.again ? "Here it is again: fix it now." : "It comes back later: your chance to fix it.";
}

/** The one sentence a screen reader hears after an answer. The win is read from its heading. */
export function announcement(s: Session | null): string {
  if (s?.phase !== "play") return "";
  const next = `${isLast(s.round) ? "Last question" : "Next"}: ${s.round.prompt}`;
  if (s.miss) return `Not quite. ${s.miss.prompt} = ${s.miss.expected}. ${missNote(s.miss)} ${next}`;
  if (s.callout) {
    const combo = s.run.combo > 1 ? ` ${String(s.run.combo)} in a row.` : "";
    return `Right!${combo} ${next}`;
  }
  return "";
}
