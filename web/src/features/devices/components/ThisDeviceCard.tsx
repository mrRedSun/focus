import { zodResolver } from "@hookform/resolvers/zod";
import { Controller, useForm } from "react-hook-form";
import { FieldError } from "@/components/form/FieldError";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import type { Me } from "@/features/me/api";
import { useMe } from "@/features/me/queries";
import { usePeople } from "@/features/people/queries";
import { applyFieldErrors } from "@/lib/api/apply-field-errors";
import { useClaimDevice } from "../queries";
import { claimSchema, type ClaimForm } from "../schemas";
import { deviceName } from "../types";
import { PersonPicker } from "./PersonPicker";

function describe(m: Me | undefined, error: Error | null): string {
  if (error) return error.message;
  if (!m) return "Looking up this device…";
  if (m.resolved) return `${m.kind === "wireguard" ? "WireGuard peer" : "MAC"} ${m.ident ?? ""} at ${m.client_ip}`;
  if (!m.client_ip) return "The proxy did not send a client address.";
  if (m.outside)
    return `You reached focus from outside the home network (${m.client_ip}), so it can't tell which device this is. Use the home DNS on this device, or assign it from the device list below.`;
  if (m.pending) return "The router has not been read yet; try again in a minute.";
  return `${m.client_ip} is not in the router's leases or ARP table.`;
}

export function ThisDeviceCard() {
  const me = useMe();
  const people = usePeople();
  const claim = useClaimDevice();
  const form = useForm<ClaimForm>({
    resolver: zodResolver(claimSchema),
    values: { person_id: me.data?.device?.person_id ?? 0, label: me.data?.device?.label ?? "" },
  });

  const onSubmit = form.handleSubmit(async (values) => {
    try {
      await claim.mutateAsync(values);
    } catch (err) {
      applyFieldErrors(err, form.setError, ["person_id", "label"]);
    }
  });

  const m = me.data;
  const owner = people.data?.find((p) => p.id === m?.device?.person_id);
  return (
    <Card>
      <CardHeader>
        <CardTitle>This device</CardTitle>
        <CardDescription>{describe(m, me.error)}</CardDescription>
      </CardHeader>
      {m?.resolved && (
        <CardContent>
          {m.device && (
            <p className="mb-4 text-sm">
              Known as <span className="font-medium">{deviceName(m.device)}</span>
              {owner ? `, belongs to ${owner.name}.` : ", not assigned yet."}
            </p>
          )}
          {!owner && (
            <p className="mb-4 text-sm text-muted-foreground">
              Usage is stored from the moment you claim this device; earlier traffic was not kept.
            </p>
          )}
          <form onSubmit={(e) => { void onSubmit(e); }} className="grid gap-4 sm:grid-cols-[1fr_1fr_auto] sm:items-end" noValidate>
            <div className="grid gap-1.5">
              <Label htmlFor="claim-person">Belongs to</Label>
              <Controller
                control={form.control}
                name="person_id"
                render={({ field }) => (
                  <PersonPicker id="claim-person" people={people.data ?? []} value={field.value || null}
                    onChange={(v) => { field.onChange(v ?? 0); }} />
                )}
              />
              <FieldError message={form.formState.errors.person_id?.message} />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="claim-label">Label</Label>
              <Input id="claim-label" placeholder={m.hostname || "e.g. iPhone"} {...form.register("label")} />
              <FieldError message={form.formState.errors.label?.message} />
            </div>
            <Button type="submit" disabled={claim.isPending}>
              This is my device
            </Button>
            <div className="sm:col-span-3">
              <FieldError message={form.formState.errors.root?.message} />
              {claim.isSuccess && <p className="text-sm text-muted-foreground">Saved.</p>}
            </div>
          </form>
        </CardContent>
      )}
    </Card>
  );
}
