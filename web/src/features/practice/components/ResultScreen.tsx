import { useEffect, useLayoutEffect, useRef, type ReactNode } from "react";
import { Link } from "react-router";
import { formatCountdown } from "@/lib/format";
import type { StarStep } from "../api";
import { useDirector } from "../effects/director-context";
import { breakLength, starProgress } from "../game/score";
import type { DoneSession } from "../game/session";
import { outcome } from "../outcome";
import { useReveal } from "../useReveal";
import { BlockText } from "./BlockText";
import { SlabButton } from "./SlabButton";
import { Star } from "./Star";

interface Props {
  session: DoneSession;
  steps: readonly StarStep[];
  timeZone: string;
  reduced: boolean;
  starting: boolean;
  error: string | undefined;
  onAgain: () => void;
  /** Back to the choice of games. */
  onOther: () => void;
}

/** The pieces of the last wall clear the view first. */
const wallFallsMs = 450;

const titles = ["The wall held", "You broke through", "You broke through", "Great escape", "Great escape", "Total demolition"];

export function ResultScreen({ session, steps, timeZone, reduced, starting, error, onAgain, onOther }: Props) {
  const { answer, result, bestCombo, misses, playedMs } = session;
  const director = useDirector();
  const hero = useRef<HTMLDivElement>(null);
  const stars = useRef<HTMLDivElement>(null);

  // The score counts up at a steady pace, and each star lands as the count
  // passes it: slow enough that they never come faster than three a second.
  const reveal = useReveal(900 + result.stars * 560, wallFallsMs, reduced);
  const score = Math.round(result.score * reveal);
  const lit = reveal === 1 ? result.stars : Math.min(result.stars, starProgress(score, result.max_score, steps).earned);
  const earned = answer.grant ? Math.min(result.earned_seconds, steps[lit - 1]?.seconds ?? 0) : 0;
  const missing = starProgress(result.score, result.max_score, steps).next;

  useLayoutEffect(() => {
    if (hero.current) director.aimAt(hero.current);
  });
  useEffect(() => {
    if (lit > 0) director.star(stars.current?.children[lit - 1] ?? null, lit);
  }, [director, lit]);
  const counted = reveal === 1;
  useEffect(() => {
    if (counted) director.finale(result.stars, result.max_stars);
  }, [director, counted, result]);

  const stats: [string, ReactNode][] = [
    ...(playedMs === null ? [] : [["Time", formatCountdown(playedMs)] as [string, ReactNode]]),
    ["Longest combo", bestCombo],
    ["Misses", misses],
  ];
  const title = titles[result.stars] ?? "You broke through";

  return (
    <div className="ar-screen ar-result" data-counted={counted}>
      <h1 className="ar-heading" id="ar-result-text">
        <span className="sr-only">
          {title}. {result.score} points, {result.stars} of {result.max_stars} stars.
          {answer.grant ? ` You earned ${breakLength(result.earned_seconds)}.` : ""} {outcome(answer, timeZone)}
        </span>
        <BlockText>{title}</BlockText>
      </h1>
      <div ref={stars} className="ar-result-stars" aria-hidden>
        {Array.from({ length: result.max_stars }, (_, i) => (
          <span key={i}>
            <Star lit={i < lit} key={String(i < lit)} />
          </span>
        ))}
      </div>
      <div ref={hero} className="ar-hero" aria-hidden>
        {answer.grant ? (
          <span className="ar-earned">
            <BlockText>{earned === 0 ? "0 min" : `+${breakLength(earned)}`}</BlockText>
          </span>
        ) : (
          <BlockText>{String(score)}</BlockText>
        )}
        <p>
          {answer.grant ? `${String(score)} of ${String(result.max_score)} points` : `of ${String(result.max_score)} points`}
        </p>
      </div>
      <div className="ar-result-text">
        <p className="ar-lead" aria-hidden>
          {outcome(answer, timeZone)}
        </p>
        {missing && (
          <p>
            {result.stars === 0 ? "Only " : ""}
            {missing.missing} points short of {result.stars === 0 ? "the first star" : `star ${String(missing.star)}`}.
            {result.stars === 0 ? " Answering faster is worth as much as answering right." : ""}
          </p>
        )}
      </div>
      <dl className="ar-stats">
        {stats.map(([name, value]) => (
          <div key={name}>
            <dt>{name}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      <div className="ar-actions">
        <SlabButton focus describedBy="ar-result-text" onClick={onAgain} disabled={starting}>
          Play again
        </SlabButton>
        <button type="button" className="ar-link" onClick={onOther}>
          Choose a game
        </button>
        <Link to="/" className="ar-link">
          Back to Today
        </Link>
      </div>
      {error && (
        <p role="alert" className="ar-error">
          {error}
        </p>
      )}
    </div>
  );
}
