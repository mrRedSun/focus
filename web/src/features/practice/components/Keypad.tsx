import { Delete } from "lucide-react";
import { useRef, type ReactNode, type Ref } from "react";
import { BlockText } from "./BlockText";

interface Props {
  ref?: Ref<HTMLDivElement>;
  onDigit: (d: string) => void;
  onBackspace: () => void;
  onSubmit: () => void;
}

const keys = ["1", "2", "3", "4", "5", "6", "7", "8", "9"];

/** Reacts when the finger lands, not when it leaves; clicks without a pointer (keyboard, screen reader) work too. */
function Key({ name, onPress, children, strong }: { name: string; onPress: () => void; children: ReactNode; strong?: boolean }) {
  const pressed = useRef(false);
  return (
    <button
      type="button"
      className="ar-key"
      data-key={name}
      data-strong={strong}
      aria-label={name}
      // Keeps the focus in the answer field.
      onMouseDown={(e) => { e.preventDefault(); }}
      onPointerDown={(e) => {
        if (e.button !== 0) return;
        pressed.current = true;
        onPress();
      }}
      onClick={() => {
        if (!pressed.current) onPress();
        pressed.current = false;
      }}
    >
      <span>{children}</span>
    </button>
  );
}

/** A large on-screen number pad; the keyboard works too. */
export function Keypad({ ref, onDigit, onBackspace, onSubmit }: Props) {
  return (
    <div ref={ref} className="ar-keypad" role="group" aria-label="Number pad">
      {keys.map((k) => (
        <Key key={k} name={k} onPress={() => { onDigit(k); }}>
          <BlockText>{k}</BlockText>
        </Key>
      ))}
      <Key name="Delete" onPress={onBackspace}>
        <Delete aria-hidden />
      </Key>
      <Key name="0" onPress={() => { onDigit("0"); }}>
        <BlockText>0</BlockText>
      </Key>
      <Key name="OK" onPress={onSubmit} strong>
        <BlockText>OK</BlockText>
      </Key>
    </div>
  );
}
