package config

import "os"

type Config struct {
	DatabaseURL string
	Port        string
	JWTSecret   string // new secret key for JWT!!
}

func Load() *Config {
	return &Config{
		DatabaseURL: getEnv("DATABASE_URL", "host=localhost user=postgres password=postgres dbname=postgres sslmode=disable"),
		Port:        getEnv("PORT", "8000"),
		JWTSecret:   getEnv("JWT_SECRET", "will change this in production"), // CHANGE THIS IN PRODUCTION!!
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
