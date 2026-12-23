import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { meKeys } from "@/features/me/queries";
import { todayKeys } from "@/features/today/queries";
import { devicesApi } from "./api";
import type { DeviceUpdate } from "./types";

export const deviceKeys = {
  all: ["devices"] as const,
};

export function useDevices() {
  return useQuery({ queryKey: deviceKeys.all, queryFn: ({ signal }) => devicesApi.list(signal) });
}

function useInvalidateDevices() {
  const qc = useQueryClient();
  return () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: deviceKeys.all }),
      qc.invalidateQueries({ queryKey: meKeys.all }),
      qc.invalidateQueries({ queryKey: todayKeys.all }),
    ]);
}

export function useUpdateDevice() {
  const invalidate = useInvalidateDevices();
  return useMutation({
    mutationFn: ({ id, body }: { id: number; body: DeviceUpdate }) => devicesApi.update(id, body),
    onSuccess: invalidate,
  });
}

export function useClaimDevice() {
  const invalidate = useInvalidateDevices();
  return useMutation({ mutationFn: devicesApi.claim, onSuccess: invalidate });
}

export function useSetDeviceIgnored() {
  const invalidate = useInvalidateDevices();
  return useMutation({
    mutationFn: ({ id, ignored }: { id: number; ignored: boolean }) => devicesApi.setIgnored(id, ignored),
    onSuccess: invalidate,
  });
}

export function useRejectRecognition() {
  const invalidate = useInvalidateDevices();
  return useMutation({ mutationFn: devicesApi.rejectRecognition, onSuccess: invalidate });
}
