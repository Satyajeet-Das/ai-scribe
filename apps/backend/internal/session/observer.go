package session

import (
	"context"

	"github.com/google/uuid"
)

// ObservationKind names something technical that happened to a session.
type ObservationKind string

const (
	ObservedStarted       ObservationKind = "SESSION_STARTED"
	ObservedSubmitted     ObservationKind = "SESSION_SUBMITTED"
	ObservedExpired       ObservationKind = "SESSION_EXPIRED"
	ObservedDisconnected  ObservationKind = "DISCONNECTED"
	ObservedReconnected   ObservationKind = "RECONNECTED"
	ObservedSecondClient  ObservationKind = "SECOND_CLIENT"
	ObservedIPChanged     ObservationKind = "IP_CHANGED"
	ObservedTimeExtended  ObservationKind = "TIME_EXTENDED"
	ObservedOutageCredit  ObservationKind = "SERVER_OUTAGE_CREDITED"
	ObservedTabHidden     ObservationKind = "TAB_HIDDEN"
	ObservedTabVisible    ObservationKind = "TAB_VISIBLE"
	ObservedBrowserOnline ObservationKind = "BROWSER_ONLINE"
	ObservedBrowserOff    ObservationKind = "BROWSER_OFFLINE"

	ObservedVoiceConnected    ObservationKind = "VOICE_CONNECTED"
	ObservedVoiceDisconnected ObservationKind = "VOICE_DISCONNECTED"
	ObservedVoiceReplaced     ObservationKind = "VOICE_REPLACED"
	ObservedSpeechFailed      ObservationKind = "SPEECH_FAILURE"
)

// Observation is one such event. Details holds counts, durations and codes only:
// never answers, transcripts or question text.
type Observation struct {
	Kind      ObservationKind
	SessionID uuid.UUID
	ExamID    uuid.UUID
	Details   map[string]any
}

// Observer is told what happens to sessions. It must not fail the exam: it
// deals with its own errors.
type Observer interface {
	SessionObserved(ctx context.Context, o Observation)
}

// ChangeNotifier is told when a running session's time changes, so whatever is
// attached to it can tell the student.
type ChangeNotifier interface {
	SessionChanged(sessionID uuid.UUID, reason string)
}

// Why a session's time changed.
const ChangeTimeExtended = "time_extended"

// Observe makes svc report to o. It must be called before the service is used.
func Observe(svc Service, o Observer) {
	if s, ok := svc.(*sessionService); ok {
		s.observer = o
	}
}

// NotifyOnChange makes svc tell n when a session's time changes.
func NotifyOnChange(svc Service, n ChangeNotifier) {
	if s, ok := svc.(*sessionService); ok {
		s.changed = n
	}
}

func (s *sessionService) observe(ctx context.Context, kind ObservationKind, sess *Session, details map[string]any) {
	if s.observer == nil {
		return
	}
	s.observer.SessionObserved(context.WithoutCancel(ctx), Observation{
		Kind: kind, SessionID: sess.ID, ExamID: sess.ExamID, Details: details,
	})
}
