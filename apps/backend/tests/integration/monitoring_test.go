package integration

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Satyajeet-Das/ai-scribe/internal/answer"
	"github.com/Satyajeet-Das/ai-scribe/internal/assignment"
	"github.com/Satyajeet-Das/ai-scribe/internal/exam"
	"github.com/Satyajeet-Das/ai-scribe/internal/monitoring"
	platformauth "github.com/Satyajeet-Das/ai-scribe/internal/platform/auth"
	"github.com/Satyajeet-Das/ai-scribe/internal/platform/logger"
	"github.com/Satyajeet-Das/ai-scribe/internal/platform/redis"
	"github.com/Satyajeet-Das/ai-scribe/internal/question"
	"github.com/Satyajeet-Das/ai-scribe/internal/session"
	"github.com/Satyajeet-Das/ai-scribe/internal/user"
)

func TestMonitoring_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	testDB, cleanup := SetupTestDB(t)
	defer cleanup()

	ctx := context.Background()
	log := logger.NewLoggerService(testDB.Config.Observability)
	l := logger.NewLoggerWithService(testDB.Config.Observability, log)
	redisClient := redis.New(testDB.Config, &l, log)
	defer redisClient.Close()

	userRepo := user.NewRepository(testDB.Pool)
	examRepo := exam.NewRepository(testDB.Pool)
	assignmentRepo := assignment.NewRepository(testDB.Pool)
	questionRepo := question.NewRepository(testDB.Pool)
	examSvc := exam.NewService(examRepo, &l)
	assignmentSvc := assignment.NewService(assignmentRepo, examSvc, userRepo, &l)
	txMgr := &dbTxManager{pool: testDB.Pool}
	questionSvc := question.NewService(questionRepo, examSvc, txMgr, &l)
	sessionSvc := session.NewService(session.NewRepository(testDB.Pool), assignmentSvc, examSvc, questionSvc,
		session.NewRedisCache(redisClient), txMgr, &l)
	answerSvc := answer.NewService(answer.NewRepository(testDB.Pool), sessionSvc, questionSvc, &l)
	monitor := monitoring.NewService(monitoring.NewRepository(testDB.Pool), examSvc, userRepo, sessionSvc, monitoring.Options{}, &l)
	session.Observe(sessionSvc, monitor)

	newUser := func(name, role string) *user.User {
		clerk := uuid.NewString()
		u := &user.User{ClerkID: &clerk, Email: name + "@monitoring.test", PasswordHash: "hash", Role: role, FirstName: name, LastName: "T", IsActive: true}
		require.NoError(t, userRepo.Create(ctx, u))
		return u
	}
	teacher := newUser("owner", "TEACHER")
	otherTeacher := newUser("other", "TEACHER")
	proctor := newUser("proctor", "PROCTOR")

	ex := &exam.Exam{CreatedBy: teacher.ID, Title: "Monitored", Subject: "Physics", DurationMins: 60,
		DisconnectGraceSeconds: 600, Status: exam.StatusPublished}
	require.NoError(t, examRepo.Create(ctx, ex))
	stored, err := examRepo.GetByID(ctx, ex.ID)
	require.NoError(t, err)
	require.Equal(t, 600, stored.DisconnectGraceSeconds)

	q := &question.Question{ExamID: ex.ID, QuestionNumber: 1, Type: question.TypeEssay, Text: "SECRET-QUESTION", Points: 5}
	require.NoError(t, questionRepo.Create(ctx, q))

	start := func(name string) (*user.User, *session.Session) {
		student := newUser(name, "STUDENT")
		a := &assignment.Assignment{ExamID: ex.ID, StudentID: student.ID, Status: assignment.StatusAssigned}
		require.NoError(t, assignmentRepo.Create(ctx, a))
		sess, _, err := sessionSvc.StartSession(ctx, session.StartSessionRequest{AssignmentID: &a.ID}, student.ID)
		require.NoError(t, err)
		return student, sess
	}
	student, sess := start("asha")

	// silence pretends the student was last heard from d ago.
	silence := func(id uuid.UUID, d time.Duration) {
		_, err := testDB.Pool.Exec(ctx, `UPDATE sessions SET last_seen_at = $2 WHERE id = $1`, id, time.Now().UTC().Add(-d))
		require.NoError(t, err)
	}
	beat := func(id, studentID uuid.UUID) (*session.Session, error) {
		s, _, err := sessionSvc.Heartbeat(ctx, id, studentID, session.HeartbeatInput{ClientID: "tab", IP: "192.0.2.1"})
		return s, err
	}
	count := func(query string, args ...any) int {
		var n int
		require.NoError(t, testDB.Pool.QueryRow(ctx, query, args...).Scan(&n))
		return n
	}

	_, err = beat(sess.ID, student.ID)
	require.NoError(t, err)
	_, err = answerSvc.SubmitAnswer(ctx, sess.ID, q.ID, answer.SubmitAnswerRequest{TextAnswer: "SECRET-ANSWER"}, student.ID)
	require.NoError(t, err)

	t.Run("concurrent heartbeats count a gap once", func(t *testing.T) {
		silence(sess.ID, 2*time.Minute)
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := beat(sess.ID, student.ID)
				assert.NoError(t, err)
			}()
		}
		wg.Wait()
		got, _, err := sessionSvc.GetSession(ctx, sess.ID, student.ID)
		require.NoError(t, err)
		assert.InDelta(t, 120, got.OfflineSeconds, 3)
		assert.Equal(t, 1, got.DisconnectCount)
		assert.Equal(t, 1, count(`SELECT COUNT(*) FROM session_events WHERE session_id = $1 AND type = 'RECONNECTED'`, sess.ID))
	})

	admin := monitoring.Caller{ID: uuid.New(), Role: platformauth.RoleAdmin}
	owner := monitoring.Caller{ID: teacher.ID, Role: platformauth.RoleTeacher}
	watcher := monitoring.Caller{ID: proctor.ID, Role: platformauth.RoleProctor}

	t.Run("a proctor sees only assigned exams", func(t *testing.T) {
		_, err := monitor.Sessions(ctx, ex.ID, monitoring.SessionFilter{}, watcher)
		assert.ErrorIs(t, err, monitoring.ErrNotFound)
		exams, err := monitor.Exams(ctx, watcher)
		require.NoError(t, err)
		assert.Empty(t, exams)
		_, err = monitor.Session(ctx, sess.ID, watcher)
		assert.ErrorIs(t, err, monitoring.ErrNotFound)

		_, err = monitor.Sessions(ctx, ex.ID, monitoring.SessionFilter{}, monitoring.Caller{ID: otherTeacher.ID, Role: platformauth.RoleTeacher})
		assert.ErrorIs(t, err, monitoring.ErrNotFound)

		_, err = monitor.AssignProctor(ctx, ex.ID, student.Email, owner, monitoring.Meta{})
		assert.ErrorIs(t, err, monitoring.ErrNotProctor)
		proctors, err := monitor.AssignProctor(ctx, ex.ID, proctor.Email, owner, monitoring.Meta{})
		require.NoError(t, err)
		require.Len(t, proctors, 1)

		exams, err = monitor.Exams(ctx, watcher)
		require.NoError(t, err)
		require.Len(t, exams, 1)
		assert.Equal(t, 1, exams[0].Connected)
		_, err = monitor.ListProctors(ctx, ex.ID, watcher)
		assert.ErrorIs(t, err, monitoring.ErrForbiddenRole, "a proctor cannot manage assignments")
	})

	t.Run("views carry progress and no content", func(t *testing.T) {
		list, err := monitor.Sessions(ctx, ex.ID, monitoring.SessionFilter{State: "connected", Search: "ash"}, watcher)
		require.NoError(t, err)
		require.Equal(t, 1, list.Total)
		view := list.Sessions[0]
		assert.Equal(t, monitoring.ConnectionConnected, view.Connection)
		assert.Equal(t, 1, view.CurrentQuestion)
		assert.Equal(t, 1, view.TotalQuestions)
		assert.Equal(t, 1, view.AnsweredCount)

		detail, err := monitor.Session(ctx, sess.ID, watcher)
		require.NoError(t, err)
		assert.NotEmpty(t, detail.Events)
		body, err := json.Marshal([]any{list, detail})
		require.NoError(t, err)
		assert.False(t, strings.Contains(string(body), "SECRET"), "monitoring must not return questions or answers")
	})

	t.Run("extra time is added once and audited", func(t *testing.T) {
		grant := monitoring.ExtraTime{Minutes: 10, Reason: "screen reader crashed", RequestID: uuid.New()}
		view, err := monitor.GrantExtraTime(ctx, sess.ID, grant, watcher, monitoring.Meta{IP: "192.0.2.9"})
		require.NoError(t, err)
		assert.Equal(t, 600, view.ExtraSeconds)
		view, err = monitor.GrantExtraTime(ctx, sess.ID, grant, watcher, monitoring.Meta{})
		require.NoError(t, err)
		assert.Equal(t, 600, view.ExtraSeconds)
		assert.Equal(t, 1, count(`SELECT COUNT(*) FROM audit_events WHERE action = 'monitoring.time_extended' AND session_id = $1`, sess.ID))

		// An audit event that cannot be written stops the grant.
		_, err = testDB.Pool.Exec(ctx, `ALTER TABLE audit_events ADD CONSTRAINT no_more CHECK (action <> 'monitoring.time_extended') NOT VALID`)
		require.NoError(t, err)
		grant.RequestID = uuid.New()
		_, err = monitor.GrantExtraTime(ctx, sess.ID, grant, admin, monitoring.Meta{})
		assert.Error(t, err)
		assert.Equal(t, 600, count(`SELECT extra_seconds FROM sessions WHERE id = $1`, sess.ID))
		_, err = testDB.Pool.Exec(ctx, `ALTER TABLE audit_events DROP CONSTRAINT no_more`)
		require.NoError(t, err)
	})

	t.Run("alerts are raised once and can be acknowledged", func(t *testing.T) {
		silence(sess.ID, 3*time.Minute)
		require.NoError(t, sessionSvc.Sweep(ctx))
		require.NoError(t, sessionSvc.Sweep(ctx))
		page, err := monitor.Alerts(ctx, monitoring.AlertFilter{Status: "open"}, watcher)
		require.NoError(t, err)
		kinds := map[string]monitoring.Alert{}
		for _, a := range page.Alerts {
			kinds[a.Kind] = a
		}
		require.Contains(t, kinds, monitoring.AlertLongOffline)
		long := kinds[monitoring.AlertLongOffline]
		assert.Equal(t, 1, long.Occurrences)

		acked, err := monitor.Acknowledge(ctx, long.ID, "rang the centre", watcher, monitoring.Meta{})
		require.NoError(t, err)
		assert.Equal(t, monitoring.AlertAcknowledged, acked.Status)
		require.NoError(t, sessionSvc.Sweep(ctx))
		assert.Equal(t, 1, count(`SELECT COUNT(*) FROM session_alerts WHERE session_id = $1 AND kind = $2`, sess.ID, monitoring.AlertLongOffline),
			"the same disconnection does not raise the alert again")
	})

	t.Run("a service outage is not charged to the student", func(t *testing.T) {
		_, err := beat(sess.ID, student.ID)
		require.NoError(t, err)
		offline := count(`SELECT offline_seconds FROM sessions WHERE id = $1`, sess.ID)
		silence(sess.ID, 20*time.Minute)
		_, err = testDB.Pool.Exec(ctx, `UPDATE server_beats SET last_alive_at = $1`, time.Now().UTC().Add(-20*time.Minute))
		require.NoError(t, err)

		require.NoError(t, sessionSvc.RecoverFromOutage(ctx))
		back, err := beat(sess.ID, student.ID)
		require.NoError(t, err, "a 20 minute outage is more than the 10 minute allowance")
		assert.InDelta(t, offline, back.OfflineSeconds, 3)
		assert.InDelta(t, 600+1200, back.ExtraSeconds, 3)
	})

	t.Run("the sweep expires a session past its allowance", func(t *testing.T) {
		silence(sess.ID, 11*time.Minute)
		require.NoError(t, sessionSvc.Sweep(ctx))
		got, _, err := sessionSvc.GetSession(ctx, sess.ID, student.ID)
		require.NoError(t, err)
		assert.Equal(t, session.StatusExpired, got.Status)
		assert.Equal(t, session.ReasonOfflineAllowance, got.EndReason)

		detail, err := monitor.Session(ctx, sess.ID, owner)
		require.NoError(t, err)
		assert.Equal(t, monitoring.ConnectionEnded, detail.Session.Connection)
		assert.Len(t, detail.Extensions, 1)

		_, err = monitor.GrantExtraTime(ctx, sess.ID,
			monitoring.ExtraTime{Minutes: 5, Reason: "too late", RequestID: uuid.New()}, owner, monitoring.Meta{})
		assert.ErrorIs(t, err, session.ErrSessionNotInProgress)

		summary, err := monitor.Summary(ctx, admin)
		require.NoError(t, err)
		assert.Zero(t, summary.InProgress)
		require.NoError(t, monitor.RemoveProctor(ctx, ex.ID, proctor.ID, owner, monitoring.Meta{}))
		_, err = monitor.Session(ctx, sess.ID, watcher)
		assert.ErrorIs(t, err, monitoring.ErrNotFound)
	})
}
