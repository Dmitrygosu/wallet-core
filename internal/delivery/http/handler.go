package http

import (
	"net/http"

	"github.com/Dmitrygosu/wallet-core/internal/app/walletservice"
	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/wallet"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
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

// createWallet godoc
// @Summary Create wallet
// @Tags wallets
// @Accept json
// @Produce json
// @Param input body createWalletRequest true "Request body"
// @Success 201 {object} wallet.Wallet
// @Failure 400,500 {object} map[string]string
// @Router /wallets [post]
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
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, w)
}

type depositRequest struct {
	WalletID string          `json:"wallet_id" binding:"required,uuid"`
	Amount   decimal.Decimal `json:"amount" binding:"required,gt=0"`
	Currency string          `json:"currency" binding:"required,oneof=USD EUR RUB"`
}

// deposit godoc
// @Summary Deposit funds
// @Tags wallets
// @Accept json
// @Produce json
// @Param input body depositRequest true "Request body"
// @Success 200 {object} map[string]string
// @Failure 400,404,500 {object} map[string]string
// @Router /wallets/deposit [post]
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
		if err == walletservice.ErrWalletNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "wallet not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"transaction_id": txID})
}

type transferRequest struct {
	FromWalletID string          `json:"from_wallet_id" binding:"required,uuid"`
	ToWalletID   string          `json:"to_wallet_id" binding:"required,uuid"`
	Amount       decimal.Decimal `json:"amount" binding:"required,gt=0"`
	Currency     string          `json:"currency" binding:"required,oneof=USD EUR RUB"`
}

// transfer godoc
// @Summary Transfer funds
// @Tags transfers
// @Accept json
// @Produce json
// @Param input body transferRequest true "Request body"
// @Success 200 {object} map[string]string
// @Failure 400,402,500 {object} map[string]string
// @Router /transfers [post]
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
		if err == walletservice.ErrSameAccount {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err == wallet.ErrInsufficientFunds {
			c.JSON(http.StatusPaymentRequired, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"transaction_id": txID})
}
