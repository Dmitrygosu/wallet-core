package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Dmitrygosu/wallet-core/internal/app/walletservice"
	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/wallet"
)

// WalletService is the application layer behind the HTTP API.
type WalletService interface {
	CreateWallet(ctx context.Context, cmd walletservice.CreateWalletDTO) (*wallet.Wallet, error)
	GetWallet(ctx context.Context, ownerID, walletID uuid.UUID) (*wallet.Wallet, error)
	Deposit(ctx context.Context, cmd walletservice.DepositDTO) (walletservice.Result, error)
	Transfer(ctx context.Context, cmd walletservice.TransferDTO) (walletservice.Result, error)
}

const (
	idempotencyKeyHeader    = "Idempotency-Key"
	idempotentReplayHeader  = "Idempotent-Replayed"
	maxIdempotencyKeyLength = 255
)

type Handler struct {
	service WalletService
}

func NewHandler(s WalletService) *Handler {
	return &Handler{service: s}
}

// RegisterRoutes mounts the API; every route requires authentication.
func (h *Handler) RegisterRoutes(r gin.IRouter, auth gin.HandlerFunc) {
	v1 := r.Group("/api/v1", auth)
	v1.POST("/wallets", h.createWallet)
	v1.GET("/wallets/:id", h.getWallet)
	v1.POST("/wallets/deposit", h.deposit)
	v1.POST("/transfers", h.transfer)
}

type walletResponse struct {
	ID        uuid.UUID `json:"id"`
	OwnerID   uuid.UUID `json:"owner_id"`
	Balance   string    `json:"balance"`
	Currency  string    `json:"currency"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toWalletResponse(w *wallet.Wallet) walletResponse {
	return walletResponse{
		ID:      w.ID,
		OwnerID: w.OwnerID,
		// Money is serialised as a string so that clients never round it through a float.
		Balance:   w.Balance.Amount.StringFixed(money.MinorUnits),
		Currency:  string(w.Balance.Currency),
		Version:   w.Version,
		CreatedAt: w.CreatedAt,
		UpdatedAt: w.UpdatedAt,
	}
}

type transactionResponse struct {
	TransactionID uuid.UUID `json:"transaction_id"`
}

type createWalletRequest struct {
	Currency string `json:"currency" binding:"required"`
}

func (h *Handler) createWallet(c *gin.Context) {
	var req createWalletRequest
	if !bindJSON(c, &req) {
		return
	}

	w, err := h.service.CreateWallet(c.Request.Context(), walletservice.CreateWalletDTO{
		OwnerID:  callerID(c),
		Currency: money.Currency(req.Currency),
	})
	if err != nil {
		writeError(c, err)
		return
	}

	c.Header("Location", "/api/v1/wallets/"+w.ID.String())
	c.JSON(http.StatusCreated, toWalletResponse(w))
}

func (h *Handler) getWallet(c *gin.Context) {
	walletID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		abortWithError(c, http.StatusBadRequest, "invalid_request", "wallet id must be a UUID")
		return
	}

	w, err := h.service.GetWallet(c.Request.Context(), callerID(c), walletID)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, toWalletResponse(w))
}

// Amounts are validated by the service: validator tags such as gt=0 are
// silently ignored for struct types like decimal.Decimal.
type depositRequest struct {
	WalletID uuid.UUID       `json:"wallet_id" binding:"required"`
	Amount   decimal.Decimal `json:"amount"`
	Currency string          `json:"currency" binding:"required"`
}

func (h *Handler) deposit(c *gin.Context) {
	var req depositRequest
	if !bindJSON(c, &req) {
		return
	}
	key, ok := idempotencyKey(c)
	if !ok {
		return
	}

	res, err := h.service.Deposit(c.Request.Context(), walletservice.DepositDTO{
		InitiatorID:    callerID(c),
		ToWalletID:     req.WalletID,
		Amount:         req.Amount,
		Currency:       money.Currency(req.Currency),
		IdempotencyKey: key,
	})
	if err != nil {
		writeError(c, err)
		return
	}

	writeResult(c, res)
}

type transferRequest struct {
	FromWalletID uuid.UUID       `json:"from_wallet_id" binding:"required"`
	ToWalletID   uuid.UUID       `json:"to_wallet_id" binding:"required"`
	Amount       decimal.Decimal `json:"amount"`
	Currency     string          `json:"currency" binding:"required"`
}

func (h *Handler) transfer(c *gin.Context) {
	var req transferRequest
	if !bindJSON(c, &req) {
		return
	}
	key, ok := idempotencyKey(c)
	if !ok {
		return
	}

	res, err := h.service.Transfer(c.Request.Context(), walletservice.TransferDTO{
		InitiatorID:    callerID(c),
		FromWalletID:   req.FromWalletID,
		ToWalletID:     req.ToWalletID,
		Amount:         req.Amount,
		Currency:       money.Currency(req.Currency),
		IdempotencyKey: key,
	})
	if err != nil {
		writeError(c, err)
		return
	}

	writeResult(c, res)
}

// writeResult answers a money movement; replays get the original transaction
// id and the Idempotent-Replayed header.
func writeResult(c *gin.Context, res walletservice.Result) {
	if res.Replayed {
		c.Header(idempotentReplayHeader, "true")
	}
	c.JSON(http.StatusOK, transactionResponse{TransactionID: res.TransactionID})
}

// idempotencyKey reads the optional Idempotency-Key header. It reports false
// (after answering 400) when the header is present but malformed.
func idempotencyKey(c *gin.Context) (string, bool) {
	key := c.GetHeader(idempotencyKeyHeader)
	if key == "" {
		return "", true
	}
	if len(key) > maxIdempotencyKeyLength || !isVisibleASCII(key) {
		abortWithError(c, http.StatusBadRequest, "invalid_idempotency_key",
			"Idempotency-Key must be 1-255 visible ASCII characters")
		return "", false
	}
	return key, true
}

func isVisibleASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '!' || s[i] > '~' {
			return false
		}
	}
	return true
}

func bindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		abortWithError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return false
	}
	return true
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func abortWithError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": apiError{Code: code, Message: message}})
}

// writeError maps domain errors to HTTP statuses. Unexpected errors are logged
// by the middleware and never returned to the client verbatim.
func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, money.ErrInvalidAmount):
		abortWithError(c, http.StatusBadRequest, "invalid_amount", err.Error())
	case errors.Is(err, money.ErrUnsupportedCurrency):
		abortWithError(c, http.StatusBadRequest, "unsupported_currency", err.Error())
	case errors.Is(err, walletservice.ErrSameAccount):
		abortWithError(c, http.StatusBadRequest, "same_wallet", err.Error())
	case errors.Is(err, walletservice.ErrForbidden):
		abortWithError(c, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, walletservice.ErrWalletNotFound):
		abortWithError(c, http.StatusNotFound, "wallet_not_found", err.Error())
	case errors.Is(err, wallet.ErrInsufficientFunds):
		abortWithError(c, http.StatusUnprocessableEntity, "insufficient_funds", err.Error())
	case errors.Is(err, money.ErrCurrencyMismatch):
		abortWithError(c, http.StatusUnprocessableEntity, "currency_mismatch", err.Error())
	case errors.Is(err, walletservice.ErrIdempotencyKeyReused):
		abortWithError(c, http.StatusUnprocessableEntity, "idempotency_key_reused", err.Error())
	default:
		_ = c.Error(err)
		abortWithError(c, http.StatusInternalServerError, "internal_error", "internal error")
	}
}
