/**
 * What staff see about exams as they are sat. Mirrors
 * apps/backend/internal/monitoring/model.go. Nothing here carries answers or
 * question text.
 */

export interface Proctor {
  id: string;
  email: string;
  firstName: string;
  lastName: string;
  assignedAt: string;
}

export interface ExamOverview {
  examId: string;
  title: string;
  subject: string;
  status: string;
  durationMins: number;
  inProgress: number;
  connected: number;
  disconnected: number;
  ended: number;
  openAlerts: number;
}

export type ConnectionState = "connected" | "disconnected" | "not_reporting" | "ended";

export interface SessionView {
  sessionId: string;
  examId: string;
  studentId: string;
  studentName: string;
  rollNo?: string;
  status: string;
  endReason?: string;
  connection: ConnectionState;
  paused: boolean;
  lastSeenAt?: string;
  startedAt: string;
  submittedAt?: string;
  remainingSeconds?: number;
  offlineSeconds: number;
  allowanceSeconds: number;
  disconnectCount: number;
  extraSeconds: number;
  currentQuestion: number;
  totalQuestions: number;
  answeredCount: number;
  openAlerts: number;
}

export interface MonitoringEvent {
  id: number;
  type: string;
  severity: string;
  occurredAt: string;
  details: Record<string, unknown> | null;
}

export interface MonitoringAlert {
  id: string;
  sessionId: string;
  examId: string;
  examTitle: string;
  studentName: string;
  kind: string;
  status: "OPEN" | "ACKNOWLEDGED";
  firstAt: string;
  lastAt: string;
  occurrences: number;
  acknowledgedAt?: string;
  note?: string;
}

export interface TimeExtension {
  seconds: number;
  reason: string;
  grantedByName: string;
  createdAt: string;
}

export interface SessionDetail {
  session: SessionView;
  events: MonitoringEvent[];
  alerts: MonitoringAlert[];
  extensions: TimeExtension[];
}

export interface MonitoringSummary {
  inProgress: number;
  connected: number;
  disconnected: number;
  openAlerts: number;
  voiceConnections: number;
}

export type SessionStateFilter = "" | "connected" | "disconnected" | "in_progress" | "ended";

export interface SessionPage {
  sessions: SessionView[];
  total: number;
  limit: number;
  offset: number;
}

export interface AlertPage {
  alerts: MonitoringAlert[];
  total: number;
  limit: number;
  offset: number;
}
