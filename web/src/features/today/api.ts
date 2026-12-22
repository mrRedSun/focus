import { http, withQuery } from "@/lib/api/client";
import type { Today, Unblock } from "./types";

export const todayApi = {
  get: (person: number, signal?: AbortSignal) => http.get<Today>(withQuery("/api/today", { person }), signal),
  unblock: (body: { person_id: number; group_id: number }) => http.post<Unblock>("/api/unblocks", body),
};
