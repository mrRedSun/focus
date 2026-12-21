import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { peopleApi } from "./api";

export const peopleKeys = {
  all: ["people"] as const,
};

export function usePeople() {
  return useQuery({ queryKey: peopleKeys.all, queryFn: ({ signal }) => peopleApi.list(signal) });
}

export function useCreatePerson() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: peopleApi.create,
    onSuccess: () => qc.invalidateQueries({ queryKey: peopleKeys.all }),
  });
}
