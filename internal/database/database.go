package database

import (
	"fmt"
	"log"
	"os"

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
	return runSQLMigrations(db)
}

func runSQLMigrations(db *gorm.DB) error {
	migrationFiles := []string{
		"migrations/001_create_users.sql",
		"migrations/002_create_categories.sql",
		"migrations/003_create_sessions.sql",
		"migrations/004_create_wallets.sql",
		"migrations/005_create_channels.sql",
		"migrations/006_create_streams.sql",
		"migrations/007_create_follows.sql",
		"migrations/008_create_remaining_tables.sql",
	}

	for _, file := range migrationFiles {
		log.Printf("Running migration: %s", file)
		if err := executeSQLFile(db, file); err != nil {
			return fmt.Errorf("failed to execute migration %s: %w", file, err)
		}
		log.Printf("Migration %s completed successfully", file)
	}

	log.Println("All database migrations completed successfully")
	return nil
}

func executeSQLFile(db *gorm.DB, filename string) error {
	content, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("failed to read migration file %s: %w", filename, err)
	}

	// Execute the SQL content
	if err := db.Exec(string(content)).Error; err != nil {
		return fmt.Errorf("failed to execute SQL from %s: %w", filename, err)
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
