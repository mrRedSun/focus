import { http } from "@/lib/api/client";
import type { Device } from "@/features/devices/types";

export interface Me {
  user: string;
  client_ip: string;
  timezone: string;
  resolved: boolean;
  kind?: "wifi" | "wireguard";
  ident?: string;
  hostname?: string;
  device: Device | null;
}

export const meApi = {
  get: (signal?: AbortSignal) => http.get<Me>("/api/me", signal),
};
