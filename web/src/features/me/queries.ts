import { useQuery } from "@tanstack/react-query";
import { meApi } from "./api";

export const meKeys = {
  all: ["me"] as const,
};

export function useMe() {
  return useQuery({ queryKey: meKeys.all, queryFn: ({ signal }) => meApi.get(signal) });
}

/** The server's timezone; times are shown in it everywhere. */
export function useTimezone(): string {
  return useMe().data?.timezone ?? "UTC";
}

/** Whether the viewer may change settings and blocks; false until known. */
export function useIsAdmin(): boolean {
  return useMe().data?.admin ?? false;
}
