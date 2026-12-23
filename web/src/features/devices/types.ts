export interface Device {
  id: number;
  kind: "wifi" | "wireguard";
  ident: string;
  label: string;
  hostname: string;
  person_id: number | null;
  last_ip: string;
  first_seen: string | null;
  last_seen: string | null;
  claimed_by: string;
  /** Ignored devices keep only their identity; nothing is recorded about them. */
  ignored: boolean;
  /** When usage storage started; null when unassigned or assigned before this was recorded. */
  assigned_at: string | null;
  /** The name the device announces on the network; empty when it never said. */
  learned_name: string;
  /** Set while the device is assigned because it was recognised as another one. */
  recognised: Recognition | null;
}

export interface Recognition {
  /** The assigned device it was recognised as. */
  device_id: number;
  at: string;
}

export interface RecentTraffic {
  group_id: number;
  bytes: number;
  ambiguous_bytes: number;
  active_min: number;
  exempt_min: number;
  lookup_min: number;
  last_activity: string;
}

/** The last time an unassigned device used a group; nothing else is stored for it. */
export interface TouchedGroup {
  group_id: number;
  last_seen: string;
}

export interface DeviceListItem extends Device {
  /** Assigned devices only. */
  recent: RecentTraffic[];
  /** Unassigned devices only, newest first. */
  touched: TouchedGroup[];
}

export interface DeviceUpdate {
  label: string;
  person_id: number | null;
}

export interface DeviceClaim {
  person_id: number;
  label: string;
}

export function deviceName(d: Device): string {
  return d.label || d.hostname || d.learned_name || d.ident;
}
