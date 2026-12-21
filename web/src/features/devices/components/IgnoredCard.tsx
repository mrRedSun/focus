import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { useSetDeviceIgnored } from "../queries";
import { deviceName, type DeviceListItem } from "../types";

/** Ignored devices: only the identity is kept, so they can be recognised and un-ignored. */
export function IgnoredCard({ devices }: { devices: DeviceListItem[] }) {
  const setIgnored = useSetDeviceIgnored();
  return (
    <Card>
      <CardHeader>
        <CardTitle>Ignored</CardTitle>
        <CardDescription>Nothing is recorded about these devices beyond their identity.</CardDescription>
      </CardHeader>
      <CardContent>
        <ul className="grid gap-2">
          {devices.map((d) => (
            <li key={d.id} className="flex items-center justify-between gap-3">
              <span className="font-mono text-xs text-muted-foreground">{deviceName(d)}</span>
              <Button
                variant="ghost"
                size="sm"
                disabled={setIgnored.isPending}
                onClick={() => { setIgnored.mutate({ id: d.id, ignored: false }); }}
              >
                Stop ignoring
              </Button>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}
