import type { FieldPath, UseFormReturn } from "react-hook-form";
import { FieldError } from "@/components/form/FieldError";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import type { GroupForm } from "../schema";

interface Props {
  form: UseFormReturn<GroupForm>;
  name: FieldPath<GroupForm>;
  label: string;
  hint?: string;
  error?: string;
}

export function NumberField({ form, name, label, hint, error }: Props) {
  return (
    <div className="grid gap-1.5">
      <Label htmlFor={name}>{label}</Label>
      <Input id={name} type="number" inputMode="numeric" {...form.register(name, { valueAsNumber: true })} />
      {hint && !error && <p className="text-xs text-muted-foreground">{hint}</p>}
      <FieldError message={error} />
    </div>
  );
}
