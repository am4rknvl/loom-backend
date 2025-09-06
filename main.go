// @title Streaming Platform API
// @version 1.0
// @description A Twitch-like streaming platform backend with tipping functionality
// @termsOfService http://swagger.io/terms/

// @contact.name API Support
// @contact.url http://www.swagger.io/support
// @contact.email support@swagger.io

// @license.name MIT
// @license.url https://opensource.org/licenses/MIT

// @host localhost:8080
// @BasePath /api
// @schemes http https

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Type "Bearer" followed by a space and JWT token.

package main

import (
	"log"
	"os"

	"streaming-platform-backend/docs"
	"streaming-platform-backend/internal/config"
	"streaming-platform-backend/internal/database"
	"streaming-platform-backend/internal/handlers"
	"streaming-platform-backend/internal/middleware"
	"streaming-platform-backend/internal/websocket"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	// Initialize configuration
	cfg := config.Load()

	// Initialize database
	db, err := database.Initialize(cfg)
	if err != nil {
		log.Fatal("Failed to initialize database:", err)
	}

	// Initialize WebSocket hub
	hub := websocket.NewHub()
	go hub.Run()

	// Initialize handlers
	authHandler := handlers.NewAuthHandler(db, cfg)
	userHandler := handlers.NewUserHandler(db)
	streamHandler := handlers.NewStreamHandler(db)
	tipHandler := handlers.NewTipHandler(db)
	adminHandler := handlers.NewAdminHandler(db)

	// Setup Gin router
	r := gin.Default()

	// CORS middleware
	corsConfig := cors.DefaultConfig()
	corsConfig.AllowOrigins = []string{"http://localhost:3000", "http://127.0.0.1:3000"}
	corsConfig.AllowCredentials = true
	corsConfig.AllowHeaders = []string{"Origin", "Content-Length", "Content-Type", "Authorization"}
	r.Use(cors.New(corsConfig))

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	// Swagger documentation
	docs.SwaggerInfo.Title = "Streaming Platform API"
	docs.SwaggerInfo.Description = "A Twitch-like streaming platform backend with tipping functionality"
	docs.SwaggerInfo.Version = "1.0"
	docs.SwaggerInfo.Host = "localhost:8080"
	docs.SwaggerInfo.BasePath = "/api/v1"
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// WebSocket endpoint
	r.GET("/ws", hub.ServeWS)

	// API routes
	api := r.Group("/api")
	{
		// Auth routes
		auth := api.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
			auth.POST("/logout", middleware.AuthMiddleware(cfg.JWTSecret), authHandler.Logout)
			auth.POST("/refresh", middleware.AuthMiddleware(cfg.JWTSecret), authHandler.RefreshToken)
			auth.POST("/reset-password", authHandler.ResetPassword)
		}

		// User routes
		users := api.Group("/users")
		users.Use(middleware.AuthMiddleware(cfg.JWTSecret))
		{
			users.GET("/profile", userHandler.GetProfile)
			users.PUT("/profile", userHandler.UpdateProfile)
			users.GET("/followers", userHandler.GetFollowers)
			users.GET("/following", userHandler.GetFollowing)
			users.GET("/watch-history", userHandler.GetWatchHistory)
			users.POST("/channel", userHandler.CreateChannel)
			users.GET("/channel", userHandler.GetChannel)
		}

		// Stream routes
		streams := api.Group("/streams")
		{
			streams.GET("", streamHandler.GetStreams)
			streams.GET("/trending", streamHandler.GetTrendingStreams)
			streams.GET("/categories", streamHandler.GetCategories)
			streams.GET("/search", streamHandler.SearchStreams)
			streams.GET("/:id", streamHandler.GetStream)

			// Protected stream routes
			protected := streams.Group("")
			protected.Use(middleware.AuthMiddleware(cfg.JWTSecret))
			{
				protected.POST("", streamHandler.CreateStream)
				protected.PUT("/:id", streamHandler.UpdateStream)
				protected.DELETE("/:id", streamHandler.DeleteStream)
				protected.POST("/:id/follow", streamHandler.FollowStream)
				protected.DELETE("/:id/follow", streamHandler.UnfollowStream)
			}
		}

		// Tip routes
		tips := api.Group("/tips")
		tips.Use(middleware.AuthMiddleware(cfg.JWTSecret))
		{
			tips.POST("", tipHandler.CreateTip)
			tips.GET("/history", tipHandler.GetTips)
			tips.GET("/balance", tipHandler.GetBalance)
			tips.POST("/withdraw", tipHandler.WithdrawFunds)
		}

		// Admin routes
		admin := api.Group("/admin")
		admin.Use(middleware.AuthMiddleware(cfg.JWTSecret))
		admin.Use(middleware.AdminMiddleware())
		{
			admin.GET("/users", adminHandler.GetUsers)
			admin.GET("/streams", adminHandler.GetStreams)
			admin.GET("/transactions", adminHandler.GetTransactions)
			admin.GET("/analytics", adminHandler.GetAnalytics)
			admin.PUT("/users/:id/ban", adminHandler.BanUser)
			admin.PUT("/users/:id/unban", adminHandler.UnbanUser)
		}
	}

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Server starting on port %s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatal("Failed to start server:", err)
	}
}
