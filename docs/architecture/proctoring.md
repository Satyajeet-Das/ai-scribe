# Proctoring, monitoring and the fair exam timer

## 1. The clock

`internal/session/clock.go` is the only place a session's time is worked out.

- Deadline = start + duration + extra time + forgiven offline time.
- It never passes start + 2 × duration + extra time (the hard cut-off).
- A gap of more than `disconnect_after` (30 s) since the last heartbeat is offline time. The clock is paused during it.
- Offline time is forgiven up to the exam's `disconnectGraceSeconds`. More than that expires the session (`OFFLINE_ALLOWANCE`).
- `disconnectGraceSeconds = 0` (the default), or a session that never sent a heartbeat, runs on wall-clock time.

The allowance is set on the exam (0 to 3600 seconds) and locked once published.

Only the heartbeat starts tracking. Saving an answer, navigating, submitting and rejoining close a gap for a session already tracked. Reading a session does not, because the voice connection does that on its own.

Each gap is added by one `UPDATE` with the row locked, so concurrent requests count it once.

### Background sweep

Every `sweep_interval` (10 s) the server marks silent sessions disconnected and expires those out of time or allowance. This replaces the never-enqueued asynq expiry task.

### Service outage

Each sweep records that the server is running. At startup, if no instance was running for longer than `disconnect_after`, the outage is added as extra time to heartbeating sessions of exams with an allowance, and is not counted against the allowance.

## 2. What the exam room must do

The exam room does this in `apps/frontend` (`hooks/use-heartbeat.ts` and `hooks/use-exam-connection.ts`). The pause works only for a room that sends heartbeats.

- `POST /api/v1/sessions/{id}/heartbeat` every `intervalSeconds` (15 s) with `{ "clientId": "...", "signals": [] }`.
  - `clientId` identifies the tab and must survive a reload (`sessionStorage`), or a reload looks like a second client.
  - `signals` may hold `tab_hidden`, `tab_visible`, `online`, `offline`. They are recorded only.
  - Send one immediately when the connection returns. A `409` means the session has ended.
- Set the countdown from `remainingSeconds` in each response. `paused`, `allowanceRemainingSeconds` and `extraSeconds` say what to announce.
- While offline, stop the countdown and announce it with `aria-live="assertive"`.
- On the voice socket, an unasked `session.state` with `reason: "time_extended"` means time was added: update the countdown and announce it.

## 3. Who can see what

| Role | Exams |
|---|---|
| Administrator | All |
| Teacher | Their own |
| Proctor | Only those they are assigned to |

Anything else answers 404. Monitoring never returns answers, transcripts or question text; its queries do not select them.

PROCTOR and ADMIN accounts are created by an administrator (`POST /api/v1/admin/users`). Public registration gives out only STUDENT and TEACHER.

## 4. Endpoints (under `/api/v1`)

| Route | Purpose |
|---|---|
| `GET/POST /exams/{exam_id}/proctors`, `DELETE .../{proctor_id}` | Assign proctors (owner or administrator) |
| `GET /monitoring/exams` | Watchable exams with live counts |
| `GET /monitoring/exams/{exam_id}/sessions?state=&search=&limit=&offset=` | Connection, progress and time per session |
| `GET /monitoring/sessions/{id}` | One session with timeline, alerts and extensions |
| `GET /monitoring/alerts?status=&examId=` | Alerts |
| `POST /monitoring/alerts/{id}/acknowledge` | `{ "note": "" }` |
| `POST /monitoring/sessions/{id}/extra-time` | `{ "minutes", "reason", "requestId" }` |
| `GET /monitoring/summary` | Service-wide counts (administrator) |

Dashboards poll (every 10 s while the tab is visible); there is no push channel. The screens are under `/monitoring`; proctor assignment is on the exam's page and staff accounts are under `/admin/users`.

Extra time is for sessions in progress only. It is written and audited in one transaction, and a repeated `requestId` adds nothing. It does not revive an expired session.

## 5. Events and alerts

`session_events` is an append-only timeline: start, submit, expiry, disconnect, reconnect, second client, address change, added time, outage credit, voice connections, speech failures and browser signals. A failed write is logged and never blocks the exam.

| Alert | Raised when (defaults) |
|---|---|
| `REPEATED_DISCONNECTS` | 3 or more disconnections |
| `LONG_OFFLINE` | Offline for 2 minutes |
| `ALLOWANCE_NEARLY_SPENT` | 80% of the allowance used |
| `SECOND_CLIENT` | Another tab while the first was connected |
| `IP_CHANGED` | The client address changed |
| `SPEECH_FAILURES` | 3 speech failures in 5 minutes |
| `EXPIRED_OFFLINE` | Expired by exceeding the allowance |

Settings: `SCRIBE_MONITORING.*`, see `apps/backend/.env.example`.

## 6. Known limits

- A student can block heartbeats while a question is on screen and gain up to the allowance. It is bounded, recorded and alerted.
- An expired session cannot be revived.
- IP addresses are kept with events, with no automatic retention limit.
- Live voice notification and `voiceConnections` cover one server instance. Others pick up a change within a minute.
