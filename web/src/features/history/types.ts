import type { Person } from "@/features/people/api";

export interface HistoryGroup {
  group_id: number;
  charged_min: number;
  active_device_min: number;
  exempt_min: number;
  bytes: number;
  ambiguous_bytes: number;
  ambiguous_min: number;
  /** Part of bytes attributed through the shared address list. */
  shared_bytes: number;
  /** Active device-minutes with bytes from the shared address list. */
  shared_active_min: number;
  would_be_blocks: number;
  /** Blocks the router confirmed that started this day. */
  enforced_blocks: number;
}

export interface HistoryDay {
  date: string;
  groups: HistoryGroup[];
}

export interface History {
  person: Person;
  groups: { id: number; name: string }[];
  days: HistoryDay[];
}

export interface HistoryRange {
  from: string;
  to: string;
}
