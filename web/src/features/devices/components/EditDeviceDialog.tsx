import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { Controller, useForm } from "react-hook-form";
import { FieldError } from "@/components/form/FieldError";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { usePeople } from "@/features/people/queries";
import { applyFieldErrors } from "@/lib/api/apply-field-errors";
import { useUpdateDevice } from "../queries";
import { deviceEditSchema, type DeviceEditForm } from "../schemas";
import { deviceName, type Device } from "../types";
import { PersonPicker } from "./PersonPicker";

export function EditDeviceDialog({ device }: { device: Device }) {
  const [open, setOpen] = useState(false);
  const people = usePeople();
  const update = useUpdateDevice();
  const form = useForm<DeviceEditForm>({
    resolver: zodResolver(deviceEditSchema),
    values: { label: device.label, person_id: device.person_id },
  });

  const onSubmit = form.handleSubmit(async (values) => {
    try {
      await update.mutateAsync({ id: device.id, body: values });
      setOpen(false);
    } catch (err) {
      applyFieldErrors(err, form.setError, ["label", "person_id"]);
    }
  });

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="ghost" size="sm">
          Edit
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{deviceName(device)}</DialogTitle>
          <DialogDescription>
            {device.kind === "wireguard" ? "WireGuard peer" : "MAC"} {device.ident}.{" "}
            {device.person_id === null
              ? "Assigning stores this device's usage from now on; earlier traffic was not kept."
              : "Reassigning changes charging from now on; run a replay to change past days. Unassigning deletes the device's stored per-minute usage."}
          </DialogDescription>
        </DialogHeader>
        <form id={`device-${String(device.id)}`} onSubmit={(e) => { void onSubmit(e); }} className="grid gap-4" noValidate>
          <div className="grid gap-1.5">
            <Label htmlFor={`label-${String(device.id)}`}>Label</Label>
            <Input id={`label-${String(device.id)}`} placeholder={device.hostname || device.learned_name} {...form.register("label")} />
            <FieldError message={form.formState.errors.label?.message} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor={`owner-${String(device.id)}`}>Belongs to</Label>
            <Controller
              control={form.control}
              name="person_id"
              render={({ field }) => (
                <PersonPicker id={`owner-${String(device.id)}`} people={people.data ?? []} value={field.value}
                  onChange={field.onChange} allowNobody />
              )}
            />
            <FieldError message={form.formState.errors.person_id?.message ?? form.formState.errors.root?.message} />
          </div>
        </form>
        <DialogFooter>
          <Button type="submit" form={`device-${String(device.id)}`} disabled={update.isPending}>
            Save
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
