package config

import (
	"errors"
	"fmt"

	"github.com/spf13/viper"
)

// MinJWTSecretLength is the minimum HMAC key size accepted for HS256 (RFC 7518, 3.2).
const MinJWTSecretLength = 32

type Config struct {
	App      AppConfig      `mapstructure:"APP"`
	HTTP     HTTPConfig     `mapstructure:"HTTP"`
	Postgres PostgresConfig `mapstructure:"POSTGRES"`
	Logger   LoggerConfig   `mapstructure:"LOGGER"`
	Auth     AuthConfig     `mapstructure:"AUTH"`
}

type AppConfig struct {
	Name    string `mapstructure:"NAME"`
	Version string `mapstructure:"VERSION"`
}

type HTTPConfig struct {
	Port string `mapstructure:"PORT"`
}

type PostgresConfig struct {
	URL string `mapstructure:"URL"`
}

type LoggerConfig struct {
	Level string `mapstructure:"LEVEL"`
}

type AuthConfig struct {
	JWTSecret string `mapstructure:"JWT_SECRET"`
	Audience  string `mapstructure:"AUDIENCE"`
}

// Load reads the configuration from the environment (and an optional
// config.yaml) and validates it.
func Load() (*Config, error) {
	viper.SetDefault("APP.NAME", "wallet-core")
	viper.SetDefault("APP.VERSION", "1.0.0")
	viper.SetDefault("HTTP.PORT", "8080")
	viper.SetDefault("LOGGER.LEVEL", "info")
	viper.SetDefault("AUTH.AUDIENCE", "wallet-core")

	viper.AutomaticEnv()

	envBindings := map[string]string{
		"POSTGRES.URL":    "DB_URL",
		"HTTP.PORT":       "HTTP_PORT",
		"LOGGER.LEVEL":    "LOGGER_LEVEL",
		"AUTH.JWT_SECRET": "JWT_SECRET",
		"AUTH.AUDIENCE":   "JWT_AUDIENCE",
	}
	for key, env := range envBindings {
		if err := viper.BindEnv(key, env); err != nil {
			return nil, fmt.Errorf("config: bind %s: %w", env, err)
		}
	}

	viper.AddConfigPath(".")
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")

	var notFound viper.ConfigFileNotFoundError
	if err := viper.ReadInConfig(); err != nil && !errors.As(err, &notFound) {
		return nil, fmt.Errorf("config: read config.yaml: %w", err)
	}

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("config: unmarshal: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	return &cfg, nil
}

// Validate reports every missing or unsafe setting at once.
func (c *Config) Validate() error {
	var errs []error
	if c.Postgres.URL == "" {
		errs = append(errs, errors.New("DB_URL is required"))
	}
	if len(c.Auth.JWTSecret) < MinJWTSecretLength {
		errs = append(errs, fmt.Errorf("JWT_SECRET must be at least %d bytes", MinJWTSecretLength))
	}
	if c.Auth.Audience == "" {
		errs = append(errs, errors.New("JWT_AUDIENCE must not be empty"))
	}
	return errors.Join(errs...)
}
