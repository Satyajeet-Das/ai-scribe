import { renderHook, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach, type MockInstance } from "vitest";
import { useHeartbeat, tabClientId } from "@/hooks/use-heartbeat";
import { sessionsApi, ApiError } from "@/services/api";
import type { HeartbeatResponse } from "@/types/exam-types";

const answer = { intervalSeconds: 15, remainingSeconds: 600 } as HeartbeatResponse;

const tick = (ms = 0) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)));

describe("useHeartbeat", () => {
  let beat: MockInstance<typeof sessionsApi.heartbeat>;
  const onBeat = vi.fn();
  const onRefused = vi.fn();
  const start = (enabled = true) =>
    renderHook((props) => useHeartbeat({ sessionId: "s1", onBeat, onRefused, ...props }), {
      initialProps: { enabled },
    });

  beforeEach(() => {
    vi.useFakeTimers();
    sessionStorage.clear();
    onBeat.mockClear();
    onRefused.mockClear();
    beat = vi.spyOn(sessionsApi, "heartbeat").mockResolvedValue(answer);
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("beats at once and then every interval, with the same tab id", async () => {
    start();
    await tick();
    expect(beat).toHaveBeenCalledTimes(1);
    await tick(15000);
    expect(beat).toHaveBeenCalledTimes(2);
    expect(beat.mock.calls[0][1].clientId).toBe(beat.mock.calls[1][1].clientId);
    // A reload reads the same id from the tab's storage.
    expect(tabClientId()).toBe(beat.mock.calls[0][1].clientId);
    expect(onBeat).toHaveBeenCalledWith(answer);
  });

  it("does nothing while disabled and stops when disabled", async () => {
    const hook = start(false);
    await tick(60000);
    expect(beat).not.toHaveBeenCalled();
    hook.rerender({ enabled: true });
    await tick();
    hook.rerender({ enabled: false });
    await tick(60000);
    expect(beat).toHaveBeenCalledTimes(1);
  });

  it("is offline after two unanswered beats, and recovers", async () => {
    beat.mockRejectedValue(new ApiError("down", 0));
    const { result } = start();
    await tick();
    expect(result.current.offline).toBe(false);
    await tick(5000);
    expect(result.current.offline).toBe(true);
    beat.mockResolvedValue(answer);
    await tick(5000);
    expect(result.current.offline).toBe(false);
  });

  it("sends browser signals, keeping them until a beat gets through", async () => {
    const { result } = start();
    await tick();
    beat.mockRejectedValueOnce(new ApiError("down", 0));
    act(() => void window.dispatchEvent(new Event("offline")));
    expect(result.current.offline).toBe(true);
    act(() => void window.dispatchEvent(new Event("online")));
    await tick();
    await tick(5000);
    expect(beat.mock.calls.at(-1)?.[1].signals).toEqual(["offline", "online"]);
    expect(result.current.offline).toBe(false);
  });

  it("reports a refused beat instead of going offline", async () => {
    beat.mockRejectedValue(new ApiError("session time has expired", 409));
    const { result } = start();
    await tick();
    expect(onRefused).toHaveBeenCalledTimes(1);
    expect(result.current.offline).toBe(false);
  });
});
