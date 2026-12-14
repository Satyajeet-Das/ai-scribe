-- Migration 010: fair exam timer (pause on disconnect), proctoring and monitoring.
--
-- A session's time is worked out from started_at, plus time added by staff
-- (extra_seconds), plus disconnected time forgiven up to the exam's allowance.
-- See internal/session/clock.go.

-- How many seconds of disconnection, in total, pause a student's clock. Zero,
-- the default, keeps the exam on wall-clock time.
ALTER TABLE exams
    ADD COLUMN IF NOT EXISTS disconnect_grace_seconds INT NOT NULL DEFAULT 0
        CHECK (disconnect_grace_seconds BETWEEN 0 AND 3600);

ALTER TABLE sessions
    -- NULL until the exam room sends its first heartbeat. Such a session is on
    -- wall-clock time and is never treated as disconnected.
    ADD COLUMN IF NOT EXISTS last_seen_at TIMESTAMPTZ,
    -- Set while the session is known to be disconnected.
    ADD COLUMN IF NOT EXISTS disconnected_since TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS offline_seconds INT NOT NULL DEFAULT 0 CHECK (offline_seconds >= 0),
    ADD COLUMN IF NOT EXISTS disconnect_count INT NOT NULL DEFAULT 0 CHECK (disconnect_count >= 0),
    ADD COLUMN IF NOT EXISTS extra_seconds INT NOT NULL DEFAULT 0 CHECK (extra_seconds >= 0),
    ADD COLUMN IF NOT EXISTS client_id VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS last_ip INET,
    -- Why the session expired; empty otherwise.
    ADD COLUMN IF NOT EXISTS end_reason VARCHAR(30) NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_sessions_in_progress ON sessions (last_seen_at) WHERE status = 'IN_PROGRESS';

-- Which proctors may watch which exams. A proctor sees nothing else.
CREATE TABLE IF NOT EXISTS exam_proctors (
    exam_id UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    proctor_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    assigned_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (exam_id, proctor_id)
);

CREATE INDEX IF NOT EXISTS idx_exam_proctors_proctor ON exam_proctors (proctor_id);

-- Append-only timeline of technical events in a session. It never holds answers,
-- transcripts or question text.
CREATE TABLE IF NOT EXISTS session_events (
    id BIGSERIAL PRIMARY KEY,
    session_id UUID NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    exam_id UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    type VARCHAR(40) NOT NULL,
    severity VARCHAR(10) NOT NULL DEFAULT 'INFO' CHECK (severity IN ('INFO', 'WARNING')),
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    details JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS idx_session_events_session ON session_events (session_id, id);

-- Something a person should look at. Repeats of the same kind are counted on the
-- one open alert rather than added again.
CREATE TABLE IF NOT EXISTS session_alerts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id UUID NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    exam_id UUID NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    kind VARCHAR(40) NOT NULL,
    status VARCHAR(12) NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'ACKNOWLEDGED')),
    first_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    occurrences INT NOT NULL DEFAULT 1 CHECK (occurrences >= 1),
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    acknowledged_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    acknowledged_at TIMESTAMPTZ,
    note TEXT CHECK (note IS NULL OR char_length(note) <= 500)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_session_alert_open ON session_alerts (session_id, kind) WHERE status = 'OPEN';
CREATE INDEX IF NOT EXISTS idx_session_alerts_exam ON session_alerts (exam_id, status, last_at DESC);

-- Time added to a running session, and why.
CREATE TABLE IF NOT EXISTS session_time_extensions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id UUID NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    seconds INT NOT NULL CHECK (seconds > 0),
    reason TEXT NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 3 AND 500),
    granted_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    granted_role VARCHAR(50) NOT NULL DEFAULT '',
    -- The client's ID for this grant, so a retried request adds no more time.
    request_id UUID NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_session_time_extensions_session ON session_time_extensions (session_id, created_at);

-- When any server instance was last known to be running, so that an outage of the
-- whole service is not charged to students.
CREATE TABLE IF NOT EXISTS server_beats (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    last_alive_at TIMESTAMPTZ NOT NULL
);

---- create above / drop below ----

DROP TABLE IF EXISTS server_beats;
DROP TABLE IF EXISTS session_time_extensions;
DROP TABLE IF EXISTS session_alerts;
DROP TABLE IF EXISTS session_events;
DROP TABLE IF EXISTS exam_proctors;
DROP INDEX IF EXISTS idx_sessions_in_progress;
ALTER TABLE sessions
    DROP COLUMN IF EXISTS last_seen_at,
    DROP COLUMN IF EXISTS disconnected_since,
    DROP COLUMN IF EXISTS offline_seconds,
    DROP COLUMN IF EXISTS disconnect_count,
    DROP COLUMN IF EXISTS extra_seconds,
    DROP COLUMN IF EXISTS client_id,
    DROP COLUMN IF EXISTS last_ip,
    DROP COLUMN IF EXISTS end_reason;
ALTER TABLE exams DROP COLUMN IF EXISTS disconnect_grace_seconds;
