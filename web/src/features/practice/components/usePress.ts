import { useRef, type MouseEvent, type PointerEvent } from "react";

/**
 * Handlers for a button that reacts when the finger lands, not when it
 * leaves. Clicks without a pointer (keyboard, screen reader) work too. The
 * focus stays where it is.
 */
export function usePress(onPress: () => void) {
  const pressed = useRef(false);
  return {
    onMouseDown: (e: MouseEvent) => { e.preventDefault(); },
    onPointerDown: (e: PointerEvent) => {
      if (e.button !== 0) return;
      pressed.current = true;
      onPress();
    },
    onClick: () => {
      if (!pressed.current) onPress();
      pressed.current = false;
    },
  };
}
