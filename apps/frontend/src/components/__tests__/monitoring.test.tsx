import { render, screen, fireEvent, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach, type MockInstance } from "vitest";
import ExamMonitorPage from "@/app/(dashboard)/monitoring/exams/[examId]/page";
import SessionMonitorPage from "@/app/(dashboard)/monitoring/sessions/[sessionId]/page";
import AccountsPage from "@/app/(dashboard)/admin/users/page";
import { monitoringApi } from "@/services/monitoring-api";
import { ApiError } from "@/services/api";
import { isRoleAllowedRoute } from "@/lib/constants";
import { useAuthStore } from "@/store/auth-store";
import type { Role } from "@/types/auth";
import type { SessionDetail, SessionView } from "@/types/monitoring";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn(), prefetch: vi.fn() }),
  usePathname: () => "/monitoring",
}));

const view: SessionView = {
  sessionId: "sess-1",
  examId: "exam-1",
  studentId: "stu-1",
  studentName: "Sam Student",
  rollNo: "R-1",
  status: "IN_PROGRESS",
  connection: "disconnected",
  paused: true,
  startedAt: "2026-12-14T10:00:00Z",
  remainingSeconds: 605,
  offlineSeconds: 45,
  allowanceSeconds: 120,
  disconnectCount: 1,
  extraSeconds: 0,
  currentQuestion: 2,
  totalQuestions: 5,
  answeredCount: 1,
  openAlerts: 1,
};

const alert = {
  id: "alert-1",
  sessionId: "sess-1",
  examId: "exam-1",
  examTitle: "Exam",
  studentName: "Sam Student",
  kind: "REPEATED_DISCONNECTS",
  status: "OPEN" as const,
  firstAt: "2026-12-14T10:01:00Z",
  lastAt: "2026-12-14T10:01:00Z",
  occurrences: 1,
};

const detail: SessionDetail = {
  session: view,
  alerts: [alert],
  extensions: [],
  events: [
    {
      id: 2,
      type: "RECONNECTED",
      severity: "INFO",
      occurredAt: "2026-12-14T10:02:00Z",
      details: { gapSeconds: 45 },
    },
  ],
};

const signIn = (role: Role) =>
  useAuthStore.setState({
    user: { id: "u", email: "u@x.edu", firstName: "U", lastName: "V", role },
    isAuthenticated: true,
    isHydrated: true,
    status: "authenticated",
    accessToken: "t",
  });

/** Moves time on a second at a time, so React can act on each one as it would. */
const tick = async (ms = 0) => {
  let left = ms;
  do {
    const step = Math.min(left, 1000);
    await act(async () => void (await vi.advanceTimersByTimeAsync(step)));
    left -= step;
  } while (left > 0);
};

const setVisibility = (state: "visible" | "hidden") => {
  Object.defineProperty(document, "visibilityState", { configurable: true, get: () => state });
  act(() => void document.dispatchEvent(new Event("visibilitychange")));
};

describe("monitoring screens", () => {
  let getSession: MockInstance<typeof monitoringApi.getSession>;
  let grant: MockInstance<typeof monitoringApi.grantExtraTime>;

  beforeEach(() => {
    vi.useFakeTimers();
    signIn("PROCTOR");
    getSession = vi.spyOn(monitoringApi, "getSession").mockResolvedValue(detail);
    grant = vi.spyOn(monitoringApi, "grantExtraTime").mockResolvedValue(view);
    vi.spyOn(monitoringApi, "listSessions").mockResolvedValue({
      sessions: [view],
      total: 1,
      limit: 25,
      offset: 0,
    });
    vi.spyOn(monitoringApi, "listAlerts").mockResolvedValue({
      alerts: [alert],
      total: 1,
      limit: 50,
      offset: 0,
    });
    vi.spyOn(monitoringApi, "listExams").mockResolvedValue([]);
  });
  afterEach(() => {
    setVisibility("visible");
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("shows each student's connection and progress in words", async () => {
    render(<ExamMonitorPage params={{ examId: "exam-1" }} />);
    await tick();
    const row = screen.getByRole("row", { name: /Sam Student/ });
    expect(row).toHaveTextContent("Disconnected, timer paused");
    expect(row).toHaveTextContent("2 of 5");
    expect(row).toHaveTextContent("10:05");
    expect(screen.getByText("1 open alert.")).toBeInTheDocument();
  });

  it("acknowledges an alert with a note", async () => {
    const acknowledge = vi.spyOn(monitoringApi, "acknowledgeAlert").mockResolvedValue(alert);
    render(<ExamMonitorPage params={{ examId: "exam-1" }} />);
    await tick();
    fireEvent.click(screen.getByRole("button", { name: /^Acknowledge: / }));
    fireEvent.change(screen.getByLabelText("Note (optional)"), { target: { value: "seen" } });
    fireEvent.click(screen.getByRole("button", { name: "Confirm" }));
    await tick();
    expect(acknowledge).toHaveBeenCalledWith("alert-1", "seen");
  });

  it("reads again while visible, and not while hidden", async () => {
    render(<SessionMonitorPage params={{ sessionId: "sess-1" }} />);
    await tick();
    expect(getSession).toHaveBeenCalledTimes(1);
    await tick(10000);
    expect(getSession).toHaveBeenCalledTimes(2);
    setVisibility("hidden");
    await tick(60000);
    expect(getSession).toHaveBeenCalledTimes(2);
    setVisibility("visible");
    await tick();
    expect(getSession).toHaveBeenCalledTimes(3);
  });

  it("keeps what is on screen when a read fails", async () => {
    render(<SessionMonitorPage params={{ sessionId: "sess-1" }} />);
    await tick();
    getSession.mockRejectedValue(new ApiError("down", 0));
    await tick(10000);
    expect(screen.getByRole("alert")).toHaveTextContent("Could not reach the server");
    expect(screen.getByText("Connection restored after 45 seconds")).toBeInTheDocument();
  });

  it("retries extra time under the same request id", async () => {
    grant.mockRejectedValueOnce(new ApiError("Network connection failed", 0));
    render(<SessionMonitorPage params={{ sessionId: "sess-1" }} />);
    await tick();
    fireEvent.click(screen.getByRole("button", { name: "Give extra time" }));
    await tick();
    fireEvent.change(screen.getByLabelText("Reason"), { target: { value: "Power cut" } });
    fireEvent.click(screen.getByRole("button", { name: "Add time" }));
    await tick();
    fireEvent.click(screen.getByRole("button", { name: "Add time" }));
    await tick();
    expect(grant).toHaveBeenCalledTimes(2);
    expect(grant.mock.calls[0][1]).toEqual(grant.mock.calls[1][1]);
    expect(grant.mock.calls[0][1].requestId).toMatch(/^[0-9a-f-]{36}$/);
    expect(screen.getByText("5 minutes added.")).toBeInTheDocument();
  });

  it("offers no extra time once the exam has ended", async () => {
    getSession.mockResolvedValue({
      ...detail,
      session: { ...view, status: "EXPIRED", connection: "ended", endReason: "OFFLINE_ALLOWANCE" },
    });
    render(<SessionMonitorPage params={{ sessionId: "sess-1" }} />);
    await tick();
    expect(screen.getByRole("button", { name: "Give extra time" })).toBeDisabled();
    expect(screen.getByText("disconnected for longer than the exam allows")).toBeInTheDocument();
  });

  it("does not load anything for a student", async () => {
    signIn("STUDENT");
    render(<SessionMonitorPage params={{ sessionId: "sess-1" }} />);
    await tick();
    expect(screen.getByText("Access Restricted")).toBeInTheDocument();
    expect(getSession).not.toHaveBeenCalled();
  });

  it("lets only an administrator create staff accounts", async () => {
    const create = vi.spyOn(monitoringApi, "createAccount").mockResolvedValue({
      user: { id: "p", email: "p@x.edu", firstName: "P", lastName: "Q", role: "PROCTOR" },
    });
    signIn("TEACHER");
    const first = render(<AccountsPage />);
    expect(screen.getByText("Access Restricted")).toBeInTheDocument();
    first.unmount();

    signIn("ADMIN");
    render(<AccountsPage />);
    for (const [label, value] of [
      ["First name", "P"],
      ["Last name", "Q"],
      ["Email", "p@x.edu"],
      ["Temporary password", "password1"],
    ]) {
      fireEvent.change(screen.getByLabelText(label), { target: { value } });
    }
    fireEvent.click(screen.getByRole("button", { name: "Create account" }));
    await tick();
    expect(create).toHaveBeenCalledWith(expect.objectContaining({ role: "PROCTOR" }));
    expect(screen.getByText("Account created for p@x.edu.")).toBeInTheDocument();
  });

  it("keeps proctors to monitoring", () => {
    expect(isRoleAllowedRoute("PROCTOR", "/monitoring/exams/1")).toBe(true);
    expect(isRoleAllowedRoute("PROCTOR", "/sessions")).toBe(false);
    expect(isRoleAllowedRoute("STUDENT", "/monitoring")).toBe(false);
    expect(isRoleAllowedRoute("TEACHER", "/admin/users")).toBe(false);
  });
});
