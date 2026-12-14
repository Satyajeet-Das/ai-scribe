import { useCallback, useEffect, useRef, useState } from "react";
import { useHeartbeat } from "@/hooks/use-heartbeat";
import { formatDuration } from "@/lib/utils";
import type { HeartbeatResponse } from "@/types/exam-types";

/** How long the "connection restored" or "time added" message stays on screen. */
const NOTICE_MS = 10000;

export interface ExamConnectionNotice {
  /** Changes with every new message, so a repeated one is announced again. */
  seq: number;
  tone: "warning" | "info";
  text: string;
}

export interface UseExamConnectionOptions {
  sessionId: string;
  enabled: boolean;
  /** The exam's allowance: how long a disconnection pauses the clock. 0 never does. */
  allowanceSeconds: number;
  /** Extra time the session had when it was loaded. */
  initialExtraSeconds: number;
  /** The server's remaining time, from each beat. */
  onTime: (remainingSeconds: number) => void;
  onRefused: () => void;
}

/**
 * The exam room's view of its connection: whether the clock is paused, and what
 * the student should be told. Only changes are announced, never every beat.
 */
export function useExamConnection({
  sessionId,
  enabled,
  allowanceSeconds,
  initialExtraSeconds,
  onTime,
  onRefused,
}: UseExamConnectionOptions) {
  const [notice, setNotice] = useState<ExamConnectionNotice | null>(null);
  /** The server only pauses a session it has heard from at least once. */
  const [tracked, setTracked] = useState(false);
  const [allowanceSpent, setAllowanceSpent] = useState(false);
  const extraRef = useRef<number | null>(null);
  const allowanceLeftRef = useRef<number | null>(null);
  const lastBeatRef = useRef(0);
  const remainingRef = useRef(0);
  const wasOfflineRef = useRef(false);
  const seqRef = useRef(0);

  const say = useCallback((tone: ExamConnectionNotice["tone"], text: string) => {
    seqRef.current += 1;
    setNotice({ seq: seqRef.current, tone, text });
  }, []);

  const handleBeat = useCallback(
    (response: HeartbeatResponse) => {
      setTracked(true);
      setAllowanceSpent(false);
      lastBeatRef.current = Date.now();
      allowanceLeftRef.current = response.allowanceRemainingSeconds ?? null;

      if (typeof response.remainingSeconds === "number") {
        remainingRef.current = response.remainingSeconds;
        onTime(response.remainingSeconds);
      }

      const extra = response.extraSeconds ?? 0;
      const before = extraRef.current ?? initialExtraSeconds;
      extraRef.current = extra;
      if (extra > before) {
        say("info", `${formatDuration(extra - before)} added to your exam.`);
      }
    },
    [initialExtraSeconds, onTime, say]
  );

  const { offline, beatNow } = useHeartbeat({ sessionId, enabled, onBeat: handleBeat, onRefused });

  const pauses = allowanceSeconds > 0 && tracked;
  const paused = offline && pauses && !allowanceSpent;

  useEffect(() => {
    if (offline === wasOfflineRef.current) return;
    wasOfflineRef.current = offline;
    if (!offline) {
      say("info", "Connection restored.");
      return;
    }
    if (pauses) {
      const left = allowanceLeftRef.current ?? allowanceSeconds;
      say(
        "warning",
        `Connection lost. Your exam timer is paused. You can be disconnected for up to ${formatDuration(left)} more. Your work is kept on this device.`
      );
    } else {
      say(
        "warning",
        "Connection lost. Your exam timer keeps running. Your work is kept on this device until the connection returns."
      );
    }
  }, [offline, pauses, allowanceSeconds, say]);

  // The server cannot be asked while offline, so the allowance is counted here.
  useEffect(() => {
    if (!offline || !pauses) return;
    const left = allowanceLeftRef.current ?? allowanceSeconds;
    const ms = Math.max(0, lastBeatRef.current + left * 1000 - Date.now());
    const timer = setTimeout(() => {
      setAllowanceSpent(true);
      say(
        "warning",
        "You have been disconnected for longer than this exam allows. It may have ended. Reconnect to check."
      );
    }, ms);
    return () => clearTimeout(timer);
  }, [offline, pauses, allowanceSeconds, say]);

  useEffect(() => {
    if (!notice || notice.tone !== "info") return;
    const timer = setTimeout(() => setNotice(null), NOTICE_MS);
    return () => clearTimeout(timer);
  }, [notice]);

  return { notice, paused, offline, pauses, beatNow };
}
