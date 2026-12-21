import { http } from "@/lib/api/client";
import type { Group, GroupInput } from "./types";

export const groupsApi = {
  list: (signal?: AbortSignal) => http.get<Group[]>("/api/groups", signal),
  create: (body: GroupInput) => http.post<Group>("/api/groups", body),
  update: (id: number, body: GroupInput) => http.put<Group>(`/api/groups/${String(id)}`, body),
};
