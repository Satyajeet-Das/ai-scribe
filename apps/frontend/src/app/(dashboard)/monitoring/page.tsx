"use client";

import { useCallback } from "react";
import Link from "next/link";
import { ProtectedRoute } from "@/components/auth/protected-route";
import { RefreshBar } from "@/components/monitoring/refresh-bar";
import { Card, CardContent } from "@/components/ui/card";
import { usePolling } from "@/hooks/use-polling";
import { DESIGN_TOKENS } from "@/lib/constants";
import { monitoringApi } from "@/services/monitoring-api";
import { useAuthStore } from "@/store/auth-store";

export default function MonitoringPage() {
  return (
    <ProtectedRoute allowedRoles={["TEACHER", "ADMIN", "PROCTOR"]}>
      <div className={DESIGN_TOKENS.layout.container}>
        <div className={`${DESIGN_TOKENS.layout.pageSection} space-y-6`}>
          <h1 className={DESIGN_TOKENS.typography.h1}>Exam monitoring</h1>
          <Overview />
        </div>
      </div>
    </ProtectedRoute>
  );
}

function Overview() {
  const isAdmin = useAuthStore((s) => s.user?.role === "ADMIN");
  const load = useCallback(
    async (signal: AbortSignal) => {
      const [exams, summary] = await Promise.all([
        monitoringApi.listExams(signal),
        isAdmin ? monitoringApi.getSummary(signal) : Promise.resolve(null),
      ]);
      return { exams, summary };
    },
    [isAdmin]
  );
  const { data, error, loading, reload, updatedAt } = usePolling(`monitoring:${isAdmin}`, load);

  return (
    <div className="space-y-4">
      <RefreshBar updatedAt={updatedAt} loading={loading} error={error} onRefresh={reload} />

      {data?.summary && (
        <dl className="grid grid-cols-2 gap-3 sm:grid-cols-5">
          {(
            [
              ["In progress", data.summary.inProgress],
              ["Connected", data.summary.connected],
              ["Disconnected", data.summary.disconnected],
              ["Open alerts", data.summary.openAlerts],
              ["Voice connections", data.summary.voiceConnections],
            ] as const
          ).map(([label, value]) => (
            <Card key={label}>
              <CardContent className="p-4">
                <dt className="text-xs text-muted-foreground">{label}</dt>
                <dd className="text-2xl font-bold tabular-nums">{value}</dd>
              </CardContent>
            </Card>
          ))}
        </dl>
      )}

      {data && data.exams.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          There are no exams for you to watch. A teacher or administrator assigns proctors to an
          exam.
        </p>
      ) : (
        data && (
          <div className="overflow-x-auto rounded-lg border">
            <table className="w-full text-sm">
              <caption className="sr-only">Exams you can watch</caption>
              <thead className="bg-muted/50 text-left">
                <tr>
                  {["Exam", "In progress", "Connected", "Disconnected", "Finished", "Open alerts"].map(
                    (h) => (
                      <th key={h} scope="col" className="p-3 font-semibold">
                        {h}
                      </th>
                    )
                  )}
                </tr>
              </thead>
              <tbody className="divide-y">
                {data.exams.map((exam) => (
                  <tr key={exam.examId}>
                    <th scope="row" className="p-3 text-left font-medium">
                      <Link className="underline" href={`/monitoring/exams/${exam.examId}`}>
                        {exam.title}
                      </Link>
                      <span className="block text-xs font-normal text-muted-foreground">
                        {exam.subject}
                      </span>
                    </th>
                    <td className="p-3 tabular-nums">{exam.inProgress}</td>
                    <td className="p-3 tabular-nums">{exam.connected}</td>
                    <td className="p-3 tabular-nums">{exam.disconnected}</td>
                    <td className="p-3 tabular-nums">{exam.ended}</td>
                    <td className="p-3 tabular-nums">{exam.openAlerts}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )
      )}
    </div>
  );
}
