import { useIsAdmin, useTimezone } from "@/features/me/queries";
import { useSelectedPerson } from "@/features/people/useSelectedPerson";
import { PageHeader } from "@/app/PageHeader";
import { QueryState } from "@/app/QueryState";
import { NoPeople } from "@/app/NoPeople";
import { useToday } from "./queries";
import { GroupTodayCard } from "./components/GroupTodayCard";

export function TodayPage() {
  const { personId } = useSelectedPerson();
  const today = useToday(personId);
  const timeZone = useTimezone();
  const admin = useIsAdmin();
  return (
    <>
      <PageHeader
        title="Today"
        description={
          today.data?.groups.some((g) => g.mode === "enforce")
            ? "Groups in enforce mode are blocked on the router once their quota is used; shadow groups only show what would happen."
            : "Shadow mode: nothing is blocked; blocks show what would happen."
        }
      />
      {personId === null ? (
        <NoPeople />
      ) : (
        <QueryState query={today}>
          {(t) => (
            <div className="grid gap-4 lg:grid-cols-2">
              {t.groups.map((g) => (
                <GroupTodayCard
                  key={g.group_id}
                  group={g}
                  person={t.person}
                  dayStart={t.day_start}
                  dayEnd={t.day_end}
                  timeZone={timeZone}
                  canUnblock={admin}
                />
              ))}
            </div>
          )}
        </QueryState>
      )}
    </>
  );
}
