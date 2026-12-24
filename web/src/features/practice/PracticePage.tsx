import { useSearchParams } from "react-router";
import { NoPeople } from "@/app/NoPeople";
import { QueryState } from "@/app/QueryState";
import { useTimezone } from "@/features/me/queries";
import { useSelectedPerson } from "@/features/people/useSelectedPerson";
import type { GameName } from "./api";
import { Arcade } from "./components/Arcade";
import { parseGame } from "./game/games";
import { useGames } from "./queries";

/** Which group to earn a break for and which game to play come from the address: ?group=1&game=flags. */
export function PracticePage() {
  const { personId } = useSelectedPerson();
  const [params, setParams] = useSearchParams();
  const groupParam = Number(params.get("group"));
  const group = Number.isInteger(groupParam) && groupParam > 0 ? groupParam : null;
  const overview = useGames(personId, group);
  const timeZone = useTimezone();

  // Opened again, the page then continues this game.
  const nameGame = (game: GameName) => {
    setParams((old) => {
      const next = new URLSearchParams(old);
      next.set("game", game);
      return next;
    }, { replace: true });
  };

  if (personId !== null && overview.data) {
    // Kept on screen when a refresh fails: the result of a game must not disappear.
    return (
      <Arcade
        key={`${String(personId)}-${String(group)}`}
        overview={overview.data}
        person={personId}
        group={group}
        timeZone={timeZone}
        wanted={parseGame(params.get("game"))}
        onPlay={nameGame}
        onRefresh={() => void overview.refetch()}
      />
    );
  }
  return <div className="p-4">{personId === null ? <NoPeople /> : <QueryState query={overview}>{() => null}</QueryState>}</div>;
}
