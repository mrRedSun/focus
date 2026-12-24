import { useSearchParams } from "react-router";
import { NoPeople } from "@/app/NoPeople";
import { QueryState } from "@/app/QueryState";
import { useTimezone } from "@/features/me/queries";
import { useSelectedPerson } from "@/features/people/useSelectedPerson";
import { Arcade } from "./components/Arcade";
import { useGameStatus } from "./queries";

export function PracticePage() {
  const { personId } = useSelectedPerson();
  const [params] = useSearchParams();
  const groupParam = Number(params.get("group"));
  const group = Number.isInteger(groupParam) && groupParam > 0 ? groupParam : null;
  const status = useGameStatus(personId, group);
  const timeZone = useTimezone();

  if (personId !== null && status.data) {
    // Kept on screen when a refresh fails: the result of a game must not disappear.
    return (
      <Arcade
        key={`${String(personId)}-${String(group)}`}
        status={status.data}
        person={personId}
        group={group}
        timeZone={timeZone}
        onRefresh={() => void status.refetch()}
      />
    );
  }
  return <div className="p-4">{personId === null ? <NoPeople /> : <QueryState query={status}>{() => null}</QueryState>}</div>;
}
