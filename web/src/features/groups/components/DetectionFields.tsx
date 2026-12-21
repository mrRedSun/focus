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
        hint="Minutes at or below this can be exempt: after an exempt-marker lookup, or with no foreground lookups. 0 turns exemptions off." error={errors?.audio_max_bytes_per_min?.message} />
      <NumberField form={form} name="detection.exempt_marker_window_min" label="Exempt marker window (min)"
        hint="How long an exempt-marker lookup (e.g. music.youtube.com) keeps audio-band minutes exempt."
        error={errors?.exempt_marker_window_min?.message} />
      <NumberField form={form} name="detection.foreground_window_min" label="Foreground window (min)"
        hint="Without a marker, a shared lookup this recent means foreground use."
        error={errors?.foreground_window_min?.message} />
      <NumberField form={form} name="detection.gap_bridge_min" label="Bridge gaps up to (min)"
        error={errors?.gap_bridge_min?.message} />
    </fieldset>
  );
}
