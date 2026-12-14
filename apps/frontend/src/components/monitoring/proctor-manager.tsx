"use client";

import { useCallback, useState, type FormEvent } from "react";
import { Loader2, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { useRemoteResource } from "@/hooks/use-remote-resource";
import { monitoringApi } from "@/services/monitoring-api";
import { ApiError } from "@/services/api";
import type { Proctor } from "@/types/monitoring";

const messageOf = (err: unknown, fallback: string) =>
  err instanceof ApiError ? err.message : fallback;

/** Who may watch this exam live. Shown to the exam's owner and administrators. */
export function ProctorManager({ examId }: { examId: string }) {
  const load = useCallback(
    (signal: AbortSignal) => monitoringApi.listProctors(examId, signal),
    [examId]
  );
  const { data: proctors, error, reload } = useRemoteResource(`proctors:${examId}`, load);

  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  const [status, setStatus] = useState("");
  const [removing, setRemoving] = useState<Proctor | null>(null);

  const assign = async (e: FormEvent) => {
    e.preventDefault();
    if (!email.trim() || busy) return;
    setBusy(true);
    setProblem(null);
    setStatus("");
    try {
      await monitoringApi.assignProctor(examId, email.trim());
      setStatus(`${email.trim()} can now watch this exam.`);
      setEmail("");
      reload();
    } catch (err) {
      setProblem(messageOf(err, "The proctor could not be added."));
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    if (!removing || busy) return;
    setBusy(true);
    setProblem(null);
    setStatus("");
    try {
      await monitoringApi.removeProctor(examId, removing.id);
      setStatus(`${removing.email} can no longer watch this exam.`);
      setRemoving(null);
      reload();
    } catch (err) {
      setProblem(messageOf(err, "The proctor could not be removed."));
      setRemoving(null);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle>Proctors</CardTitle>
        <CardDescription>
          Proctors see connection and progress for this exam, never answers. An administrator
          creates their accounts.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <form onSubmit={assign} className="flex flex-wrap items-end gap-2">
          <div className="space-y-1.5 grow max-w-sm">
            <Label htmlFor="proctor-email">Proctor&apos;s email</Label>
            <Input
              id="proctor-email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              disabled={busy}
            />
          </div>
          <Button type="submit" disabled={busy || !email.trim()}>
            {busy && <Loader2 className="mr-2 size-4 animate-spin" />}
            Add proctor
          </Button>
        </form>

        {problem && (
          <p role="alert" className="text-sm font-medium text-destructive">
            {problem}
          </p>
        )}
        <p role="status" className="text-sm text-muted-foreground">
          {status}
        </p>

        {error ? (
          <p role="alert" className="text-sm text-destructive">
            The list of proctors could not be loaded.{" "}
            <button type="button" className="underline" onClick={reload}>
              Retry
            </button>
          </p>
        ) : !proctors ? (
          <p className="text-sm text-muted-foreground">Loading proctors…</p>
        ) : proctors.length === 0 ? (
          <p className="text-sm text-muted-foreground">No proctors are assigned to this exam.</p>
        ) : (
          <ul className="divide-y rounded-lg border">
            {proctors.map((p) => (
              <li key={p.id} className="flex items-center justify-between gap-3 p-3 text-sm">
                <span>
                  <span className="font-medium">
                    {p.firstName} {p.lastName}
                  </span>{" "}
                  <span className="text-muted-foreground">{p.email}</span>
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={`Remove ${p.email}`}
                  onClick={() => setRemoving(p)}
                  disabled={busy}
                >
                  <Trash2 className="size-4" />
                </Button>
              </li>
            ))}
          </ul>
        )}

        <Dialog open={removing !== null} onOpenChange={(open) => !open && !busy && setRemoving(null)}>
          <DialogContent className="sm:max-w-md">
            <DialogHeader>
              <DialogTitle>Remove proctor</DialogTitle>
              <DialogDescription>
                {removing?.email} will no longer be able to watch this exam.
              </DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={() => setRemoving(null)} disabled={busy}>
                Cancel
              </Button>
              <Button variant="destructive" onClick={remove} disabled={busy}>
                Remove proctor
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </CardContent>
    </Card>
  );
}
