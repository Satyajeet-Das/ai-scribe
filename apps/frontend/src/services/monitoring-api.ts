import { apiFetch } from "@/services/api";
import type {
  AlertPage,
  ExamOverview,
  MonitoringAlert,
  MonitoringSummary,
  Proctor,
  SessionDetail,
  SessionPage,
  SessionStateFilter,
  SessionView,
} from "@/types/monitoring";
import type { RegisterPayload, RegisterResponse } from "@/types/auth";

const id = encodeURIComponent;

function withQuery(path: string, params: Record<string, string | number | undefined>): string {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== "" && value !== 0) query.set(key, String(value));
  }
  const qs = query.toString();
  return qs ? `${path}?${qs}` : path;
}

/** Client for watching exams as they are sat, and assigning who may watch. */
export const monitoringApi = {
  async listExams(signal?: AbortSignal): Promise<ExamOverview[]> {
    const res = await apiFetch<{ exams: ExamOverview[] | null }>("/monitoring/exams", { signal });
    return res.exams ?? [];
  },

  getSummary(signal?: AbortSignal): Promise<MonitoringSummary> {
    return apiFetch<MonitoringSummary>("/monitoring/summary", { signal });
  },

  listSessions(
    examId: string,
    params: { state?: SessionStateFilter; search?: string; limit?: number; offset?: number },
    signal?: AbortSignal
  ): Promise<SessionPage> {
    return apiFetch<SessionPage>(
      withQuery(`/monitoring/exams/${id(examId)}/sessions`, params),
      { signal }
    );
  },

  getSession(sessionId: string, signal?: AbortSignal): Promise<SessionDetail> {
    return apiFetch<SessionDetail>(`/monitoring/sessions/${id(sessionId)}`, { signal });
  },

  listAlerts(
    params: { examId?: string; status?: string; limit?: number },
    signal?: AbortSignal
  ): Promise<AlertPage> {
    return apiFetch<AlertPage>(withQuery("/monitoring/alerts", params), { signal });
  },

  acknowledgeAlert(alertId: string, note: string): Promise<MonitoringAlert> {
    return apiFetch<MonitoringAlert>(`/monitoring/alerts/${id(alertId)}/acknowledge`, {
      method: "POST",
      body: JSON.stringify({ note }),
    });
  },

  /** A repeated `requestId` adds nothing, so a retry is safe. */
  grantExtraTime(
    sessionId: string,
    body: { minutes: number; reason: string; requestId: string }
  ): Promise<SessionView> {
    return apiFetch<SessionView>(`/monitoring/sessions/${id(sessionId)}/extra-time`, {
      method: "POST",
      body: JSON.stringify(body),
    });
  },

  async listProctors(examId: string, signal?: AbortSignal): Promise<Proctor[]> {
    const res = await apiFetch<{ proctors: Proctor[] | null }>(`/exams/${id(examId)}/proctors`, {
      signal,
    });
    return res.proctors ?? [];
  },

  async assignProctor(examId: string, email: string): Promise<Proctor[]> {
    const res = await apiFetch<{ proctors: Proctor[] | null }>(`/exams/${id(examId)}/proctors`, {
      method: "POST",
      body: JSON.stringify({ email }),
    });
    return res.proctors ?? [];
  },

  removeProctor(examId: string, proctorId: string): Promise<void> {
    return apiFetch<void>(`/exams/${id(examId)}/proctors/${id(proctorId)}`, { method: "DELETE" });
  },

  /** Creates an account with any role. Administrators only. */
  createAccount(payload: RegisterPayload): Promise<RegisterResponse> {
    return apiFetch<RegisterResponse>("/admin/users", {
      method: "POST",
      body: JSON.stringify(payload),
    });
  },
};
