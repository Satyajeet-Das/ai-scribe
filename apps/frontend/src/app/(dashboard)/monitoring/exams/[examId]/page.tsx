"use client";

import { use, useCallback, useState } from "react";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { ProtectedRoute } from "@/components/auth/protected-route";
import { AlertList } from "@/components/monitoring/alert-list";
import { RefreshBar } from "@/components/monitoring/refresh-bar";
import { clockText, connectionLabel } from "@/components/monitoring/labels";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useDebounce } from "@/hooks/use-debounce";
import { usePolling } from "@/hooks/use-polling";
import { DESIGN_TOKENS } from "@/lib/constants";
import { formatDuration } from "@/lib/utils";
import { monitoringApi } from "@/services/monitoring-api";
import type { SessionStateFilter } from "@/types/monitoring";

const PAGE_SIZE = 25;

const FILTERS: { value: SessionStateFilter; label: string }[] = [
  { value: "", label: "All students" },
  { value: "in_progress", label: "In progress" },
  { value: "connected", label: "Connected" },
  { value: "disconnected", label: "Disconnected" },
  { value: "ended", label: "Finished" },
];

export default function ExamMonitorPage({
  params,
}: {
  params: Promise<{ examId: string }> | { examId: string };
}) {
  const { examId } = "then" in params ? use(params) : params;
  return (
    <ProtectedRoute allowedRoles={["TEACHER", "ADMIN", "PROCTOR"]}>
      <div className={DESIGN_TOKENS.layout.containerWide}>
        <div className={`${DESIGN_TOKENS.layout.pageSection} space-y-6`}>
          <Link
            href="/monitoring"
            className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground"
          >
            <ArrowLeft className="size-4" aria-hidden="true" />
            All watched exams
          </Link>
          <ExamMonitor examId={examId} />
        </div>
      </div>
    </ProtectedRoute>
  );
}

function ExamMonitor({ examId }: { examId: string }) {
  const [state, setState] = useState<SessionStateFilter>("");
  const [search, setSearch] = useState("");
  const [offset, setOffset] = useState(0);
  const query = useDebounce(search.trim(), 300);

  const load = useCallback(
    async (signal: AbortSignal) => {
      const [page, alerts, exams] = await Promise.all([
        monitoringApi.listSessions(
          examId,
          { state, search: query, limit: PAGE_SIZE, offset },
          signal
        ),
        monitoringApi.listAlerts({ examId, status: "OPEN", limit: 50 }, signal),
        monitoringApi.listExams(signal),
      ]);
      return { page, alerts, exam: exams.find((e) => e.examId === examId) };
    },
    [examId, state, query, offset]
  );
  const { data, error, loading, reload, updatedAt } = usePolling(
    `monitor:${examId}:${state}:${query}:${offset}`,
    load,
    examId
  );

  const page = data?.page;

  return (
    <>
      <h1 className={DESIGN_TOKENS.typography.h2}>{data?.exam?.title ?? "Exam monitoring"}</h1>
      <RefreshBar updatedAt={updatedAt} loading={loading} error={error} onRefresh={reload} />

      {data && (
        <section aria-labelledby="alerts-heading" className="space-y-2">
          <h2 id="alerts-heading" className={DESIGN_TOKENS.typography.h3}>
            Alerts
          </h2>
          <AlertList alerts={data.alerts.alerts ?? []} onChanged={reload} linkToSession />
        </section>
      )}

      <section aria-labelledby="students-heading" className="space-y-3">
        <h2 id="students-heading" className={DESIGN_TOKENS.typography.h3}>
          Students
        </h2>
        <div className="flex flex-wrap items-end gap-3">
          <div className="space-y-1">
            <Label htmlFor="monitor-search">Search by name or roll number</Label>
            <Input
              id="monitor-search"
              type="search"
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setOffset(0);
              }}
            />
          </div>
          <div className="space-y-1">
            <Label htmlFor="monitor-state">Show</Label>
            <select
              id="monitor-state"
              className="h-8 rounded-lg border border-input bg-background px-2 text-sm"
              value={state}
              onChange={(e) => {
                setState(e.target.value as SessionStateFilter);
                setOffset(0);
              }}
            >
              {FILTERS.map((f) => (
                <option key={f.value} value={f.value}>
                  {f.label}
                </option>
              ))}
            </select>
          </div>
        </div>

        {page && (
          <>
            <div className="overflow-x-auto rounded-lg border">
              <table className="w-full text-sm">
                <caption className="sr-only">Students sitting this exam</caption>
                <thead className="bg-muted/50 text-left">
                  <tr>
                    {[
                      "Student",
                      "Connection",
                      "Question",
                      "Answered",
                      "Time left",
                      "Offline",
                      "Extra time",
                      "Open alerts",
                    ].map((h) => (
                      <th key={h} scope="col" className="p-3 font-semibold">
                        {h}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y">
                  {(page.sessions ?? []).map((s) => (
                    <tr key={s.sessionId}>
                      <th scope="row" className="p-3 text-left font-medium">
                        <Link className="underline" href={`/monitoring/sessions/${s.sessionId}`}>
                          {s.studentName}
                        </Link>
                        {s.rollNo && (
                          <span className="block text-xs font-normal text-muted-foreground">
                            {s.rollNo}
                          </span>
                        )}
                      </th>
                      <td className="p-3">{connectionLabel(s)}</td>
                      <td className="p-3 tabular-nums">
                        {s.currentQuestion} of {s.totalQuestions}
                      </td>
                      <td className="p-3 tabular-nums">{s.answeredCount}</td>
                      <td className="p-3 tabular-nums">{clockText(s.remainingSeconds)}</td>
                      <td className="p-3">
                        {s.offlineSeconds > 0 ? formatDuration(s.offlineSeconds) : "None"}
                      </td>
                      <td className="p-3">
                        {s.extraSeconds > 0 ? formatDuration(s.extraSeconds) : "None"}
                      </td>
                      <td className="p-3 tabular-nums">{s.openAlerts}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {page.total === 0 && (
              <p className="text-sm text-muted-foreground">No students match.</p>
            )}
            {page.total > PAGE_SIZE && (
              <nav aria-label="Pages of students" className="flex items-center gap-3 text-sm">
                <Button
                  variant="outline"
                  size="sm"
                  disabled={offset === 0}
                  onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
                >
                  Previous
                </Button>
                <span>
                  {offset + 1}–{Math.min(offset + PAGE_SIZE, page.total)} of {page.total}
                </span>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={offset + PAGE_SIZE >= page.total}
                  onClick={() => setOffset(offset + PAGE_SIZE)}
                >
                  Next
                </Button>
              </nav>
            )}
          </>
        )}
      </section>
    </>
  );
}
