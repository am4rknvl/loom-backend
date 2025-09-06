package handlers

import (
	"net/http"
	"strconv"
	"time"

	"streaming-platform-backend/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AdminHandler struct {
	db *gorm.DB
}

func NewAdminHandler(db *gorm.DB) *AdminHandler {
	return &AdminHandler{db: db}
}

func (h *AdminHandler) GetDashboardStats(c *gin.Context) {
	var stats struct {
		TotalUsers    int64   `json:"total_users"`
		TotalStreams  int64   `json:"total_streams"`
		LiveStreams   int64   `json:"live_streams"`
		TotalTips     int64   `json:"total_tips"`
		TotalRevenue  float64 `json:"total_revenue"`
		PlatformFees  float64 `json:"platform_fees"`
		ActiveUsers   int64   `json:"active_users"`
		NewUsersToday int64   `json:"new_users_today"`
	}

	// Total users
	h.db.Model(&models.User{}).Count(&stats.TotalUsers)

	// Total streams
	h.db.Model(&models.Stream{}).Count(&stats.TotalStreams)

	// Live streams
	h.db.Model(&models.Stream{}).Where("status = ?", "live").Count(&stats.LiveStreams)

	// Total tips
	h.db.Model(&models.Tip{}).Count(&stats.TotalTips)

	// Total revenue and platform fees
	h.db.Model(&models.Tip{}).Select("COALESCE(SUM(amount_cents), 0)").Scan(&stats.TotalRevenue)
	h.db.Model(&models.Tip{}).Select("COALESCE(SUM(amount_cents * commission_bps / 10000), 0)").Scan(&stats.PlatformFees)

	// Active users (users who logged in in the last 30 days)
	h.db.Model(&models.User{}).Where("updated_at > ?", time.Now().AddDate(0, 0, -30)).Count(&stats.ActiveUsers)

	// New users today
	today := time.Now().Truncate(24 * time.Hour)
	h.db.Model(&models.User{}).Where("created_at >= ?", today).Count(&stats.NewUsersToday)

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    stats,
	})
}

func (h *AdminHandler) GetUsers(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset := (page - 1) * limit

	search := c.Query("search")
	status := c.Query("status") // "active", "banned", "all"

	query := h.db.Model(&models.User{})

	// Apply filters
	if search != "" {
		query = query.Where("username ILIKE ? OR email ILIKE ?", 
			"%"+search+"%", "%"+search+"%")
	}

	// Note: User banning is now handled through role field
	// For now, we'll filter by role if needed
	switch status {
	case "banned":
		// In the new model, banned users might have a specific role or status
		// This would need to be implemented based on your business logic
	case "active":
		// Active users are those with normal roles
		query = query.Where("role IN ?", []string{"viewer", "creator", "admin"})
	}

	var users []models.User
	var total int64

	// Get users
	if err := query.Order("created_at DESC").Offset(offset).Limit(limit).Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch users",
		})
		return
	}

	// Get total count
	query.Count(&total)

	// Remove passwords
	for i := range users {
		users[i].PasswordHash = ""
	}

	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}

	response := models.PaginatedResponse{
		Data:       users,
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

func (h *AdminHandler) BanUser(c *gin.Context) {
	userID := c.Param("user_id")

	var req struct {
		Reason string `json:"reason"`
	}
	c.ShouldBindJSON(&req)

	var user models.User
	if err := h.db.First(&user, userID).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "User not found",
		})
		return
	}

	if user.Role == "admin" {
		c.JSON(http.StatusForbidden, models.APIResponse{
			Success: false,
			Error:   "Cannot ban admin users",
		})
		return
	}

	// Ban user and stop any live streams
	tx := h.db.Begin()

	// In the new model, we might set role to a banned state or use a different approach
	// For now, we'll update the role to indicate banned status
	if err := tx.Model(&user).Update("role", "banned").Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to ban user",
		})
		return
	}

	// Stop any live streams - need to find streams through channel relationship
	if err := tx.Table("streams").
		Joins("JOIN channels ON channels.id = streams.channel_id").
		Where("channels.user_id = ? AND streams.status = ?", userID, "live").
		Updates(map[string]interface{}{
			"status":             "ended",
			"concurrent_viewers": 0,
			"ended_at":          time.Now(),
		}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to stop user streams",
		})
		return
	}

	tx.Commit()

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Message: "User banned successfully",
	})
}

func (h *AdminHandler) UnbanUser(c *gin.Context) {
	userID := c.Param("user_id")

	var user models.User
	if err := h.db.First(&user, userID).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "User not found",
		})
		return
	}

	// Restore user role - assuming they were a viewer before being banned
	if err := h.db.Model(&user).Update("role", "viewer").Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to unban user",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Message: "User unbanned successfully",
	})
}

func (h *AdminHandler) GetStreams(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset := (page - 1) * limit

	status := c.Query("status") // "live", "offline", "all"

	query := h.db.Preload("Channel").Preload("Channel.User").Preload("Category")

	switch status {
	case "live":
		query = query.Where("status = ?", "live")
	case "offline":
		query = query.Where("status IN ?", []string{"ended", "archived"})
	}

	var streams []models.Stream
	var total int64

	// Get streams
	if err := query.Order("created_at DESC").Offset(offset).Limit(limit).Find(&streams).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch streams",
		})
		return
	}

	// Get total count
	countQuery := h.db.Model(&models.Stream{})
	switch status {
	case "live":
		countQuery = countQuery.Where("status = ?", "live")
	case "offline":
		countQuery = countQuery.Where("status IN ?", []string{"ended", "archived"})
	}
	countQuery.Count(&total)

	// Remove passwords
	for i := range streams {
		if streams[i].Channel.User.PasswordHash != "" {
			streams[i].Channel.User.PasswordHash = ""
		}
	}

	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}

	response := models.PaginatedResponse{
		Data:       streams,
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

func (h *AdminHandler) ForceStopStream(c *gin.Context) {
	streamID := c.Param("stream_id")

	var req struct {
		Reason string `json:"reason"`
	}
	c.ShouldBindJSON(&req)

	var stream models.Stream
	if err := h.db.First(&stream, streamID).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "Stream not found",
		})
		return
	}

	if stream.Status != "live" {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Stream is not live",
		})
		return
	}

	// Stop the stream
	updates := map[string]interface{}{
		"status":              "ended",
		"concurrent_viewers":  0,
		"ended_at":           time.Now(),
	}

	if err := h.db.Model(&stream).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to stop stream",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Message: "Stream stopped successfully",
	})
}

func (h *AdminHandler) GetTransactions(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset := (page - 1) * limit

	transactionType := c.Query("type") // "tip_sent", "tip_received", "platform_fee", etc.

	query := h.db.Preload("User")

	if transactionType != "" {
		query = query.Where("type = ?", transactionType)
	}

	var transactions []models.LedgerEntry
	var total int64

	// Get transactions
	if err := query.Order("created_at DESC").Offset(offset).Limit(limit).Find(&transactions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch transactions",
		})
		return
	}

	// Get total count
	countQuery := h.db.Model(&models.LedgerEntry{})
	if transactionType != "" {
		countQuery = countQuery.Where("type = ?", transactionType)
	}
	countQuery.Count(&total)

	// Remove password hashes
	for i := range transactions {
		if transactions[i].User != nil {
			transactions[i].User.PasswordHash = ""
		}
	}

	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}

	response := models.PaginatedResponse{
		Data:       transactions,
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

func (h *AdminHandler) GetAnalytics(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	startDate := time.Now().AddDate(0, 0, -days)

	// Daily user registrations
	var dailyRegistrations []struct {
		Date  string `json:"date"`
		Count int64  `json:"count"`
	}
	h.db.Model(&models.User{}).
		Select("DATE(created_at) as date, COUNT(*) as count").
		Where("created_at >= ?", startDate).
		Group("DATE(created_at)").
		Order("date").
		Scan(&dailyRegistrations)

	// Daily tips
	var dailyTips []struct {
		Date   string  `json:"date"`
		Count  int64   `json:"count"`
		Amount float64 `json:"amount"`
	}
	h.db.Model(&models.Tip{}).
		Select("DATE(created_at) as date, COUNT(*) as count, COALESCE(SUM(amount_cents), 0) as amount").
		Where("created_at >= ?", startDate).
		Group("DATE(created_at)").
		Order("date").
		Scan(&dailyTips)

	// Top streamers by tips received
	var topStreamers []struct {
		ToUserID     string  `json:"to_user_id"`
		Username     string  `json:"username"`
		TotalTips    int64   `json:"total_tips"`
		TotalAmount  float64 `json:"total_amount"`
	}
	h.db.Table("tips").
		Select("tips.to_user_id, users.username, COUNT(*) as total_tips, COALESCE(SUM(tips.amount_cents - (tips.amount_cents * tips.commission_bps / 10000)), 0) as total_amount").
		Joins("JOIN users ON users.id = tips.to_user_id").
		Where("tips.created_at >= ? AND tips.to_user_id IS NOT NULL", startDate).
		Group("tips.to_user_id, users.username").
		Order("total_amount DESC").
		Limit(10).
		Scan(&topStreamers)

	// Category popularity
	var categoryStats []struct {
		CategoryID   uint   `json:"category_id"`
		CategoryName string `json:"category_name"`
		StreamCount  int64  `json:"stream_count"`
		ViewerCount  int64  `json:"viewer_count"`
	}
	h.db.Table("streams").
		Select("streams.category_id, categories.name as category_name, COUNT(*) as stream_count, COALESCE(SUM(streams.total_viewers), 0) as viewer_count").
		Joins("JOIN categories ON categories.id = streams.category_id").
		Where("streams.created_at >= ?", startDate).
		Group("streams.category_id, categories.name").
		Order("viewer_count DESC").
		Scan(&categoryStats)

	analytics := gin.H{
		"daily_registrations": dailyRegistrations,
		"daily_tips":         dailyTips,
		"top_streamers":      topStreamers,
		"category_stats":     categoryStats,
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    analytics,
	})
}
