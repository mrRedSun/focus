import type { Device } from "@/features/devices/types";
import type { Person } from "@/features/people/api";
import type { QuotaModel } from "@/features/groups/types";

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

export interface GroupToday {
  group_id: number;
  name: string;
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
