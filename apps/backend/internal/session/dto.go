package session

import (
	"errors"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/Satyajeet-Das/ai-scribe/internal/question"
)

var validate = validator.New()

type StartSessionRequest struct {
	AssignmentID *uuid.UUID `json:"assignmentId,omitempty"`
	ExamID       *uuid.UUID `json:"examId,omitempty"`
}

func (r *StartSessionRequest) Validate() error {
	if err := validate.Struct(r); err != nil {
		return err
	}
	hasAssignment := r.AssignmentID != nil && *r.AssignmentID != uuid.Nil
	hasExam := r.ExamID != nil && *r.ExamID != uuid.Nil
	if !hasAssignment && !hasExam {
		return errors.New("either assignmentId or examId is required")
	}
	return nil
}

type SessionResponse struct {
	ID               uuid.UUID  `json:"id"`
	AssignmentID     uuid.UUID  `json:"assignmentId"`
	ExamID           uuid.UUID  `json:"examId"`
	StudentID        uuid.UUID  `json:"studentId"`
	Status           Status     `json:"status"`
	CurrentQuestionID *uuid.UUID `json:"currentQuestionId,omitempty"`
	StartedAt        time.Time  `json:"startedAt"`
	SubmittedAt      *time.Time `json:"submittedAt,omitempty"`
	DurationMins     int        `json:"durationMins,omitempty"`
	RemainingSeconds *int64     `json:"remainingSeconds,omitempty"`
	// Paused is true while the student counts as disconnected.
	Paused                    bool   `json:"paused,omitempty"`
	ExtraSeconds              int    `json:"extraSeconds,omitempty"`
	AllowanceRemainingSeconds *int64 `json:"allowanceRemainingSeconds,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

func ToSessionResponse(s *Session, durationMins int) SessionResponse {
	var remainingSecs, allowanceSecs *int64
	paused := false
	if s.Status == StatusInProgress && durationMins > 0 {
		clock := s.Clock
		if clock == nil {
			wall := ClockAt(s, durationMins, ClockPolicy{}, time.Now())
			clock = &wall
		}
		rem := int64(clock.Remaining.Seconds())
		remainingSecs = &rem
		paused = clock.Paused
		if left := int64(clock.AllowanceLeft.Seconds()); left > 0 || clock.Offline > 0 {
			allowanceSecs = &left
		}
	}

	var currentQID *uuid.UUID
	if s.CurrentQuestionID != uuid.Nil {
		currentQID = &s.CurrentQuestionID
	}

	return SessionResponse{
		ID:                s.ID,
		AssignmentID:      s.AssignmentID,
		ExamID:            s.ExamID,
		StudentID:         s.StudentID,
		Status:            s.Status,
		CurrentQuestionID: currentQID,
		StartedAt:         s.StartedAt,
		SubmittedAt:       s.SubmittedAt,
		DurationMins:      durationMins,
		RemainingSeconds:  remainingSecs,
		Paused:                    paused,
		ExtraSeconds:              s.ExtraSeconds,
		AllowanceRemainingSeconds: allowanceSecs,
		CreatedAt:         s.CreatedAt,
		UpdatedAt:         s.UpdatedAt,
	}
}

// HeartbeatRequest is the exam room saying it is connected.
type HeartbeatRequest struct {
	ClientID string   `json:"clientId" validate:"max=64"`
	Signals  []string `json:"signals,omitempty" validate:"max=20"`
}

func (r *HeartbeatRequest) Validate() error {
	return validate.Struct(r)
}

// HeartbeatResponse is the student's time, as the server has it.
type HeartbeatResponse struct {
	SessionResponse
	DisconnectCount int `json:"disconnectCount"`
	OfflineSeconds  int `json:"offlineSeconds"`
	// IntervalSeconds is how often the next heartbeats are expected.
	IntervalSeconds int `json:"intervalSeconds"`
}

type SubmitSessionResponse struct {
	ID          uuid.UUID `json:"id"`
	Status      Status    `json:"status"`
	SubmittedAt time.Time `json:"submittedAt"`
	Message     string    `json:"message"`
}

type PaginatedSessionsResponse struct {
	Sessions []SessionResponse `json:"sessions"`
	Total    int               `json:"total"`
	Limit    int               `json:"limit"`
	Offset   int               `json:"offset"`
}

type StudentOptionResponse struct {
	ID           uuid.UUID `json:"id"`
	OptionKey    string    `json:"optionKey"`
	OptionText   string    `json:"optionText"`
	DisplayOrder int       `json:"displayOrder"`
}

type StudentQuestionResponse struct {
	ID             uuid.UUID               `json:"id"`
	ExamID         uuid.UUID               `json:"examId"`
	QuestionNumber int                     `json:"questionNumber"`
	Text           string                  `json:"text"`
	Type           question.Type           `json:"type"`
	Points         int                     `json:"points"`
	Options        []StudentOptionResponse `json:"options,omitempty"`
	IsFirst        bool                    `json:"isFirst"`
	IsLast         bool                    `json:"isLast"`
	TotalQuestions int                     `json:"totalQuestions"`
	CurrentIndex   int                     `json:"currentIndex"`
}
