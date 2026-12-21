import { Controller, useWatch, type UseFormReturn } from "react-hook-form";
import { FieldError } from "@/components/form/FieldError";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { GroupForm } from "../schema";
import { NumberField } from "./NumberField";

export function QuotaFields({ form }: { form: UseFormReturn<GroupForm> }) {
  const model = useWatch({ control: form.control, name: "quota.model" });
  const errors = form.formState.errors.quota;
  return (
    <fieldset className="grid gap-4 sm:grid-cols-2">
      <legend className="mb-3 text-sm font-medium">Quota</legend>
      <div className="grid gap-1.5">
        <Label htmlFor="quota.model">Model</Label>
        <Controller
          control={form.control}
          name="quota.model"
          render={({ field }) => (
            <Select value={field.value} onValueChange={field.onChange}>
              <SelectTrigger id="quota.model" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="daily">Daily (resets at a time of day)</SelectItem>
                <SelectItem value="rolling">Rolling window</SelectItem>
              </SelectContent>
            </Select>
          )}
        />
      </div>
      <NumberField form={form} name="quota.limit_min" label="Limit (minutes)" error={errors?.limit_min?.message} />
      {model === "daily" ? (
        <div className="grid gap-1.5">
          <Label htmlFor="quota.reset_at">Day resets at</Label>
          <Input id="quota.reset_at" type="time" {...form.register("quota.reset_at")} />
          <FieldError message={errors?.reset_at?.message} />
        </div>
      ) : (
        <>
          <NumberField form={form} name="quota.window_min" label="Window (minutes)" error={errors?.window_min?.message} />
          <NumberField
            form={form}
            name="quota.block_min"
            label="Block for (minutes)"
            hint="The window restarts when the block ends."
            error={errors?.block_min?.message}
          />
        </>
      )}
    </fieldset>
  );
}
