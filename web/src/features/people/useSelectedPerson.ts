import { useContext } from "react";
import { SelectedPersonContext, type SelectedPerson } from "./selected-person-context";

export function useSelectedPerson(): SelectedPerson {
  const ctx = useContext(SelectedPersonContext);
  if (!ctx) throw new Error("useSelectedPerson must be used inside SelectedPersonProvider");
  return ctx;
}
