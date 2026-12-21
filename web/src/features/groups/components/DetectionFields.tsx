import type { UseFormReturn } from "react-hook-form";
import type { GroupForm } from "../schema";
import { NumberField } from "./NumberField";

export function DetectionFields({ form }: { form: UseFormReturn<GroupForm> }) {
  const errors = form.formState.errors.detection;
  return (
    <fieldset className="grid gap-4 sm:grid-cols-2">
      <legend className="mb-3 text-sm font-medium">Detection</legend>
      <NumberField form={form} name="detection.active_bytes_per_min" label="Active from (bytes/min)"
        hint="Strong-class download that makes a minute active." error={errors?.active_bytes_per_min?.message} />
      <NumberField form={form} name="detection.audio_max_bytes_per_min" label="Audio band up to (bytes/min)"
        hint="0 turns the background-audio rule off." error={errors?.audio_max_bytes_per_min?.message} />
      <NumberField form={form} name="detection.exempt_marker_window_min" label="Exempt marker window (min)"
        error={errors?.exempt_marker_window_min?.message} />
      <NumberField form={form} name="detection.foreground_window_min" label="Foreground window (min)"
        error={errors?.foreground_window_min?.message} />
      <NumberField form={form} name="detection.gap_bridge_min" label="Bridge gaps up to (min)"
        error={errors?.gap_bridge_min?.message} />
    </fieldset>
  );
}
