import { render, screen, act, fireEvent } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach, type MockInstance } from "vitest";
import ActiveSessionRoomPage from "@/app/(dashboard)/sessions/[id]/page";
import { sessionsApi, examsApi, ApiError } from "@/services/api";
import { useAuthStore } from "@/store/auth-store";
import type { VoiceSessionState } from "@/services/voice/protocol";
import type { Exam, HeartbeatResponse, Session, StudentQuestionResponse } from "@/types/exam-types";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn(), prefetch: vi.fn() }),
  usePathname: () => "/sessions/sess-1",
}));

let voiceState: (s: VoiceSessionState) => void = () => {};
vi.mock("@/components/voice/voice-assistant", () => ({
  VoiceAssistant: (props: { onSessionState?: (s: VoiceSessionState) => void }) => {
    voiceState = (s) => props.onSessionState?.(s);
    return null;
  },
}));

const session: Session = {
  id: "sess-1",
  assignmentId: "a",
  examId: "exam-1",
  studentId: "s",
  status: "IN_PROGRESS",
  currentQuestionId: "q-1",
  startedAt: new Date().toISOString(),
  durationMins: 45,
  remainingSeconds: 600,
};

const question: StudentQuestionResponse = {
  id: "q-1",
  examId: "exam-1",
  questionNumber: 1,
  text: "A question",
  type: "ESSAY",
  points: 1,
  isFirst: true,
  isLast: true,
  totalQuestions: 1,
  currentIndex: 1,
};

const answer = (over: Partial<HeartbeatResponse> = {}): HeartbeatResponse => ({
  ...session,
  intervalSeconds: 15,
  disconnectCount: 0,
  offlineSeconds: 0,
  allowanceRemainingSeconds: 120,
  ...over,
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
const timer = () => screen.getByLabelText(/^Time remaining/);
const status = () => screen.getByTestId("connection-status");
const down = new ApiError("Network connection failed", 0);

describe("exam room connection", () => {
  let beat: MockInstance<typeof sessionsApi.heartbeat>;

  async function open(allowanceSeconds: number) {
    vi.spyOn(examsApi, "getExam").mockResolvedValue({
      title: "Exam",
      subject: "Subject",
      disconnectGraceSeconds: allowanceSeconds,
    } as Exam);
    render(<ActiveSessionRoomPage params={{ id: "sess-1" }} />);
    await tick();
    await tick();
  }

  beforeEach(() => {
    vi.useFakeTimers();
    sessionStorage.clear();
    useAuthStore.setState({
      user: { id: "s", email: "s@x.edu", firstName: "S", lastName: "C", role: "STUDENT" as const },
      isAuthenticated: true,
      isHydrated: true,
      status: "authenticated",
      accessToken: "valid-token",
    });
    vi.spyOn(sessionsApi, "getSession").mockResolvedValue(session);
    vi.spyOn(sessionsApi, "getAnswers").mockResolvedValue([]);
    vi.spyOn(sessionsApi, "getCurrentQuestion").mockResolvedValue(question);
    beat = vi.spyOn(sessionsApi, "heartbeat").mockResolvedValue(answer());
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("follows the server's time even when it repeats itself", async () => {
    await open(120);
    await tick(10000);
    expect(timer()).toHaveTextContent("09:50");
    await tick(5000); // the next beat still says 600
    expect(timer()).toHaveTextContent("10:00");
  });

  it("freezes the clock while disconnected when the exam allows it", async () => {
    await open(120);
    beat.mockRejectedValue(down);
    await tick(20000);
    expect(status()).toHaveTextContent("Your exam timer is paused");
    expect(timer()).toHaveTextContent("Paused");
    const frozen = timer().textContent;
    await tick(30000);
    expect(timer().textContent).toBe(frozen);

    beat.mockResolvedValue(answer({ remainingSeconds: 580 }));
    await tick(5000);
    expect(status()).toHaveTextContent("Connection restored.");
    expect(timer()).not.toHaveTextContent("Paused");
  });

  it("says when the allowance has run out", async () => {
    await open(120);
    beat.mockRejectedValue(down);
    await tick(130000);
    expect(status()).toHaveTextContent("It may have ended");
  });

  it("keeps counting, and mentions no allowance, when the exam has none", async () => {
    beat.mockResolvedValue(answer({ allowanceRemainingSeconds: 0 }));
    await open(0);
    beat.mockRejectedValue(down);
    await tick(20000);
    expect(status()).toHaveTextContent("Your exam timer keeps running");
    expect(timer()).not.toHaveTextContent("Paused");
  });

  it("does not end a pausing exam just because the server cannot be reached", async () => {
    beat.mockResolvedValue(answer({ remainingSeconds: 3 }));
    await open(120);
    vi.mocked(sessionsApi.getSession).mockRejectedValue(down);
    beat.mockRejectedValue(down);
    await tick(10000);
    expect(screen.queryByTestId("exam-expired-card")).not.toBeInTheDocument();
  });

  it("sends an answer typed while offline once the connection returns", async () => {
    const save = vi.spyOn(sessionsApi, "submitAnswer").mockRejectedValue(down);
    await open(120);
    beat.mockRejectedValue(down);
    await tick(20000);
    fireEvent.change(screen.getByLabelText("Your Response"), { target: { value: "typed offline" } });
    await tick(1000);
    save.mockReset().mockResolvedValue({ revisionNo: 1 } as never);
    beat.mockResolvedValue(answer());
    await tick(5000);
    expect(save).toHaveBeenCalledTimes(1);
    expect(save.mock.calls[0][2]).toMatchObject({ textAnswer: "typed offline" });
  });

  it("announces added time once, and fetches it when voice reports it", async () => {
    await open(120);
    beat.mockResolvedValue(answer({ remainingSeconds: 900, extraSeconds: 300 }));
    const before = beat.mock.calls.length;
    await act(async () => voiceState({ status: "IN_PROGRESS", reason: "time_extended" }));
    await tick();
    expect(beat.mock.calls.length).toBe(before + 1);
    expect(status()).toHaveTextContent("5 minutes added to your exam.");
    expect(timer()).toHaveTextContent("15:00");
    await tick(30000); // later beats repeat the same total
    expect(status()).toHaveTextContent("");
  });
});
