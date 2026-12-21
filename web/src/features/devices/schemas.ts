import { z } from "zod";

export const claimSchema = z.object({
  person_id: z.number({ error: "Choose a person" }).int().positive("Choose a person"),
  label: z.string().trim().max(64, "At most 64 characters"),
});
export type ClaimForm = z.infer<typeof claimSchema>;

export const deviceEditSchema = z.object({
  label: z.string().trim().max(64, "At most 64 characters"),
  person_id: z.number().int().positive().nullable(),
});
export type DeviceEditForm = z.infer<typeof deviceEditSchema>;

export const personSchema = z.object({
  name: z.string().trim().min(1, "Enter a name").max(64, "At most 64 characters"),
});
export type PersonForm = z.infer<typeof personSchema>;
