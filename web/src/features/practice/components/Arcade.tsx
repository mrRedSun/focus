import { useEffect, useMemo, useState } from "react";
import type { GameName, GamesOverview } from "../api";
import { Director } from "../effects/director";
import { readSoundOn, SoundBoard } from "../effects/sound";
import { useMedia } from "../effects/useMedia";
import { readLastGame, storeLastGame } from "../game/games";
import { sceneLevel } from "../game/run";
import { starProgress } from "../game/score";
import { answerSession, goOn, isReturning, resumeSession, startSession, type Session } from "../game/session";
import { materialOf } from "../game/stages";
import { useAbandon, useStartRound } from "../queries";
import { usePicture } from "../usePicture";
import { ArcadeStage, type StageProps } from "./ArcadeStage";
import { BreakScreen } from "./BreakScreen";
import { Mastery } from "./Mastery";
import { PlayScreen } from "./PlayScreen";
import { ResultScreen } from "./ResultScreen";
import { StartScreen } from "./StartScreen";
import "../arcade.css";
import "../games.css";

interface Props {
  overview: GamesOverview;
  person: number;
  group: number | null;
  timeZone: string;
  /** The game the address asks for. */
  wanted: GameName | null;
  /** A game begins or goes on: the address should name it. */
  onPlay: (game: GameName) => void;
  onRefresh: () => void;
}

/** What the scene shows for each phase of a game. */
function sceneOf(s: Session | null, { eligibility }: GamesOverview): Pick<StageProps, "level" | "material" | "stars" | "running" | "calm" | "open"> {
  const rest = { level: 0, material: "brick", stars: 0, running: false, calm: false, open: false } as const;
  if (!s) return rest;
  if (s.phase === "done") return { ...rest, material: "steel", stars: s.result.stars, open: s.result.stars > 0 };
  const { round, run } = s;
  return {
    level: sceneLevel(run.combo),
    material: materialOf(round.stage),
    stars: starProgress(round.score, round.max_score, eligibility.stars).earned,
    running: s.phase === "play",
    calm: isReturning(round),
    open: false,
  };
}

/** One game after another for one person and group: the phases and what connects them. */
export function Arcade({ overview, person, group, timeZone, wanted, onPlay, onRefresh }: Props) {
  const reduced = useMedia("(prefers-reduced-motion: reduce)");
  const [sound] = useState(() => new SoundBoard(readSoundOn()));
  useEffect(() => () => { sound.close(); }, [sound]);
  const director = useMemo(() => new Director(sound, reduced), [sound, reduced]);

  const [own, setOwn] = useState<Session | null>(null);
  const [leftId, setLeftId] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const start = useStartRound();
  const abandon = useAbandon();
  const [picked, setPicked] = useState<GameName | null>(null);
  const { active, eligibility, games } = overview;
  const waiting = useMemo(() => (active && active.id !== leftId ? resumeSession(active, 0) : null), [active, leftId]);
  // A running clock does not wait for a click, unless the address asks for another game.
  const session = own ?? (waiting?.phase === "play" && (wanted ?? waiting.round.game) === waiting.round.game ? waiting : null);
  const [last] = useState(readLastGame);
  const chosen = picked ?? wanted ?? waiting?.round.game ?? last ?? "multiplication";
  // Here, and not on the play screen: the next flag loads during a break, and before a game goes on.
  const picture = usePicture((session?.phase === "done" ? null : (session ?? waiting)?.round.image) ?? null);

  const begin = async (game: GameName): Promise<boolean> => {
    setNotice(null);
    setPicked(game);
    storeLastGame(game);
    try {
      const now = Date.now();
      if (!own && waiting?.round.game === game) setOwn(waiting.phase === "ready" ? goOn(waiting, now) : waiting);
      else setOwn(startSession(await start.mutateAsync({ person, group, game }), Date.now()));
      onPlay(game);
      return true;
    } catch {
      return false; // start.error is shown
    }
  };

  const leave = (id: string, message: string | null) => {
    setLeftId(id);
    setOwn(null);
    setNotice(message);
    onRefresh();
  };

  return (
    <>
      <ArcadeStage director={director} reduced={reduced} {...sceneOf(session, overview)}>
        {!session ? (
          <StartScreen
            overview={overview}
            chosen={chosen}
            waiting={waiting}
            notice={notice}
            error={start.error?.message}
            starting={start.isPending}
            onChoose={setPicked}
            onStart={() => begin(chosen)}
          />
        ) : session.phase === "play" ? (
          <PlayScreen
            key={session.round.id}
            session={session}
            steps={eligibility.stars}
            picture={picture}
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
            onAgain={() => void begin(session.answer.round.game)}
            onOther={() => { leave(session.answer.round.id, null); }}
          />
        ) : session.phase === "break" ? (
          <BreakScreen key={session.round.stage} session={session} steps={eligibility.stars} onGoOn={() => { setOwn(goOn(session, Date.now())); }} />
        ) : null}
      </ArcadeStage>
      {(!session || session.phase === "done") && <Mastery person={person} game={session ? session.answer.round.game : chosen} games={games} open={!session && waiting !== null} />}
    </>
  );
}
