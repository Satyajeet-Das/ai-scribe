package session

import "time"

// This file is the only place a session's remaining time is worked out.

// Why a session expired.
const (
	ReasonTimeUp           = "TIME_UP"
	ReasonOfflineAllowance = "OFFLINE_ALLOWANCE"
	// ReasonCutOff is the hard limit that no amount of disconnection can move.
	ReasonCutOff = "CUT_OFF"
)

// DefaultDisconnectAfter is how long without a heartbeat before a student counts
// as disconnected.
const DefaultDisconnectAfter = 30 * time.Second

// ClockPolicy is what decides how a session's time runs.
type ClockPolicy struct {
	// Allowance is the total disconnected time that pauses the clock. Zero
	// means the exam runs on wall-clock time.
	Allowance time.Duration
	// DisconnectAfter is the silence that counts as a disconnection. Zero means
	// DefaultDisconnectAfter.
	DisconnectAfter time.Duration
}

// Clock is a session's time at one moment.
type Clock struct {
	// Timed is false for an exam with no duration; nothing below then applies.
	Timed     bool
	Deadline  time.Time
	Remaining time.Duration
	// Paused is true while the student is disconnected and time is not running.
	Paused bool
	// Offline is all disconnected time so far, including a gap still open.
	Offline time.Duration
	// AllowanceLeft is how much more disconnection the exam forgives.
	AllowanceLeft time.Duration
	// Over says why time is up, or is empty while it is not.
	Over string
}

// ClockAt works out the session's time.
//
// Disconnected time is forgiven only when the exam allows it and the exam room
// has sent at least one heartbeat. A client that never sends one gets ordinary
// wall-clock time, so withholding heartbeats gains nothing.
func ClockAt(s *Session, durationMins int, p ClockPolicy, now time.Time) Clock {
	if durationMins <= 0 {
		return Clock{}
	}
	if p.DisconnectAfter <= 0 {
		p.DisconnectAfter = DefaultDisconnectAfter
	}
	c := Clock{Timed: true, Offline: time.Duration(s.OfflineSeconds) * time.Second}

	pausing := p.Allowance > 0 && s.LastSeenAt != nil
	if pausing {
		if gap := now.Sub(*s.LastSeenAt); gap > p.DisconnectAfter {
			c.Paused = true
			c.Offline += gap
		}
	}

	duration := time.Duration(durationMins) * time.Minute
	extra := time.Duration(s.ExtraSeconds) * time.Second
	forgiven := min(c.Offline, p.Allowance)
	cutOff := s.StartedAt.Add(2*duration + extra)

	c.Deadline = s.StartedAt.Add(duration + extra + forgiven)
	reason := ReasonTimeUp
	if c.Deadline.After(cutOff) {
		c.Deadline, reason = cutOff, ReasonCutOff
	}
	c.Remaining = max(c.Deadline.Sub(now), 0)
	c.AllowanceLeft = max(p.Allowance-c.Offline, 0)

	switch {
	case pausing && c.Offline > p.Allowance:
		c.Over = ReasonOfflineAllowance
		c.Remaining = 0
	case now.After(c.Deadline):
		c.Over = reason
	}
	if c.Over != "" {
		c.Paused = false
	}
	return c
}

// DeadlineOf is when a session's time runs out, or zero for an untimed exam. It
// moves later while the student is disconnected or when time is added, so long
// lived holders of it must read it again.
func DeadlineOf(s *Session, durationMins int) time.Time {
	if durationMins <= 0 {
		return time.Time{}
	}
	if s.Clock != nil {
		return s.Clock.Deadline
	}
	return ClockAt(s, durationMins, ClockPolicy{}, time.Now()).Deadline
}
