import type { FieldValues, Path, UseFormSetError } from "react-hook-form";
import { ApiError } from "./client";

/**
 * Copies server-side field errors onto a form. Fields the form does not
 * know about end up on "root" so they are still shown.
 */
export function applyFieldErrors<T extends FieldValues>(err: unknown, setError: UseFormSetError<T>, known: readonly Path<T>[]) {
  if (!(err instanceof ApiError)) {
    setError("root", { message: err instanceof Error ? err.message : "Request failed" });
    return;
  }
  const fields = Object.entries(err.fields);
  if (fields.length === 0) {
    setError("root", { message: err.message });
    return;
  }
  for (const [field, message] of fields) {
    const target = known.find((k) => k === field);
    setError(target ?? "root", { message: target ? message : `${field}: ${message}` });
  }
}
