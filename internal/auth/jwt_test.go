package auth_test

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Dmitrygosu/wallet-core/internal/auth"
)

var (
	secret   = []byte("test-secret-that-is-long-enough-32b")
	audience = "wallet-core"
)

func sign(t *testing.T, method jwt.SigningMethod, key any, claims jwt.Claims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, claims).SignedString(key)
	require.NoError(t, err)
	return token
}

func validClaims(subject string) jwt.RegisteredClaims {
	return jwt.RegisteredClaims{
		Subject:   subject,
		Audience:  jwt.ClaimStrings{audience},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}
}

func TestVerify_AcceptsIssuedToken(t *testing.T) {
	owner := uuid.New()
	token, err := auth.Issue(secret, audience, owner, time.Minute)
	require.NoError(t, err)

	got, err := auth.NewVerifier(secret, audience).Verify(token)

	require.NoError(t, err)
	assert.Equal(t, owner, got)
}

func TestVerify_RejectsUntrustedTokens(t *testing.T) {
	owner := uuid.NewString()
	expired := validClaims(owner)
	expired.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Hour))
	noExpiry := validClaims(owner)
	noExpiry.ExpiresAt = nil
	otherAudience := validClaims(owner)
	otherAudience.Audience = jwt.ClaimStrings{"another-service"}

	tests := map[string]string{
		"garbage":          "not-a-jwt",
		"wrong secret":     sign(t, jwt.SigningMethodHS256, []byte("some-other-secret-of-32-bytes!!!"), validClaims(owner)),
		"alg none":         sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, validClaims(owner)),
		"unexpected alg":   sign(t, jwt.SigningMethodHS512, secret, validClaims(owner)),
		"expired":          sign(t, jwt.SigningMethodHS256, secret, expired),
		"no expiry":        sign(t, jwt.SigningMethodHS256, secret, noExpiry),
		"wrong audience":   sign(t, jwt.SigningMethodHS256, secret, otherAudience),
		"subject not uuid": sign(t, jwt.SigningMethodHS256, secret, validClaims("alice")),
		"empty subject":    sign(t, jwt.SigningMethodHS256, secret, validClaims("")),
	}
	verifier := auth.NewVerifier(secret, audience)
	for name, token := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := verifier.Verify(token)
			require.ErrorIs(t, err, auth.ErrInvalidToken)
		})
	}
}
