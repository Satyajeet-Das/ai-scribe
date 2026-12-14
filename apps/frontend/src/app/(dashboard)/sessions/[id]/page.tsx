"use client";

import { useEffect, useRef, useState, use, useCallback } from "react";
import Link from "next/link";
import { CheckCircle2, Home, Loader2, AlertTriangle, ShieldAlert, RotateCcw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { StudentExamRoom } from "@/components/student-exam-room";
import { VoiceAssistant, type VoiceActivity } from "@/components/voice/voice-assistant";
import type { VoiceSessionState } from "@/services/voice/protocol";
import { ProtectedRoute } from "@/components/auth/protected-route";
import { useExamConnection } from "@/hooks/use-exam-connection";
import { sessionsApi, examsApi, ApiError } from "@/services/api";
import type { Answer, Session, StudentQuestionResponse, SessionStatus } from "@/types/exam-types";

/** How long after the last keystroke a typed answer is saved. */
const TEXT_SAVE_DELAY_MS = 800;

type SaveStatus = "idle" | "unsaved" | "saving" | "saved" | "failed";

/** An answer the server has not confirmed yet. */
type PendingAnswer = {
  value: { textAnswer: string; selectedOptionId?: string };
  /** A save of this value was tried and failed. */
  attempted: boolean;
};

/** The save state to show for a question, given what is queued for it. */
function statusOnArrival(entry: PendingAnswer | undefined): { status: SaveStatus; error: string | null } {
  if (!entry) return { status: "idle", error: null };
  if (entry.attempted) {
    return { status: "failed", error: "Your answer to this question has not been saved yet." };
  }
  return { status: "unsaved", error: null };
}

export default function ActiveSessionRoomPage({
  params,
}: {
  params: Promise<{ id: string }> | { id: string };
}) {
  const resolvedParams = "then" in params ? use(params) : params;
  const sessionId = resolvedParams.id;

  const [session, setSession] = useState<Session | null>(null);
  const [currentQuestion, setCurrentQuestion] = useState<StudentQuestionResponse | null>(null);
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const [saveStatus, setSaveStatus] = useState<SaveStatus>("idle");
  const [saveError, setSaveError] = useState<string | null>(null);

  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [navigating, setNavigating] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  const [initialSeconds, setInitialSeconds] = useState(45 * 60);
  const [sessionStatus, setSessionStatus] = useState<SessionStatus>("IN_PROGRESS");
  const [submittedAt, setSubmittedAt] = useState<string | null>(null);

  const [examTitle, setExamTitle] = useState("Candidate Assessment");
  const [subject, setSubject] = useState("Subject");
  const [allowanceSeconds, setAllowanceSeconds] = useState(0);

  // Every report of the time resets the countdown, even an unchanged figure.
  const [timeSync, setTimeSync] = useState(0);
  const syncTime = useCallback((seconds: number) => {
    setInitialSeconds(Math.max(0, seconds));
    setTimeSync((n) => n + 1);
  }, []);

  // A heartbeat was refused: see whether the exam is over, without reloading
  // the room under the student.
  const handleHeartbeatRefused = useCallback(async () => {
    try {
      const sess = await sessionsApi.getSession(sessionId);
      if (sess.status === "SUBMITTED") {
        setSubmittedAt(sess.submittedAt ? sess.submittedAt.slice(11, 19) : "Completed");
        setSessionStatus(sess.status);
      } else if (sess.status === "EXPIRED") {
        setSessionStatus(sess.status);
      }
    } catch {
      // The next beat asks again.
    }
  }, [sessionId]);

  const connection = useExamConnection({
    sessionId,
    enabled: !loading && !loadError && session !== null && sessionStatus === "IN_PROGRESS",
    allowanceSeconds,
    initialExtraSeconds: session?.extraSeconds ?? 0,
    onTime: syncTime,
    onRefused: handleHeartbeatRefused,
  });
  const { beatNow } = connection;

  // Load Session and Hydrate State from Authoritative Backend
  const loadSession = useCallback(async () => {
    setLoading(true);
    setLoadError(null);

    try {
      const sess = await sessionsApi.getSession(sessionId);
      setSession(sess);
      setSessionStatus(sess.status);

      // Handle Terminal Submitted State
      if (sess.status === "SUBMITTED") {
        setSubmittedAt(sess.submittedAt ? sess.submittedAt.slice(11, 19) : "Completed");
        setLoading(false);
        return;
      }

      // Handle Terminal Expired State
      if (sess.status === "EXPIRED") {
        setLoading(false);
        return;
      }

      // Sync Countdown Timer
      if (sess.remainingSeconds !== undefined && sess.remainingSeconds !== null) {
        syncTime(sess.remainingSeconds);
      } else if (sess.durationMins) {
        setInitialSeconds(sess.durationMins * 60);
      }

      // Fetch Exam Info if available
      if (sess.examId) {
        examsApi.getExam(sess.examId).then((ex) => {
          if (ex) {
            setExamTitle(ex.title);
            setSubject(ex.subject);
            setAllowanceSeconds(ex.disconnectGraceSeconds ?? 0);
          }
        }).catch(() => {});
      }

      // Fetch Saved Answers
      try {
        const savedList = await sessionsApi.getAnswers(sessionId);
        if (savedList && savedList.length > 0) {
          const ansMap: Record<string, string> = {};
          for (const a of savedList) {
            ansMap[a.questionId] = a.selectedOptionId || a.textAnswer || "";
          }
          setAnswers(ansMap);
        }
        // Saves say which revision they replace only when every revision is
        // known; a server that does not report them gets plain saves.
        const list = savedList ?? [];
        if (list.every((a) => typeof a.revisionNo === "number")) {
          revisionsRef.current = new Map(list.map((a) => [a.questionId, a.revisionNo as number]));
          revisionsKnownRef.current = true;
        }
      } catch {
        // Non-fatal if no answers saved yet
      }

      // Fetch Current Question
      try {
        const qResp = await sessionsApi.getCurrentQuestion(sessionId);
        setCurrentQuestion(qResp);
      } catch (err: unknown) {
        console.warn("Could not fetch current question from endpoint:", err);
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Failed to load examination session";
      setLoadError(msg);
    } finally {
      setLoading(false);
    }
  }, [sessionId, syncTime]);

  useEffect(() => {
    loadSession();
  }, [loadSession]);

  // The question on screen, readable from callbacks without re-creating them.
  const shownQuestionIdRef = useRef<string | null>(null);
  useEffect(() => {
    shownQuestionIdRef.current = currentQuestion?.id ?? null;
  }, [currentQuestion]);

  // What the voice assistant is in the middle of. Changing question during any
  // of these would silently throw work away, so navigation waits for the
  // student to finish or cancel it.
  const voiceActivityRef = useRef<VoiceActivity>({
    recording: false,
    processing: false,
    awaitingConfirmation: false,
  });
  const [navigationNotice, setNavigationNotice] = useState<string | null>(null);

  const navigationBlocker = (): string | null => {
    const a = voiceActivityRef.current;
    if (a.recording) {
      return "A recording is in progress. Stop it with Enter, or choose Discard recording, before changing question.";
    }
    if (a.processing) {
      return "Your last recording is still being processed. Please wait a moment before changing question.";
    }
    if (a.awaitingConfirmation) {
      return "You have an answer waiting for confirmation. Choose Yes, save answer or No, cancel before changing question.";
    }
    return null;
  };

  const handleVoiceActivity = useCallback((activity: VoiceActivity) => {
    voiceActivityRef.current = activity;
    if (!activity.recording && !activity.processing && !activity.awaitingConfirmation) {
      setNavigationNotice(null);
    }
  }, []);

  // Answers the server has not confirmed, one entry per question, kept until a
  // save of that exact value succeeds. Typed text and option choices share one
  // queue, and each run sends only the newest value for a question, so an
  // older request can never overwrite newer work and a failed save is never
  // forgotten when the student moves on.
  const pendingRef = useRef<Map<string, PendingAnswer>>(new Map());
  const textTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const saveChainRef = useRef<Promise<boolean>>(Promise.resolve(true));
  // Questions whose newest answer failed to save.
  const [failedQuestionIds, setFailedQuestionIds] = useState<string[]>([]);

  // The revision of each answer as last seen from the server. Every save says
  // which revision it replaces, so it cannot silently overwrite an answer that
  // changed elsewhere (for example a dictation confirmed meanwhile).
  const revisionsRef = useRef<Map<string, number>>(new Map());
  const revisionsKnownRef = useRef(false);
  const noteRevision = (questionId: string, a: Answer | null | undefined) => {
    if (typeof a?.revisionNo === "number") revisionsRef.current.set(questionId, a.revisionNo);
  };

  // Answers whose save was refused because the saved one changed: the saved
  // answer, until the student chooses which to keep. Not sent meanwhile.
  const conflictsRef = useRef<Map<string, Answer>>(new Map());
  const [conflicts, setConflicts] = useState<Record<string, Answer>>({});
  const setConflict = (questionId: string, saved: Answer | null) => {
    if (saved) conflictsRef.current.set(questionId, saved);
    else conflictsRef.current.delete(questionId);
    setConflicts(Object.fromEntries(conflictsRef.current));
  };

  const markFailed = useCallback((questionId: string, failed: boolean) => {
    setFailedQuestionIds((prev) => {
      if (failed) return prev.includes(questionId) ? prev : [...prev, questionId];
      return prev.includes(questionId) ? prev.filter((id) => id !== questionId) : prev;
    });
  }, []);

  /**
   * Saves every answer the server has not confirmed. Resolves true when
   * nothing is left unsaved, and false when a save failed (the value is kept
   * for a retry).
   */
  const flushPending = useCallback((): Promise<boolean> => {
    if (textTimerRef.current !== null) {
      clearTimeout(textTimerRef.current);
      textTimerRef.current = null;
    }
    const run = async (): Promise<boolean> => {
      const pending = pendingRef.current;
      const tried = new Set<PendingAnswer>();
      for (;;) {
        const next = Array.from(pending).find(([, entry]) => !tried.has(entry));
        if (!next) break;
        const [questionId, entry] = next;
        tried.add(entry);
        const isShown = () => questionId === shownQuestionIdRef.current;
        if (conflictsRef.current.has(questionId)) continue; // waits for the student's choice

        if (!entry.value.selectedOptionId && entry.value.textAnswer.trim() === "") {
          // The server rejects an empty answer, so a saved answer cannot be
          // cleared. Say so rather than showing a state that is not true.
          pending.delete(questionId);
          markFailed(questionId, false);
          if (isShown()) {
            setSaveStatus("failed");
            setSaveError(
              "An answer that was already saved cannot be cleared. Type a new answer to replace it."
            );
          }
          continue;
        }

        pending.delete(questionId);
        if (isShown()) {
          setSaveStatus("saving");
          setSaveError(null);
        }
        const seen = revisionsRef.current.get(questionId) ?? (revisionsKnownRef.current ? 0 : undefined);
        try {
          const saved = await sessionsApi.submitAnswer(
            sessionId,
            questionId,
            seen === undefined ? entry.value : { ...entry.value, expectedRevisionNo: seen }
          );
          noteRevision(questionId, saved);
        } catch (err: unknown) {
          // Keep the value for a retry unless the student has changed it since.
          if (!pending.has(questionId)) {
            entry.attempted = true;
            pending.set(questionId, entry);
          }
          markFailed(questionId, true);
          if (err instanceof ApiError && err.code === "ANSWER_CHANGED") {
            // The saved answer changed since this one was typed. Show both and
            // let the student choose; retrying would only be refused again.
            let current: Answer | null = null;
            try {
              current = await sessionsApi.getQuestionAnswer(sessionId, questionId);
            } catch {
              // Shown as an ordinary failure below; a retry asks again.
            }
            if (current) {
              setConflict(questionId, current);
              if (isShown()) {
                setSaveStatus("failed");
                setSaveError("This answer was changed somewhere else. Choose which version to keep.");
              }
              continue;
            }
          }
          if (isShown()) {
            setSaveStatus(pending.get(questionId) === entry ? "failed" : "unsaved");
            setSaveError(err instanceof Error ? err.message : "Failed to save answer");
          }
          continue;
        }
        markFailed(questionId, false);
        if (isShown()) setSaveStatus(pending.has(questionId) ? "unsaved" : "saved");
      }
      return pending.size === 0;
    };
    const next = saveChainRef.current.then(run);
    saveChainRef.current = next;
    return next;
  }, [sessionId, markFailed]);

  // Answers that could not be saved while offline are sent as soon as the
  // connection returns, without the student having to notice and press Retry.
  const wasOfflineRef = useRef(false);
  useEffect(() => {
    if (wasOfflineRef.current && !connection.offline) void flushPending();
    wasOfflineRef.current = connection.offline;
  }, [connection.offline, flushPending]);

  const handleTextAnswerChange = (text: string) => {
    if (!currentQuestion) return;
    const questionId = currentQuestion.id;
    setAnswers((prev) => ({ ...prev, [questionId]: text }));
    pendingRef.current.set(questionId, { value: { textAnswer: text }, attempted: false });
    setSaveStatus("unsaved");
    setSaveError(null);
    if (textTimerRef.current !== null) clearTimeout(textTimerRef.current);
    textTimerRef.current = setTimeout(() => void flushPending(), TEXT_SAVE_DELAY_MS);
  };

  // Leaving the page with an answer the server has not confirmed would lose it.
  const hasUnsaved =
    saveStatus === "unsaved" ||
    saveStatus === "saving" ||
    saveStatus === "failed" ||
    failedQuestionIds.length > 0;
  useEffect(() => {
    if (!hasUnsaved) return;
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [hasUnsaved]);

  // Do not leave a timer behind when the page goes away.
  useEffect(
    () => () => {
      if (textTimerRef.current !== null) clearTimeout(textTimerRef.current);
    },
    []
  );

  // Save selected option. Choosing quickly (for example with the arrow keys in
  // the option list) queues behind the save in flight, and only the last
  // choice is sent after it.
  const handleSelectOption = (optionId: string) => {
    if (!currentQuestion) return;
    const qId = currentQuestion.id;
    setAnswers((prev) => ({ ...prev, [qId]: optionId }));
    pendingRef.current.set(qId, {
      value: { selectedOptionId: optionId, textAnswer: "" },
      attempted: false,
    });
    setSaveStatus("saving");
    setSaveError(null);
    void flushPending();
  };

  // Retry every answer that has not been saved, on this question or another.
  const handleRetrySave = () => {
    void flushPending();
  };

  // The student chose between their answer and the one saved elsewhere.
  const handleResolveConflict = (keepMine: boolean) => {
    if (!currentQuestion) return;
    const questionId = currentQuestion.id;
    const saved = conflictsRef.current.get(questionId);
    if (!saved) return;
    setConflict(questionId, null);
    noteRevision(questionId, saved);
    if (keepMine) {
      // Saved again, now as a deliberate replacement of the newer answer.
      void flushPending();
      return;
    }
    pendingRef.current.delete(questionId);
    markFailed(questionId, false);
    setAnswers((prev) => ({ ...prev, [questionId]: saved.selectedOptionId || saved.textAnswer || "" }));
    setSaveStatus("saved");
    setSaveError(null);
  };

  const shownConflict = currentQuestion ? conflicts[currentQuestion.id] : undefined;
  const conflictLabel = (() => {
    if (!shownConflict || !currentQuestion) return null;
    if (shownConflict.selectedOptionId) {
      const o = currentQuestion.options?.find((opt) => opt.id === shownConflict.selectedOptionId);
      return o ? `Option ${o.optionKey}: ${o.optionText}` : "A different option";
    }
    return shownConflict.textAnswer;
  })();

  // Shows a question the page has moved to, with the save state of whatever
  // is still queued for it.
  const arriveAt = (question: StudentQuestionResponse) => {
    setCurrentQuestion(question);
    const { status, error } = statusOnArrival(pendingRef.current.get(question.id));
    setSaveStatus(status);
    setSaveError(error);
  };

  // Navigate to Next Question
  const handleNext = async () => {
    if (navigating || submitting) return;
    const blocker = navigationBlocker();
    if (blocker) {
      setNavigationNotice(blocker);
      return;
    }
    setNavigationNotice(null);
    // Never move away from an answer the server has not confirmed.
    if (!(await flushPending())) return;
    setNavigating(true);

    try {
      await sessionsApi.nextQuestion(sessionId);
      arriveAt(await sessionsApi.getCurrentQuestion(sessionId));
    } catch (err: unknown) {
      console.error("Failed to advance question:", err);
      setNavigationNotice("Could not move to the next question. Check your connection and try again.");
    } finally {
      setNavigating(false);
    }
  };

  // Navigate to Previous Question
  const handlePrevious = async () => {
    if (navigating || submitting) return;
    const blocker = navigationBlocker();
    if (blocker) {
      setNavigationNotice(blocker);
      return;
    }
    setNavigationNotice(null);
    if (!(await flushPending())) return;
    setNavigating(true);

    try {
      await sessionsApi.previousQuestion(sessionId);
      arriveAt(await sessionsApi.getCurrentQuestion(sessionId));
    } catch (err: unknown) {
      console.error("Failed to go to previous question:", err);
      setNavigationNotice("Could not move to the previous question. Check your connection and try again.");
    } finally {
      setNavigating(false);
    }
  };

  // Handle Final Exam Submission
  const handleSubmit = async () => {
    if (submitting) return;
    // Submitting seals the exam, so every typed answer must be saved first.
    if (!(await flushPending())) return;
    setSubmitting(true);

    try {
      const res = await sessionsApi.submitSession(sessionId);
      setSessionStatus("SUBMITTED");
      setSubmittedAt(
        res.submittedAt ? res.submittedAt.slice(11, 19) : new Date().toISOString().slice(11, 19)
      );
    } catch (err: unknown) {
      // If error indicates already submitted (Conflict 409), refresh authoritative state
      if (err instanceof ApiError && (err.isConflict() || err.status === 409)) {
        try {
          const sess = await sessionsApi.getSession(sessionId);
          if (sess.status === "SUBMITTED") {
            setSessionStatus("SUBMITTED");
            setSubmittedAt(sess.submittedAt ? sess.submittedAt.slice(11, 19) : "Completed");
            return;
          }
        } catch {
          // ignore
        }
      }

      console.error("Submission failed:", err);
      alert("Submission encountered a network issue. Please check your connection and retry.");
    } finally {
      setSubmitting(false);
    }
  };

  // What submitting now would throw away. Submitting stops the voice
  // assistant, so the student is told before, not after.
  const getSubmitWarning = (): string | null => {
    const a = voiceActivityRef.current;
    if (a.recording) {
      return "A recording is in progress. If you submit now, it is discarded and not saved as an answer.";
    }
    if (a.processing) {
      return "Your last recording is still being processed. If you submit now, it will not be saved as an answer.";
    }
    if (a.awaitingConfirmation) {
      return "An answer is waiting for your confirmation. If you submit now, it will not be saved.";
    }
    return null;
  };

  // Handle Session Expiration. The countdown on this device has reached zero;
  // the server decides whether the exam is over.
  const expiringRef = useRef(false);
  const handleExpire = async () => {
    if (expiringRef.current) return;
    expiringRef.current = true;
    try {
      // Last chance for typed text: the server still accepts it until its own
      // deadline, and refuses it after.
      await flushPending();
      const sess = await sessionsApi.getSession(sessionId);
      if (sess.status === "EXPIRED" || sess.status === "SUBMITTED") {
        setSessionStatus(sess.status);
      } else if (sess.remainingSeconds && sess.remainingSeconds > 0) {
        // This device's clock ran ahead: carry on with the server's time.
        syncTime(sess.remainingSeconds);
      } else {
        setSessionStatus("EXPIRED");
      }
    } catch {
      if (connection.pauses) {
        // The clock pauses while disconnected, so only the server can say the
        // exam is over. Ask again as soon as it can be reached.
        beatNow();
      } else {
        // The server cannot be asked; time is up on this device, so stop here.
        setSessionStatus("EXPIRED");
      }
    } finally {
      expiringRef.current = false;
    }
  };

  // Voice assistant: the backend reported the session's position (on connect,
  // on reconnect, and after voice navigation). It is authoritative.
  const handleVoiceSessionState = useCallback((state: VoiceSessionState) => {
    if (state.remainingSeconds !== undefined) {
      syncTime(state.remainingSeconds);
    }
    // The heartbeat says how much was added, and announces it once.
    if (state.reason === "time_extended") beatNow();
    const question = state.question;
    if (question) {
      if (shownQuestionIdRef.current !== question.id) {
        // The page moved without going through handleNext, so save what was
        // typed on the question being left. If that fails, the answer stays
        // queued for its own question and the student is told.
        void flushPending();
        const { status, error } = statusOnArrival(pendingRef.current.get(question.id));
        setSaveStatus(status);
        setSaveError(error);
      }
      setCurrentQuestion(question);
    }
  }, [flushPending, syncTime, beatNow]);

  // Voice assistant: the backend confirmed an answer was persisted. The
  // selection shown on screen is re-read from the HTTP API rather than assumed.
  const handleVoiceAnswerSaved = useCallback(
    async (questionId: string) => {
      const entry = pendingRef.current.get(questionId);
      if (entry && !entry.attempted) {
        // The student has typed since. That text is saved next; it names the
        // revision it replaces, so if the dictation is newer the student is
        // asked which to keep instead of losing either.
        return;
      }
      if (entry) {
        // A typed value that never reached the server is replaced by the
        // answer just confirmed; retrying it later would undo that answer.
        pendingRef.current.delete(questionId);
        markFailed(questionId, false);
      }
      try {
        const saved = await sessionsApi.getQuestionAnswer(sessionId, questionId);
        if (pendingRef.current.has(questionId)) return; // typed while this was loading
        noteRevision(questionId, saved);
        setAnswers((prev) => ({
          ...prev,
          [questionId]: saved.selectedOptionId || saved.textAnswer || "",
        }));
        if (questionId === shownQuestionIdRef.current) {
          setSaveStatus("saved");
          setSaveError(null);
        }
      } catch {
        // The answer is saved on the server; only the on-screen copy is stale.
      }
    },
    [sessionId, markFailed]
  );

  // Loading State
  if (loading) {
    return (
      <ProtectedRoute allowedRoles={["STUDENT", "ADMIN"]}>
        <div className="flex min-h-screen items-center justify-center p-4 bg-background">
          <div className="flex flex-col items-center gap-3">
            <Loader2 className="size-8 animate-spin text-primary" />
            <p className="text-sm font-medium text-muted-foreground">Connecting to active assessment room...</p>
          </div>
        </div>
      </ProtectedRoute>
    );
  }

  // Load Error State
  if (loadError) {
    return (
      <ProtectedRoute allowedRoles={["STUDENT", "ADMIN"]}>
        <div className="flex min-h-screen items-center justify-center p-4 bg-background">
          <Card className="w-full max-w-md p-6 border-destructive/20 text-center">
            <CardHeader className="flex flex-col items-center">
              <ShieldAlert className="size-12 text-destructive mb-2" />
              <CardTitle className="text-xl font-bold">Failed to Load Session</CardTitle>
              <CardDescription className="text-sm text-muted-foreground mt-2">
                {loadError}
              </CardDescription>
            </CardHeader>
            <CardContent className="mt-4 flex flex-col gap-2">
              <Button onClick={loadSession} className="w-full gap-2 font-semibold">
                <RotateCcw className="size-4" />
                Retry Reconnection
              </Button>
              <Link href="/my-exams" className="w-full">
                <Button variant="outline" className="w-full font-semibold">
                  Return to My Assessments
                </Button>
              </Link>
            </CardContent>
          </Card>
        </div>
      </ProtectedRoute>
    );
  }

  // Terminal State: SUBMITTED
  if (sessionStatus === "SUBMITTED") {
    return (
      <ProtectedRoute allowedRoles={["STUDENT", "ADMIN"]}>
        <div className="flex min-h-screen items-center justify-center p-4 bg-background">
          <Card className="w-full max-w-md text-center p-6 shadow-md border" data-testid="exam-submitted-card">
            <CardHeader className="flex flex-col items-center">
              <div className="size-16 rounded-full bg-emerald-100 dark:bg-emerald-950 flex items-center justify-center mb-4">
                <CheckCircle2 className="size-10 text-emerald-600 dark:text-emerald-400" />
              </div>
              <CardTitle className="text-2xl font-bold">Exam Submitted Successfully</CardTitle>
              <CardDescription className="mt-2 text-sm text-muted-foreground" suppressHydrationWarning>
                Your answers have been permanently recorded. Submitted at{" "}
                <strong className="text-foreground">{submittedAt || "just now"}</strong>.
              </CardDescription>
            </CardHeader>
            <CardContent className="mt-6 flex flex-col gap-3">
              <div className="rounded-lg bg-muted p-3 text-xs text-muted-foreground">
                Total questions answered: <strong>{Object.keys(answers).length}</strong>
              </div>
              <Link href="/my-exams" className="w-full">
                <Button className="w-full font-semibold gap-2">
                  <Home className="size-4" />
                  Return to Candidate Dashboard
                </Button>
              </Link>
            </CardContent>
          </Card>
        </div>
      </ProtectedRoute>
    );
  }

  // Terminal State: EXPIRED
  if (sessionStatus === "EXPIRED") {
    return (
      <ProtectedRoute allowedRoles={["STUDENT", "ADMIN"]}>
        <div className="flex min-h-screen items-center justify-center p-4 bg-background">
          <Card className="w-full max-w-md text-center p-6 shadow-md border border-destructive/30" data-testid="exam-expired-card">
            <CardHeader className="flex flex-col items-center">
              <div className="size-16 rounded-full bg-amber-100 dark:bg-amber-950 flex items-center justify-center mb-4">
                <AlertTriangle className="size-10 text-amber-600 dark:text-amber-400" />
              </div>
              <CardTitle className="text-2xl font-bold">Exam Time Expired</CardTitle>
              <CardDescription className="mt-2 text-sm text-muted-foreground">
                The allotted time for this examination has ended. All confirmed answers have been sealed.
              </CardDescription>
            </CardHeader>
            <CardContent className="mt-6 flex flex-col gap-3">
              <Link href="/my-exams" className="w-full">
                <Button className="w-full font-semibold gap-2">
                  <Home className="size-4" />
                  Return to Candidate Dashboard
                </Button>
              </Link>
            </CardContent>
          </Card>
        </div>
      </ProtectedRoute>
    );
  }

  // Active State: IN_PROGRESS
  return (
    <ProtectedRoute allowedRoles={["STUDENT", "ADMIN"]}>
      <StudentExamRoom
        currentQuestion={currentQuestion}
        totalQuestions={currentQuestion?.totalQuestions || 1}
        initialSeconds={initialSeconds}
        timeSync={timeSync}
        paused={connection.paused}
        connectionNotice={connection.notice}
        answers={answers}
        saveStatus={saveStatus}
        saveError={saveError}
        onSelectOption={handleSelectOption}
        onTextAnswerChange={handleTextAnswerChange}
        onRetrySave={handleRetrySave}
        onNext={handleNext}
        onPrevious={handlePrevious}
        onSubmit={handleSubmit}
        navigating={navigating}
        submitting={submitting}
        examTitle={examTitle}
        subject={subject}
        onExpire={handleExpire}
        navigationNotice={navigationNotice}
        unsavedElsewhere={failedQuestionIds.filter((id) => id !== currentQuestion?.id).length}
        getSubmitWarning={getSubmitWarning}
        answerConflict={conflictLabel === null ? null : { savedAnswer: conflictLabel }}
        onResolveConflict={handleResolveConflict}
        voiceSlot={
          <VoiceAssistant
            sessionId={sessionId}
            questionId={currentQuestion?.id ?? null}
            disabled={navigating || submitting}
            allowVoiceAnswer={currentQuestion ? currentQuestion.type !== "MCQ" : false}
            onActivityChange={handleVoiceActivity}
            onSessionState={handleVoiceSessionState}
            onAnswerSaved={handleVoiceAnswerSaved}
            onSessionEnded={loadSession}
          />
        }
      />
    </ProtectedRoute>
  );
}
