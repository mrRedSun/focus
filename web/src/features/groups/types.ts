export type DomainClass = "strong" | "shared" | "exempt_marker" | "cohosted";
export type QuotaModel = "daily" | "rolling";
export type EnforcementMode = "shadow" | "enforce";

export interface DomainRule {
  suffix: string;
  class: DomainClass;
}

export interface Detection {
  active_bytes_per_min: number;
  audio_max_bytes_per_min: number;
  exempt_marker_window_min: number;
  foreground_window_min: number;
  gap_bridge_min: number;
}

export interface Quota {
  model: QuotaModel;
  limit_min: number;
  reset_at: string;
  window_min: number;
  block_min: number;
}

export interface Group {
  id: number;
  name: string;
  domains: DomainRule[];
  detection: Detection;
  quota: Quota;
  mode: EnforcementMode;
  /** The most a practice game earns during a block, and how many games a day; rounds 0 = no daily limit. */
  reward: Reward;
}

export interface Reward {
  minutes: number;
  rounds: number;
}

export type GroupInput = Omit<Group, "id">;
