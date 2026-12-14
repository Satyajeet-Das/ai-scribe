"use client";

import { use, useCallback, useState } from "react";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { ProtectedRoute } from "@/components/auth/protected-route";
import { AlertList } from "@/components/monitoring/alert-list";
import { ExtraTimeDialog } from "@/components/monitoring/extra-time-dialog";
import { RefreshBar } from "@/components/monitoring/refresh-bar";
import {
  clockText,
  connectionLabel,
  dateTime,
  endReasonLabel,
  eventText,
} from "@/components/monitoring/labels";
import { Button } from "@/components/ui/button";
import { usePolling } from "@/hooks/use-polling";
import { DESIGN_TOKENS } from "@/lib/constants";
import { formatDuration } from "@/lib/utils";
import { monitoringApi } from "@/services/monitoring-api";

export default function SessionMonitorPage({
  params,
}: {
  params: Promise<{ sessionId: string }> | { sessionId: string };
}) {
  const { sessionId } = "then" in params ? use(params) : params;
  return (
    <ProtectedRoute allowedRoles={["TEACHER", "ADMIN", "PROCTOR"]}>
      <div className={DESIGN_TOKENS.layout.container}>
        <div className={`${DESIGN_TOKENS.layout.pageSection} space-y-6`}>
          <SessionMonitor sessionId={sessionId} />
        </div>
      </div>
    </ProtectedRoute>
  );
}

function SessionMonitor({ sessionId }: { sessionId: string }) {
  const load = useCallback(
    (signal: AbortSignal) => monitoringApi.getSession(sessionId, signal),
    [sessionId]
  );
  const { data, error, loading, reload, updatedAt } = usePolling(`session:${sessionId}`, load);
  const [granting, setGranting] = useState(false);
  const [granted, setGranted] = useState("");

  const s = data?.session;
  const running = s?.status === "IN_PROGRESS";

  return (
    <>
      <Link
        href={s ? `/monitoring/exams/${s.examId}` : "/monitoring"}
        className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeft className="size-4" aria-hidden="true" />
        Back to the exam
      </Link>
      <h1 className={DESIGN_TOKENS.typography.h2}>
        {s ? s.studentName : "Student session"}
        {s?.rollNo && <span className="ml-2 text-base text-muted-foreground">{s.rollNo}</span>}
      </h1>
      <RefreshBar updatedAt={updatedAt} loading={loading} error={error} onRefresh={reload} />

      {data && s && (
        <>
          <dl className="grid grid-cols-2 gap-4 rounded-lg border p-4 text-sm sm:grid-cols-4">
            {(
              [
                ["Connection", connectionLabel(s)],
                ["Time left", clockText(s.remainingSeconds)],
                ["Question", `${s.currentQuestion} of ${s.totalQuestions}`],
                ["Answered", String(s.answeredCount)],
                [
                  "Offline",
                  `${formatDuration(s.offlineSeconds)}${
                    s.allowanceSeconds > 0
                      ? ` of ${formatDuration(s.allowanceSeconds)} allowed`
                      : ""
                  }`,
                ],
                ["Disconnections", String(s.disconnectCount)],
                ["Extra time", s.extraSeconds > 0 ? formatDuration(s.extraSeconds) : "None"],
                ["Started", dateTime(s.startedAt)],
                ...(s.endReason ? [["Ended because", endReasonLabel(s.endReason)]] : []),
              ] as [string, string][]
            ).map(([label, value]) => (
              <div key={label}>
                <dt className="text-xs text-muted-foreground">{label}</dt>
                <dd className="font-medium">{value}</dd>
              </div>
            ))}
          </dl>

          <div className="space-y-2">
            <Button onClick={() => setGranting(true)} disabled={!running}>
              Give extra time
            </Button>
            {!running && (
              <p className="text-xs text-muted-foreground">
                Time can only be added while the exam is in progress.
              </p>
            )}
            <p role="status" className="text-sm font-medium">
              {granted}
            </p>
          </div>
          <ExtraTimeDialog
            sessionId={sessionId}
            studentName={s.studentName}
            open={granting}
            onOpenChange={setGranting}
            onGranted={(minutes) => {
              setGranted(`${formatDuration(minutes * 60)} added.`);
              reload();
            }}
          />

          <section aria-labelledby="alerts-heading" className="space-y-2">
            <h2 id="alerts-heading" className={DESIGN_TOKENS.typography.h3}>
              Alerts
            </h2>
            <AlertList alerts={data.alerts ?? []} onChanged={reload} />
          </section>

          {(data.extensions ?? []).length > 0 && (
            <section aria-labelledby="extensions-heading" className="space-y-2">
              <h2 id="extensions-heading" className={DESIGN_TOKENS.typography.h3}>
                Time added
              </h2>
              <ul className="divide-y rounded-lg border text-sm">
                {data.extensions.map((x) => (
                  <li key={x.createdAt} className="p-3">
                    <strong>{formatDuration(x.seconds)}</strong> by {x.grantedByName}: {x.reason}
                    <span className="block text-xs text-muted-foreground">
                      {dateTime(x.createdAt)}
                    </span>
                  </li>
                ))}
              </ul>
            </section>
          )}

          <section aria-labelledby="timeline-heading" className="space-y-2">
            <h2 id="timeline-heading" className={DESIGN_TOKENS.typography.h3}>
              Timeline
            </h2>
            <ol className="divide-y rounded-lg border text-sm">
              {(data.events ?? []).map((event) => (
                <li key={event.id} className="flex flex-wrap justify-between gap-2 p-3">
                  <span>{eventText(event)}</span>
                  <time dateTime={event.occurredAt} className="text-xs text-muted-foreground">
                    {dateTime(event.occurredAt)}
                  </time>
                </li>
              ))}
            </ol>
          </section>
        </>
      )}
    </>
  );
}
