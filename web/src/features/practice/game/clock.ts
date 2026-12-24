/** The running clock of a question, in the time of performance.now(). */
export interface Clock {
  seq: number;
  limitMs: number;
  /** The first part of the clock, in which speed still pays in full. */
  fullSpeedMs: number;
  endsAt: number;
}

/** Where the speed points start to fall, as a share of the clock from its start. */
export function dropAt(clock: Pick<Clock, "limitMs" | "fullSpeedMs">): number {
  return Math.min(1, clock.fullSpeedMs / clock.limitMs);
}

export function remaining(clock: Clock, now: number): number {
  return Math.max(0, clock.endsAt - now);
}
