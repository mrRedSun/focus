import { QueryClient } from "@tanstack/react-query";
import { ApiError } from "@/lib/api/client";

export function createQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        // Client errors will not fix themselves; retry only server/network failures.
        retry: (count, err) => count < 2 && !(err instanceof ApiError && err.status < 500),
      },
    },
  });
}
