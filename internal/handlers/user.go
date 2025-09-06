package handlers

import (
	"net/http"
	"strconv"

	"streaming-platform-backend/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type UserHandler struct {
	db *gorm.DB
}

func NewUserHandler(db *gorm.DB) *UserHandler {
	return &UserHandler{db: db}
}

func (h *UserHandler) GetProfile(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	var user models.User
	if err := h.db.First(&user, userID).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "User not found",
		})
		return
	}

	// Remove password from response
	user.PasswordHash = ""

	// Get follower and following counts
	var followerCount, followingCount int64
	// Count followers of user's channel
	h.db.Model(&models.Follow{}).Joins("JOIN channels ON follows.channel_id = channels.id").Where("channels.user_id = ?", userID).Count(&followerCount)
	// Count channels this user follows
	h.db.Model(&models.Follow{}).Where("follower_id = ?", userID).Count(&followingCount)

	// Create response with actual User model fields
	response := gin.H{
		"id":             user.ID,
		"username":       user.Username,
		"email":          user.Email,
		"role":           user.Role,
		"emailVerified":  user.EmailVerified,
		"avatarUrl":      user.AvatarURL,
		"bio":            user.Bio,
		"socials":        user.Socials,
		"followerCount":  followerCount,
		"followingCount": followingCount,
		"createdAt":      user.CreatedAt,
		"updatedAt":     user.UpdatedAt,
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    response,
	})
}

func (h *UserHandler) UpdateProfile(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	var req models.UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   err.Error(),
		})
		return
	}

	var user models.User
	if err := h.db.First(&user, userID).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "User not found",
		})
		return
	}

	// Update fields if provided
	updates := make(map[string]interface{})
	if req.Bio != nil {
		user.Bio = req.Bio
		updates["bio"] = *req.Bio
	}
	if req.AvatarURL != nil {
		user.AvatarURL = req.AvatarURL
		updates["avatar_url"] = *req.AvatarURL
	}

	if len(updates) > 0 {
		if err := h.db.Model(&user).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, models.APIResponse{
				Success: false,
				Error:   "Failed to update profile",
			})
			return
		}
	}

	// Fetch updated user
	if err := h.db.First(&user, userID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch updated profile",
		})
		return
	}

	// Remove password from response
	user.PasswordHash = ""

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    user,
		Message: "Profile updated successfully",
	})
}

func (h *UserHandler) GetFollowers(c *gin.Context) {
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

	var followers []models.Follow
	var total int64

	// Get followers with user details
	if err := h.db.Preload("Follower").Joins("JOIN channels ON follows.channel_id = channels.id").Where("channels.user_id = ?", userID).
		Offset(offset).Limit(limit).Find(&followers).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch followers",
		})
		return
	}

	// Get total count
	h.db.Model(&models.Follow{}).Joins("JOIN channels ON follows.channel_id = channels.id").Where("channels.user_id = ?", userID).Count(&total)

	// Extract follower users and remove passwords
	var followerUsers []models.User
	for _, follow := range followers {
		follow.Follower.PasswordHash = ""
		followerUsers = append(followerUsers, follow.Follower)
	}

	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}

	response := models.PaginatedResponse{
		Data:       followerUsers,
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

func (h *UserHandler) GetFollowing(c *gin.Context) {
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

	var following []models.Follow
	var total int64

	// Get following with user details
	if err := h.db.Preload("Channel").Preload("Channel.User").Where("follower_id = ?", userID).
		Offset(offset).Limit(limit).Find(&following).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch following",
		})
		return
	}

	// Get total count
	h.db.Model(&models.Follow{}).Where("follower_id = ?", userID).Count(&total)

	// Extract followed channel users and remove passwords
	var followedUsers []models.User
	for _, follow := range following {
		follow.Channel.User.PasswordHash = ""
		followedUsers = append(followedUsers, follow.Channel.User)
	}

	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}

	response := models.PaginatedResponse{
		Data:       followedUsers,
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

func (h *UserHandler) GetWatchHistory(c *gin.Context) {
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

	var watchHistory []models.WatchHistory
	var total int64

	// Get watch history with stream and channel details
	if err := h.db.Preload("Stream").Preload("Stream.Channel").Preload("Stream.Channel.User").
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Offset(offset).Limit(limit).Find(&watchHistory).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch watch history",
		})
		return
	}

	// Get total count
	h.db.Model(&models.WatchHistory{}).Where("user_id = ?", userID).Count(&total)

	// Note: Password removal would be handled in the preload if needed

	totalPages := int(total) / limit
	if int(total)%limit != 0 {
		totalPages++
	}

	response := models.PaginatedResponse{
		Data:       watchHistory,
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

func (h *UserHandler) CreateChannel(c *gin.Context) {
	// Get user ID from context
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	// Parse userID string to UUID
	userIDStr, ok := userID.(string)
	if !ok {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Invalid user ID format",
		})
		return
	}

	userUUID, err := uuid.Parse(userIDStr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Invalid user ID format",
		})
		return
	}

	// Parse request body
	var req models.CreateChannelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Invalid request body: " + err.Error(),
		})
		return
	}

	// Validate required fields
	if req.Title == nil || *req.Title == "" {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Channel title is required",
		})
		return
	}

	// Check if user already has a channel
	var existingChannel models.Channel
	if err := h.db.Where("user_id = ?", userUUID).First(&existingChannel).Error; err == nil {
		c.JSON(http.StatusConflict, models.APIResponse{
			Success: false,
			Error:   "User already has a channel",
		})
		return
	} else if err != gorm.ErrRecordNotFound {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to check existing channels",
		})
		return
	}

	// Initialize tags if nil
	tags := req.Tags
	if tags == nil {
		tags = []string{}
	}

	// Create channel
	channel := models.Channel{
		UserID:   userUUID,
		Title:    req.Title,
		Category: req.Category,
		Tags:     tags,
		IsLive:   false,
	}

	if err := h.db.Create(&channel).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to create channel",
		})
		return
	}

	// Load user relationship
	h.db.Preload("User").First(&channel, channel.ID)
	channel.User.PasswordHash = ""

	c.JSON(http.StatusCreated, models.APIResponse{
		Success: true,
		Data:    channel,
		Message: "Channel created successfully",
	})
}

func (h *UserHandler) GetChannel(c *gin.Context) {
	userID, exists := c.Get("userID")
	if !exists {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "User not authenticated",
		})
		return
	}

	var channel models.Channel
	if err := h.db.Preload("User").Where("user_id = ?", userID).First(&channel).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "Channel not found",
		})
		return
	}

	channel.User.PasswordHash = ""

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    channel,
	})
}
