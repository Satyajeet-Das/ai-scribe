import { useCallback, useEffect, useRef, useState } from "react";
import { sessionsApi } from "@/services/api";
import { randomId } from "@/lib/utils";
import type { HeartbeatResponse, HeartbeatSignal } from "@/types/exam-types";

const DEFAULT_INTERVAL_MS = 15000;
/** While beats are failing they are sent sooner, to notice the connection's return. */
const RETRY_MS = 5000;
/** One lost request is ordinary; this many in a row mean the server is out of reach. */
const FAILURES_UNTIL_OFFLINE = 2;
const MAX_SIGNALS = 20;
const CLIENT_ID_KEY = "ai_scribe_client_id";

/** Identifies this tab, and survives a reload so it is not taken for a second one. */
export function tabClientId(): string {
  try {
    let id = sessionStorage.getItem(CLIENT_ID_KEY);
    if (!id) {
      id = randomId();
      sessionStorage.setItem(CLIENT_ID_KEY, id);
    }
    return id;
  } catch {
    return randomId();
  }
}

export interface UseHeartbeatOptions {
  sessionId: string;
  /** False stops the beats: not loaded yet, submitted or expired. */
  enabled: boolean;
  onBeat: (response: HeartbeatResponse) => void;
  /** The server refused the beat because the session may be over. */
  onRefused: () => void;
}

export interface Heartbeat {
  /** The server cannot be reached, or the browser says there is no network. */
  offline: boolean;
  /** Sends a beat now instead of waiting for the next one. */
  beatNow: () => void;
}

export function useHeartbeat({ sessionId, enabled, onBeat, onRefused }: UseHeartbeatOptions): Heartbeat {
  const [offline, setOffline] = useState(false);
  const callbacks = useRef({ onBeat, onRefused });
  useEffect(() => {
    callbacks.current = { onBeat, onRefused };
  }, [onBeat, onRefused]);
  const sendRef = useRef<() => void>(() => {});

  useEffect(() => {
    if (!enabled) return;

    let stopped = false;
    let inFlight = false;
    let again = false;
    let failures = 0;
    let intervalMs = DEFAULT_INTERVAL_MS;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let signals: HeartbeatSignal[] = [];
    const clientId = tabClientId();

    const note = (signal: HeartbeatSignal) => {
      signals = [...signals, signal].slice(-MAX_SIGNALS);
    };

    const send = async () => {
      if (stopped) return;
      // One at a time; a request made meanwhile follows straight after.
      if (inFlight) {
        again = true;
        return;
      }
      inFlight = true;
      clearTimeout(timer);
      const sending = signals;
      signals = [];
      try {
        const response = await sessionsApi.heartbeat(sessionId, { clientId, signals: sending });
        if (stopped) return;
        failures = 0;
        setOffline(false);
        if (response.intervalSeconds > 0) intervalMs = response.intervalSeconds * 1000;
        callbacks.current.onBeat(response);
      } catch (err: unknown) {
        if (stopped) return;
        signals = [...sending, ...signals].slice(-MAX_SIGNALS);
        const status = (err as { status?: unknown } | null)?.status;
        if (status === 0 || (typeof status === "number" && status >= 500)) {
          failures += 1;
          if (failures >= FAILURES_UNTIL_OFFLINE) setOffline(true);
        } else if (status === 409 || status === 400) {
          callbacks.current.onRefused();
        }
      } finally {
        inFlight = false;
        if (!stopped) {
          if (again) {
            again = false;
            void send();
          } else {
            timer = setTimeout(() => void send(), failures > 0 ? RETRY_MS : intervalMs);
          }
        }
      }
    };
    sendRef.current = () => void send();

    const handleOnline = () => {
      note("online");
      void send();
    };
    const handleOffline = () => {
      note("offline");
      setOffline(true);
    };
    const handleVisibility = () => {
      if (document.visibilityState === "hidden") {
        note("tab_hidden");
      } else {
        note("tab_visible");
        void send();
      }
    };
    window.addEventListener("online", handleOnline);
    window.addEventListener("offline", handleOffline);
    document.addEventListener("visibilitychange", handleVisibility);
    void send();

    return () => {
      stopped = true;
      clearTimeout(timer);
      sendRef.current = () => {};
      window.removeEventListener("online", handleOnline);
      window.removeEventListener("offline", handleOffline);
      document.removeEventListener("visibilitychange", handleVisibility);
    };
  }, [sessionId, enabled]);

  const beatNow = useCallback(() => sendRef.current(), []);

  return { offline: enabled && offline, beatNow };
}
