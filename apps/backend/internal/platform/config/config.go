package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/go-playground/validator/v10"
	_ "github.com/joho/godotenv/autoload"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/v2"
	"github.com/rs/zerolog"
)

type Config struct {
	Primary       Primary              `koanf:"primary" validate:"required"`
	Server        ServerConfig         `koanf:"server" validate:"required"`
	Database      DatabaseConfig       `koanf:"database" validate:"required"`
	Auth          AuthConfig           `koanf:"auth" validate:"required"`
	Redis         RedisConfig          `koanf:"redis" validate:"required"`
	Integration   IntegrationConfig    `koanf:"integration"`
	Voice         VoiceConfig          `koanf:"voice"`
	Recording     RecordingConfig      `koanf:"recording"`
	Documents     DocumentsConfig      `koanf:"documents"`
	Monitoring    MonitoringConfig     `koanf:"monitoring"`
	Observability *ObservabilityConfig `koanf:"observability"`
}

type Primary struct {
	Env string `koanf:"env" validate:"required"`
}

type ServerConfig struct {
	Port               string   `koanf:"port" validate:"required"`
	ReadTimeout        int      `koanf:"read_timeout" validate:"required"`
	WriteTimeout       int      `koanf:"write_timeout" validate:"required"`
	IdleTimeout        int      `koanf:"idle_timeout" validate:"required"`
	CORSAllowedOrigins []string `koanf:"cors_allowed_origins" validate:"required"`
}

type DatabaseConfig struct {
	Host            string `koanf:"host" validate:"required"`
	Port            int    `koanf:"port" validate:"required"`
	User            string `koanf:"user" validate:"required"`
	Password        string `koanf:"password"`
	Name            string `koanf:"name" validate:"required"`
	SSLMode         string `koanf:"ssl_mode" validate:"required"`
	MaxOpenConns    int    `koanf:"max_open_conns" validate:"required"`
	MaxIdleConns    int    `koanf:"max_idle_conns" validate:"required"`
	ConnMaxLifetime int    `koanf:"conn_max_lifetime" validate:"required"`
	ConnMaxIdleTime int    `koanf:"conn_max_idle_time" validate:"required"`
}

type RedisConfig struct {
	Address string `koanf:"address" validate:"required"`
}

type IntegrationConfig struct {
	ResendAPIKey string `koanf:"resend_api_key"`
}

type AuthConfig struct {
	SecretKey            string `koanf:"secret_key" validate:"required"`
	AccessTokenDuration  int    `koanf:"access_token_duration"`
	RefreshTokenDuration int    `koanf:"refresh_token_duration"`
	Issuer               string `koanf:"issuer"`
}

// splitList turns what the environment gave for a list setting into a list:
// entries are split on commas, trimmed, and blank ones dropped. The loader
// does none of this itself, so "a,b" arrives as one entry and an empty
// variable as a list holding one empty string.
func splitList(in []string) []string {
	var out []string
	for _, v := range in {
		for _, part := range strings.Split(v, ",") {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func LoadConfig() (*Config, error) {
	logger := zerolog.New(zerolog.ConsoleWriter{Out: os.Stderr}).With().Timestamp().Logger()

	k := koanf.New(".")

	// First load legacy BOILERPLATE_ variables if any exist
	_ = k.Load(env.Provider("BOILERPLATE_", ".", func(s string) string {
		return strings.ToLower(strings.TrimPrefix(s, "BOILERPLATE_"))
	}), nil)

	// Then overlay with SCRIBE_ variables
	err := k.Load(env.Provider("SCRIBE_", ".", func(s string) string {
		return strings.ToLower(strings.TrimPrefix(s, "SCRIBE_"))
	}), nil)
	if err != nil {
		logger.Error().Err(err).Msg("could not load env variables")
		return nil, fmt.Errorf("loading env variables: %w", err)
	}

	mainConfig := &Config{}

	if err := k.Unmarshal("", mainConfig); err != nil {
		logger.Error().Err(err).Msg("could not unmarshal config")
		return nil, fmt.Errorf("unmarshaling config: %w", err)
	}

	validate := validator.New()
	if err := validate.Struct(mainConfig); err != nil {
		logger.Error().Err(err).Msg("config validation failed")
		return nil, fmt.Errorf("validating config: %w", err)
	}

	// An empty variable (SCRIBE_VOICE.ALLOWED_ORIGINS="", as .env.example ships
	// it) loads as a list holding one empty string, not an empty list. Left as
	// it is, "empty means use the CORS list" never applied and the WebSocket
	// accepted no origin at all.
	mainConfig.Voice.AllowedOrigins = splitList(mainConfig.Voice.AllowedOrigins)
	mainConfig.Server.CORSAllowedOrigins = splitList(mainConfig.Server.CORSAllowedOrigins)

	// The voice pipeline is on unless explicitly disabled.
	if !k.Exists("voice.enabled") {
		mainConfig.Voice.Enabled = true
	}
	mainConfig.Voice.ApplyDefaults()
	if err := mainConfig.Voice.Validate(); err != nil {
		logger.Error().Err(err).Msg("invalid voice config")
		return nil, fmt.Errorf("validating voice config: %w", err)
	}

	mainConfig.Recording.ApplyDefaults()
	if err := mainConfig.Recording.Validate(); err != nil {
		logger.Error().Err(err).Msg("invalid recording config")
		return nil, fmt.Errorf("validating recording config: %w", err)
	}
	if err := mainConfig.Recording.ValidateForEnvironment(mainConfig.Primary.Env); err != nil {
		logger.Error().Err(err).Msg("invalid recording config for this environment")
		return nil, fmt.Errorf("validating recording config: %w", err)
	}

	mainConfig.Documents.ApplyDefaults()
	if err := mainConfig.Documents.Validate(); err != nil {
		logger.Error().Err(err).Msg("invalid documents config")
		return nil, fmt.Errorf("validating documents config: %w", err)
	}
	if err := mainConfig.Documents.ValidateForEnvironment(mainConfig.Primary.Env); err != nil {
		logger.Error().Err(err).Msg("invalid documents config for this environment")
		return nil, fmt.Errorf("validating documents config: %w", err)
	}

	mainConfig.Monitoring.ApplyDefaults()
	if err := mainConfig.Monitoring.Validate(); err != nil {
		logger.Error().Err(err).Msg("invalid monitoring config")
		return nil, fmt.Errorf("validating monitoring config: %w", err)
	}

	if mainConfig.Observability == nil {
		mainConfig.Observability = DefaultObservabilityConfig()
	}

	if mainConfig.Observability.ServiceName == "" {
		mainConfig.Observability.ServiceName = "ai-scribe"
	}
	mainConfig.Observability.Environment = mainConfig.Primary.Env

	if err := mainConfig.Observability.Validate(); err != nil {
		logger.Error().Err(err).Msg("invalid observability config")
		return nil, fmt.Errorf("validating observability config: %w", err)
	}

	return mainConfig, nil
}
