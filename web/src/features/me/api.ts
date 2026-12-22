import { http } from "@/lib/api/client";
import type { Device } from "@/features/devices/types";

export interface Me {
  user: string;
  /** May change people, devices, groups and blocks (proxy.admin_users). */
  admin: boolean;
  client_ip: string;
  timezone: string;
  /** True before the server has read the router for the first time. */
  pending: boolean;
  /** True when the address is outside the home client networks, so no device can be resolved. */
  outside: boolean;
  resolved: boolean;
  kind?: "wifi" | "wireguard";
  ident?: string;
  hostname?: string;
  device: Device | null;
}

export const meApi = {
  get: (signal?: AbortSignal) => http.get<Me>("/api/me", signal),
};
