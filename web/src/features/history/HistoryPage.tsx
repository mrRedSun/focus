import { useState } from "react";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { NoPeople } from "@/app/NoPeople";
import { PageHeader } from "@/app/PageHeader";
import { QueryState } from "@/app/QueryState";
import { useTimezone } from "@/features/me/queries";
import { useSelectedPerson } from "@/features/people/useSelectedPerson";
import { addDays, isoDate } from "@/lib/format";
import { useHistory } from "./queries";
import { HistoryTable } from "./components/HistoryTable";
import type { HistoryRange } from "./types";

export function HistoryPage() {
  const timeZone = useTimezone();
  const { personId } = useSelectedPerson();
  const today = isoDate(new Date(), timeZone);
  const [range, setRange] = useState<HistoryRange>({ from: addDays(today, -13), to: today });
  const history = useHistory(personId, range);

  return (
    <>
      <PageHeader
        title="History"
        description="Minutes per local day (midnight to midnight). Compare Charged with Screen Time."
      />
      <div className="mb-4 flex flex-wrap gap-3">
        <div className="grid gap-1.5">
          <Label htmlFor="from">From</Label>
          <Input id="from" type="date" value={range.from} max={range.to}
            onChange={(e) => { if (e.target.value) setRange({ ...range, from: e.target.value }); }} />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="to">To</Label>
          <Input id="to" type="date" value={range.to} min={range.from} max={today}
            onChange={(e) => { if (e.target.value) setRange({ ...range, to: e.target.value }); }} />
        </div>
      </div>
      {personId === null ? (
        <NoPeople />
      ) : (
        <QueryState query={history}>
          {(h) => (
            <Tabs defaultValue={String(h.groups[0]?.id ?? "")}>
              <TabsList>
                {h.groups.map((g) => (
                  <TabsTrigger key={g.id} value={String(g.id)}>
                    {g.name}
                  </TabsTrigger>
                ))}
              </TabsList>
              {h.groups.map((g) => (
                <TabsContent key={g.id} value={String(g.id)}>
                  <Card>
                    <CardContent className="px-2 sm:px-6">
                      <HistoryTable groupId={g.id} days={h.days} />
                    </CardContent>
                  </Card>
                </TabsContent>
              ))}
            </Tabs>
          )}
        </QueryState>
      )}
    </>
  );
}
