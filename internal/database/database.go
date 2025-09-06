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
	// Enable required PostgreSQL extensions
	if err := enableExtensions(db); err != nil {
		return fmt.Errorf("failed to enable extensions: %w", err)
	}

	// Migrate tables in dependency order - one at a time to ensure proper sequencing
	// 1. Independent tables first
	if err := db.AutoMigrate(&models.User{}); err != nil {
		return err
	}
	if err := db.AutoMigrate(&models.Category{}); err != nil {
		return err
	}
	
	// 2. Tables that depend on User
	if err := db.AutoMigrate(&models.Session{}); err != nil {
		return fmt.Errorf("failed to migrate Session: %w", err)
	}
	if err := db.AutoMigrate(&models.Wallet{}); err != nil {
		return fmt.Errorf("failed to migrate Wallet: %w", err)
	}
	
	log.Println("Creating channels table...")
	if err := db.AutoMigrate(&models.Channel{}); err != nil {
		return fmt.Errorf("failed to migrate Channel: %w", err)
	}
	log.Println("Channels table created successfully")
	
	// 3. Tables that depend on Channel
	if err := db.AutoMigrate(&models.Stream{}); err != nil {
		return err
	}
	if err := db.AutoMigrate(&models.Follow{}); err != nil {
		return err
	}
	
	// 4. Tables that depend on Stream
	if err := db.AutoMigrate(&models.VOD{}); err != nil {
		return err
	}
	if err := db.AutoMigrate(&models.ChatMessage{}); err != nil {
		return err
	}
	if err := db.AutoMigrate(&models.ChatModeration{}); err != nil {
		return err
	}
	
	// 5. Tables that depend on User and Stream
	if err := db.AutoMigrate(&models.WatchHistory{}); err != nil {
		return err
	}
	if err := db.AutoMigrate(&models.Tip{}); err != nil {
		return err
	}
	
	// 6. Remaining tables
	if err := db.AutoMigrate(&models.LedgerEntry{}); err != nil {
		return err
	}
	if err := db.AutoMigrate(&models.Notification{}); err != nil {
		return err
	}
	if err := db.AutoMigrate(&models.Payout{}); err != nil {
		return err
	}
	if err := db.AutoMigrate(&models.Report{}); err != nil {
		return err
	}
	
	return nil
}

func enableExtensions(db *gorm.DB) error {
	// Enable citext extension for case-insensitive text
	if err := db.Exec("CREATE EXTENSION IF NOT EXISTS citext;").Error; err != nil {
		return fmt.Errorf("failed to enable citext extension: %w", err)
	}

	// Enable uuid-ossp extension for UUID generation
	if err := db.Exec("CREATE EXTENSION IF NOT EXISTS \"uuid-ossp\";").Error; err != nil {
		return fmt.Errorf("failed to enable uuid-ossp extension: %w", err)
	}

	return nil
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
				Username:      "admin",
				Email:         "admin@example.com",
				PasswordHash:  hashedPassword,
				Role:          "admin",
				EmailVerified: true,
			}

			if err := db.Create(&admin).Error; err != nil {
				return fmt.Errorf("failed to create admin user: %w", err)
			}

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

func hashPassword(password string) (string, error) {
	return utils.HashPassword(password)
}
