import { Controller, useWatch, type UseFormReturn } from "react-hook-form";
import { FieldError } from "@/components/form/FieldError";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { GroupForm } from "../schema";
import { NumberField } from "./NumberField";

export function EnforcementFields({ form }: { form: UseFormReturn<GroupForm> }) {
  const mode = useWatch({ control: form.control, name: "mode" });
  return (
    <fieldset className="grid gap-4 sm:grid-cols-2">
      <legend className="mb-3 text-sm font-medium">Blocking</legend>
      <div className="grid gap-1.5">
        <Label htmlFor="mode">Mode</Label>
        <Controller
          control={form.control}
          name="mode"
          render={({ field }) => (
            <Select value={field.value} onValueChange={field.onChange}>
              <SelectTrigger id="mode" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="shadow">Shadow (only show what would be blocked)</SelectItem>
                <SelectItem value="enforce">Enforce (block on the router)</SelectItem>
              </SelectContent>
            </Select>
          )}
        />
        <FieldError message={form.formState.errors.mode?.message} />
      </div>
      <p className="text-xs text-muted-foreground sm:self-end">
        {mode === "enforce"
          ? "When the quota is used up, the person's devices cannot reach this group's own addresses until the block ends. Shared CDN and front-end addresses are never blocked."
          : "Nothing is blocked. The dashboard shows when a block would start."}
      </p>
      <NumberField
        form={form}
        name="reward.minutes"
        label="Most minutes per game"
        hint="A perfect practice game adds this much to the allowance of the day. The score decides: each of five stars is a fifth, rounded up to whole minutes."
        error={form.formState.errors.reward?.minutes?.message}
      />
      <NumberField
        form={form}
        name="reward.rounds"
        label="Rewarded games per day"
        hint="0 means no limit. Practice past it earns nothing."
        error={form.formState.errors.reward?.rounds?.message}
      />
    </fieldset>
  );
}
