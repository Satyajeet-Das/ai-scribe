package monitoring

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/Satyajeet-Das/ai-scribe/internal/session"
)

func TestEvaluate(t *testing.T) {
	now := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	kinds := func(kind session.ObservationKind, failures int, details map[string]any) []string {
		var out []string
		for _, r := range Evaluate(session.Observation{Kind: kind, Details: details}, failures, DefaultThresholds(), now) {
			out = append(out, r.Kind)
		}
		return out
	}

	assert.Empty(t, kinds(session.ObservedDisconnected, 0, map[string]any{"disconnectCount": 2}))
	assert.Equal(t, []string{AlertRepeatedDisconnects}, kinds(session.ObservedDisconnected, 0, map[string]any{"disconnectCount": 3}))

	assert.Empty(t, kinds(session.ObservedStillOffline, 0, map[string]any{"gapSeconds": 119, "offlineSeconds": 719, "allowanceSeconds": 900}))
	assert.Equal(t, []string{AlertLongOffline, AlertAllowanceLow},
		kinds(session.ObservedStillOffline, 0, map[string]any{"gapSeconds": 120, "offlineSeconds": 720, "allowanceSeconds": 900}))
	assert.Empty(t, kinds(session.ObservedReconnected, 0, map[string]any{"offlineSeconds": 90}), "no allowance, no allowance alert")

	assert.Empty(t, kinds(session.ObservedSpeechFailed, 2, nil))
	assert.Equal(t, []string{AlertSpeechFailures}, kinds(session.ObservedSpeechFailed, 3, nil))

	assert.Equal(t, []string{AlertExpiredOffline}, kinds(session.ObservedExpired, 0, map[string]any{"reason": session.ReasonOfflineAllowance}))
	assert.Empty(t, kinds(session.ObservedExpired, 0, map[string]any{"reason": session.ReasonTimeUp}))
	assert.Empty(t, kinds(session.ObservedTabHidden, 0, nil), "browser signals never alert")
}
