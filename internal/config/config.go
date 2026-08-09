// Package config loads the application configuration.
package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// GeminiConfig holds Gemini API settings.
type GeminiConfig struct {
	APIKey    string
	ModelName string
}

// OpenAIConfig holds OpenAI-compatible API settings.
type OpenAIConfig struct {
	APIKey    string
	BaseURL   string
	ModelName string
}

// Config unifies the entire application configuration.
type Config struct {
	DBUser        string
	DBPassword    string
	DBName        string
	DBHost        string
	DBPort        string
	EncryptionKey string

	// MaintenanceHour and MaintenanceMinute set when daily summarization may run.
	MaintenanceHour   int
	MaintenanceMinute int

	LLMProvider string
	Gemini      GeminiConfig
	OpenAI      OpenAIConfig

	TEIUrl string
}

// Load reads environment variables and returns a structured config.
func Load() *Config {
	_ = godotenv.Load()

	return &Config{
		DBUser:        getEnv("DB_USER", "postgres"),
		DBPassword:    getEnv("DB_PASSWORD", ""),
		DBName:        getEnv("DB_NAME", "memos"),
		DBHost:        getEnv("DB_HOST", "127.0.0.1"),
		DBPort:        getEnv("DB_PORT", "5432"),
		EncryptionKey: getEnv("ENCRYPTION_KEY", ""),

		MaintenanceHour:   getEnvInt("MAINTENANCE_HOUR", 7, 0, 23),
		MaintenanceMinute: getEnvInt("MAINTENANCE_MINUTE", 0, 0, 59),

		LLMProvider: getEnv("LLM_PROVIDER", "gemini"),

		Gemini: GeminiConfig{
			APIKey:    getEnv("GEMINI_API_KEY", ""),
			ModelName: getEnv("GEMINI_MODEL_NAME", "gemini-3.5-flash"),
		},

		OpenAI: OpenAIConfig{
			APIKey:    getEnv("OPENAI_API_KEY", ""),
			BaseURL:   getEnv("OPENAI_BASE_URL", "https://api.openai.com"),
			ModelName: getEnv("OPENAI_MODEL_NAME", "gpt-4o-mini"),
		},

		TEIUrl: getEnv("TEI_URL", "http://127.0.0.1:8080"),
	}
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback, min, max int) int {
	raw, exists := os.LookupEnv(key)
	if !exists {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < min || value > max {
		return fallback
	}
	return value
}
