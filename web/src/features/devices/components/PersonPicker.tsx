import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { Person } from "@/features/people/api";

const nobody = "none";

interface Props {
  id: string;
  people: Person[];
  value: number | null;
  onChange: (id: number | null) => void;
  allowNobody?: boolean;
}

export function PersonPicker({ id, people, value, onChange, allowNobody = false }: Props) {
  return (
    <Select
      value={value === null ? (allowNobody ? nobody : undefined) : String(value)}
      onValueChange={(v) => { onChange(v === nobody ? null : Number(v)); }}
    >
      <SelectTrigger id={id} className="w-full">
        <SelectValue placeholder="Choose a person" />
      </SelectTrigger>
      <SelectContent>
        {allowNobody && <SelectItem value={nobody}>Nobody</SelectItem>}
        {people.map((p) => (
          <SelectItem key={p.id} value={String(p.id)}>
            {p.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
