package session

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestClockAt(t *testing.T) {
	start := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	at := func(d time.Duration) time.Time { return start.Add(d) }
	seen := func(d time.Duration) *time.Time { v := at(d); return &v }
	policy := ClockPolicy{Allowance: 15 * time.Minute, DisconnectAfter: 30 * time.Second}

	tests := []struct {
		name      string
		sess      Session
		policy    ClockPolicy
		now       time.Time
		remaining time.Duration
		paused    bool
		over      string
	}{
		{
			name: "no heartbeat ever is wall-clock time", sess: Session{}, policy: policy,
			now: at(20 * time.Minute), remaining: 40 * time.Minute,
		},
		{
			name: "no allowance is wall-clock time", sess: Session{LastSeenAt: seen(time.Minute)},
			now: at(20 * time.Minute), remaining: 40 * time.Minute,
		},
		{
			name: "a gap of exactly the threshold still runs", sess: Session{LastSeenAt: seen(10 * time.Minute)}, policy: policy,
			now: at(10*time.Minute + 30*time.Second), remaining: 49*time.Minute + 30*time.Second,
		},
		{
			name: "a longer gap pauses from the last heartbeat", sess: Session{LastSeenAt: seen(10 * time.Minute)}, policy: policy,
			now: at(15 * time.Minute), remaining: 50 * time.Minute, paused: true,
		},
		{
			name: "earlier gaps stay forgiven", sess: Session{LastSeenAt: seen(20 * time.Minute), OfflineSeconds: 300}, policy: policy,
			now: at(20 * time.Minute), remaining: 45 * time.Minute,
		},
		{
			name: "past the allowance", sess: Session{LastSeenAt: seen(10 * time.Minute), OfflineSeconds: 60}, policy: policy,
			now: at(25 * time.Minute), over: ReasonOfflineAllowance,
		},
		{
			name: "exactly the allowance is allowed", sess: Session{LastSeenAt: seen(10 * time.Minute)}, policy: policy,
			now: at(25 * time.Minute), remaining: 50 * time.Minute, paused: true,
		},
		{
			name: "added time counts", sess: Session{ExtraSeconds: 600}, policy: policy,
			now: at(65 * time.Minute), remaining: 5 * time.Minute,
		},
		{
			name: "time up", sess: Session{}, policy: policy,
			now: at(time.Hour + time.Second), over: ReasonTimeUp,
		},
		{
			name: "the cut-off is not moved by disconnection",
			sess: Session{LastSeenAt: seen(2 * time.Hour), OfflineSeconds: 2 * 3600},
			// An allowance longer than the exam itself.
			policy: ClockPolicy{Allowance: 3 * time.Hour},
			now:    at(2*time.Hour + time.Second), over: ReasonCutOff,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sess := tc.sess
			sess.StartedAt = start
			c := ClockAt(&sess, 60, tc.policy, tc.now)
			assert.Equal(t, tc.over, c.Over)
			assert.Equal(t, tc.paused, c.Paused)
			assert.Equal(t, tc.remaining, c.Remaining)
		})
	}

	assert.False(t, ClockAt(&Session{StartedAt: start}, 0, policy, at(100*time.Hour)).Timed, "an untimed exam never ends")
}
