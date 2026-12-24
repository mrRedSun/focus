import type { GameName, GameProgress } from "../api";
import { useMastery } from "../queries";
import { CountryMastery } from "./CountryMastery";
import { MasteryLegend } from "./MasteryLegend";
import { ProgressSummary } from "./ProgressSummary";
import { TimesTables } from "./TimesTables";

const titles: Record<GameName, string> = {
  multiplication: "Times tables",
  flags: "Flags you know",
  capitals: "Capitals you know",
  mixed: "Your three games",
};

interface Props {
  person: number;
  game: GameName;
  games: readonly GameProgress[];
  /** An unfinished game: only numbers are shown, nothing that helps to answer it. */
  open: boolean;
}

/** What the player knows already. Only shown between games, because it holds the answers. */
export function Mastery({ person, game, games, open }: Props) {
  const summary = open || game === "mixed";
  return (
    <section className="ar-tables" aria-labelledby="ar-tables-title">
      <h2 id="ar-tables-title">{titles[summary ? "mixed" : game]}</h2>
      {summary ? <ProgressSummary games={games} /> : <Facts person={person} game={game} />}
      <MasteryLegend />
    </section>
  );
}

function Facts({ person, game }: { person: number; game: GameName }) {
  const { data, error } = useMastery(person, game);
  if (error) return <p className="mb-4 text-center text-sm">Could not load what you know: {error.message}</p>;
  if (!data) return null;
  return game === "multiplication" ? <TimesTables cells={data} /> : <CountryMastery cells={data} capitals={game === "capitals"} />;
}
