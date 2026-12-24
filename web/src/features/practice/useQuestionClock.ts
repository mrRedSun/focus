import { useEffect, useEffectEvent, useState } from "react";
import { ApiError } from "@/lib/api/client";
import { practiceApi, type Round } from "./api";
import { remaining, type Clock } from "./game/clock";

/** The question has landed and can be read by now. */
const landedMs = 200;

interface Options {
  visible: boolean;
  /** An answer is on its way: it is too late to report the question. */
  isAnswering: () => boolean;
  onTimeout: () => void;
  onLost: (message: string) => void;
}

/**
 * The clock of the current question. It starts once the question is shown
 * (`visible`) on a page that is in view, tells the server so, and then
 * follows the time the server says is left. Null while no clock runs. The
 * server refuses the start when the game is over there: then onLost is called.
 */
export function useQuestionClock(round: Round, { visible, isAnswering, onTimeout, onLost }: Options): Clock | null {
  const [clock, setClock] = useState<Clock | null>(null);
  const { id, seq, limit_ms: limitMs, full_speed_ms: fullSpeedMs, remaining_ms: leftMs } = round;

  const answering = useEffectEvent(isAnswering);
  const lost = useEffectEvent(onLost);

  useEffect(() => {
    if (!visible || limitMs === null) return;
    let current = true;
    let landing: ReturnType<typeof setTimeout> | undefined;
    const run = (left: number) => {
      setClock({ seq, limitMs, fullSpeedMs: fullSpeedMs ?? 0, endsAt: performance.now() + left });
    };
    const start = () => {
      if (document.hidden) return;
      document.removeEventListener("visibilitychange", start);
      landing = setTimeout(() => {
        run(leftMs ?? limitMs);
        if (answering()) return;
        practiceApi.startClock(id, seq).then(
          (r) => {
            if (current && r.seq === seq && r.remaining_ms !== null) run(r.remaining_ms);
          },
          (err: unknown) => {
            if (current && !answering() && err instanceof ApiError && err.status === 409) lost(err.message);
            // Without the report the server counts from when it sent the
            // question. The clock here goes on; the answer shows a real problem.
          },
        );
      }, landedMs);
    };
    document.addEventListener("visibilitychange", start);
    start();
    return () => {
      current = false;
      clearTimeout(landing);
      document.removeEventListener("visibilitychange", start);
    };
  }, [id, seq, limitMs, fullSpeedMs, leftMs, visible]);

  const running = clock?.seq === seq && visible ? clock : null;
  const timeout = useEffectEvent(onTimeout);
  useEffect(() => {
    if (!running) return;
    const t = setTimeout(() => { timeout(); }, remaining(running, performance.now()));
    return () => { clearTimeout(t); };
  }, [running]);
  return running;
}
