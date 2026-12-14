package monitoring

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/rs/zerolog"

	"github.com/Satyajeet-Das/ai-scribe/internal/audit"
	"github.com/Satyajeet-Das/ai-scribe/internal/exam"
	platformauth "github.com/Satyajeet-Das/ai-scribe/internal/platform/auth"
	"github.com/Satyajeet-Das/ai-scribe/internal/session"
	"github.com/Satyajeet-Das/ai-scribe/internal/user"
)

// Exams is the exam module's reads, including its ownership check.
type Exams interface {
	GetExam(ctx context.Context, id uuid.UUID) (*exam.Exam, error)
	GetExamForCaller(ctx context.Context, id uuid.UUID, caller exam.Caller) (*exam.Exam, error)
}

// Users finds the account a proctor is assigned by.
type Users interface {
	GetByEmail(ctx context.Context, email string) (*user.User, error)
}

// Sessions is where time is added: the session module owns the clock.
type Sessions interface {
	ExtendTime(ctx context.Context, e session.Extension, meta audit.Event) (*session.Session, int, bool, error)
}

// Options are monitoring's settings.
type Options struct {
	Thresholds      Thresholds
	DisconnectAfter time.Duration
	// MaxExtension bounds one grant of extra time.
	MaxExtension time.Duration
	// VoiceConnections counts live voice connections, for the summary.
	VoiceConnections func() int
}

func (o Options) withDefaults() Options {
	if o.Thresholds == (Thresholds{}) {
		o.Thresholds = DefaultThresholds()
	}
	if o.DisconnectAfter <= 0 {
		o.DisconnectAfter = session.DefaultDisconnectAfter
	}
	if o.MaxExtension <= 0 {
		o.MaxExtension = time.Hour
	}
	return o
}

// Service is staff monitoring of exams in progress.
type Service struct {
	repo     Repository
	exams    Exams
	users    Users
	sessions Sessions
	opts     Options
	logger   *zerolog.Logger
	now      func() time.Time
}

// NewService builds the monitoring service.
func NewService(repo Repository, exams Exams, users Users, sessions Sessions, opts Options, logger *zerolog.Logger) *Service {
	return &Service{
		repo: repo, exams: exams, users: users, sessions: sessions,
		opts: opts.withDefaults(), logger: logger,
		now: func() time.Time { return time.Now().UTC() },
	}
}

// writeTimeout bounds recording an observation, so a slow database cannot hold
// up the exam request that caused it.
const writeTimeout = 2 * time.Second

// SessionObserved implements session.Observer: it adds the event to the
// session's timeline and raises what alerts it calls for. A failure is logged
// and never reaches the exam.
func (s *Service) SessionObserved(ctx context.Context, o session.Observation) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()

	fail := func(err error) {
		s.logger.Warn().Err(err).Str("event", "monitoring.record_failed").
			Str("session_id", o.SessionID.String()).Str("type", string(o.Kind)).Msg("could not record session event")
	}

	// Still being offline is not a new event, only a condition to alert on.
	if o.Kind != session.ObservedStillOffline {
		if err := s.repo.AddEvent(ctx, o, severity(o.Kind)); err != nil {
			fail(err)
			return
		}
	}

	now := s.now()
	failures := 0
	if o.Kind == session.ObservedSpeechFailed {
		var err error
		if failures, err = s.repo.CountEvents(ctx, o.SessionID, o.Kind, now.Add(-s.opts.Thresholds.SpeechWindow)); err != nil {
			fail(err)
			return
		}
	}
	for _, raise := range Evaluate(o, failures, s.opts.Thresholds, now) {
		if err := s.repo.RaiseAlert(ctx, o, raise); err != nil {
			fail(err)
		}
	}
}

// ---------------------------------------------------------------------------
// Access
// ---------------------------------------------------------------------------

func (s *Service) scope(c Caller) (Scope, error) {
	if c.ID == uuid.Nil {
		return Scope{}, ErrForbiddenRole
	}
	switch c.Role {
	case platformauth.RoleAdmin:
		return Scope{All: true}, nil
	case platformauth.RoleTeacher:
		return Scope{OwnerID: c.ID}, nil
	case platformauth.RoleProctor:
		return Scope{ProctorID: c.ID}, nil
	}
	return Scope{}, ErrForbiddenRole
}

// watchable returns the exam if the caller may watch it: an administrator any,
// a teacher their own, a proctor one they are assigned to.
func (s *Service) watchable(ctx context.Context, examID uuid.UUID, c Caller) (*exam.Exam, error) {
	if _, err := s.scope(c); err != nil {
		return nil, err
	}
	if c.Role != platformauth.RoleProctor {
		return s.owned(ctx, examID, c)
	}
	ok, err := s.repo.IsProctor(ctx, examID, c.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		s.denied(examID, c)
		return nil, ErrNotFound
	}
	ex, err := s.exams.GetExam(ctx, examID)
	if errors.Is(err, exam.ErrExamNotFound) {
		return nil, ErrNotFound
	}
	return ex, err
}

// owned returns the exam if the caller may manage it.
func (s *Service) owned(ctx context.Context, examID uuid.UUID, c Caller) (*exam.Exam, error) {
	if c.ID == uuid.Nil || (c.Role != platformauth.RoleAdmin && c.Role != platformauth.RoleTeacher) {
		return nil, ErrForbiddenRole
	}
	ex, err := s.exams.GetExamForCaller(ctx, examID, exam.Caller{ID: c.ID, Role: c.Role})
	if errors.Is(err, exam.ErrExamNotFound) || errors.Is(err, exam.ErrUnauthorizedCreator) {
		s.denied(examID, c)
		return nil, ErrNotFound
	}
	return ex, err
}

func (s *Service) denied(examID uuid.UUID, c Caller) {
	s.logger.Warn().Str("event", "monitoring.access_denied").Str("exam_id", examID.String()).
		Str("user_id", c.ID.String()).Str("role", string(c.Role)).Msg("monitoring access refused")
}

func event(c Caller, m Meta, action, resource string, id uuid.UUID, metadata map[string]any) audit.Event {
	return audit.Event{
		ActorID: c.ID, ActorRole: string(c.Role), Action: action, ResourceType: resource, ResourceID: id,
		RequestID: m.RequestID, IP: m.IP, Metadata: metadata,
	}
}

// ---------------------------------------------------------------------------
// Proctor assignment
// ---------------------------------------------------------------------------

// ListProctors returns who may watch an exam, to its owner or an administrator.
func (s *Service) ListProctors(ctx context.Context, examID uuid.UUID, c Caller) ([]Proctor, error) {
	if _, err := s.owned(ctx, examID, c); err != nil {
		return nil, err
	}
	return s.repo.ListProctors(ctx, examID)
}

// AssignProctor lets the proctor with that email watch the exam.
func (s *Service) AssignProctor(ctx context.Context, examID uuid.UUID, email string, c Caller, m Meta) ([]Proctor, error) {
	if _, err := s.owned(ctx, examID, c); err != nil {
		return nil, err
	}
	u, err := s.users.GetByEmail(ctx, strings.TrimSpace(email))
	if errors.Is(err, user.ErrUserNotFound) {
		return nil, ErrNotProctor
	}
	if err != nil {
		return nil, err
	}
	if !u.IsActive || u.Role != string(platformauth.RoleProctor) {
		return nil, ErrNotProctor
	}
	ev := event(c, m, audit.ActionProctorAssign, audit.ResourceExam, examID, map[string]any{"proctorId": u.ID})
	if err := s.repo.AssignProctor(ctx, examID, u.ID, c.ID, ev); err != nil {
		return nil, err
	}
	return s.repo.ListProctors(ctx, examID)
}

// RemoveProctor withdraws a proctor from an exam.
func (s *Service) RemoveProctor(ctx context.Context, examID, proctorID uuid.UUID, c Caller, m Meta) error {
	if _, err := s.owned(ctx, examID, c); err != nil {
		return err
	}
	ev := event(c, m, audit.ActionProctorRemove, audit.ResourceExam, examID, map[string]any{"proctorId": proctorID})
	return s.repo.RemoveProctor(ctx, examID, proctorID, ev)
}

// ---------------------------------------------------------------------------
// Watching
// ---------------------------------------------------------------------------

func (s *Service) silentSince() time.Time { return s.now().Add(-s.opts.DisconnectAfter) }

// Exams lists the exams the caller may watch.
func (s *Service) Exams(ctx context.Context, c Caller) ([]ExamOverview, error) {
	scope, err := s.scope(c)
	if err != nil {
		return nil, err
	}
	return s.repo.Exams(ctx, scope, s.silentSince())
}

func (s *Service) view(row SessionRow) SessionView {
	sess := row.Session
	v := SessionView{
		SessionID: sess.ID, ExamID: sess.ExamID, StudentID: sess.StudentID,
		StudentName: strings.TrimSpace(row.FirstName + " " + row.LastName), RollNo: row.RollNo,
		Status: sess.Status, EndReason: sess.EndReason, Connection: ConnectionEnded,
		LastSeenAt: sess.LastSeenAt, StartedAt: sess.StartedAt, SubmittedAt: sess.SubmittedAt,
		OfflineSeconds: sess.OfflineSeconds, AllowanceSeconds: row.AllowanceSeconds,
		DisconnectCount: sess.DisconnectCount, ExtraSeconds: sess.ExtraSeconds,
		CurrentQuestion: row.CurrentQuestion, TotalQuestions: row.TotalQuestions,
		AnsweredCount: row.AnsweredCount, OpenAlerts: row.OpenAlerts,
	}
	if sess.Status != session.StatusInProgress {
		return v
	}
	now := s.now()
	switch {
	case sess.LastSeenAt == nil:
		v.Connection = ConnectionUnknown
	case now.Sub(*sess.LastSeenAt) > s.opts.DisconnectAfter:
		v.Connection = ConnectionDisconnected
	default:
		v.Connection = ConnectionConnected
	}
	clock := session.ClockAt(&sess, row.DurationMins, session.ClockPolicy{
		Allowance:       time.Duration(row.AllowanceSeconds) * time.Second,
		DisconnectAfter: s.opts.DisconnectAfter,
	}, now)
	if clock.Timed {
		remaining := int64(clock.Remaining.Seconds())
		v.RemainingSeconds = &remaining
		v.Paused = clock.Paused
		v.OfflineSeconds = int(clock.Offline.Seconds())
	}
	return v
}

func page(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 50
	}
	return min(limit, 200), max(offset, 0)
}

// Sessions lists an exam's sessions.
func (s *Service) Sessions(ctx context.Context, examID uuid.UUID, f SessionFilter, c Caller) (*SessionPage, error) {
	switch f.State {
	case "", "in_progress", "ended", ConnectionConnected, ConnectionDisconnected:
	default:
		return nil, fmt.Errorf("%w: state must be in_progress, connected, disconnected or ended", ErrInvalidInput)
	}
	if _, err := s.watchable(ctx, examID, c); err != nil {
		return nil, err
	}
	f.Limit, f.Offset = page(f.Limit, f.Offset)
	f.Search = strings.TrimSpace(f.Search)
	rows, total, err := s.repo.Sessions(ctx, examID, f, s.silentSince())
	if err != nil {
		return nil, err
	}
	out := &SessionPage{Sessions: make([]SessionView, 0, len(rows)), Total: total, Limit: f.Limit, Offset: f.Offset}
	for _, row := range rows {
		out.Sessions = append(out.Sessions, s.view(row))
	}
	return out, nil
}

// watchedSession returns a session the caller may watch.
func (s *Service) watchedSession(ctx context.Context, sessionID uuid.UUID, c Caller) (*SessionRow, error) {
	if _, err := s.scope(c); err != nil {
		return nil, err
	}
	row, err := s.repo.Session(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if _, err := s.watchable(ctx, row.Session.ExamID, c); err != nil {
		return nil, err
	}
	return row, nil
}

// timelineLimit is how many of a session's most recent events are returned.
const timelineLimit = 500

// Session returns one session with its timeline, alerts and added time.
func (s *Service) Session(ctx context.Context, sessionID uuid.UUID, c Caller) (*SessionDetail, error) {
	row, err := s.watchedSession(ctx, sessionID, c)
	if err != nil {
		return nil, err
	}
	out := &SessionDetail{Session: s.view(*row)}
	if out.Events, err = s.repo.Events(ctx, sessionID, timelineLimit); err != nil {
		return nil, err
	}
	// The caller has been checked against this session's exam already.
	if out.Alerts, _, err = s.repo.Alerts(ctx, Scope{All: true}, AlertFilter{SessionID: sessionID, Limit: 100}); err != nil {
		return nil, err
	}
	if out.Extensions, err = s.repo.Extensions(ctx, sessionID); err != nil {
		return nil, err
	}
	return out, nil
}

// Alerts lists alerts across the exams the caller may watch.
func (s *Service) Alerts(ctx context.Context, f AlertFilter, c Caller) (*AlertPage, error) {
	scope, err := s.scope(c)
	if err != nil {
		return nil, err
	}
	f.Status = strings.ToUpper(strings.TrimSpace(f.Status))
	if f.Status != "" && f.Status != AlertOpen && f.Status != AlertAcknowledged {
		return nil, fmt.Errorf("%w: status must be open or acknowledged", ErrInvalidInput)
	}
	f.Limit, f.Offset = page(f.Limit, f.Offset)
	alerts, total, err := s.repo.Alerts(ctx, scope, f)
	if err != nil {
		return nil, err
	}
	return &AlertPage{Alerts: alerts, Total: total, Limit: f.Limit, Offset: f.Offset}, nil
}

// Acknowledge marks an alert as seen to, with an optional note.
func (s *Service) Acknowledge(ctx context.Context, alertID uuid.UUID, note string, c Caller, m Meta) (*Alert, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 500 {
		return nil, fmt.Errorf("%w: a note is at most 500 characters", ErrInvalidInput)
	}
	if _, err := s.scope(c); err != nil {
		return nil, err
	}
	alert, err := s.repo.Alert(ctx, alertID)
	if err != nil {
		return nil, err
	}
	if _, err := s.watchable(ctx, alert.ExamID, c); err != nil {
		return nil, err
	}
	ev := event(c, m, audit.ActionAlertAck, audit.ResourceAlert, alertID, nil)
	ev.SessionID = alert.SessionID
	if err := s.repo.Acknowledge(ctx, alertID, c.ID, note, ev); err != nil {
		return nil, err
	}
	return s.repo.Alert(ctx, alertID)
}

// ExtraTime is a grant of more time.
type ExtraTime struct {
	Minutes   int
	Reason    string
	RequestID uuid.UUID
}

// GrantExtraTime adds time to a running session. Repeating a request ID adds
// nothing more. The grant is audited in the same transaction, so it is not made
// if it cannot be recorded.
func (s *Service) GrantExtraTime(ctx context.Context, sessionID uuid.UUID, in ExtraTime, c Caller, m Meta) (*SessionView, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	maxMinutes := int(s.opts.MaxExtension.Minutes())
	switch {
	case in.Minutes < 1 || in.Minutes > maxMinutes:
		return nil, fmt.Errorf("%w: minutes must be between 1 and %d", ErrInvalidInput, maxMinutes)
	case utf8.RuneCountInString(in.Reason) < 3 || utf8.RuneCountInString(in.Reason) > 500:
		return nil, fmt.Errorf("%w: a reason of 3 to 500 characters is required", ErrInvalidInput)
	case in.RequestID == uuid.Nil:
		return nil, fmt.Errorf("%w: requestId is required", ErrInvalidInput)
	}
	row, err := s.watchedSession(ctx, sessionID, c)
	if err != nil {
		return nil, err
	}

	grant := session.Extension{
		SessionID: sessionID, Seconds: in.Minutes * 60, Reason: in.Reason,
		GrantedBy: c.ID, Role: string(c.Role), RequestID: in.RequestID,
	}
	ev := event(c, m, audit.ActionTimeExtended, audit.ResourceSession, sessionID,
		map[string]any{"seconds": grant.Seconds, "examId": row.Session.ExamID})
	ev.SessionID = sessionID
	_, _, added, err := s.sessions.ExtendTime(ctx, grant, ev)
	if err != nil {
		return nil, err
	}
	if added {
		s.logger.Info().Str("event", "monitoring.time_extended").Str("session_id", sessionID.String()).
			Str("user_id", c.ID.String()).Int("seconds", grant.Seconds).Msg("extra time granted")
	}

	row, err = s.repo.Session(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	v := s.view(*row)
	return &v, nil
}

// Summary is the state of the whole service, for administrators.
func (s *Service) Summary(ctx context.Context, c Caller) (*Summary, error) {
	if c.Role != platformauth.RoleAdmin {
		return nil, ErrForbiddenRole
	}
	out, err := s.repo.Counts(ctx, s.silentSince())
	if err != nil {
		return nil, err
	}
	if s.opts.VoiceConnections != nil {
		out.VoiceConnections = s.opts.VoiceConnections()
	}
	return &out, nil
}
