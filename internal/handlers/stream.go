package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"streaming-platform-backend/internal/models"
)

type StreamHandler struct {
	db *gorm.DB
}

func NewStreamHandler(db *gorm.DB) *StreamHandler {
	return &StreamHandler{db: db}
}

func (h *StreamHandler) GetStreams(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset := (page - 1) * limit

	category := c.Query("category")
	search := c.Query("search")
	isLive := c.Query("is_live")

	query := h.db.Preload("Channel").Preload("Channel.User")

	// Apply filters
	if category != "" {
		query = query.Joins("JOIN categories ON streams.category_id = categories.id").Where("categories.name = ?", category)
	}

	if search != "" {
		query = query.Where("streams.title ILIKE ? OR streams.description ILIKE ?", "%"+search+"%", "%"+search+"%")
	}

	if isLive == "true" {
		query = query.Where("streams.status = ?", "live")
	}

	var streams []models.Stream
	var total int64

	// Get streams
	if err := query.Offset(offset).Limit(limit).Find(&streams).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch streams",
		})
		return
	}

	// Get total count with same filters
	countQuery := h.db.Model(&models.Stream{})
	if category != "" {
		countQuery = countQuery.Joins("JOIN categories ON streams.category_id = categories.id").Where("categories.name = ?", category)
	}
	if search != "" {
		countQuery = countQuery.Where("streams.title ILIKE ? OR streams.description ILIKE ?", "%"+search+"%", "%"+search+"%")
	}
	if isLive == "true" {
		countQuery = countQuery.Where("streams.status = ?", "live")
	}
	countQuery.Count(&total)

	// Remove passwords from streamers
	for i := range streams {
		streams[i].Channel.User.PasswordHash = ""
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

func (h *StreamHandler) GetStream(c *gin.Context) {
	streamID := c.Param("id")

	var stream models.Stream
	if err := h.db.Preload("Channel").Preload("Channel.User").First(&stream, streamID).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "Stream not found",
		})
		return
	}

	// Remove password from channel user
	stream.Channel.User.PasswordHash = ""

	// Increment view count if user is authenticated
	if userID, exists := c.Get("userID"); exists {
		// Add to watch history
		watchHistory := models.WatchHistory{
			UserID:   userID.(uuid.UUID),
			StreamID: stream.ID,
		}
		h.db.Create(&watchHistory)

		// Update view count
		h.db.Model(&stream).Update("total_viewers", gorm.Expr("total_viewers + ?", 1))
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    stream,
	})
}

func (h *StreamHandler) CreateStream(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	var req models.CreateStreamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	// Get user's channel
	var channel models.Channel
	if err := h.db.Where("user_id = ?", userID).First(&channel).Error; err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Channel not found. Please create a channel first",
		})
		return
	}

	// Check if channel already has an active stream
	if channel.IsLive {
		c.JSON(http.StatusConflict, models.APIResponse{
			Success: false,
			Error:   "You already have an active stream",
		})
		return
	}

	// Create stream
	stream := models.Stream{
		ChannelID:         channel.ID,
		Title:             req.Title,
		Description:       req.Description,
		Status:            "scheduled",
		ConcurrentViewers: 0,
		TotalViewers:      0,
	}

	if err := h.db.Create(&stream).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to create stream",
		})
		return
	}

	// Load relationships
	h.db.Preload("Channel").Preload("Channel.User").First(&stream, stream.ID)
	stream.Channel.User.PasswordHash = ""

	c.JSON(http.StatusCreated, models.APIResponse{
		Success: true,
		Data:    stream,
		Message: "Stream created successfully",
	})
}

func (h *StreamHandler) UpdateStream(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	streamID := c.Param("id")

	var req models.UpdateStreamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	var stream models.Stream
	if err := h.db.Where("id = ? AND streamer_id = ?", streamID, userID).First(&stream).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "Stream not found or you don't have permission",
		})
		return
	}

	// Update fields if provided
	updates := make(map[string]interface{})
	if req.Title != nil {
		updates["title"] = *req.Title
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.CategoryID != nil {
		// Validate that the category exists
		var category models.Category
		if err := h.db.Where("id = ?", *req.CategoryID).First(&category).Error; err != nil {
			c.JSON(http.StatusBadRequest, models.APIResponse{
				Success: false,
				Error:   "Invalid category ID",
			})
			return
		}
		updates["category_id"] = *req.CategoryID
	}

	if len(updates) > 0 {
		if err := h.db.Model(&stream).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, models.APIResponse{
				Success: false,
				Error:   "Failed to update stream",
			})
			return
		}
	}

	// Fetch updated stream
	h.db.Preload("Channel.User").First(&stream, streamID)
	stream.Channel.User.PasswordHash = ""

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    stream,
		Message: "Stream updated successfully",
	})
}

func (h *StreamHandler) StartStream(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	streamID := c.Param("id")

	var stream models.Stream
	if err := h.db.Where("id = ? AND streamer_id = ?", streamID, userID).First(&stream).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "Stream not found or you don't have permission",
		})
		return
	}

	if stream.Status == "live" {
		c.JSON(http.StatusConflict, models.APIResponse{
			Success: false,
			Error:   "Stream is already live",
		})
		return
	}

	// Start the stream
	now := time.Now()
	updates := map[string]interface{}{
		"status":     "live",
		"started_at": &now,
	}

	if err := h.db.Model(&stream).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to start stream",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Message: "Stream started successfully",
	})
}

func (h *StreamHandler) StopStream(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	streamID := c.Param("id")

	var stream models.Stream
	if err := h.db.Where("id = ? AND streamer_id = ?", streamID, userID).First(&stream).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "Stream not found or you don't have permission",
		})
		return
	}

	if stream.Status != "live" {
		c.JSON(http.StatusConflict, models.APIResponse{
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

func (h *StreamHandler) DeleteStream(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	streamID := c.Param("id")

	var stream models.Stream
	if err := h.db.Where("id = ? AND streamer_id = ?", streamID, userID).First(&stream).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "Stream not found or you don't have permission",
		})
		return
	}

	if stream.Status == "live" {
		c.JSON(http.StatusConflict, models.APIResponse{
			Success: false,
			Error:   "Cannot delete a live stream",
		})
		return
	}

	if err := h.db.Delete(&stream).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to delete stream",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Message: "Stream deleted successfully",
	})
}

func (h *StreamHandler) FollowStream(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	streamID := c.Param("id")

	// Get stream to find the streamer
	var stream models.Stream
	if err := h.db.First(&stream, streamID).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "Stream not found",
		})
		return
	}

	// Check if already following this streamer
	var existingFollow models.Follow
	if err := h.db.Where("follower_id = ? AND channel_id = ?", userID, stream.ChannelID).First(&existingFollow).Error; err == nil {
		c.JSON(http.StatusConflict, models.APIResponse{
			Success: false,
			Error:   "Already following this streamer",
		})
		return
	}

	// Create follow relationship
	follow := models.Follow{
		FollowerID: userID.(uuid.UUID),
		ChannelID:  stream.ChannelID,
	}

	if err := h.db.Create(&follow).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to follow streamer",
		})
		return
	}

	c.JSON(http.StatusCreated, models.APIResponse{
		Success: true,
		Message: "Successfully followed streamer",
	})
}

func (h *StreamHandler) UnfollowStream(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	streamID := c.Param("id")

	// Get stream to find the streamer
	var stream models.Stream
	if err := h.db.Preload("Channel").First(&stream, streamID).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "Stream not found",
		})
		return
	}

	// Find and delete follow relationship
	if err := h.db.Where("follower_id = ? AND channel_id = ?", userID, stream.ChannelID).Delete(&models.Follow{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to unfollow streamer",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Message: "Successfully unfollowed streamer",
	})
}

func (h *StreamHandler) GetTrendingStreams(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset := (page - 1) * limit

	// Get trending streams based on viewer count and recent activity
	var streams []models.Stream
	var total int64

	// Query for trending streams (live streams with high viewer count, ordered by viewer count)
	query := h.db.Preload("Channel").Preload("Channel.User").
		Where("status = ?", "live").
		Order("concurrent_viewers DESC, started_at DESC")

	if err := query.Offset(offset).Limit(limit).Find(&streams).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch trending streams",
		})
		return
	}

	// Get total count of live streams
	h.db.Model(&models.Stream{}).Where("status = ?", "live").Count(&total)

	// Remove passwords from streamers
	for i := range streams {
		streams[i].Channel.User.PasswordHash = ""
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

func (h *StreamHandler) SearchStreams(c *gin.Context) {
	query := c.Query("q")
	if query == "" {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Search query is required",
		})
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset := (page - 1) * limit

	category := c.Query("category")
	isLive := c.Query("is_live")

	var streams []models.Stream
	var total int64

	// Build search query
	searchQuery := h.db.Preload("Channel").Preload("Channel.User").
		Where("title ILIKE ? OR description ILIKE ?", "%"+query+"%", "%"+query+"%")

	// Apply additional filters
	if category != "" {
		searchQuery = searchQuery.Joins("JOIN categories ON streams.category_id = categories.id").Where("categories.name = ?", category)
	}

	if isLive == "true" {
		searchQuery = searchQuery.Where("status = ?", "live")
	}

	// Order by relevance (live streams first, then by viewer count)
	searchQuery = searchQuery.Order("CASE WHEN status = 'live' THEN 1 ELSE 0 END DESC, concurrent_viewers DESC, created_at DESC")

	if err := searchQuery.Offset(offset).Limit(limit).Find(&streams).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to search streams",
		})
		return
	}

	// Get total count with same filters
	countQuery := h.db.Model(&models.Stream{}).
		Where("title ILIKE ? OR description ILIKE ?", "%"+query+"%", "%"+query+"%")

	if category != "" {
		countQuery = countQuery.Joins("JOIN categories ON streams.category_id = categories.id").Where("categories.name = ?", category)
	}
	if isLive == "true" {
		countQuery = countQuery.Where("status = ?", "live")
	}
	countQuery.Count(&total)

	// Remove passwords from streamers
	for i := range streams {
		streams[i].Channel.User.PasswordHash = ""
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

func (h *StreamHandler) GetCategories(c *gin.Context) {
	var categories []models.Category
	if err := h.db.Find(&categories).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch categories",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    categories,
	})
}

// Helper function to generate stream key
func generateStreamKey() string {
	// In production, use a proper random string generator
	return "sk_" + strconv.FormatInt(time.Now().UnixNano(), 36)
}
