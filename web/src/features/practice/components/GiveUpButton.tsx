import { X } from "lucide-react";
import { useEffect, useState } from "react";

/** Asks once more, because a slip of the finger would end the whole game. */
export function GiveUpButton({ onGiveUp }: { onGiveUp: () => void }) {
  const [asking, setAsking] = useState(false);
  useEffect(() => {
    if (!asking) return;
    const t = setTimeout(() => { setAsking(false); }, 3000);
    return () => { clearTimeout(t); };
  }, [asking]);
  return (
    <button
      type="button"
      className="ar-tool"
      data-asking={asking}
      aria-label={asking ? "Really give up?" : "Give up this game"}
      onMouseDown={(e) => { e.preventDefault(); }}
      onClick={() => {
        if (asking) onGiveUp();
        else setAsking(true);
      }}
    >
      {asking ? "Give up?" : <X aria-hidden />}
    </button>
  );
}
