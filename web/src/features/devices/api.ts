import { http } from "@/lib/api/client";
import type { Device, DeviceClaim, DeviceListItem, DeviceUpdate } from "./types";

export const devicesApi = {
  list: (signal?: AbortSignal) => http.get<DeviceListItem[]>("/api/devices", signal),
  update: (id: number, body: DeviceUpdate) => http.patch<Device>(`/api/devices/${String(id)}`, body),
  claim: (body: DeviceClaim) => http.post<Device>("/api/devices/claim", body),
  setIgnored: (id: number, ignored: boolean) => http.put<Device>(`/api/devices/${String(id)}/ignored`, { ignored }),
  rejectRecognition: (id: number) => http.delete<Device>(`/api/devices/${String(id)}/recognition`),
};
