import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { todayKeys } from "@/features/today/queries";
import { practiceApi, type GameName } from "./api";

export const practiceKeys = {
  all: ["practice"] as const,
  games: (person: number, group: number | null) => [...practiceKeys.all, person, "games", group] as const,
  mastery: (person: number, game: GameName) => [...practiceKeys.all, person, "mastery", game] as const,
};

export function useGames(person: number | null, group: number | null) {
  return useQuery({
    queryKey: practiceKeys.games(person ?? 0, group),
    queryFn: ({ signal }) => practiceApi.games(person ?? 0, group, signal),
    enabled: person !== null,
  });
}

export function useMastery(person: number, game: GameName) {
  return useQuery({
    queryKey: practiceKeys.mastery(person, game),
    queryFn: ({ signal }) => practiceApi.mastery(person, game, signal),
  });
}

function useRefresh() {
  const qc = useQueryClient();
  return () =>
    Promise.all([qc.invalidateQueries({ queryKey: practiceKeys.all }), qc.invalidateQueries({ queryKey: todayKeys.all })]);
}

export function useStartRound() {
  return useMutation({ mutationFn: ({ person, group, game }: { person: number; group: number | null; game: GameName }) => practiceApi.start(person, group, game) });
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
