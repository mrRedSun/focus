import { http } from "@/lib/api/client";

export interface Person {
  id: number;
  name: string;
}

export const peopleApi = {
  list: (signal?: AbortSignal) => http.get<Person[]>("/api/people", signal),
  create: (name: string) => http.post<Person>("/api/people", { name }),
};
