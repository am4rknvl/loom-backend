package database

import (
	"fmt"
	"log"

	"streaming-platform-backend/internal/config"
	"streaming-platform-backend/internal/models"
	"streaming-platform-backend/internal/utils"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Initialize(cfg *config.Config) (*gorm.DB, error) {
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s",
		cfg.Database.Host,
		cfg.Database.User,
		cfg.Database.Password,
		cfg.Database.Name,
		cfg.Database.Port,
		cfg.Database.SSLMode,
	)

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Info),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// Auto-migrate the schema
	if err := AutoMigrate(db); err != nil {
		return nil, fmt.Errorf("failed to migrate database: %w", err)
	}

	// Seed initial data
	if err := SeedData(db); err != nil {
		log.Printf("Warning: failed to seed data: %v", err)
	}

	log.Println("Database initialized successfully")
	return db, nil
}

func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&models.User{},
		&models.Session{},
		&models.Channel{},
		&models.Stream{},
		&models.VOD{},
		&models.WatchHistory{},
		&models.Follow{},
		&models.Notification{},
		&models.ChatMessage{},
		&models.ChatModeration{},
		&models.Wallet{},
		&models.LedgerEntry{},
		&models.Tip{},
		&models.Payout{},
		&models.Report{},
	)
}

func SeedData(db *gorm.DB) error {
	// Create admin user if it doesn't exist
	var adminUser models.User
	if err := db.Where("email = ?", "admin@example.com").First(&adminUser).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			hashedPassword, err := hashPassword("admin123")
			if err != nil {
				return fmt.Errorf("failed to hash admin password: %w", err)
			}

			admin := models.User{
				Username:     "admin",
				Email:        "admin@example.com",
				PasswordHash: hashedPassword,
				Role:         "admin",
				EmailVerified: true,
			}

			if err := db.Create(&admin).Error; err != nil {
				return fmt.Errorf("failed to create admin user: %w", err)
			}

			// Create wallet for admin user
			wallet := models.Wallet{
				UserID:         admin.ID,
				AvailableCents: 0,
				PendingCents:   0,
				Currency:       "ETB",
			}
			if err := db.Create(&wallet).Error; err != nil {
				return fmt.Errorf("failed to create admin wallet: %w", err)
			}
		}
	}

	return nil
}

// Helper function for password hashing
func hashPassword(password string) (string, error) {
	return utils.HashPassword(password)
}
