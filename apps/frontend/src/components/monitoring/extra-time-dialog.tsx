"use client";

import { useState, type FormEvent } from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { monitoringApi } from "@/services/monitoring-api";
import { ApiError } from "@/services/api";
import { randomId } from "@/lib/utils";

interface Props {
  sessionId: string;
  studentName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onGranted: (minutes: number) => void;
}

export function ExtraTimeDialog(props: Props) {
  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className="sm:max-w-md">
        {props.open && <ExtraTimeForm {...props} />}
      </DialogContent>
    </Dialog>
  );
}

function ExtraTimeForm({ sessionId, studentName, onOpenChange, onGranted }: Props) {
  // One id for as long as the dialog is open: a double press or a retry after a
  // lost reply cannot add the time twice.
  const [requestId] = useState(randomId);
  const [minutes, setMinutes] = useState("5");
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    const n = Number(minutes);
    if (!Number.isInteger(n) || n < 1) {
      setProblem("Enter a whole number of minutes, at least 1.");
      return;
    }
    if (reason.trim().length < 3) {
      setProblem("Give a reason of at least 3 characters.");
      return;
    }
    setBusy(true);
    setProblem(null);
    try {
      await monitoringApi.grantExtraTime(sessionId, {
        minutes: n,
        reason: reason.trim(),
        requestId,
      });
      onGranted(n);
      onOpenChange(false);
    } catch (err) {
      setProblem(err instanceof ApiError ? err.message : "The time could not be added.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} noValidate className="space-y-4">
      <DialogHeader>
        <DialogTitle>Give extra time</DialogTitle>
        <DialogDescription>
          Adds time for {studentName}. Your name and the reason are recorded, and it cannot be taken
          back.
        </DialogDescription>
      </DialogHeader>
      <div className="space-y-1.5">
        <Label htmlFor="extra-minutes">Minutes</Label>
        <Input
          id="extra-minutes"
          type="number"
          min={1}
          value={minutes}
          onChange={(e) => setMinutes(e.target.value)}
          disabled={busy}
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="extra-reason">Reason</Label>
        <Textarea
          id="extra-reason"
          rows={3}
          maxLength={500}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          disabled={busy}
        />
      </div>
      {problem && (
        <p role="alert" className="text-sm font-medium text-destructive">
          {problem}
        </p>
      )}
      <DialogFooter>
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={busy}>
          Cancel
        </Button>
        <Button type="submit" disabled={busy}>
          {busy && <Loader2 className="mr-2 size-4 animate-spin" />}
          Add time
        </Button>
      </DialogFooter>
    </form>
  );
}
