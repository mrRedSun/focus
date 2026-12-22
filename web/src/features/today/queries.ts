import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { todayApi } from "./api";

export const todayKeys = {
  all: ["today"] as const,
  person: (person: number) => [...todayKeys.all, person] as const,
};

/** Today's view for a person, refreshed every minute like the collector. */
export function useToday(person: number | null) {
  return useQuery({
    queryKey: todayKeys.person(person ?? 0),
    queryFn: ({ signal }) => todayApi.get(person ?? 0, signal),
    enabled: person !== null,
    refetchInterval: 60_000,
  });
}

/** "Unblock for today": lifts the block until it would end (the next reset). */
export function useUnblock() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: todayApi.unblock,
    onSuccess: () => qc.invalidateQueries({ queryKey: todayKeys.all }),
  });
}
