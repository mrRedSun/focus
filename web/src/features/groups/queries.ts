import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { groupsApi } from "./api";
import type { GroupInput } from "./types";

export const groupKeys = {
  all: ["groups"] as const,
};

export function useGroups() {
  return useQuery({ queryKey: groupKeys.all, queryFn: ({ signal }) => groupsApi.list(signal) });
}

export function useSaveGroup() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: number | null; body: GroupInput }) =>
      id === null ? groupsApi.create(body) : groupsApi.update(id, body),
    onSuccess: () => qc.invalidateQueries(),
  });
}
