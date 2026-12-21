import { createContext } from "react";

export interface SelectedPerson {
  personId: number | null;
  setPersonId: (id: number) => void;
}

export const SelectedPersonContext = createContext<SelectedPerson | null>(null);
