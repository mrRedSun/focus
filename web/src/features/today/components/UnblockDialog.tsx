import { useState } from "react";
import { FieldError } from "@/components/form/FieldError";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { formatDateTime } from "@/lib/format";
import { useUnblock } from "../queries";

interface Props {
  personId: number;
  personName: string;
  groupId: number;
  groupName: string;
  until: string;
  timeZone: string;
}

/** Asks before lifting a block until its end; the server logs who did it. */
export function UnblockDialog({ personId, personName, groupId, groupName, until, timeZone }: Props) {
  const [open, setOpen] = useState(false);
  const unblock = useUnblock();
  const confirm = async () => {
    try {
      await unblock.mutateAsync({ person_id: personId, group_id: groupId });
      setOpen(false);
    } catch {
      // The error is shown in the dialog.
    }
  };
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        if (!o) unblock.reset();
      }}
    >
      <DialogTrigger asChild>
        <Button variant="outline" size="sm">
          Unblock for today
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Unblock {groupName} for today?</DialogTitle>
          <DialogDescription>
            {personName} can use {groupName} on all their devices until {formatDateTime(until, timeZone)}, when the
            quota resets. Usage keeps being counted. The unblock is logged with your name.
          </DialogDescription>
        </DialogHeader>
        <FieldError message={unblock.error?.message} />
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="outline">Cancel</Button>
          </DialogClose>
          <Button onClick={() => void confirm()} disabled={unblock.isPending}>
            Unblock
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
