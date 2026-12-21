import { http, withQuery } from "@/lib/api/client";
import type { History, HistoryRange } from "./types";

export const historyApi = {
  get: (person: number, range: HistoryRange, signal?: AbortSignal) =>
    http.get<History>(withQuery("/api/history", { person, from: range.from, to: range.to }), signal),
};
