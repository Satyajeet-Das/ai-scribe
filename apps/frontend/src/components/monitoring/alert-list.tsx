"use client";

import { useState, type FormEvent } from "react";
import Link from "next/link";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { monitoringApi } from "@/services/monitoring-api";
import { ApiError } from "@/services/api";
import type { MonitoringAlert } from "@/types/monitoring";
import { alertLabel, dateTime } from "./labels";

/** Alerts, each of which a person can acknowledge with an optional note. */
export function AlertList({
  alerts,
  onChanged,
  linkToSession = false,
}: {
  alerts: MonitoringAlert[];
  onChanged: () => void;
  linkToSession?: boolean;
}) {
  const open = alerts.filter((a) => a.status === "OPEN").length;
  return (
    <div className="space-y-2">
      {/* Announced only when the number changes, not on every refresh. */}
      <p role="status" className="text-sm font-medium">
        {open === 0 ? "No open alerts." : `${open} open ${open === 1 ? "alert" : "alerts"}.`}
      </p>
      {alerts.length > 0 && (
        <ul className="divide-y rounded-lg border">
          {alerts.map((alert) => (
            <AlertItem
              key={alert.id}
              alert={alert}
              onChanged={onChanged}
              linkToSession={linkToSession}
            />
          ))}
        </ul>
      )}
    </div>
  );
}

function AlertItem({
  alert,
  onChanged,
  linkToSession,
}: {
  alert: MonitoringAlert;
  onChanged: () => void;
  linkToSession: boolean;
}) {
  const [writing, setWriting] = useState(false);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const name = `${alertLabel(alert.kind)} for ${alert.studentName}`;

  const acknowledge = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setProblem(null);
    try {
      await monitoringApi.acknowledgeAlert(alert.id, note.trim());
      setWriting(false);
      onChanged();
    } catch (err) {
      setProblem(err instanceof ApiError ? err.message : "The alert could not be acknowledged.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <li className="space-y-2 p-3 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span>
          <strong>{alertLabel(alert.kind)}</strong>{" "}
          {linkToSession ? (
            <Link className="underline" href={`/monitoring/sessions/${alert.sessionId}`}>
              {alert.studentName}
            </Link>
          ) : (
            alert.studentName
          )}
          <span className="block text-xs text-muted-foreground">
            {dateTime(alert.lastAt)}
            {alert.occurrences > 1 && ` · ${alert.occurrences} times`}
          </span>
        </span>
        {alert.status === "OPEN" ? (
          !writing && (
            <Button
              variant="outline"
              size="sm"
              aria-label={`Acknowledge: ${name}`}
              onClick={() => setWriting(true)}
            >
              Acknowledge
            </Button>
          )
        ) : (
          <span className="text-xs text-muted-foreground">
            Acknowledged{alert.note ? `: ${alert.note}` : ""}
          </span>
        )}
      </div>
      {writing && alert.status === "OPEN" && (
        <form onSubmit={acknowledge} className="flex flex-wrap items-end gap-2">
          <div className="grow space-y-1">
            <Label htmlFor={`note-${alert.id}`}>Note (optional)</Label>
            <Input
              id={`note-${alert.id}`}
              value={note}
              maxLength={500}
              onChange={(e) => setNote(e.target.value)}
              disabled={busy}
              autoFocus
            />
          </div>
          <Button type="submit" size="sm" disabled={busy}>
            Confirm
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => setWriting(false)}
            disabled={busy}
          >
            Cancel
          </Button>
        </form>
      )}
      {problem && (
        <p role="alert" className="text-xs font-medium text-destructive">
          {problem}
        </p>
      )}
    </li>
  );
}
