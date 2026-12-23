import { FieldError } from "@/components/form/FieldError";
import { Button } from "@/components/ui/button";
import { formatDateTime } from "@/lib/format";
import { useRejectRecognition } from "../queries";
import { deviceName, type Device, type Recognition } from "../types";

interface Props {
  device: Device;
  recognition: Recognition;
  /** The device it was recognised as, when it is still known. */
  source: Device | undefined;
  timeZone: string;
}

/** Says that a device was assigned automatically, and lets a person undo it. */
export function RecognisedNote({ device, recognition, source, timeZone }: Props) {
  const reject = useRejectRecognition();
  const noteId = `recognised-${String(device.id)}`;
  return (
    <div className="mt-1 grid max-w-64 justify-items-start gap-1.5 whitespace-normal">
      <p id={noteId} className="text-xs text-muted-foreground">
        Recognised as{" "}
        <span className="font-medium text-foreground">{source ? deviceName(source) : "another device"}</span> after its
        Wi-Fi address changed ({formatDateTime(recognition.at, timeZone)}).
      </p>
      <Button
        variant="outline"
        size="sm"
        aria-describedby={noteId}
        disabled={reject.isPending}
        title="Unassign it, delete its stored per-minute usage and never assign it automatically again"
        onClick={() => { reject.mutate(device.id); }}
      >
        Not this device
      </Button>
      <FieldError message={reject.error?.message} />
    </div>
  );
}
