package monitoring

import (
	"time"

	"github.com/Satyajeet-Das/ai-scribe/internal/session"
)

// Thresholds are when a session is flagged.
type Thresholds struct {
	Disconnects      int
	LongOffline      time.Duration
	AllowancePercent int
	SpeechFailures   int
	SpeechWindow     time.Duration
}

// DefaultThresholds are used where none are configured.
func DefaultThresholds() Thresholds {
	return Thresholds{
		Disconnects: 3, LongOffline: 2 * time.Minute, AllowancePercent: 80,
		SpeechFailures: 3, SpeechWindow: 5 * time.Minute,
	}
}

// Raise asks for an alert.
type Raise struct {
	Kind string
	// OnceSince, when not nil, raises nothing if an alert of this kind, open or
	// acknowledged, was already raised at or after it. It stops a condition that
	// is merely still true from being raised again on every sweep.
	OnceSince *time.Time
}

// Severity of a timeline entry.
func severity(kind session.ObservationKind) string {
	switch kind {
	case session.ObservedDisconnected, session.ObservedSecondClient, session.ObservedIPChanged,
		session.ObservedExpired, session.ObservedSpeechFailed:
		return "WARNING"
	}
	return "INFO"
}

// Evaluate says which alerts an observation calls for. speechFailures is how
// many speech failures the session has had within the window, including this
// one, and matters only for a speech failure.
func Evaluate(o session.Observation, speechFailures int, t Thresholds, now time.Time) []Raise {
	var out []Raise
	number := func(key string) int {
		v, _ := o.Details[key].(int)
		return v
	}
	always := time.Time{}

	switch o.Kind {
	case session.ObservedDisconnected:
		if number("disconnectCount") >= t.Disconnects {
			out = append(out, Raise{Kind: AlertRepeatedDisconnects})
		}
	case session.ObservedStillOffline, session.ObservedReconnected:
		if gap := time.Duration(number("gapSeconds")) * time.Second; gap >= t.LongOffline {
			began := now.Add(-gap)
			out = append(out, Raise{Kind: AlertLongOffline, OnceSince: &began})
		}
		if allowance := number("allowanceSeconds"); allowance > 0 && number("offlineSeconds")*100 >= allowance*t.AllowancePercent {
			out = append(out, Raise{Kind: AlertAllowanceLow, OnceSince: &always})
		}
	case session.ObservedSecondClient:
		out = append(out, Raise{Kind: AlertSecondClient})
	case session.ObservedIPChanged:
		out = append(out, Raise{Kind: AlertIPChanged})
	case session.ObservedSpeechFailed:
		if speechFailures >= t.SpeechFailures {
			since := now.Add(-t.SpeechWindow)
			out = append(out, Raise{Kind: AlertSpeechFailures, OnceSince: &since})
		}
	case session.ObservedExpired:
		if o.Details["reason"] == session.ReasonOfflineAllowance {
			out = append(out, Raise{Kind: AlertExpiredOffline})
		}
	}
	return out
}
