import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { usePeople } from "./queries";
import { useSelectedPerson } from "./useSelectedPerson";

export function PersonSelect() {
  const people = usePeople();
  const { personId, setPersonId } = useSelectedPerson();
  const list = people.data ?? [];
  if (list.length === 0) return null;
  return (
    <Select value={personId ? String(personId) : undefined} onValueChange={(v) => { setPersonId(Number(v)); }}>
      <SelectTrigger size="sm" className="w-36" aria-label="Person">
        <SelectValue placeholder="Person" />
      </SelectTrigger>
      <SelectContent>
        {list.map((p) => (
          <SelectItem key={p.id} value={String(p.id)}>
            {p.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
