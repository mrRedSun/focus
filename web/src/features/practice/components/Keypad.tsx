import { Delete } from "lucide-react";
import { Button } from "@/components/ui/button";

interface Props {
  onDigit: (d: string) => void;
  onBackspace: () => void;
  onSubmit: () => void;
  disabled?: boolean;
}

const keys = ["1", "2", "3", "4", "5", "6", "7", "8", "9"];

/** A large on-screen number pad for phones; the keyboard works too. */
export function Keypad({ onDigit, onBackspace, onSubmit, disabled }: Props) {
  const key = "h-14 text-2xl font-semibold tabular-nums sm:h-12 sm:text-xl";
  return (
    <div className="mx-auto grid w-full max-w-xs grid-cols-3 gap-2" role="group" aria-label="Number pad">
      {keys.map((k) => (
        <Button key={k} type="button" variant="outline" className={key} disabled={disabled} onClick={() => { onDigit(k); }}>
          {k}
        </Button>
      ))}
      <Button type="button" variant="outline" className={key} disabled={disabled} onClick={onBackspace} aria-label="Delete">
        <Delete className="size-6" />
      </Button>
      <Button type="button" variant="outline" className={key} disabled={disabled} onClick={() => { onDigit("0"); }}>
        0
      </Button>
      <Button type="button" className={key} disabled={disabled} onClick={onSubmit}>
        OK
      </Button>
    </div>
  );
}
