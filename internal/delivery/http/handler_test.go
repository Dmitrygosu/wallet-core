package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Dmitrygosu/wallet-core/internal/app/walletservice"
	"github.com/Dmitrygosu/wallet-core/internal/auth"
	delivery "github.com/Dmitrygosu/wallet-core/internal/delivery/http"
	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/wallet"
)

const (
	testSecret   = "handler-test-secret-of-32-bytes!!"
	testAudience = "wallet-core"
)

// fakeService records the commands it receives and returns preset results.
type fakeService struct {
	err          error
	wallet       *wallet.Wallet
	result       walletservice.Result
	lastCreate   walletservice.CreateWalletDTO
	lastDeposit  walletservice.DepositDTO
	lastTransfer walletservice.TransferDTO
	lastGetOwner uuid.UUID
	calls        int
}

func (f *fakeService) CreateWallet(_ context.Context, cmd walletservice.CreateWalletDTO) (*wallet.Wallet, error) {
	f.calls++
	f.lastCreate = cmd
	if f.err != nil {
		return nil, f.err
	}
	return wallet.New(cmd.OwnerID, cmd.Currency), nil
}

func (f *fakeService) GetWallet(_ context.Context, ownerID, _ uuid.UUID) (*wallet.Wallet, error) {
	f.calls++
	f.lastGetOwner = ownerID
	return f.wallet, f.err
}

func (f *fakeService) Deposit(_ context.Context, cmd walletservice.DepositDTO) (walletservice.Result, error) {
	f.calls++
	f.lastDeposit = cmd
	return f.result, f.err
}

func (f *fakeService) Transfer(_ context.Context, cmd walletservice.TransferDTO) (walletservice.Result, error) {
	f.calls++
	f.lastTransfer = cmd
	return f.result, f.err
}

func newRouter(svc delivery.WalletService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	verifier := auth.NewVerifier([]byte(testSecret), testAudience)
	delivery.NewHandler(svc).RegisterRoutes(r, delivery.AuthMiddleware(verifier))
	return r
}

func tokenFor(t *testing.T, owner uuid.UUID) string {
	t.Helper()
	token, err := auth.Issue([]byte(testSecret), testAudience, owner, time.Minute)
	require.NoError(t, err)
	return token
}

func call(r http.Handler, method, path, token, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	var body errorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
	return body
}

func TestEveryRouteRequiresAValidToken(t *testing.T) {
	svc := &fakeService{}
	r := newRouter(svc)
	otherSecret, err := auth.Issue([]byte("another-secret-that-is-32-bytes!!"), testAudience, uuid.New(), time.Minute)
	require.NoError(t, err)

	routes := [][2]string{
		{http.MethodPost, "/api/v1/wallets"},
		{http.MethodGet, "/api/v1/wallets/" + uuid.NewString()},
		{http.MethodPost, "/api/v1/wallets/deposit"},
		{http.MethodPost, "/api/v1/transfers"},
	}
	for _, route := range routes {
		for name, token := range map[string]string{"no token": "", "forged token": otherSecret} {
			rec := call(r, route[0], route[1], token, `{}`)
			assert.Equal(t, http.StatusUnauthorized, rec.Code, "%s %s (%s)", route[0], route[1], name)
			assert.Contains(t, rec.Header().Get("WWW-Authenticate"), "Bearer")
		}
	}
	assert.Zero(t, svc.calls, "the service must not be reached without authentication")
}

func TestCreateWallet_OwnerComesFromToken(t *testing.T) {
	svc := &fakeService{}
	caller := uuid.New()

	rec := call(newRouter(svc), http.MethodPost, "/api/v1/wallets", tokenFor(t, caller),
		`{"currency":"USD","owner_id":"`+uuid.NewString()+`"}`)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, caller, svc.lastCreate.OwnerID, "owner_id from the body must be ignored")

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "0.00", body["balance"])
	assert.Equal(t, "USD", body["currency"])
	assert.Equal(t, "/api/v1/wallets/"+body["id"].(string), rec.Header().Get("Location"))
}

func TestTransfer_CallerIsTheInitiator(t *testing.T) {
	svc := &fakeService{result: walletservice.Result{TransactionID: uuid.New()}}
	caller, from, to := uuid.New(), uuid.New(), uuid.New()

	rec := call(newRouter(svc), http.MethodPost, "/api/v1/transfers", tokenFor(t, caller),
		`{"from_wallet_id":"`+from.String()+`","to_wallet_id":"`+to.String()+`","amount":"12.30","currency":"USD"}`)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, caller, svc.lastTransfer.InitiatorID)
	assert.Equal(t, from, svc.lastTransfer.FromWalletID)
	assert.True(t, svc.lastTransfer.Amount.Equal(decimal.RequireFromString("12.30")))
	assert.Empty(t, svc.lastTransfer.IdempotencyKey)
	assert.Empty(t, rec.Header().Get("Idempotent-Replayed"))
	assert.JSONEq(t, `{"transaction_id":"`+svc.result.TransactionID.String()+`"}`, rec.Body.String())
}

func TestIdempotencyKeyHeader(t *testing.T) {
	token := tokenFor(t, uuid.New())
	body := `{"from_wallet_id":"` + uuid.NewString() + `","to_wallet_id":"` + uuid.NewString() + `","amount":"1","currency":"USD"}`

	t.Run("is passed to the service and replays are flagged", func(t *testing.T) {
		svc := &fakeService{result: walletservice.Result{TransactionID: uuid.New(), Replayed: true}}

		rec := call(newRouter(svc), http.MethodPost, "/api/v1/transfers", token, body, "Idempotency-Key", "order-42")

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "order-42", svc.lastTransfer.IdempotencyKey)
		assert.Equal(t, "true", rec.Header().Get("Idempotent-Replayed"))
	})

	t.Run("malformed keys are rejected", func(t *testing.T) {
		for name, key := range map[string]string{"too long": strings.Repeat("k", 256), "with spaces": "my key"} {
			svc := &fakeService{}
			rec := call(newRouter(svc), http.MethodPost, "/api/v1/wallets/deposit", token,
				`{"wallet_id":"`+uuid.NewString()+`","amount":"1","currency":"USD"}`, "Idempotency-Key", key)

			assert.Equal(t, http.StatusBadRequest, rec.Code, name)
			assert.Equal(t, "invalid_idempotency_key", decodeError(t, rec).Error.Code, name)
			assert.Zero(t, svc.calls, name)
		}
	})
}

func TestDeposit_CallerIsTheInitiator(t *testing.T) {
	svc := &fakeService{result: walletservice.Result{TransactionID: uuid.New()}}
	caller, walletID := uuid.New(), uuid.New()

	rec := call(newRouter(svc), http.MethodPost, "/api/v1/wallets/deposit", tokenFor(t, caller),
		`{"wallet_id":"`+walletID.String()+`","amount":"5","currency":"RUB"}`)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, caller, svc.lastDeposit.InitiatorID)
	assert.Equal(t, walletID, svc.lastDeposit.ToWalletID)
	assert.Equal(t, money.RUB, svc.lastDeposit.Currency)
}

func TestMalformedRequestsAreRejected(t *testing.T) {
	svc := &fakeService{}
	r := newRouter(svc)
	token := tokenFor(t, uuid.New())

	cases := map[string][3]string{
		"broken json":      {http.MethodPost, "/api/v1/transfers", `{"from_wallet_id":`},
		"missing wallet":   {http.MethodPost, "/api/v1/wallets/deposit", `{"amount":"1","currency":"USD"}`},
		"wallet not uuid":  {http.MethodPost, "/api/v1/wallets/deposit", `{"wallet_id":"42","amount":"1","currency":"USD"}`},
		"amount not money": {http.MethodPost, "/api/v1/wallets/deposit", `{"wallet_id":"` + uuid.NewString() + `","amount":"ten","currency":"USD"}`},
		"missing currency": {http.MethodPost, "/api/v1/wallets", `{}`},
		"bad id in path":   {http.MethodGet, "/api/v1/wallets/not-a-uuid", ``},
	}
	for name, tc := range cases {
		rec := call(r, tc[0], tc[1], token, tc[2])
		assert.Equal(t, http.StatusBadRequest, rec.Code, name)
		assert.Equal(t, "invalid_request", decodeError(t, rec).Error.Code, name)
	}
	assert.Zero(t, svc.calls)
}

func TestDomainErrorsAreMappedToStatusCodes(t *testing.T) {
	cases := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{money.ErrInvalidAmount, http.StatusBadRequest, "invalid_amount"},
		{money.ErrUnsupportedCurrency, http.StatusBadRequest, "unsupported_currency"},
		{walletservice.ErrSameAccount, http.StatusBadRequest, "same_wallet"},
		{walletservice.ErrForbidden, http.StatusForbidden, "forbidden"},
		{walletservice.ErrWalletNotFound, http.StatusNotFound, "wallet_not_found"},
		{wallet.ErrInsufficientFunds, http.StatusUnprocessableEntity, "insufficient_funds"},
		{money.ErrCurrencyMismatch, http.StatusUnprocessableEntity, "currency_mismatch"},
		{walletservice.ErrIdempotencyKeyReused, http.StatusUnprocessableEntity, "idempotency_key_reused"},
	}
	token := tokenFor(t, uuid.New())
	body := `{"from_wallet_id":"` + uuid.NewString() + `","to_wallet_id":"` + uuid.NewString() + `","amount":"1","currency":"USD"}`
	for _, tc := range cases {
		rec := call(newRouter(&fakeService{err: tc.err}), http.MethodPost, "/api/v1/transfers", token, body)
		assert.Equal(t, tc.wantStatus, rec.Code, tc.wantCode)
		assert.Equal(t, tc.wantCode, decodeError(t, rec).Error.Code)
	}
}

func TestUnexpectedErrorsAreNotLeaked(t *testing.T) {
	svc := &fakeService{err: errors.New(`pq: relation "wallets" does not exist at 10.0.0.5`)}

	rec := call(newRouter(svc), http.MethodGet, "/api/v1/wallets/"+uuid.NewString(), tokenFor(t, uuid.New()), ``)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Equal(t, "internal_error", decodeError(t, rec).Error.Code)
	assert.NotContains(t, rec.Body.String(), "10.0.0.5")
}

func TestGetWallet_IsScopedToCaller(t *testing.T) {
	caller := uuid.New()
	w := wallet.New(caller, money.EUR)
	svc := &fakeService{wallet: w}

	rec := call(newRouter(svc), http.MethodGet, "/api/v1/wallets/"+w.ID.String(), tokenFor(t, caller), ``)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, caller, svc.lastGetOwner)
	assert.Contains(t, rec.Body.String(), `"balance":"0.00"`)
}
