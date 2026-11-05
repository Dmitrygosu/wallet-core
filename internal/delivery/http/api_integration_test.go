package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Dmitrygosu/wallet-core/internal/app/walletservice"
	"github.com/Dmitrygosu/wallet-core/internal/auth"
	"github.com/Dmitrygosu/wallet-core/internal/bootstrap"
	delivery "github.com/Dmitrygosu/wallet-core/internal/delivery/http"
)

// TestAPI_NegativeTransferCannotDrainAWallet replays, end to end, the attack
// that used to work: a transfer of a negative amount from the attacker's
// wallet to the victim's one.
func TestAPI_NegativeTransferCannotDrainAWallet(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, bootstrap.Migrate(ctx, pool))

	gin.SetMode(gin.TestMode)
	r := gin.New()
	verifier := auth.NewVerifier([]byte(testSecret), testAudience)
	delivery.NewHandler(walletservice.New(pool)).RegisterRoutes(r, delivery.AuthMiddleware(verifier))

	victim, attacker := tokenFor(t, uuid.New()), tokenFor(t, uuid.New())
	victimWallet := createWallet(t, r, victim)
	attackerWallet := createWallet(t, r, attacker)

	rec := call(r, http.MethodPost, "/api/v1/wallets/deposit", victim,
		`{"wallet_id":"`+victimWallet+`","amount":"100.00","currency":"USD"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = call(r, http.MethodPost, "/api/v1/transfers", attacker,
		`{"from_wallet_id":"`+attackerWallet+`","to_wallet_id":"`+victimWallet+`","amount":"-100","currency":"USD"}`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "invalid_amount", decodeError(t, rec).Error.Code)

	rec = call(r, http.MethodPost, "/api/v1/transfers", attacker,
		`{"from_wallet_id":"`+victimWallet+`","to_wallet_id":"`+attackerWallet+`","amount":"100","currency":"USD"}`)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	assert.Equal(t, "100.00", balance(t, r, victim, victimWallet))
	assert.Equal(t, "0.00", balance(t, r, attacker, attackerWallet))
}

func createWallet(t *testing.T, r http.Handler, token string) string {
	t.Helper()
	rec := call(r, http.MethodPost, "/api/v1/wallets", token, `{"currency":"USD"}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var body struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.ID
}

func balance(t *testing.T, r http.Handler, token, walletID string) string {
	t.Helper()
	rec := call(r, http.MethodGet, "/api/v1/wallets/"+walletID, token, ``)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Balance string `json:"balance"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Balance
}
