package handlers

import (
	"net/http"
	"strconv"

	"streaming-platform-backend/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type TipHandler struct {
	db *gorm.DB
}

func NewTipHandler(db *gorm.DB) *TipHandler {
	return &TipHandler{db: db}
}

func (h *TipHandler) CreateTip(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	var req models.CreateTipRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Get user's wallet to check balance
	var wallet models.Wallet
	if err := h.db.Where("user_id = ?", userID).First(&wallet).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "User wallet not found",
		})
		return
	}

	// Calculate platform fee (10% = 1000 bps)
	commissionAmount := (req.AmountCents * 1000) / 10000 // Default 10%
	creatorAmount := req.AmountCents - commissionAmount

	// Check if user has sufficient balance
	if wallet.AvailableCents < req.AmountCents {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Insufficient balance",
		})
		return
	}

	// Start transaction
	tx := h.db.Begin()

	// Create tip record
	userUUID := userID.(uuid.UUID)
	fromUserID := userUUID
	tip := models.Tip{
		StreamID:       req.StreamID,
		FromUserID:     &fromUserID,
		ToUserID:       &req.ToUserID,
		AmountCents:    req.AmountCents,
		Currency:       "ETB",
		Status:         "captured",
		CommissionBPS:  1000, // 10%
		IdempotencyKey: &req.IdempotencyKey,
	}

	if err := tx.Create(&tip).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to create tip",
		})
		return
	}

	// Update sender's wallet (deduct amount)
	if err := tx.Model(&wallet).Update("available_cents", gorm.Expr("available_cents - ?", req.AmountCents)).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to update sender balance",
		})
		return
	}

	// Update receiver's wallet (add creator amount)
	if err := tx.Model(&models.Wallet{}).Where("user_id = ?", req.ToUserID).
		Update("available_cents", gorm.Expr("available_cents + ?", creatorAmount)).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to update receiver balance",
		})
		return
	}

	// Create ledger entries
	// Sender entry (debit)
	senderEntry := models.LedgerEntry{
		UserID:             &userUUID,
		CounterpartyUserID: &req.ToUserID,
		Type:               "tip_escrow",
		AmountCents:        -req.AmountCents,
		Currency:           "ETB",
		ReferenceID:        &tip.ID,
	}
	if err := tx.Create(&senderEntry).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to create sender ledger entry",
		})
		return
	}

	// Receiver entry (credit)
	senderUUID := userID.(uuid.UUID)
	receiverEntry := models.LedgerEntry{
		UserID:             &req.ToUserID,
		CounterpartyUserID: &senderUUID,
		Type:               "tip_release",
		AmountCents:        creatorAmount,
		Currency:           "ETB",
		ReferenceID:        &tip.ID,
	}
	if err := tx.Create(&receiverEntry).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to create receiver ledger entry",
		})
		return
	}

	// Platform commission entry
	platformEntry := models.LedgerEntry{
		UserID:      nil, // Platform entry
		Type:        "commission",
		AmountCents: commissionAmount,
		Currency:    "ETB",
		ReferenceID: &tip.ID,
	}
	if err := tx.Create(&platformEntry).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to create platform ledger entry",
		})
		return
	}

	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to complete tip transaction",
		})
		return
	}

	c.JSON(http.StatusCreated, models.APIResponse{
		Success: true,
		Data:    tip,
		Message: "Tip sent successfully",
	})
}

func (h *TipHandler) GetTips(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset := (page - 1) * limit

	tipType := c.Query("type") // "sent" or "received"

	var tips []models.Tip
	var total int64

	query := h.db.Preload("FromUser").Preload("ToUser").Preload("Stream")

	switch tipType {
	case "sent":
		query = query.Where("from_user_id = ?", userID)
	case "received":
		query = query.Where("to_user_id = ?", userID)
	default:
		// Get both sent and received tips
		query = query.Where("from_user_id = ? OR to_user_id = ?", userID, userID)
	}

	// Get tips
	if err := query.Order("created_at DESC").Offset(offset).Limit(limit).Find(&tips).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch tips",
		})
		return
	}

	// Get total count
	countQuery := h.db.Model(&models.Tip{})
	switch tipType {
	case "sent":
		countQuery = countQuery.Where("from_user_id = ?", userID)
	case "received":
		countQuery = countQuery.Where("to_user_id = ?", userID)
	default:
		countQuery = countQuery.Where("from_user_id = ? OR to_user_id = ?", userID, userID)
	}
	countQuery.Count(&total)

	// Remove passwords
	for i := range tips {
		if tips[i].FromUser != nil {
			tips[i].FromUser.PasswordHash = ""
		}
		if tips[i].ToUser != nil {
			tips[i].ToUser.PasswordHash = ""
		}
	}

	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}

	response := models.PaginatedResponse{
		Data:       tips,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    response,
	})
}

func (h *TipHandler) GetStreamTips(c *gin.Context) {
	streamID := c.Param("stream_id")

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset := (page - 1) * limit

	var tips []models.Tip
	var total int64

	// Get tips for specific stream
	if err := h.db.Preload("FromUser").Where("stream_id = ?", streamID).
		Order("created_at DESC").Offset(offset).Limit(limit).Find(&tips).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch stream tips",
		})
		return
	}

	// Get total count
	h.db.Model(&models.Tip{}).Where("stream_id = ?", streamID).Count(&total)

	// Remove passwords
	for i := range tips {
		if tips[i].FromUser != nil {
			tips[i].FromUser.PasswordHash = ""
		}
	}

	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}

	response := models.PaginatedResponse{
		Data:       tips,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    response,
	})
}

func (h *TipHandler) GetTipStats(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	// Get tip statistics
	var sentStats struct {
		TotalAmount float64 `json:"total_amount"`
		TotalCount  int64   `json:"total_count"`
	}

	var receivedStats struct {
		TotalAmount float64 `json:"total_amount"`
		TotalCount  int64   `json:"total_count"`
	}

	// Tips sent
	h.db.Model(&models.Tip{}).Where("from_user_id = ?", userID).
		Select("COALESCE(SUM(amount_cents), 0) as total_amount, COUNT(*) as total_count").
		Scan(&sentStats)

	// Tips received (calculate creator amount after commission)
	h.db.Model(&models.Tip{}).Where("to_user_id = ?", userID).
		Select("COALESCE(SUM(amount_cents - (amount_cents * commission_bps / 10000)), 0) as total_amount, COUNT(*) as total_count").
		Scan(&receivedStats)

	// Recent tips (last 30 days)
	var recentSent, recentReceived float64
	h.db.Model(&models.Tip{}).Where("from_user_id = ? AND created_at > NOW() - INTERVAL '30 days'", userID).
		Select("COALESCE(SUM(amount_cents), 0)").Scan(&recentSent)

	h.db.Model(&models.Tip{}).Where("to_user_id = ? AND created_at > NOW() - INTERVAL '30 days'", userID).
		Select("COALESCE(SUM(amount_cents - (amount_cents * commission_bps / 10000)), 0)").Scan(&recentReceived)

	stats := gin.H{
		"tips_sent": gin.H{
			"total_amount": sentStats.TotalAmount,
			"total_count":  sentStats.TotalCount,
			"recent_30d":   recentSent,
		},
		"tips_received": gin.H{
			"total_amount": receivedStats.TotalAmount,
			"total_count":  receivedStats.TotalCount,
			"recent_30d":   recentReceived,
		},
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    stats,
	})
}

func (h *TipHandler) GetBalance(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	// Get user wallet balance
	var wallet models.Wallet
	if err := h.db.Where("user_id = ?", userID).First(&wallet).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "User wallet not found",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data: gin.H{
			"available_cents": wallet.AvailableCents,
			"pending_cents":   wallet.PendingCents,
			"currency":        wallet.Currency,
		},
	})
}

func (h *TipHandler) WithdrawFunds(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	var req struct {
		Amount float64 `json:"amount" binding:"required,gt=0"`
		Method string  `json:"method" binding:"required"` // "bank", "paypal", etc.
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Get user wallet to check balance
	var wallet models.Wallet
	if err := h.db.Where("user_id = ?", userID).First(&wallet).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "User wallet not found",
		})
		return
	}

	// Convert amount to cents
	amountCents := int64(req.Amount * 100)

	// Check if user has sufficient balance
	if wallet.AvailableCents < amountCents {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Insufficient balance",
		})
		return
	}

	// Minimum withdrawal amount check (10.00 ETB = 1000 cents)
	if amountCents < 1000 {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Minimum withdrawal amount is 10.00 ETB",
		})
		return
	}

	// Start transaction
	tx := h.db.Begin()

	// Update wallet balance
	if err := tx.Model(&wallet).Update("available_cents", gorm.Expr("available_cents - ?", amountCents)).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to update balance",
		})
		return
	}

	// Create withdrawal ledger entry
	userUUID := userID.(uuid.UUID)
	withdrawalEntry := models.LedgerEntry{
		UserID:      &userUUID,
		Type:        "payout_request",
		AmountCents: -amountCents,
		Currency:    "ETB",
	}

	if err := tx.Create(&withdrawalEntry).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to create withdrawal record",
		})
		return
	}

	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to process withdrawal",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data: gin.H{
			"transaction_id": withdrawalEntry.ID,
			"amount_cents":   -withdrawalEntry.AmountCents,
			"status":         "pending",
		},
		Message: "Withdrawal request submitted successfully",
	})
}
