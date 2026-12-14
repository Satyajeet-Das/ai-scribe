package voice

import (
	"testing"
)

func TestSessionChanged_SendsTheNewState(t *testing.T) {
	h := newHarness(t)
	c, _ := h.connect()

	h.svc.SessionChanged(h.sessionID, "time_extended")

	state := decode[SessionState](t, c.until(TypeSessionState))
	if state.Reason != "time_extended" || state.RemainingSeconds == nil {
		t.Fatalf("unexpected state: %+v", state)
	}
}
