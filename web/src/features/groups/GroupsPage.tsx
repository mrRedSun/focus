import { useState } from "react";
import { Button } from "@/components/ui/button";
import { PageHeader } from "@/app/PageHeader";
import { QueryState } from "@/app/QueryState";
import { cn } from "@/lib/utils";
import { GroupEditor } from "./components/GroupEditor";
import { useGroups } from "./queries";

type Selection = number | "new" | null;

export function GroupsPage() {
  const groups = useGroups();
  const [selected, setSelected] = useState<Selection>(null);
  return (
    <>
      <PageHeader
        title="Groups"
        description="Websites, how they are detected, and their quota."
        actions={
          <Button variant="outline" size="sm" onClick={() => { setSelected("new"); }}>
            New group
          </Button>
        }
      />
      <QueryState query={groups}>
        {(list) => {
          const current = selected === "new" ? null : (list.find((g) => g.id === selected) ?? list[0] ?? null);
          return (
            <div className="space-y-4">
              <div className="flex flex-wrap gap-2" role="tablist" aria-label="Groups">
                {list.map((g) => (
                  <button
                    key={g.id}
                    type="button"
                    role="tab"
                    aria-selected={selected !== "new" && current?.id === g.id}
                    onClick={() => { setSelected(g.id); }}
                    className={cn(
                      "rounded-md border px-3 py-1.5 text-sm",
                      selected !== "new" && current?.id === g.id ? "bg-muted font-medium" : "text-muted-foreground",
                    )}
                  >
                    {g.name}
                  </button>
                ))}
              </div>
              <GroupEditor
                key={selected === "new" ? "new" : (current?.id ?? "none")}
                group={selected === "new" ? null : current}
                onSaved={(g) => { setSelected(g.id); }}
              />
            </div>
          );
        }}
      </QueryState>
    </>
  );
}
