package http

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Dmitrygosu/wallet-core/internal/app/walletservice"
	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/wallet"
)

type Handler struct {
	service *walletservice.Service
}

func NewHandler(s *walletservice.Service) *Handler {
	return &Handler{service: s}
}

func (h *Handler) RegisterRoutes(r *gin.Engine) {
	v1 := r.Group("/api/v1")
	{
		v1.POST("/wallets", h.createWallet)
		v1.POST("/wallets/deposit", h.deposit)
		v1.POST("/transfers", h.transfer)
	}
}

type createWalletRequest struct {
	OwnerID  string `json:"owner_id" binding:"required,uuid"`
	Currency string `json:"currency" binding:"required,oneof=USD EUR RUB"`
}

func (h *Handler) createWallet(c *gin.Context) {
	var req createWalletRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ownerID, _ := uuid.Parse(req.OwnerID)
	cmd := walletservice.CreateWalletDTO{
		OwnerID:  ownerID,
		Currency: money.Currency(req.Currency),
	}

	w, err := h.service.CreateWallet(c.Request.Context(), cmd)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusCreated, w)
}

// Amounts are validated by the service: validator tags such as gt=0 are
// silently ignored for struct types like decimal.Decimal.
type depositRequest struct {
	WalletID string          `json:"wallet_id" binding:"required,uuid"`
	Amount   decimal.Decimal `json:"amount"`
	Currency string          `json:"currency" binding:"required,oneof=USD EUR RUB"`
}

func (h *Handler) deposit(c *gin.Context) {
	var req depositRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	walletID, _ := uuid.Parse(req.WalletID)
	cmd := walletservice.DepositDTO{
		ToWalletID: walletID,
		Amount:     req.Amount,
		Currency:   money.Currency(req.Currency),
	}

	txID, err := h.service.Deposit(c.Request.Context(), cmd)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"transaction_id": txID})
}

type transferRequest struct {
	FromWalletID string          `json:"from_wallet_id" binding:"required,uuid"`
	ToWalletID   string          `json:"to_wallet_id" binding:"required,uuid"`
	Amount       decimal.Decimal `json:"amount"`
	Currency     string          `json:"currency" binding:"required,oneof=USD EUR RUB"`
}

func (h *Handler) transfer(c *gin.Context) {
	var req transferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	fromID, _ := uuid.Parse(req.FromWalletID)
	toID, _ := uuid.Parse(req.ToWalletID)

	cmd := walletservice.TransferDTO{
		FromWalletID: fromID,
		ToWalletID:   toID,
		Amount:       req.Amount,
		Currency:     money.Currency(req.Currency),
	}

	txID, err := h.service.Transfer(c.Request.Context(), cmd)
	if err != nil {
		writeError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"transaction_id": txID})
}

// writeError maps domain errors to HTTP statuses. Unexpected errors are logged
// by the middleware and never returned to the client verbatim.
func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, money.ErrInvalidAmount),
		errors.Is(err, money.ErrUnsupportedCurrency),
		errors.Is(err, walletservice.ErrSameAccount):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, walletservice.ErrWalletNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "wallet not found"})
	case errors.Is(err, wallet.ErrInsufficientFunds):
		c.JSON(http.StatusPaymentRequired, gin.H{"error": err.Error()})
	case errors.Is(err, money.ErrCurrencyMismatch):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
	default:
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}
