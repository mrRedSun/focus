import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { FieldError } from "@/components/form/FieldError";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useCreatePerson, usePeople } from "@/features/people/queries";
import { applyFieldErrors } from "@/lib/api/apply-field-errors";
import { personSchema, type PersonForm } from "../schemas";

export function PeopleCard() {
  const people = usePeople();
  const create = useCreatePerson();
  const form = useForm<PersonForm>({ resolver: zodResolver(personSchema), defaultValues: { name: "" } });

  const onSubmit = form.handleSubmit(async (values) => {
    try {
      await create.mutateAsync(values.name);
      form.reset();
    } catch (err) {
      applyFieldErrors(err, form.setError, ["name"]);
    }
  });

  return (
    <Card>
      <CardHeader>
        <CardTitle>People</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        {(people.data ?? []).length > 0 && (
          <ul className="flex flex-wrap gap-2 text-sm">
            {people.data?.map((p) => (
              <li key={p.id} className="rounded-md bg-muted px-2 py-1">
                {p.name}
              </li>
            ))}
          </ul>
        )}
        <form onSubmit={(e) => { void onSubmit(e); }} className="flex items-end gap-2" noValidate>
          <div className="grid flex-1 gap-1.5">
            <Label htmlFor="person-name">Add a person</Label>
            <Input id="person-name" placeholder="Name" {...form.register("name")} />
          </div>
          <Button type="submit" variant="secondary" disabled={create.isPending}>
            Add
          </Button>
        </form>
        <FieldError message={form.formState.errors.name?.message ?? form.formState.errors.root?.message} />
      </CardContent>
    </Card>
  );
}
