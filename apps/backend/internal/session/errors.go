package session

import "errors"

var (
	ErrSessionNotFound           = errors.New("session not found")
	ErrSessionExpired            = errors.New("session time has expired")
	ErrSessionAlreadySubmitted   = errors.New("session has already been submitted")
	ErrSessionNotInProgress      = errors.New("session is not currently in progress")
	ErrInvalidAssignment         = errors.New("invalid assignment: assignment not found")
	ErrAssignmentRevoked         = errors.New("cannot start session: assignment has been revoked")
	ErrExamArchived              = errors.New("cannot start session: exam is archived")
	ErrExamNotPublished          = errors.New("cannot start session: exam is not published")
	ErrActiveSessionAlreadyExists = errors.New("an active session is already in progress for this assignment")
	ErrUnauthorizedStudent       = errors.New("unauthorized: student does not own this session or assignment")
	ErrNoNextQuestion            = errors.New("already at the last question")
	ErrNoPreviousQuestion        = errors.New("already at the first question")
	ErrNoQuestionsInExam         = errors.New("exam has no questions")
	ErrExtensionLimit            = errors.New("this session has reached the most extra time that can be added")
	ErrExtensionRequestReused    = errors.New("this request ID was already used for a different grant")
	ErrUntimedExam               = errors.New("this exam has no time limit to extend")
)
