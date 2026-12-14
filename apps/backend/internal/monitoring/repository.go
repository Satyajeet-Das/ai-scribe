package monitoring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Satyajeet-Das/ai-scribe/internal/audit"
	"github.com/Satyajeet-Das/ai-scribe/internal/session"
)

// Repository is monitoring's storage. No query here selects an answer,
// transcript or question text.
type Repository interface {
	AddEvent(ctx context.Context, o session.Observation, severity string) error
	CountEvents(ctx context.Context, sessionID uuid.UUID, kind session.ObservationKind, since time.Time) (int, error)
	RaiseAlert(ctx context.Context, o session.Observation, r Raise) error

	IsProctor(ctx context.Context, examID, userID uuid.UUID) (bool, error)
	ListProctors(ctx context.Context, examID uuid.UUID) ([]Proctor, error)
	AssignProctor(ctx context.Context, examID, proctorID, assignedBy uuid.UUID, ev audit.Event) error
	RemoveProctor(ctx context.Context, examID, proctorID uuid.UUID, ev audit.Event) error

	Exams(ctx context.Context, scope Scope, silentSince time.Time) ([]ExamOverview, error)
	Sessions(ctx context.Context, examID uuid.UUID, f SessionFilter, silentSince time.Time) ([]SessionRow, int, error)
	Session(ctx context.Context, sessionID uuid.UUID) (*SessionRow, error)
	Events(ctx context.Context, sessionID uuid.UUID, limit int) ([]Event, error)
	Extensions(ctx context.Context, sessionID uuid.UUID) ([]Extension, error)
	Alerts(ctx context.Context, scope Scope, f AlertFilter) ([]Alert, int, error)
	Alert(ctx context.Context, id uuid.UUID) (*Alert, error)
	Acknowledge(ctx context.Context, id, by uuid.UUID, note string, ev audit.Event) error
	Counts(ctx context.Context, silentSince time.Time) (Summary, error)
}

type pgRepository struct {
	pool *pgxpool.Pool
}

// NewRepository returns monitoring's PostgreSQL storage.
func NewRepository(pool *pgxpool.Pool) Repository { return &pgRepository{pool: pool} }

func detailsJSON(d map[string]any) (string, error) {
	if d == nil {
		d = map[string]any{}
	}
	b, err := json.Marshal(d)
	return string(b), err
}

func (r *pgRepository) AddEvent(ctx context.Context, o session.Observation, severity string) error {
	details, err := detailsJSON(o.Details)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO session_events (session_id, exam_id, type, severity, details)
		VALUES ($1, $2, $3, $4, $5::jsonb)`, o.SessionID, o.ExamID, string(o.Kind), severity, details)
	return err
}

func (r *pgRepository) CountEvents(ctx context.Context, sessionID uuid.UUID, kind session.ObservationKind, since time.Time) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM session_events WHERE session_id = $1 AND type = $2 AND occurred_at >= $3`,
		sessionID, string(kind), since).Scan(&n)
	return n, err
}

func (r *pgRepository) RaiseAlert(ctx context.Context, o session.Observation, raise Raise) error {
	details, err := detailsJSON(o.Details)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO session_alerts (session_id, exam_id, kind, details)
		SELECT $1::uuid, $2::uuid, $3::varchar, $4::jsonb
		WHERE $5::timestamptz IS NULL OR NOT EXISTS (
			SELECT 1 FROM session_alerts WHERE session_id = $1::uuid AND kind = $3::varchar AND last_at >= $5::timestamptz)
		ON CONFLICT (session_id, kind) WHERE status = 'OPEN'
		DO UPDATE SET occurrences = session_alerts.occurrences + 1, last_at = NOW(), details = EXCLUDED.details`,
		o.SessionID, o.ExamID, raise.Kind, details, raise.OnceSince)
	return err
}

func (r *pgRepository) IsProctor(ctx context.Context, examID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM exam_proctors WHERE exam_id = $1 AND proctor_id = $2)`,
		examID, userID).Scan(&ok)
	return ok, err
}

func (r *pgRepository) ListProctors(ctx context.Context, examID uuid.UUID) ([]Proctor, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.id, u.email, u.first_name, u.last_name, p.created_at
		FROM exam_proctors p JOIN users u ON u.id = p.proctor_id
		WHERE p.exam_id = $1 ORDER BY u.first_name, u.last_name, u.id`, examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Proctor{}
	for rows.Next() {
		var p Proctor
		if err := rows.Scan(&p.ID, &p.Email, &p.FirstName, &p.LastName, &p.AssignedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// audited runs change and records ev in one transaction, so neither happens
// without the other. change reports whether it changed anything; if not, there
// is nothing to record.
func (r *pgRepository) audited(ctx context.Context, ev audit.Event, change func(pgx.Tx) (bool, error)) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	changed, err := change(tx)
	if err != nil || !changed {
		return err
	}
	if err := audit.RecordTx(ctx, tx, ev); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *pgRepository) AssignProctor(ctx context.Context, examID, proctorID, assignedBy uuid.UUID, ev audit.Event) error {
	return r.audited(ctx, ev, func(tx pgx.Tx) (bool, error) {
		res, err := tx.Exec(ctx, `
			INSERT INTO exam_proctors (exam_id, proctor_id, assigned_by) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING`, examID, proctorID, assignedBy)
		return res.RowsAffected() > 0, err
	})
}

func (r *pgRepository) RemoveProctor(ctx context.Context, examID, proctorID uuid.UUID, ev audit.Event) error {
	return r.audited(ctx, ev, func(tx pgx.Tx) (bool, error) {
		res, err := tx.Exec(ctx, `DELETE FROM exam_proctors WHERE exam_id = $1 AND proctor_id = $2`, examID, proctorID)
		return res.RowsAffected() > 0, err
	})
}

// scopeCondition limits a query on exams e to what scope may see, using three
// arguments starting at position n.
func scopeCondition(n int) string {
	return fmt.Sprintf(`($%d OR e.created_by = $%d OR EXISTS (
		SELECT 1 FROM exam_proctors ep WHERE ep.exam_id = e.id AND ep.proctor_id = $%d))`, n, n+1, n+2)
}

func (r *pgRepository) Exams(ctx context.Context, scope Scope, silentSince time.Time) ([]ExamOverview, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT e.id, e.title, e.subject, e.status, e.duration_mins,
		       COUNT(s.id) FILTER (WHERE s.status = 'IN_PROGRESS'),
		       COUNT(s.id) FILTER (WHERE s.status = 'IN_PROGRESS' AND s.last_seen_at >= $1),
		       COUNT(s.id) FILTER (WHERE s.status = 'IN_PROGRESS' AND s.last_seen_at < $1),
		       COUNT(s.id) FILTER (WHERE s.status <> 'IN_PROGRESS'),
		       (SELECT COUNT(*) FROM session_alerts a WHERE a.exam_id = e.id AND a.status = 'OPEN')
		FROM exams e
		LEFT JOIN sessions s ON s.exam_id = e.id
		WHERE e.deleted_at IS NULL AND (e.status = 'PUBLISHED' OR s.id IS NOT NULL) AND `+scopeCondition(2)+`
		GROUP BY e.id
		ORDER BY COUNT(s.id) FILTER (WHERE s.status = 'IN_PROGRESS') DESC, e.created_at DESC
		LIMIT 200`, silentSince, scope.All, scope.OwnerID, scope.ProctorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExamOverview{}
	for rows.Next() {
		var o ExamOverview
		if err := rows.Scan(&o.ExamID, &o.Title, &o.Subject, &o.Status, &o.DurationMins,
			&o.InProgress, &o.Connected, &o.Disconnected, &o.Ended, &o.OpenAlerts); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

const sessionSelect = `
	SELECT s.id, s.exam_id, s.student_id, s.status, COALESCE(s.current_question_id, '00000000-0000-0000-0000-000000000000'::uuid),
	       s.started_at, s.submitted_at, s.last_seen_at, s.offline_seconds, s.disconnect_count, s.extra_seconds, s.end_reason,
	       u.first_name, u.last_name, u.roll_no, e.duration_mins, e.disconnect_grace_seconds,
	       (SELECT COUNT(*) FROM questions q WHERE q.exam_id = s.exam_id),
	       (SELECT COUNT(*) FROM questions q WHERE q.exam_id = s.exam_id AND q.question_number <=
	            (SELECT c.question_number FROM questions c WHERE c.id = s.current_question_id)),
	       (SELECT COUNT(*) FROM answers a WHERE a.session_id = s.id
	            AND (a.selected_option_id IS NOT NULL OR btrim(a.text_answer) <> '')),
	       (SELECT COUNT(*) FROM session_alerts al WHERE al.session_id = s.id AND al.status = 'OPEN')
	FROM sessions s
	JOIN users u ON u.id = s.student_id
	JOIN exams e ON e.id = s.exam_id`

func scanSession(row pgx.Row) (SessionRow, error) {
	var out SessionRow
	s := &out.Session
	err := row.Scan(&s.ID, &s.ExamID, &s.StudentID, &s.Status, &s.CurrentQuestionID,
		&s.StartedAt, &s.SubmittedAt, &s.LastSeenAt, &s.OfflineSeconds, &s.DisconnectCount, &s.ExtraSeconds, &s.EndReason,
		&out.FirstName, &out.LastName, &out.RollNo, &out.DurationMins, &out.AllowanceSeconds,
		&out.TotalQuestions, &out.CurrentQuestion, &out.AnsweredCount, &out.OpenAlerts)
	return out, err
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (r *pgRepository) Sessions(ctx context.Context, examID uuid.UUID, f SessionFilter, silentSince time.Time) ([]SessionRow, int, error) {
	args := []any{examID}
	where := []string{"s.exam_id = $1"}
	switch f.State {
	case "in_progress":
		where = append(where, "s.status = 'IN_PROGRESS'")
	case "ended":
		where = append(where, "s.status <> 'IN_PROGRESS'")
	case ConnectionConnected, ConnectionDisconnected:
		op := ">="
		if f.State == ConnectionDisconnected {
			op = "<"
		}
		args = append(args, silentSince)
		where = append(where, fmt.Sprintf("s.status = 'IN_PROGRESS' AND s.last_seen_at %s $%d", op, len(args)))
	}
	if f.Search != "" {
		args = append(args, "%"+likeEscaper.Replace(f.Search)+"%")
		where = append(where, fmt.Sprintf("(u.roll_no ILIKE $%[1]d OR (u.first_name || ' ' || u.last_name) ILIKE $%[1]d)", len(args)))
	}
	condition := " WHERE " + strings.Join(where, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions s JOIN users u ON u.id = s.student_id`+condition, args...).
		Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, f.Limit, f.Offset)
	rows, err := r.pool.Query(ctx, sessionSelect+condition+fmt.Sprintf(
		` ORDER BY (s.status = 'IN_PROGRESS') DESC, u.roll_no, s.started_at DESC, s.id LIMIT $%d OFFSET $%d`,
		len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []SessionRow
	for rows.Next() {
		row, err := scanSession(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, row)
	}
	return out, total, rows.Err()
}

func (r *pgRepository) Session(ctx context.Context, sessionID uuid.UUID) (*SessionRow, error) {
	row, err := scanSession(r.pool.QueryRow(ctx, sessionSelect+` WHERE s.id = $1`, sessionID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *pgRepository) Events(ctx context.Context, sessionID uuid.UUID, limit int) ([]Event, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, type, severity, occurred_at, details FROM session_events
		WHERE session_id = $1 ORDER BY id DESC LIMIT $2`, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Type, &e.Severity, &e.OccurredAt, &e.Details); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *pgRepository) Extensions(ctx context.Context, sessionID uuid.UUID) ([]Extension, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT x.seconds, x.reason, x.granted_by, u.first_name || ' ' || u.last_name, x.created_at
		FROM session_time_extensions x JOIN users u ON u.id = x.granted_by
		WHERE x.session_id = $1 ORDER BY x.created_at`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Extension{}
	for rows.Next() {
		var e Extension
		if err := rows.Scan(&e.Seconds, &e.Reason, &e.GrantedBy, &e.GrantedName, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

const alertFrom = `
	FROM session_alerts a
	JOIN sessions s ON s.id = a.session_id
	JOIN users u ON u.id = s.student_id
	JOIN exams e ON e.id = a.exam_id`

const alertColumns = `a.id, a.session_id, a.exam_id, e.title, u.first_name || ' ' || u.last_name, a.kind, a.status,
	a.first_at, a.last_at, a.occurrences, a.details, a.acknowledged_by, a.acknowledged_at, a.note`

func scanAlert(row pgx.Row) (Alert, error) {
	var a Alert
	err := row.Scan(&a.ID, &a.SessionID, &a.ExamID, &a.ExamTitle, &a.StudentName, &a.Kind, &a.Status,
		&a.FirstAt, &a.LastAt, &a.Occurrences, &a.Details, &a.AcknowledgedBy, &a.AcknowledgedAt, &a.Note)
	return a, err
}

func (r *pgRepository) Alerts(ctx context.Context, scope Scope, f AlertFilter) ([]Alert, int, error) {
	args := []any{scope.All, scope.OwnerID, scope.ProctorID}
	where := []string{"e.deleted_at IS NULL", scopeCondition(1)}
	add := func(column string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	if f.Status != "" {
		add("a.status", f.Status)
	}
	if f.ExamID != uuid.Nil {
		add("a.exam_id", f.ExamID)
	}
	if f.SessionID != uuid.Nil {
		add("a.session_id", f.SessionID)
	}
	condition := " WHERE " + strings.Join(where, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*)`+alertFrom+condition, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := r.pool.Query(ctx, `SELECT `+alertColumns+alertFrom+condition+
		fmt.Sprintf(` ORDER BY a.last_at DESC, a.id LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Alert{}
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

func (r *pgRepository) Alert(ctx context.Context, id uuid.UUID) (*Alert, error) {
	a, err := scanAlert(r.pool.QueryRow(ctx, `SELECT `+alertColumns+alertFrom+` WHERE a.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// Acknowledge changes nothing for an alert already acknowledged: the first
// person's name and note stand.
func (r *pgRepository) Acknowledge(ctx context.Context, id, by uuid.UUID, note string, ev audit.Event) error {
	return r.audited(ctx, ev, func(tx pgx.Tx) (bool, error) {
		res, err := tx.Exec(ctx, `
			UPDATE session_alerts
			SET status = 'ACKNOWLEDGED', acknowledged_by = $2, acknowledged_at = NOW(), note = NULLIF($3, '')
			WHERE id = $1 AND status = 'OPEN'`, id, by, note)
		return res.RowsAffected() > 0, err
	})
}

func (r *pgRepository) Counts(ctx context.Context, silentSince time.Time) (Summary, error) {
	var s Summary
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE last_seen_at >= $1),
		       COUNT(*) FILTER (WHERE last_seen_at < $1),
		       (SELECT COUNT(*) FROM session_alerts WHERE status = 'OPEN')
		FROM sessions WHERE status = 'IN_PROGRESS'`, silentSince).
		Scan(&s.InProgress, &s.Connected, &s.Disconnected, &s.OpenAlerts)
	return s, err
}
