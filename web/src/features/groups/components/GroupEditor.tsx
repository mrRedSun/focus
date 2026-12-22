import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { FieldError } from "@/components/form/FieldError";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Separator } from "@/components/ui/separator";
import { applyFieldErrors } from "@/lib/api/apply-field-errors";
import { useSaveGroup } from "../queries";
import { emptyGroup, groupSchema, toForm, toInput, type GroupForm } from "../schema";
import type { Group } from "../types";
import { DetectionFields } from "./DetectionFields";
import { DomainsFields } from "./DomainsFields";
import { EnforcementFields } from "./EnforcementFields";
import { QuotaFields } from "./QuotaFields";

interface Props {
  group: Group | null;
  onSaved: (g: Group) => void;
}

const serverFields = ["name", "mode", "reward.minutes", "reward.rounds", "quota.limit_min", "quota.reset_at", "quota.window_min", "quota.block_min",
  "detection.active_bytes_per_min", "detection.audio_max_bytes_per_min", "detection.exempt_marker_window_min",
  "detection.foreground_window_min", "detection.gap_bridge_min"] as const;

export function GroupEditor({ group, onSaved }: Props) {
  const save = useSaveGroup();
  const form = useForm<GroupForm>({
    resolver: zodResolver(groupSchema),
    values: group ? toForm(group) : emptyGroup,
  });

  const onSubmit = form.handleSubmit(async (values) => {
    try {
      onSaved(await save.mutateAsync({ id: group?.id ?? null, body: toInput(values) }));
    } catch (err) {
      applyFieldErrors(err, form.setError, serverFields);
    }
  });

  return (
    <Card>
      <CardHeader>
        <CardTitle>{group ? group.name : "New group"}</CardTitle>
        <CardDescription>
          Changes apply from the next poll. To recompute past days run{" "}
          <code className="text-xs">focus replay -from … -to …</code>.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form onSubmit={(e) => { void onSubmit(e); }} className="space-y-6" noValidate>
          <div className="grid max-w-sm gap-1.5">
            <Label htmlFor="name">Name</Label>
            <Input id="name" {...form.register("name")} />
            <FieldError message={form.formState.errors.name?.message} />
          </div>
          <Separator />
          <DomainsFields form={form} />
          <Separator />
          <QuotaFields form={form} />
          <Separator />
          <EnforcementFields form={form} />
          <Separator />
          <DetectionFields form={form} />
          <div className="flex items-center gap-3">
            <Button type="submit" disabled={save.isPending || !form.formState.isDirty}>
              Save
            </Button>
            {save.isSuccess && !form.formState.isDirty && <span className="text-sm text-muted-foreground">Saved.</span>}
          </div>
          <FieldError message={form.formState.errors.root?.message} />
        </form>
      </CardContent>
    </Card>
  );
}
