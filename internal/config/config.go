package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port      string
	Database  DatabaseConfig
	JWTSecret string
	JWTExpiry time.Duration
	CORS      CORSConfig
	Upload    UploadConfig
}

type DatabaseConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
}

type CORSConfig struct {
	Origins []string
}

type UploadConfig struct {
	Path    string
	MaxSize int64
}

func Load() *Config {
	jwtExpiry, _ := time.ParseDuration(getEnv("JWT_EXPIRES_IN", "24h"))
	maxUploadSize, _ := strconv.ParseInt(getEnv("MAX_UPLOAD_SIZE", "10485760"), 10, 64)

	return &Config{
		Port: getEnv("PORT", "8080"),
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     getEnv("DB_USER", "postgres"),
			Password: getEnv("DB_PASSWORD", "password"),
			Name:     getEnv("DB_NAME", "streaming_platform"),
			SSLMode:  getEnv("DB_SSL_MODE", "disable"),
		},
		JWTSecret: getEnv("JWT_SECRET", "your-secret-key"),
		JWTExpiry: jwtExpiry,
		CORS: CORSConfig{
			Origins: []string{
				getEnv("CORS_ORIGINS", "http://localhost:3000"),
			},
		},
		Upload: UploadConfig{
			Path:    getEnv("UPLOAD_PATH", "./uploads"),
			MaxSize: maxUploadSize,
		},
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
