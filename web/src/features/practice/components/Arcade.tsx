import { useEffect, useMemo, useState } from "react";
import type { GameStatus } from "../api";
import { Director } from "../effects/director";
import { readSoundOn, SoundBoard } from "../effects/sound";
import { useMedia } from "../effects/useMedia";
import { sceneLevel } from "../game/run";
import { starProgress } from "../game/score";
import { answerSession, goOn, isReturning, resumeSession, startSession, type Session } from "../game/session";
import { materialOf } from "../game/stages";
import { useAbandon, useStartRound } from "../queries";
import { ArcadeStage, type StageProps } from "./ArcadeStage";
import { BreakScreen } from "./BreakScreen";
import { PlayScreen } from "./PlayScreen";
import { ResultScreen } from "./ResultScreen";
import { StartScreen } from "./StartScreen";
import { TimesTables } from "./TimesTables";
import "../arcade.css";

interface Props {
  status: GameStatus;
  person: number;
  group: number | null;
  timeZone: string;
  onRefresh: () => void;
}

/** What the scene shows for each phase of a game. */
function sceneOf(s: Session | null, status: GameStatus): Pick<StageProps, "level" | "material" | "stars" | "running" | "calm" | "open"> {
  const rest = { level: 0, material: "brick", stars: 0, running: false, calm: false, open: false } as const;
  if (!s) return rest;
  if (s.phase === "done") return { ...rest, material: "steel", stars: s.result.stars, open: s.result.stars > 0 };
  const { round, run } = s;
  return {
    level: sceneLevel(run.combo),
    material: materialOf(round.stage),
    stars: starProgress(round.score, round.max_score, status.eligibility.stars).earned,
    running: s.phase === "play",
    calm: isReturning(round),
    open: false,
  };
}

/** One game after another for one person and group: the phases and what connects them. */
export function Arcade({ status, person, group, timeZone, onRefresh }: Props) {
  const reduced = useMedia("(prefers-reduced-motion: reduce)");
  const [sound] = useState(() => new SoundBoard(readSoundOn()));
  useEffect(() => () => { sound.close(); }, [sound]);
  const director = useMemo(() => new Director(sound, reduced), [sound, reduced]);

  const [own, setOwn] = useState<Session | null>(null);
  const [leftId, setLeftId] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const start = useStartRound();
  const abandon = useAbandon();
  const { active, eligibility } = status;
  const waiting = useMemo(() => (active && active.id !== leftId ? resumeSession(active, 0) : null), [active, leftId]);
  const session = own ?? waiting;

  const begin = async (): Promise<boolean> => {
    setNotice(null);
    try {
      setOwn(startSession(await start.mutateAsync({ person, group }), Date.now()));
      return true;
    } catch {
      return false; // start.error is shown
    }
  };

  const leave = (id: string, message: string) => {
    setLeftId(id);
    setOwn(null);
    setNotice(message);
    onRefresh();
  };

  return (
    <>
      <ArcadeStage director={director} reduced={reduced} {...sceneOf(session, status)}>
        {!session ? (
          <StartScreen eligibility={eligibility} notice={notice} error={start.error?.message} starting={start.isPending} onStart={begin} />
        ) : session.phase === "play" ? (
          <PlayScreen
            key={session.round.id}
            session={session}
            steps={eligibility.stars}
            onAnswered={(result, given) => { setOwn(answerSession(session, result, given, eligibility.stars, Date.now())); }}
            onLost={(message) => { leave(session.round.id, message); }}
            onGiveUp={() => {
              void abandon.mutateAsync(session.round.id).then(
                () => { leave(session.round.id, "Game given up."); },
                (err: unknown) => { leave(session.round.id, err instanceof Error ? err.message : "Could not give up the game"); },
              );
            }}
          />
        ) : session.phase === "done" ? (
          <ResultScreen
            key={session.answer.round.id}
            session={session}
            steps={eligibility.stars}
            timeZone={timeZone}
            reduced={reduced}
            starting={start.isPending}
            error={start.error?.message}
            onAgain={() => void begin()}
          />
        ) : (
          <BreakScreen key={session.round.stage} session={session} steps={eligibility.stars} onGoOn={() => { setOwn(goOn(session, Date.now())); }} />
        )}
      </ArcadeStage>
      {(!session || session.phase === "done") && <TimesTables cells={status.mastery} />}
    </>
  );
}
