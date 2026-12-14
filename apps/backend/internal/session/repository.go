package session

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Satyajeet-Das/ai-scribe/internal/audit"
)

type Repository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*Session, error)
	GetActiveByAssignmentID(ctx context.Context, assignmentID uuid.UUID) (*Session, error)
	ListByStudentID(ctx context.Context, studentID uuid.UUID, limit, offset int) ([]Session, int, error)
	Create(ctx context.Context, s *Session) error
	UpdateCurrentQuestion(ctx context.Context, id uuid.UUID, questionID uuid.UUID) error
	Submit(ctx context.Context, id uuid.UUID, submittedAt time.Time) error
	Expire(ctx context.Context, id uuid.UUID, reason string) error

	// Touch records that the student of an in-progress session was just heard
	// from, adding any disconnected gap to the session's offline time. It is one
	// atomic step, so concurrent requests count a gap once. It returns nil when
	// no session matches.
	Touch(ctx context.Context, p TouchParams) (*TouchResult, error)
	// ListRunning returns every session in progress with the exam settings its
	// clock depends on.
	ListRunning(ctx context.Context) ([]RunningSession, error)
	// MarkDisconnected marks a session silent since before silentSince as
	// disconnected. It reports false if it already was, or has been heard from.
	MarkDisconnected(ctx context.Context, id uuid.UUID, silentSince time.Time) (bool, error)
	// Extend adds time to a session in progress, and records the audit event in
	// the same transaction. It reports false, and changes nothing, when the
	// request ID has already been applied.
	Extend(ctx context.Context, e Extension, maxTotalSeconds int, ev audit.Event) (bool, error)
	// Beat records that a server instance is running.
	Beat(ctx context.Context, now time.Time) error
	// CreditOutage gives back the time the whole service was down to sessions
	// whose exam pauses on disconnection, and returns them.
	CreditOutage(ctx context.Context, now time.Time, minOutage time.Duration) ([]Session, time.Duration, error)
}

// TouchParams says who was heard from.
type TouchParams struct {
	SessionID       uuid.UUID
	StudentID       uuid.UUID
	Now             time.Time
	DisconnectAfter time.Duration
	// Start begins heartbeat tracking. Without it, a session that has never sent
	// a heartbeat is left on wall-clock time.
	Start    bool
	ClientID string
	IP       string
}

// TouchResult is the session after the touch, with what it was before.
type TouchResult struct {
	Session          Session
	PreviousSeenAt   *time.Time
	PreviousClientID string
	PreviousIP       string
	WasDisconnected  bool
}

// RunningSession is a session in progress and its exam's clock settings.
type RunningSession struct {
	Session
	DurationMins     int
	AllowanceSeconds int
}

// Extension is time added to a session.
type Extension struct {
	SessionID uuid.UUID
	Seconds   int
	Reason    string
	GrantedBy uuid.UUID
	Role      string
	RequestID uuid.UUID
}

type pgRepository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &pgRepository{
		pool: pool,
	}
}

// sessionColumns lists a session's columns under the table alias s, in the
// order scanTargets reads them.
const sessionColumns = `s.id, s.assignment_id, s.exam_id, s.student_id, s.status,
	COALESCE(s.current_question_id, '00000000-0000-0000-0000-000000000000'::uuid),
	s.started_at, s.submitted_at, s.created_at, s.updated_at,
	s.last_seen_at, s.disconnected_since, s.offline_seconds, s.disconnect_count, s.extra_seconds,
	s.client_id, COALESCE(host(s.last_ip), ''), s.end_reason`

func scanTargets(s *Session) []any {
	return []any{
		&s.ID, &s.AssignmentID, &s.ExamID, &s.StudentID, &s.Status,
		&s.CurrentQuestionID,
		&s.StartedAt, &s.SubmittedAt, &s.CreatedAt, &s.UpdatedAt,
		&s.LastSeenAt, &s.DisconnectedSince, &s.OfflineSeconds, &s.DisconnectCount, &s.ExtraSeconds,
		&s.ClientID, &s.LastIP, &s.EndReason,
	}
}

func (r *pgRepository) GetByID(ctx context.Context, id uuid.UUID) (*Session, error) {
	var s Session
	err := r.pool.QueryRow(ctx, `SELECT `+sessionColumns+` FROM sessions s WHERE s.id = $1`, id).Scan(scanTargets(&s)...)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *pgRepository) GetActiveByAssignmentID(ctx context.Context, assignmentID uuid.UUID) (*Session, error) {
	var s Session
	err := r.pool.QueryRow(ctx, `SELECT `+sessionColumns+` FROM sessions s WHERE s.assignment_id = $1 AND s.status = 'IN_PROGRESS'`,
		assignmentID).Scan(scanTargets(&s)...)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (r *pgRepository) ListByStudentID(ctx context.Context, studentID uuid.UUID, limit, offset int) ([]Session, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions WHERE student_id = $1`, studentID).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.pool.Query(ctx, `SELECT `+sessionColumns+` FROM sessions s
		WHERE s.student_id = $1 ORDER BY s.started_at DESC LIMIT $2 OFFSET $3`, studentID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var sessions []Session
	for rows.Next() {
		var s Session
		if err := rows.Scan(scanTargets(&s)...); err != nil {
			return nil, 0, err
		}
		sessions = append(sessions, s)
	}

	return sessions, total, rows.Err()
}

func (r *pgRepository) Create(ctx context.Context, s *Session) error {
	query := `
		INSERT INTO sessions (id, assignment_id, exam_id, student_id, status, current_question_id, started_at, submitted_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	now := time.Now().UTC()
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	if s.StartedAt.IsZero() {
		s.StartedAt = now
	}
	s.CreatedAt = now
	s.UpdatedAt = now

	var qIDParam *uuid.UUID
	if s.CurrentQuestionID != uuid.Nil {
		qIDParam = &s.CurrentQuestionID
	}

	_, err := r.pool.Exec(ctx, query,
		s.ID,
		s.AssignmentID,
		s.ExamID,
		s.StudentID,
		s.Status,
		qIDParam,
		s.StartedAt,
		s.SubmittedAt,
		s.CreatedAt,
		s.UpdatedAt,
	)
	return err
}

func (r *pgRepository) UpdateCurrentQuestion(ctx context.Context, id uuid.UUID, questionID uuid.UUID) error {
	query := `
		UPDATE sessions
		SET current_question_id = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'IN_PROGRESS'
	`
	res, err := r.pool.Exec(ctx, query, id, questionID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrSessionNotInProgress
	}
	return nil
}

func (r *pgRepository) Submit(ctx context.Context, id uuid.UUID, submittedAt time.Time) error {
	query := `
		UPDATE sessions
		SET status = 'SUBMITTED', submitted_at = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'IN_PROGRESS'
	`
	res, err := r.pool.Exec(ctx, query, id, submittedAt)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrSessionNotInProgress
	}
	return nil
}

func (r *pgRepository) Expire(ctx context.Context, id uuid.UUID, reason string) error {
	res, err := r.pool.Exec(ctx, `
		UPDATE sessions
		SET status = 'EXPIRED', end_reason = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'IN_PROGRESS'`, id, reason)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrSessionNotInProgress
	}
	return nil
}

func (r *pgRepository) Touch(ctx context.Context, p TouchParams) (*TouchResult, error) {
	var ip *netip.Addr
	if a, err := netip.ParseAddr(p.IP); err == nil {
		ip = &a
	}
	// FOR UPDATE makes a second, concurrent touch wait and then read the row the
	// first one wrote, so the same gap is never added twice.
	query := `
		WITH prev AS (
			SELECT id, last_seen_at, client_id, COALESCE(host(last_ip), '') AS ip, disconnected_since,
			       (last_seen_at IS NOT NULL AND $3::timestamptz - last_seen_at > make_interval(secs => $4)) AS gapped
			FROM sessions
			WHERE id = $1 AND student_id = $2 AND status = 'IN_PROGRESS' AND ($5 OR last_seen_at IS NOT NULL)
			FOR UPDATE
		)
		UPDATE sessions s SET
			offline_seconds = s.offline_seconds +
				CASE WHEN prev.gapped THEN EXTRACT(EPOCH FROM ($3::timestamptz - prev.last_seen_at))::int ELSE 0 END,
			disconnect_count = s.disconnect_count +
				CASE WHEN prev.gapped AND prev.disconnected_since IS NULL THEN 1 ELSE 0 END,
			disconnected_since = NULL,
			last_seen_at = GREATEST($3::timestamptz, prev.last_seen_at),
			client_id = COALESCE(NULLIF($6, ''), s.client_id),
			last_ip = COALESCE($7::inet, s.last_ip),
			updated_at = NOW()
		FROM prev
		WHERE s.id = prev.id
		RETURNING ` + sessionColumns + `, prev.last_seen_at, prev.client_id, prev.ip, prev.disconnected_since IS NOT NULL`

	var out TouchResult
	targets := append(scanTargets(&out.Session),
		&out.PreviousSeenAt, &out.PreviousClientID, &out.PreviousIP, &out.WasDisconnected)
	err := r.pool.QueryRow(ctx, query, p.SessionID, p.StudentID, p.Now, p.DisconnectAfter.Seconds(),
		p.Start, p.ClientID, ip).Scan(targets...)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &out, nil
}

func (r *pgRepository) ListRunning(ctx context.Context) ([]RunningSession, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+sessionColumns+`, e.duration_mins, e.disconnect_grace_seconds
		FROM sessions s JOIN exams e ON e.id = s.exam_id
		WHERE s.status = 'IN_PROGRESS'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RunningSession
	for rows.Next() {
		var rs RunningSession
		if err := rows.Scan(append(scanTargets(&rs.Session), &rs.DurationMins, &rs.AllowanceSeconds)...); err != nil {
			return nil, err
		}
		out = append(out, rs)
	}
	return out, rows.Err()
}

func (r *pgRepository) MarkDisconnected(ctx context.Context, id uuid.UUID, silentSince time.Time) (bool, error) {
	res, err := r.pool.Exec(ctx, `
		UPDATE sessions
		SET disconnected_since = last_seen_at, disconnect_count = disconnect_count + 1, updated_at = NOW()
		WHERE id = $1 AND status = 'IN_PROGRESS' AND disconnected_since IS NULL AND last_seen_at < $2`, id, silentSince)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() > 0, nil
}

func (r *pgRepository) Extend(ctx context.Context, e Extension, maxTotalSeconds int, ev audit.Event) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	var status Status
	var total int
	err = tx.QueryRow(ctx, `SELECT status, extra_seconds FROM sessions WHERE id = $1 FOR UPDATE`, e.SessionID).Scan(&status, &total)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, ErrSessionNotFound
		}
		return false, err
	}

	// A retry of a grant that was applied succeeds even if the session has ended
	// since.
	var priorSession uuid.UUID
	var priorSeconds int
	err = tx.QueryRow(ctx, `SELECT session_id, seconds FROM session_time_extensions WHERE request_id = $1`, e.RequestID).
		Scan(&priorSession, &priorSeconds)
	switch {
	case err == nil:
		if priorSession != e.SessionID || priorSeconds != e.Seconds {
			return false, ErrExtensionRequestReused
		}
		return false, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return false, err
	}

	if status != StatusInProgress {
		return false, ErrSessionNotInProgress
	}
	if total+e.Seconds > maxTotalSeconds {
		return false, ErrExtensionLimit
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO session_time_extensions (session_id, seconds, reason, granted_by, granted_role, request_id)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		e.SessionID, e.Seconds, e.Reason, e.GrantedBy, e.Role, e.RequestID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET extra_seconds = extra_seconds + $2, updated_at = NOW() WHERE id = $1`,
		e.SessionID, e.Seconds); err != nil {
		return false, err
	}
	if err := audit.RecordTx(ctx, tx, ev); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func (r *pgRepository) Beat(ctx context.Context, now time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO server_beats (id, last_alive_at) VALUES (1, $1)
		ON CONFLICT (id) DO UPDATE SET last_alive_at = GREATEST(server_beats.last_alive_at, EXCLUDED.last_alive_at)`, now)
	return err
}

func (r *pgRepository) CreditOutage(ctx context.Context, now time.Time, minOutage time.Duration) ([]Session, time.Duration, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	// The row lock makes instances starting together credit an outage once.
	var last time.Time
	err = tx.QueryRow(ctx, `SELECT last_alive_at FROM server_beats WHERE id = 1 FOR UPDATE`).Scan(&last)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	outage := now.Sub(last)
	if outage <= minOutage {
		return nil, 0, nil
	}
	seconds := int(outage.Seconds())

	// Moving last_seen_at forward keeps the outage out of the next gap, so it is
	// not also counted against the student's allowance.
	rows, err := tx.Query(ctx, `
		UPDATE sessions s SET
			extra_seconds = s.extra_seconds + $1,
			last_seen_at = LEAST(s.last_seen_at + make_interval(secs => $1), $2::timestamptz),
			updated_at = NOW()
		FROM exams e
		WHERE e.id = s.exam_id AND s.status = 'IN_PROGRESS' AND e.disconnect_grace_seconds > 0
		  AND s.last_seen_at IS NOT NULL
		RETURNING `+sessionColumns, seconds, now)
	if err != nil {
		return nil, 0, err
	}
	var out []Session
	for rows.Next() {
		var s Session
		if err := rows.Scan(scanTargets(&s)...); err != nil {
			rows.Close()
			return nil, 0, err
		}
		out = append(out, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE server_beats SET last_alive_at = $1 WHERE id = 1`, now); err != nil {
		return nil, 0, err
	}
	return out, outage, tx.Commit(ctx)
}
