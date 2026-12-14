package config

import (
	"fmt"
	"time"
)

// MonitoringConfig controls the exam room heartbeat, the sweep that acts on it,
// and when staff are alerted. Whether a particular exam's clock pauses on
// disconnection is that exam's own setting, not this one.
type MonitoringConfig struct {
	// HeartbeatInterval is how often the exam room is told to report.
	HeartbeatInterval time.Duration `koanf:"heartbeat_interval"`
	// DisconnectAfter is the silence that counts as a disconnection.
	DisconnectAfter time.Duration `koanf:"disconnect_after"`
	// SweepInterval is how often silent and overdue sessions are looked for.
	SweepInterval time.Duration `koanf:"sweep_interval"`
	// MaxExtensionMinutes bounds one grant of extra time, and MaxTotalMinutes
	// all grants to one session.
	MaxExtensionMinutes int `koanf:"max_extension_minutes"`
	MaxTotalMinutes     int `koanf:"max_total_minutes"`

	Alerts MonitoringAlertConfig `koanf:"alerts"`
}

// MonitoringAlertConfig is when a session is flagged for a person to look at.
type MonitoringAlertConfig struct {
	Disconnects      int           `koanf:"disconnects"`
	LongOffline      time.Duration `koanf:"long_offline"`
	AllowancePercent int           `koanf:"allowance_percent"`
	VoiceFailures    int           `koanf:"voice_failures"`
	VoiceWindow      time.Duration `koanf:"voice_window"`
}

// ApplyDefaults fills every unset field.
func (m *MonitoringConfig) ApplyDefaults() {
	setDur(&m.HeartbeatInterval, 15*time.Second)
	setDur(&m.DisconnectAfter, 30*time.Second)
	setDur(&m.SweepInterval, 10*time.Second)
	setInt(&m.MaxExtensionMinutes, 60)
	setInt(&m.MaxTotalMinutes, 240)
	setInt(&m.Alerts.Disconnects, 3)
	setDur(&m.Alerts.LongOffline, 2*time.Minute)
	setInt(&m.Alerts.AllowancePercent, 80)
	setInt(&m.Alerts.VoiceFailures, 3)
	setDur(&m.Alerts.VoiceWindow, 5*time.Minute)
}

// Validate rejects settings under which connected students would look
// disconnected, or an outage of the service would go unnoticed.
func (m *MonitoringConfig) Validate() error {
	if m.HeartbeatInterval < 5*time.Second {
		return fmt.Errorf("monitoring.heartbeat_interval must be at least 5s")
	}
	// One lost heartbeat must not count as a disconnection.
	if m.DisconnectAfter < 2*m.HeartbeatInterval {
		return fmt.Errorf("monitoring.disconnect_after must be at least twice monitoring.heartbeat_interval")
	}
	if m.SweepInterval < time.Second || m.SweepInterval >= m.DisconnectAfter {
		return fmt.Errorf("monitoring.sweep_interval must be at least 1s and shorter than monitoring.disconnect_after")
	}
	if m.MaxExtensionMinutes < 1 || m.MaxTotalMinutes < m.MaxExtensionMinutes {
		return fmt.Errorf("monitoring.max_total_minutes must be at least monitoring.max_extension_minutes, which must be positive")
	}
	if m.Alerts.AllowancePercent < 1 || m.Alerts.AllowancePercent > 100 {
		return fmt.Errorf("monitoring.alerts.allowance_percent must be between 1 and 100")
	}
	return nil
}
