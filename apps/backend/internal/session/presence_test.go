package session

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Satyajeet-Das/ai-scribe/internal/audit"
)

// The in-memory repository keeps the semantics of the PostgreSQL one; the
// integration tests check the real queries.

func (m *mockSessionRepo) Touch(_ context.Context, p TouchParams) (*TouchResult, error) {
	s, ok := m.sessions[p.SessionID]
	if !ok || s.StudentID != p.StudentID || s.Status != StatusInProgress || (!p.Start && s.LastSeenAt == nil) {
		return nil, nil
	}
	res := &TouchResult{
		PreviousSeenAt: s.LastSeenAt, PreviousClientID: s.ClientID, PreviousIP: s.LastIP,
		WasDisconnected: s.DisconnectedSince != nil,
	}
	if s.LastSeenAt != nil && p.Now.Sub(*s.LastSeenAt) > p.DisconnectAfter {
		s.OfflineSeconds += int(p.Now.Sub(*s.LastSeenAt).Seconds())
		if s.DisconnectedSince == nil {
			s.DisconnectCount++
		}
	}
	now := p.Now
	s.LastSeenAt, s.DisconnectedSince = &now, nil
	if p.ClientID != "" {
		s.ClientID = p.ClientID
	}
	if p.IP != "" {
		s.LastIP = p.IP
	}
	res.Session = *s
	return res, nil
}

func (m *mockSessionRepo) ListRunning(context.Context) ([]RunningSession, error) {
	var out []RunningSession
	for _, s := range m.sessions {
		if s.Status == StatusInProgress {
			out = append(out, RunningSession{Session: *s, DurationMins: 60, AllowanceSeconds: 900})
		}
	}
	return out, nil
}

func (m *mockSessionRepo) MarkDisconnected(_ context.Context, id uuid.UUID, silentSince time.Time) (bool, error) {
	s := m.sessions[id]
	if s == nil || s.DisconnectedSince != nil || s.LastSeenAt == nil || !s.LastSeenAt.Before(silentSince) {
		return false, nil
	}
	s.DisconnectedSince = s.LastSeenAt
	s.DisconnectCount++
	return true, nil
}

func (m *mockSessionRepo) Extend(_ context.Context, e Extension, maxTotal int, _ audit.Event) (bool, error) {
	s := m.sessions[e.SessionID]
	if prior, ok := m.grants[e.RequestID]; ok {
		if prior != e {
			return false, ErrExtensionRequestReused
		}
		return false, nil
	}
	if s.Status != StatusInProgress {
		return false, ErrSessionNotInProgress
	}
	if s.ExtraSeconds+e.Seconds > maxTotal {
		return false, ErrExtensionLimit
	}
	if m.grants == nil {
		m.grants = map[uuid.UUID]Extension{}
	}
	m.grants[e.RequestID] = e
	s.ExtraSeconds += e.Seconds
	return true, nil
}

func (m *mockSessionRepo) Beat(context.Context, time.Time) error { return nil }

func (m *mockSessionRepo) CreditOutage(context.Context, time.Time, time.Duration) ([]Session, time.Duration, error) {
	return nil, 0, nil
}

type recordingObserver struct{ kinds []ObservationKind }

func (r *recordingObserver) SessionObserved(_ context.Context, o Observation) {
	r.kinds = append(r.kinds, o.Kind)
}

func (r *recordingObserver) count(k ObservationKind) int {
	n := 0
	for _, got := range r.kinds {
		if got == k {
			n++
		}
	}
	return n
}

type recordingChanges struct{ ids []uuid.UUID }

func (r *recordingChanges) SessionChanged(id uuid.UUID, _ string) { r.ids = append(r.ids, id) }

type pausingFixture struct {
	repo    *mockSessionRepo
	svc     Service
	id      uuid.UUID
	student uuid.UUID
	seen    *recordingObserver
	clock   time.Time
}

// newPausingFixture is a 60-minute exam with a 15-minute allowance, started
// now, with a clock the test moves.
func newPausingFixture(t *testing.T) *pausingFixture {
	t.Helper()
	repo, exams, _, _, svc, id, student := setupNavTest()
	exams.exams[repo.sessions[id].ExamID].DisconnectGraceSeconds = 900
	f := &pausingFixture{
		repo: repo, svc: svc, id: id, student: student,
		seen: &recordingObserver{}, clock: repo.sessions[id].StartedAt,
	}
	svc.(*sessionService).now = func() time.Time { return f.clock }
	Observe(svc, f.seen)
	return f
}

func (f *pausingFixture) advance(d time.Duration) { f.clock = f.clock.Add(d) }

func (f *pausingFixture) beat(t *testing.T, client string) *Session {
	t.Helper()
	sess, _, err := f.svc.Heartbeat(context.Background(), f.id, f.student, HeartbeatInput{ClientID: client})
	require.NoError(t, err)
	return sess
}

func TestSessionService_HeartbeatPausesTheClock(t *testing.T) {
	f := newPausingFixture(t)
	ctx := context.Background()
	f.beat(t, "tab-1")
	f.advance(10 * time.Minute)

	// Reading the session is not the student being there.
	sess, _, err := f.svc.GetSession(ctx, f.id, f.student)
	require.NoError(t, err)
	assert.True(t, sess.Clock.Paused)
	assert.Equal(t, 60*time.Minute, sess.Clock.Remaining)
	assert.Zero(t, f.repo.sessions[f.id].OfflineSeconds)

	back := f.beat(t, "tab-1")
	assert.False(t, back.Clock.Paused)
	assert.Equal(t, 600, back.OfflineSeconds)
	assert.Equal(t, 60*time.Minute, back.Clock.Remaining)
	assert.Equal(t, 1, f.seen.count(ObservedDisconnected))
	assert.Equal(t, 1, f.seen.count(ObservedReconnected))
}

func TestSessionService_AllowanceExceeded(t *testing.T) {
	f := newPausingFixture(t)
	f.beat(t, "tab-1")
	f.advance(16 * time.Minute)

	_, _, err := f.svc.Heartbeat(context.Background(), f.id, f.student, HeartbeatInput{})
	assert.ErrorIs(t, err, ErrSessionExpired)
	assert.Equal(t, StatusExpired, f.repo.sessions[f.id].Status)
	assert.Equal(t, ReasonOfflineAllowance, f.repo.sessions[f.id].EndReason)
	assert.Equal(t, 1, f.seen.count(ObservedExpired))
}

func TestSessionService_SecondClient(t *testing.T) {
	f := newPausingFixture(t)
	f.beat(t, "tab-1")
	f.advance(10 * time.Second)
	f.beat(t, "tab-2")
	assert.Equal(t, 1, f.seen.count(ObservedSecondClient))

	// A new tab after a gap is the student coming back.
	f.advance(2 * time.Minute)
	f.beat(t, "tab-3")
	assert.Equal(t, 1, f.seen.count(ObservedSecondClient))
}

func TestSessionService_OnlyTheStudentSeesTheSession(t *testing.T) {
	f := newPausingFixture(t)
	other := uuid.New()
	_, _, err := f.svc.GetSession(context.Background(), f.id, other)
	assert.ErrorIs(t, err, ErrUnauthorizedStudent)
	_, _, err = f.svc.Heartbeat(context.Background(), f.id, other, HeartbeatInput{})
	assert.ErrorIs(t, err, ErrUnauthorizedStudent)
}

func TestSessionService_ExtendTime(t *testing.T) {
	f := newPausingFixture(t)
	ctx := context.Background()
	changes := &recordingChanges{}
	NotifyOnChange(f.svc, changes)
	grant := Extension{SessionID: f.id, Seconds: 600, Reason: "screen reader crashed", RequestID: uuid.New()}

	sess, _, added, err := f.svc.ExtendTime(ctx, grant, audit.Event{})
	require.NoError(t, err)
	assert.True(t, added)
	assert.Equal(t, 70*time.Minute, sess.Clock.Remaining)

	_, _, added, err = f.svc.ExtendTime(ctx, grant, audit.Event{})
	require.NoError(t, err)
	assert.False(t, added, "a retried grant adds nothing")
	assert.Equal(t, []uuid.UUID{f.id}, changes.ids)

	// Past the new deadline, more time does not revive the session.
	f.advance(71 * time.Minute)
	grant.RequestID = uuid.New()
	_, _, _, err = f.svc.ExtendTime(ctx, grant, audit.Event{})
	assert.ErrorIs(t, err, ErrSessionNotInProgress)
	assert.Equal(t, StatusExpired, f.repo.sessions[f.id].Status)
}

func TestSessionService_Sweep(t *testing.T) {
	f := newPausingFixture(t)
	ctx := context.Background()
	f.beat(t, "tab-1")
	f.advance(time.Minute)

	require.NoError(t, f.svc.Sweep(ctx))
	require.NoError(t, f.svc.Sweep(ctx))
	assert.Equal(t, 1, f.seen.count(ObservedDisconnected), "a disconnection is reported once")
	assert.Equal(t, 2, f.seen.count(ObservedStillOffline))
	assert.Equal(t, 1, f.repo.sessions[f.id].DisconnectCount)

	// Returning does not count it again.
	assert.Equal(t, 1, f.beat(t, "tab-1").DisconnectCount)

	f.advance(20 * time.Minute)
	require.NoError(t, f.svc.Sweep(ctx))
	assert.Equal(t, StatusExpired, f.repo.sessions[f.id].Status)
}
