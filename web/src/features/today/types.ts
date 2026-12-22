import type { Device } from "@/features/devices/types";
import type { Person } from "@/features/people/api";
import type { EnforcementMode, QuotaModel, Reward } from "@/features/groups/types";

export interface Span {
  start: string;
  end: string;
}

export interface QuotaState {
  model: QuotaModel;
  limit_min: number;
  used_min: number;
  remaining_min: number;
  would_block: boolean;
  blocked_until: string | null;
  window_start: string;
  next_reset: string | null;
}

export interface WouldBeBlock {
  person_id: number;
  group_id: number;
  start: string;
  end: string;
  used_min: number;
  limit_min: number;
  model: QuotaModel;
}

export interface DeviceToday {
  device: Device;
  active_min: number;
  exempt_min: number;
  bytes: number;
  active: Span[];
}

/** What the plan does with a person's current block of an enforced group. */
export type BlockStatus = "blocking" | "excepted" | "no_addresses" | "no_devices" | "truncated";
/** Whether the router confirmed it. Only "applied" means the router holds it. */
export type RouterState = "applied" | "pending" | "failed" | "unavailable";

export interface BlockException {
  kind: "unblock" | "earned";
  start: string;
  until: string;
}

export interface Enforcement {
  status: BlockStatus;
  router: RouterState;
  since: string;
  until: string;
  confirmed_at: string | null;
  addresses: string[];
  applied_addresses: string[];
  devices: number;
  exception: BlockException | null;
  last_error: string;
}

export interface Unblock {
  id: number;
  person_id: number;
  group_id: number;
  created_at: string;
  until: string;
  created_by: string;
}

export interface GroupToday {
  group_id: number;
  name: string;
  mode: EnforcementMode;
  enforcement: Enforcement | null;
  reward: Reward;
  /** Charged minutes that fell into earned breaks. */
  earned_min: number;
  charged_min: number;
  charged: Span[];
  quota: QuotaState;
  would_be_blocks: WouldBeBlock[];
  devices: DeviceToday[];
}

export interface Today {
  person: Person;
  date: string;
  day_start: string;
  day_end: string;
  now: string;
  groups: GroupToday[];
}
