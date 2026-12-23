import type { UseQueryResult } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { useGroups } from "@/features/groups/queries";
import type { Group } from "@/features/groups/types";
import { InfoCard } from "./InfoCard";
import { PageLink } from "./Section";

interface Props<T> {
  title: string;
  query: UseQueryResult<T>;
  children: (data: T) => ReactNode;
}

/** The owner's own values. Without them the explanation next to it still stands. */
export function LiveCard<T>({ title, query, children }: Props<T>) {
  return (
    <InfoCard title={title} badge={<Badge variant="secondary">Live</Badge>}>
      {query.data !== undefined ? (
        children(query.data)
      ) : query.isError ? (
        <p className="text-muted-foreground">Could not load your values: {query.error.message}</p>
      ) : (
        <div className="grid gap-2" aria-busy="true" aria-label="Loading your values">
          <Skeleton className="h-6 w-full" />
          <Skeleton className="h-6 w-2/3" />
        </div>
      )}
    </InfoCard>
  );
}

/** One line per group. */
export function LiveGroups({ title, describe }: { title: string; describe: (g: Group) => ReactNode }) {
  const groups = useGroups();
  return (
    <LiveCard title={title} query={groups}>
      {(list) =>
        list.length === 0 ? (
          <p className="text-muted-foreground">
            No groups yet. Add one on the <PageLink to="/groups">Groups</PageLink> page.
          </p>
        ) : (
          <LiveList>
            {list.map((g) => (
              <LiveItem key={g.id} name={g.name}>
                {describe(g)}
              </LiveItem>
            ))}
          </LiveList>
        )
      }
    </LiveCard>
  );
}

export function LiveList({ children }: { children: ReactNode }) {
  return <dl className="grid">{children}</dl>;
}

export function LiveItem({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div className="border-b py-2 first:pt-0 last:border-0 last:pb-0">
      <dt className="font-semibold break-words">{name}</dt>
      <dd className="break-words text-muted-foreground">{children}</dd>
    </div>
  );
}
