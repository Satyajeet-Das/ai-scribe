import { formatDuration } from "@/lib/utils";
import type { MonitoringEvent, SessionView } from "@/types/monitoring";

/** Plain words for the codes the monitoring API uses. */

const EVENTS: Record<string, string> = {
  SESSION_STARTED: "Exam started",
  SESSION_SUBMITTED: "Exam submitted",
  SESSION_EXPIRED: "Exam ended",
  DISCONNECTED: "Connection lost",
  RECONNECTED: "Connection restored",
  SECOND_CLIENT: "Opened in a second tab or device",
  IP_CHANGED: "Network address changed",
  TIME_EXTENDED: "Extra time given",
  SERVER_OUTAGE_CREDITED: "Time returned after a server outage",
  TAB_HIDDEN: "Exam tab hidden",
  TAB_VISIBLE: "Exam tab shown again",
  BROWSER_ONLINE: "Browser reported that it is online",
  BROWSER_OFFLINE: "Browser reported that it is offline",
  VOICE_CONNECTED: "Voice assistant connected",
  VOICE_DISCONNECTED: "Voice assistant disconnected",
  VOICE_REPLACED: "Voice assistant moved to another connection",
  SPEECH_FAILURE: "Speech service failed",
};

const ALERTS: Record<string, string> = {
  REPEATED_DISCONNECTS: "Repeated disconnections",
  LONG_OFFLINE: "Offline for a long time",
  ALLOWANCE_NEARLY_SPENT: "Pause allowance nearly used",
  SECOND_CLIENT: "Second tab or device",
  IP_CHANGED: "Network address changed",
  SPEECH_FAILURES: "Speech service failing",
  EXPIRED_OFFLINE: "Ended while offline",
};

const END_REASONS: Record<string, string> = {
  TIME_UP: "time ran out",
  OFFLINE_ALLOWANCE: "disconnected for longer than the exam allows",
  CUT_OFF: "reached the latest possible finishing time",
};

const humanise = (code: string) => {
  const words = code.replaceAll("_", " ").toLowerCase();
  return words.charAt(0).toUpperCase() + words.slice(1);
};

export const alertLabel = (kind: string) => ALERTS[kind] ?? humanise(kind);

export const endReasonLabel = (reason: string) => END_REASONS[reason] ?? humanise(reason);

export function eventText(event: MonitoringEvent): string {
  const label = EVENTS[event.type] ?? humanise(event.type);
  const d = event.details ?? {};
  if (event.type === "SESSION_EXPIRED" && typeof d.reason === "string") {
    return `${label}: ${endReasonLabel(d.reason)}`;
  }
  const seconds = typeof d.gapSeconds === "number" ? d.gapSeconds : d.seconds;
  if (event.type === "RECONNECTED" && typeof seconds === "number") {
    return `${label} after ${formatDuration(seconds)}`;
  }
  if (typeof d.seconds === "number") return `${label}: ${formatDuration(d.seconds)}`;
  return label;
}

export function connectionLabel(s: Pick<SessionView, "connection" | "status" | "paused">): string {
  if (s.connection === "ended") return s.status === "SUBMITTED" ? "Submitted" : "Ended";
  if (s.connection === "connected") return "Connected";
  if (s.connection === "disconnected") return s.paused ? "Disconnected, timer paused" : "Disconnected";
  return "Not reporting";
}

/** A countdown figure, such as 09:05 or 1:02:00. */
export function clockText(seconds: number | undefined): string {
  if (seconds === undefined) return "—";
  const h = Math.floor(seconds / 3600);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${h > 0 ? `${h}:` : ""}${pad(Math.floor((seconds % 3600) / 60))}:${pad(seconds % 60)}`;
}

export const dateTime = (value: string) => new Date(value).toLocaleString();
