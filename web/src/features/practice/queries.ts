import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { todayKeys } from "@/features/today/queries";
import { practiceApi } from "./api";

export const practiceKeys = {
  all: ["practice"] as const,
  status: (person: number, group: number | null) => [...practiceKeys.all, person, group] as const,
};

export function useGameStatus(person: number | null, group: number | null) {
  return useQuery({
    queryKey: practiceKeys.status(person ?? 0, group),
    queryFn: ({ signal }) => practiceApi.status(person ?? 0, group, signal),
    enabled: person !== null,
  });
}

function useRefresh() {
  const qc = useQueryClient();
  return () =>
    Promise.all([qc.invalidateQueries({ queryKey: practiceKeys.all }), qc.invalidateQueries({ queryKey: todayKeys.all })]);
}

export function useStartRound() {
  return useMutation({ mutationFn: ({ person, group }: { person: number; group: number | null }) => practiceApi.start(person, group) });
}

export function useAnswer() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ id, seq, answer }: { id: string; seq: number; answer: string | null }) => practiceApi.answer(id, seq, answer),
    onSuccess: (res) => {
      if (res.won) void refresh();
    },
  });
}

export function useAbandon() {
  const refresh = useRefresh();
  return useMutation({ mutationFn: practiceApi.abandon, onSuccess: () => void refresh() });
}
