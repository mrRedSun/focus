import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { historyApi } from "./api";
import type { HistoryRange } from "./types";

export const historyKeys = {
  all: ["history"] as const,
  range: (person: number, range: HistoryRange) => [...historyKeys.all, person, range.from, range.to] as const,
};

export function useHistory(person: number | null, range: HistoryRange) {
  return useQuery({
    queryKey: historyKeys.range(person ?? 0, range),
    queryFn: ({ signal }) => historyApi.get(person ?? 0, range, signal),
    enabled: person !== null,
    placeholderData: keepPreviousData,
  });
}
