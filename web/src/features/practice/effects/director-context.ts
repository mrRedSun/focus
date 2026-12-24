import { createContext, useContext } from "react";
import type { Director } from "./director";

export const DirectorContext = createContext<Director | null>(null);

export function useDirector(): Director {
  const director = useContext(DirectorContext);
  if (!director) throw new Error("useDirector needs an ArcadeStage above it");
  return director;
}
