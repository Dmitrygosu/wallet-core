package config_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Dmitrygosu/wallet-core/internal/config"
)

func TestValidate(t *testing.T) {
	valid := config.Config{
		Postgres: config.PostgresConfig{URL: "postgres://localhost/wallet"},
		Auth:     config.AuthConfig{JWTSecret: strings.Repeat("x", config.MinJWTSecretLength), Audience: "wallet-core"},
	}
	require.NoError(t, valid.Validate())

	broken := config.Config{Auth: config.AuthConfig{JWTSecret: "short"}}
	err := broken.Validate()
	require.Error(t, err)
	for _, want := range []string{"DB_URL", "JWT_SECRET", "JWT_AUDIENCE"} {
		assert.Contains(t, err.Error(), want)
	}
}
