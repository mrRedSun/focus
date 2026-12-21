import { useQuery } from "@tanstack/react-query";
import { collectorApi } from "./api";

export const collectorKeys = {
  all: ["collector"] as const,
};

export function useCollectorStatus() {
  return useQuery({
    queryKey: collectorKeys.all,
    queryFn: ({ signal }) => collectorApi.get(signal),
    refetchInterval: 15_000,
  });
}
