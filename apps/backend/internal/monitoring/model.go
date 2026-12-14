// Package monitoring lets staff watch exams as they are sat: who is connected,
// how far they are, what went wrong technically, and extra time where it did.
//
// Nothing here returns answers, transcripts or question text. The queries never
// select them.
package monitoring

import (
	"errors"
	"time"

	"github.com/google/uuid"

	platformauth "github.com/Satyajeet-Das/ai-scribe/internal/platform/auth"
	"github.com/Satyajeet-Das/ai-scribe/internal/session"
)

var (
	// ErrNotFound covers both what does not exist and what the caller may not
	// see, so neither can be told from the other.
	ErrNotFound      = errors.New("not found")
	ErrForbiddenRole = errors.New("this role cannot do that")
	ErrNotProctor    = errors.New("no active proctor account has that email address")
	ErrInvalidInput  = errors.New("invalid request")
)

// Caller is who is asking.
type Caller struct {
	ID   uuid.UUID
	Role platformauth.Role
}

// Meta is request context kept with audit events.
type Meta struct {
	RequestID string
	IP        string
}

// Scope limits queries to the exams a caller may watch.
type Scope struct {
	All bool
	// OwnerID matches exams the caller created; ProctorID exams they are
	// assigned to. An unused one is uuid.Nil.
	OwnerID   uuid.UUID
	ProctorID uuid.UUID
}

// Alert kinds.
const (
	AlertRepeatedDisconnects = "REPEATED_DISCONNECTS"
	AlertLongOffline         = "LONG_OFFLINE"
	AlertAllowanceLow        = "ALLOWANCE_NEARLY_SPENT"
	AlertSecondClient        = "SECOND_CLIENT"
	AlertIPChanged           = "IP_CHANGED"
	AlertSpeechFailures      = "SPEECH_FAILURES"
	AlertExpiredOffline      = "EXPIRED_OFFLINE"
)

// Alert statuses.
const (
	AlertOpen         = "OPEN"
	AlertAcknowledged = "ACKNOWLEDGED"
)

// Connection states.
const (
	ConnectionConnected    = "connected"
	ConnectionDisconnected = "disconnected"
	// ConnectionUnknown is a session that has never sent a heartbeat.
	ConnectionUnknown = "not_reporting"
	ConnectionEnded   = "ended"
)

// Proctor is someone assigned to watch an exam.
type Proctor struct {
	ID         uuid.UUID `json:"id"`
	Email      string    `json:"email"`
	FirstName  string    `json:"firstName"`
	LastName   string    `json:"lastName"`
	AssignedAt time.Time `json:"assignedAt"`
}

// ExamOverview is one watchable exam and what is happening in it now.
type ExamOverview struct {
	ExamID       uuid.UUID `json:"examId"`
	Title        string    `json:"title"`
	Subject      string    `json:"subject"`
	Status       string    `json:"status"`
	DurationMins int       `json:"durationMins"`
	InProgress   int       `json:"inProgress"`
	Connected    int       `json:"connected"`
	Disconnected int       `json:"disconnected"`
	Ended        int       `json:"ended"`
	OpenAlerts   int       `json:"openAlerts"`
}

// SessionRow is a session as read from storage.
type SessionRow struct {
	Session          session.Session
	FirstName        string
	LastName         string
	RollNo           *string
	DurationMins     int
	AllowanceSeconds int
	TotalQuestions   int
	CurrentQuestion  int
	AnsweredCount    int
	OpenAlerts       int
}

// SessionView is a student's session as staff see it: connection and progress,
// never content.
type SessionView struct {
	SessionID        uuid.UUID      `json:"sessionId"`
	ExamID           uuid.UUID      `json:"examId"`
	StudentID        uuid.UUID      `json:"studentId"`
	StudentName      string         `json:"studentName"`
	RollNo           *string        `json:"rollNo,omitempty"`
	Status           session.Status `json:"status"`
	EndReason        string         `json:"endReason,omitempty"`
	Connection       string         `json:"connection"`
	Paused           bool           `json:"paused"`
	LastSeenAt       *time.Time     `json:"lastSeenAt,omitempty"`
	StartedAt        time.Time      `json:"startedAt"`
	SubmittedAt      *time.Time     `json:"submittedAt,omitempty"`
	RemainingSeconds *int64         `json:"remainingSeconds,omitempty"`
	OfflineSeconds   int            `json:"offlineSeconds"`
	AllowanceSeconds int            `json:"allowanceSeconds"`
	DisconnectCount  int            `json:"disconnectCount"`
	ExtraSeconds     int            `json:"extraSeconds"`
	CurrentQuestion  int            `json:"currentQuestion"`
	TotalQuestions   int            `json:"totalQuestions"`
	AnsweredCount    int            `json:"answeredCount"`
	OpenAlerts       int            `json:"openAlerts"`
}

// Event is one entry of a session's timeline.
type Event struct {
	ID         int64          `json:"id"`
	Type       string         `json:"type"`
	Severity   string         `json:"severity"`
	OccurredAt time.Time      `json:"occurredAt"`
	Details    map[string]any `json:"details"`
}

// Alert is something a person should look at.
type Alert struct {
	ID             uuid.UUID      `json:"id"`
	SessionID      uuid.UUID      `json:"sessionId"`
	ExamID         uuid.UUID      `json:"examId"`
	ExamTitle      string         `json:"examTitle"`
	StudentName    string         `json:"studentName"`
	Kind           string         `json:"kind"`
	Status         string         `json:"status"`
	FirstAt        time.Time      `json:"firstAt"`
	LastAt         time.Time      `json:"lastAt"`
	Occurrences    int            `json:"occurrences"`
	Details        map[string]any `json:"details"`
	AcknowledgedBy *uuid.UUID     `json:"acknowledgedBy,omitempty"`
	AcknowledgedAt *time.Time     `json:"acknowledgedAt,omitempty"`
	Note           *string        `json:"note,omitempty"`
}

// Extension is time that was added to a session.
type Extension struct {
	Seconds     int       `json:"seconds"`
	Reason      string    `json:"reason"`
	GrantedBy   uuid.UUID `json:"grantedBy"`
	GrantedName string    `json:"grantedByName"`
	CreatedAt   time.Time `json:"createdAt"`
}

// SessionDetail is one session with its history.
type SessionDetail struct {
	Session    SessionView `json:"session"`
	Events     []Event     `json:"events"`
	Alerts     []Alert     `json:"alerts"`
	Extensions []Extension `json:"extensions"`
}

// Summary is the state of the whole service, for operators.
type Summary struct {
	InProgress   int `json:"inProgress"`
	Connected    int `json:"connected"`
	Disconnected int `json:"disconnected"`
	OpenAlerts   int `json:"openAlerts"`
	// VoiceConnections counts those of this server instance only.
	VoiceConnections int `json:"voiceConnections"`
}

// SessionFilter narrows a session list.
type SessionFilter struct {
	// State is empty, connected, disconnected, in_progress or ended.
	State  string
	Search string
	Limit  int
	Offset int
}

// AlertFilter narrows an alert list. A zero ExamID means every visible exam.
type AlertFilter struct {
	Status    string
	ExamID    uuid.UUID
	SessionID uuid.UUID
	Limit     int
	Offset    int
}

// SessionPage is one page of sessions.
type SessionPage struct {
	Sessions []SessionView `json:"sessions"`
	Total    int           `json:"total"`
	Limit    int           `json:"limit"`
	Offset   int           `json:"offset"`
}

// AlertPage is one page of alerts.
type AlertPage struct {
	Alerts []Alert `json:"alerts"`
	Total  int     `json:"total"`
	Limit  int     `json:"limit"`
	Offset int     `json:"offset"`
}
