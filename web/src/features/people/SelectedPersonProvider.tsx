import { useMemo, useState, type ReactNode } from "react";
import { SelectedPersonContext } from "./selected-person-context";
import { usePeople } from "./queries";

const storageKey = "focus.person";

function readStored(): number | null {
  try {
    const v = Number(localStorage.getItem(storageKey));
    return Number.isInteger(v) && v > 0 ? v : null;
  } catch {
    return null;
  }
}

/** Remembers which person the dashboard shows, per browser. */
export function SelectedPersonProvider({ children }: { children: ReactNode }) {
  const people = usePeople();
  const [chosen, setChosen] = useState<number | null>(readStored);

  const value = useMemo(() => {
    const list = people.data ?? [];
    const personId = list.some((p) => p.id === chosen) ? chosen : (list[0]?.id ?? null);
    return {
      personId,
      setPersonId: (id: number) => {
        setChosen(id);
        try {
          localStorage.setItem(storageKey, String(id));
        } catch {
          // Storage may be unavailable (private mode); the choice then lasts for the session.
        }
      },
    };
  }, [people.data, chosen]);

  return <SelectedPersonContext value={value}>{children}</SelectedPersonContext>;
}
