import { useEffect, useRef, type ReactNode } from "react";

interface Props {
  children: ReactNode;
  onClick: () => void;
  disabled?: boolean;
  /** Takes the focus when it appears, so the game goes on with Enter. */
  focus?: boolean;
  describedBy?: string;
}

/** Enter may still be held or repeated from the last answer. */
const settleMs = 600;

/** The big button that starts something. */
export function SlabButton({ children, onClick, disabled, focus = false, describedBy }: Props) {
  const ref = useRef<HTMLButtonElement>(null);
  const shownAt = useRef(0);
  useEffect(() => {
    if (!focus) return;
    shownAt.current = performance.now();
    ref.current?.focus({ preventScroll: true });
  }, [focus]);
  return (
    <button
      ref={ref}
      type="button"
      className="ar-slab"
      disabled={disabled}
      aria-describedby={describedBy}
      onClick={(e) => {
        const byKeyboard = e.detail === 0;
        if (focus && byKeyboard && performance.now() - shownAt.current < settleMs) return;
        onClick();
      }}
    >
      <span>{children}</span>
    </button>
  );
}
