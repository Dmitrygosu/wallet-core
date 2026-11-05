// Package auth verifies the bearer tokens that identify wallet owners.
//
// The service does not issue tokens in production: an identity provider signs
// them and wallet-core only checks the signature, expiry and audience.
package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// ErrInvalidToken is returned for any token that cannot be trusted.
var ErrInvalidToken = errors.New("invalid token")

// clockSkew tolerates small clock differences between the issuer and this service.
const clockSkew = 30 * time.Second

// Verifier validates HS256 tokens issued for this service.
type Verifier struct {
	secret   []byte
	audience string
}

func NewVerifier(secret []byte, audience string) *Verifier {
	return &Verifier{secret: secret, audience: audience}
}

// Verify checks the signature, algorithm, expiry and audience of a token and
// returns the wallet owner id carried in its "sub" claim.
func (v *Verifier) Verify(token string) (uuid.UUID, error) {
	claims := &jwt.RegisteredClaims{}
	_, err := jwt.ParseWithClaims(token, claims,
		func(*jwt.Token) (any, error) { return v.secret, nil },
		// Pinning the algorithm rules out "alg: none" and algorithm confusion.
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithAudience(v.audience),
		jwt.WithLeeway(clockSkew),
	)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}

	ownerID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}
	return ownerID, nil
}

// Issue signs a short-lived token for ownerID. It is meant for local
// development (cmd/devtoken) and tests.
func Issue(secret []byte, audience string, ownerID uuid.UUID, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   ownerID.String(),
		Audience:  jwt.ClaimStrings{audience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
}
