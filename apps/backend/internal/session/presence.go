package session

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Satyajeet-Das/ai-scribe/internal/audit"
	"github.com/Satyajeet-Das/ai-scribe/internal/exam"
)

// HeartbeatInput is what the exam room sends to say it is connected.
type HeartbeatInput struct {
	// ClientID identifies the browser tab. It must survive a reload of that tab,
	// so that a reload is not taken for a second client.
	ClientID string
	IP       string
	// Signals are browser events since the last heartbeat. They are recorded for
	// staff and change nothing about the exam.
	Signals []string
}

// signalKinds are the browser signals that are accepted.
var signalKinds = map[string]ObservationKind{
	"tab_hidden":  ObservedTabHidden,
	"tab_visible": ObservedTabVisible,
	"online":      ObservedBrowserOnline,
	"offline":     ObservedBrowserOff,
}

// maxSignals bounds how many signals one heartbeat may record.
const maxSignals = 10

// touch records that the student was just heard from, updates sess to match and
// reports what that shows: a reconnection, a second client, a new address.
func (s *sessionService) touch(ctx context.Context, sess *Session, ex *exam.Exam, p TouchParams) error {
	p.SessionID, p.StudentID = sess.ID, sess.StudentID
	p.Now, p.DisconnectAfter = s.now(), s.opts.DisconnectAfter

	res, err := s.repo.Touch(ctx, p)
	if err != nil {
		return err
	}
	if res == nil {
		return nil
	}
	current := sess.CurrentQuestionID
	*sess = res.Session
	if current != uuid.Nil {
		sess.CurrentQuestionID = current
	}
	s.stamp(sess, ex)

	state := func(extra map[string]any) map[string]any {
		extra["disconnectCount"] = sess.DisconnectCount
		extra["offlineSeconds"] = sess.OfflineSeconds
		extra["allowanceSeconds"] = ex.DisconnectGraceSeconds
		return extra
	}
	connected := true
	if res.PreviousSeenAt != nil {
		if gap := p.Now.Sub(*res.PreviousSeenAt); gap > p.DisconnectAfter {
			connected = false
			if !res.WasDisconnected {
				s.observe(ctx, ObservedDisconnected, sess, state(map[string]any{}))
			}
			s.observe(ctx, ObservedReconnected, sess, state(map[string]any{"gapSeconds": int(gap.Seconds())}))
		}
	}
	// A different tab while the first was still connected. After a gap, a new
	// one is just the student coming back.
	if connected && p.ClientID != "" && res.PreviousClientID != "" && p.ClientID != res.PreviousClientID {
		s.observe(ctx, ObservedSecondClient, sess, state(map[string]any{}))
	}
	if res.PreviousIP != "" && sess.LastIP != "" && res.PreviousIP != sess.LastIP {
		s.observe(ctx, ObservedIPChanged, sess, state(map[string]any{"from": res.PreviousIP, "to": sess.LastIP}))
	}
	return nil
}

// Heartbeat takes no lock: the database update is atomic, and expiry is checked
// afterwards under the lock.
func (s *sessionService) Heartbeat(ctx context.Context, id, callerID uuid.UUID, in HeartbeatInput) (*Session, int, error) {
	sess, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	if sess == nil {
		return nil, 0, ErrSessionNotFound
	}
	if callerID == uuid.Nil || sess.StudentID != callerID {
		return nil, 0, ErrUnauthorizedStudent
	}
	switch sess.Status {
	case StatusInProgress:
	case StatusSubmitted:
		return nil, 0, ErrSessionAlreadySubmitted
	case StatusExpired:
		return nil, 0, ErrSessionExpired
	default:
		return nil, 0, ErrSessionNotInProgress
	}
	ex, err := s.examReader.GetExam(ctx, sess.ExamID)
	if err != nil {
		return nil, 0, err
	}

	if err := s.touch(ctx, sess, ex, TouchParams{Start: true, ClientID: in.ClientID, IP: in.IP}); err != nil {
		return nil, 0, err
	}
	for i, signal := range in.Signals {
		if i == maxSignals {
			break
		}
		if kind, ok := signalKinds[signal]; ok {
			s.observe(ctx, kind, sess, nil)
		}
	}

	if s.stamp(sess, ex).Over != "" {
		expired, err := s.ExpireIfOver(ctx, id)
		if err != nil {
			return nil, 0, err
		}
		if expired {
			return nil, 0, ErrSessionExpired
		}
	}
	return sess, ex.DurationMins, nil
}

func (s *sessionService) ExtendTime(ctx context.Context, e Extension, meta audit.Event) (*Session, int, bool, error) {
	unlock, err := s.cache.AcquireLock(ctx, e.SessionID, 10*time.Second)
	if err != nil {
		return nil, 0, false, err
	}
	defer func() {
		_ = unlock(context.Background())
	}()

	sess, err := s.repo.GetByID(ctx, e.SessionID)
	if err != nil {
		return nil, 0, false, err
	}
	if sess == nil {
		return nil, 0, false, ErrSessionNotFound
	}
	ex, err := s.examReader.GetExam(ctx, sess.ExamID)
	if err != nil {
		return nil, 0, false, err
	}
	if ex.DurationMins <= 0 {
		return nil, 0, false, ErrUntimedExam
	}
	// Extra time never brings back a session whose time has already run out.
	if sess.Status == StatusInProgress {
		if clock := s.stamp(sess, ex); clock.Over != "" {
			if err := s.expire(ctx, sess, clock.Over); err != nil {
				return nil, 0, false, err
			}
		}
	}

	added, err := s.repo.Extend(ctx, e, int(s.opts.MaxTotalExtension.Seconds()), meta)
	if err != nil {
		return nil, 0, false, err
	}
	if sess, err = s.repo.GetByID(ctx, e.SessionID); err != nil {
		return nil, 0, false, err
	}
	if sess.Status == StatusInProgress {
		s.stamp(sess, ex)
	}
	if added {
		s.observe(ctx, ObservedTimeExtended, sess, map[string]any{"seconds": e.Seconds})
		if s.changed != nil {
			s.changed.SessionChanged(e.SessionID, ChangeTimeExtended)
		}
	}
	return sess, ex.DurationMins, added, nil
}

// ObservedStillOffline is reported on every sweep while a student stays
// disconnected, so that alerts can be raised before they return.
const ObservedStillOffline ObservationKind = "STILL_OFFLINE"

func (s *sessionService) Sweep(ctx context.Context) error {
	now := s.now()
	if err := s.repo.Beat(ctx, now); err != nil {
		s.logger.Warn().Err(err).Msg("could not record that the server is running")
	}
	running, err := s.repo.ListRunning(ctx)
	if err != nil {
		return err
	}
	for i := range running {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rs := &running[i]
		allowance := time.Duration(rs.AllowanceSeconds) * time.Second
		clock := ClockAt(&rs.Session, rs.DurationMins, ClockPolicy{Allowance: allowance, DisconnectAfter: s.opts.DisconnectAfter}, now)
		rs.Clock = &clock
		if clock.Over != "" {
			if _, err := s.ExpireIfOver(ctx, rs.ID); err != nil {
				s.logger.Warn().Err(err).Str("session_id", rs.ID.String()).Msg("could not expire session")
			}
			continue
		}
		if rs.LastSeenAt == nil || now.Sub(*rs.LastSeenAt) <= s.opts.DisconnectAfter {
			continue
		}
		details := map[string]any{
			"offlineSeconds":   rs.OfflineSeconds + int(now.Sub(*rs.LastSeenAt).Seconds()),
			"gapSeconds":       int(now.Sub(*rs.LastSeenAt).Seconds()),
			"disconnectCount":  rs.DisconnectCount,
			"allowanceSeconds": rs.AllowanceSeconds,
		}
		if rs.DisconnectedSince == nil {
			marked, err := s.repo.MarkDisconnected(ctx, rs.ID, now.Add(-s.opts.DisconnectAfter))
			if err != nil {
				s.logger.Warn().Err(err).Str("session_id", rs.ID.String()).Msg("could not mark session disconnected")
				continue
			}
			if !marked {
				continue
			}
			details["disconnectCount"] = rs.DisconnectCount + 1
			s.observe(ctx, ObservedDisconnected, &rs.Session, details)
		}
		s.observe(ctx, ObservedStillOffline, &rs.Session, details)
	}
	return nil
}

func (s *sessionService) RecoverFromOutage(ctx context.Context) error {
	now := s.now()
	credited, outage, err := s.repo.CreditOutage(ctx, now, s.opts.DisconnectAfter)
	if err != nil {
		return err
	}
	for i := range credited {
		s.observe(ctx, ObservedOutageCredit, &credited[i], map[string]any{"seconds": int(outage.Seconds())})
	}
	if len(credited) > 0 {
		s.logger.Warn().Str("event", "session.outage_credited").Dur("outage", outage).Int("sessions", len(credited)).
			Msg("added the time the service was down to running sessions")
	}
	return s.repo.Beat(ctx, now)
}

// RunSweeper sweeps every interval until ctx is cancelled.
func RunSweeper(ctx context.Context, svc Service, interval time.Duration, onError func(error)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := svc.Sweep(ctx); err != nil && ctx.Err() == nil {
			onError(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
