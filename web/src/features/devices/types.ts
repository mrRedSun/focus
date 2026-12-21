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

export interface DeviceListItem extends Device {
  recent: RecentTraffic[];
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
  return d.label || d.hostname || d.ident;
}
