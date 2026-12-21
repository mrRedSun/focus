import { http, withQuery } from "@/lib/api/client";
import type { Today } from "./types";

export const todayApi = {
  get: (person: number, signal?: AbortSignal) => http.get<Today>(withQuery("/api/today", { person }), signal),
};
