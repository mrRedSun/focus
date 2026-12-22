import { Trash2 } from "lucide-react";
import { Controller, useFieldArray, type UseFormReturn } from "react-hook-form";
import { FieldError } from "@/components/form/FieldError";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { GroupForm } from "../schema";
import type { DomainClass } from "../types";

const classes: { value: DomainClass; label: string }[] = [
  { value: "strong", label: "Strong (bytes count)" },
  { value: "shared", label: "Shared (presence only)" },
  { value: "exempt_marker", label: "Exempt marker" },
  { value: "cohosted", label: "Co-hosted (teaches addresses)" },
];

export function DomainsFields({ form }: { form: UseFormReturn<GroupForm> }) {
  const { fields, append, remove } = useFieldArray({ control: form.control, name: "domains" });
  const errors = form.formState.errors.domains;
  return (
    <fieldset className="space-y-2">
      <legend className="mb-1 text-sm font-medium">Domains</legend>
      <p className="text-xs text-muted-foreground">
        Strong: bytes to its addresses count. Shared: lookups only show the group is in use. Exempt marker: a
        lookup makes audio-rate minutes exempt. Co-hosted: another service on the group&apos;s own servers
        (gvt1.com on YouTube&apos;s); its lookups teach which addresses are the group&apos;s, never make them
        ambiguous, and the device that looked it up is not charged.
      </p>
      {fields.map((field, i) => (
        <div key={field.id} className="grid grid-cols-[1fr_auto] gap-2 sm:grid-cols-[1fr_14rem_auto]">
          <div className="col-span-2 sm:col-span-1">
            <Input aria-label={`Domain ${String(i + 1)}`} placeholder="example.com" {...form.register(`domains.${i}.suffix`)} />
            <FieldError message={errors?.[i]?.suffix?.message} />
          </div>
          <Controller
            control={form.control}
            name={`domains.${i}.class`}
            render={({ field: f }) => (
              <Select value={f.value} onValueChange={f.onChange}>
                <SelectTrigger aria-label={`Class of domain ${String(i + 1)}`} className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {classes.map((c) => (
                    <SelectItem key={c.value} value={c.value}>
                      {c.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
          />
          <Button type="button" variant="ghost" size="icon" aria-label={`Remove domain ${String(i + 1)}`} onClick={() => { remove(i); }}>
            <Trash2 />
          </Button>
        </div>
      ))}
      <FieldError message={errors?.message ?? errors?.root?.message} />
      <Button type="button" variant="outline" size="sm" onClick={() => { append({ suffix: "", class: "strong" }); }}>
        Add domain
      </Button>
    </fieldset>
  );
}
