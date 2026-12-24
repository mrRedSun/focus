import type { AnswerResult, GameResult, Round, StarStep } from "../api";
import { advance, callout, newRun, type Callout, type Run } from "./run";
import { isQuick, starProgress } from "./score";
import { answerText, questionText } from "./words";

/** A right answer, as the screen reacts to it. */
export interface Hit {
  kind: "hit";
  /** The question as it was asked. */
  question: Round;
  callout: Callout;
  points: number;
  speedPoints: number;
}

/** A wrong answer or a clock that ran out. */
export interface Miss {
  kind: "miss";
  /** The question as it was asked. */
  question: Round;
  /** Empty when nothing was answered in time. */
  given: string;
  expected: string;
  timedOut: boolean;
  /** The combo this mistake ended. */
  endedCombo: number;
  /** The same question is asked again right away (it was the last one left). */
  again: boolean;
}

/** What has been seen of the game on this screen. */
interface Progress {
  round: Round;
  run: Run;
  /** Time spent playing up to `since`; null when the game began elsewhere, so the total is unknown. */
  playedMs: number | null;
  since: number;
  /** Where the current round of the game began. */
  stageStart: { score: number; wrong: number };
}

/** A game continued from earlier waits for the player: the clock must not start behind their back. */
export interface ReadySession extends Progress {
  phase: "ready";
}

export interface PlaySession extends Progress {
  phase: "play";
  last: Hit | Miss | null;
}

/** Between two rounds; `round` is already the next one. */
export interface BreakSession extends Progress {
  phase: "break";
  cleared: { stage: number; points: number; misses: number };
}

export interface DoneSession {
  phase: "done";
  answer: AnswerResult;
  result: GameResult;
  bestCombo: number;
  misses: number;
  playedMs: number | null;
}

export type Session = ReadySession | PlaySession | BreakSession | DoneSession;

export function startSession(round: Round, now: number): PlaySession {
  return { phase: "play", round, run: newRun, playedMs: 0, since: now, stageStart: { score: round.score, wrong: round.wrong }, last: null };
}

/** Continues a game that was started earlier or on another screen. A running clock goes on at once. */
export function resumeSession(round: Round, now: number): ReadySession | PlaySession {
  const progress: Progress = { round, run: newRun, playedMs: null, since: now, stageStart: { score: round.score, wrong: round.wrong } };
  return round.remaining_ms === null ? { ...progress, phase: "ready" } : { ...progress, phase: "play", last: null };
}

/** The player is ready for the next question. */
export function goOn(s: ReadySession | BreakSession, now: number): PlaySession {
  const { round, run, playedMs } = s;
  return { phase: "play", round, run, playedMs, since: now, stageStart: { score: round.score, wrong: round.wrong }, last: null };
}

export function answerSession(s: PlaySession, answer: AnswerResult, given: string, steps: readonly StarStep[], now: number): Session {
  const run = advance(s.run, answer.correct);
  const { round } = answer;
  const playedMs = s.playedMs === null ? null : s.playedMs + now - s.since;
  if (answer.result) {
    return { phase: "done", answer, result: answer.result, bestCombo: run.best, misses: round.wrong, playedMs };
  }
  const progress: Progress = { ...s, round, run, playedMs, since: now };
  if (round.stage > s.round.stage) {
    const { stageStart } = s;
    return {
      ...progress,
      phase: "break",
      cleared: { stage: s.round.stage, points: round.score - stageStart.score, misses: round.wrong - stageStart.wrong },
    };
  }
  return { ...progress, phase: "play", last: answer.correct ? hitOf(s, run, answer, steps) : missOf(s, answer, given) };
}

function hitOf(s: PlaySession, run: Run, answer: AnswerResult, steps: readonly StarStep[]): Hit {
  const before = starProgress(s.round.score, s.round.max_score, steps).earned;
  const after = starProgress(answer.round.score, answer.round.max_score, steps).earned;
  const { round: question } = s;
  return {
    kind: "hit",
    question,
    callout: callout(s.run, run, {
      returning: isReturning(question),
      quick: isQuick(answer.speed_points, question.full_speed_ms),
      newStar: after > before ? after : null,
    }),
    points: answer.points,
    speedPoints: answer.speed_points,
  };
}

function missOf(s: PlaySession, answer: AnswerResult, given: string): Miss {
  return {
    kind: "miss",
    question: s.round,
    given,
    expected: answer.expected,
    timedOut: answer.timed_out,
    endedCombo: s.run.combo,
    // With no other question left in the round, the missed one is next.
    again: s.round.stage_correct === s.round.stage_total - 1,
  };
}

/** One question short of the end of the game. */
export function isLast(round: Round): boolean {
  return round.stage === round.stages && round.stage_correct === round.stage_total - 1;
}

/** A question that came back after a miss: no clock and no points, only a chance to learn it. */
export function isReturning(round: Round): boolean {
  return round.limit_ms === null;
}

/** The game a mixed game changes to with this question; null while it stays the same. */
export function turnOf({ round, last }: PlaySession): Round["question_game"] | null {
  if (round.game !== "mixed" || round.question_game === last?.question.question_game) return null;
  return round.question_game;
}

export function missNote(miss: Miss): string {
  return miss.again ? "Here it is again, without a clock." : "It comes back later, without a clock: your chance to fix it.";
}

/** The one text a screen reader hears after an answer. Other screens are read from their heading. */
export function announcement(s: Session | null): string {
  if (s?.phase !== "play" || !s.last) return "";
  const { last, round } = s;
  const next = `${isLast(round) ? "Last question" : "Next"}: ${questionText(round)}`;
  if (last.kind === "miss") {
    return `${last.timedOut ? "Time is up." : "Not quite."} ${answerText(last.question, last.expected)} ${missNote(last)} ${next}`;
  }
  const parts = ["Right!"];
  if (last.points > 0) parts.push(`${String(last.points)} points.`);
  if (last.callout.kind === "star") parts.push(last.callout.text);
  if (s.run.combo > 1) parts.push(`${String(s.run.combo)} in a row.`);
  return [...parts, next].join(" ");
}
