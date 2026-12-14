package session

import (
	"time"

	"github.com/google/uuid"

	"github.com/Satyajeet-Das/ai-scribe/internal/model"
)

type Status string

const (
	StatusPending    Status = "PENDING"
	StatusNotStarted Status = "NOT_STARTED"
	StatusInProgress Status = "IN_PROGRESS"
	StatusSubmitted  Status = "SUBMITTED"
	StatusExpired    Status = "EXPIRED"
)

type Session struct {
	model.Base
	AssignmentID      uuid.UUID  `json:"assignmentId" db:"assignment_id"`
	ExamID            uuid.UUID  `json:"examId" db:"exam_id"`
	StudentID         uuid.UUID  `json:"studentId" db:"student_id"`
	Status            Status     `json:"status" db:"status"`
	CurrentQuestionID uuid.UUID  `json:"currentQuestionId,omitempty" db:"current_question_id"`
	StartedAt         time.Time  `json:"startedAt" db:"started_at"`
	SubmittedAt       *time.Time `json:"submittedAt,omitempty" db:"submitted_at"`

	// The clock fields; see clock.go.
	LastSeenAt        *time.Time `json:"lastSeenAt,omitempty" db:"last_seen_at"`
	DisconnectedSince *time.Time `json:"disconnectedSince,omitempty" db:"disconnected_since"`
	OfflineSeconds    int        `json:"offlineSeconds,omitempty" db:"offline_seconds"`
	DisconnectCount   int        `json:"disconnectCount,omitempty" db:"disconnect_count"`
	ExtraSeconds      int        `json:"extraSeconds,omitempty" db:"extra_seconds"`
	ClientID          string     `json:"-" db:"client_id"`
	LastIP            string     `json:"-" db:"last_ip"`
	EndReason         string     `json:"endReason,omitempty" db:"end_reason"`

	// Clock is the session's time as the service last worked it out. Nil for a
	// session that did not come from the service, or is not in progress.
	Clock *Clock `json:"-" db:"-"`

	// Runtime tracking field for Redis / ephemeral state
	LastActivityAt time.Time `json:"lastActivityAt,omitempty" db:"-"`
}
