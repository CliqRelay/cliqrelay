package constants

import (
	"log"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type EnvConfig struct {
	RedisURL              string
	EventBusConsumerGroup string
	S3Endpoint            string
	S3Region              string
	S3AccessKeyID         string
	S3SecretAccessKey     string
	S3Bucket              string
	S3PresignedURLExpiry  string
	S3ManageBucketCORS    bool
	SMTPHost              string
	SMTPPort              string
	AuthulaBaseURL        string
	AuthulaSecret         string
	ClientURL             string
	ExtensionURL          string
	OpenAPISpecVersion    string
	DatabaseURL           string
	StandaloneMode        string
	BaseURL               string
	Port                  string
	GoEnvironment         string
	LogLevel              string
	OpenAIBaseURL         string
	OpenAIAPIKey          string
	OpenAIModel           string
	AIModelSupportsVision *bool
	AIRequestTimeout      time.Duration
	AIFeatures            AIFeatures
}

func LoadEnvConfig() *EnvConfig {
	env := os.Getenv("GO_ENV")

	// Only attempt to load .env files in local development.
	// Production configurations should be explicitly injected into the container environment.
	if env == "" || strings.ToLower(env) == "development" {
		if err := godotenv.Load(); err != nil {
			log.Println("Note: No .env file found, relying on system environment variables.")
		}
	}

	aiFeatures, err := ParseAIFeatures(os.Getenv("AI_FEATURES"))
	if err != nil {
		log.Printf("Invalid AI_FEATURES, AI features disabled: %v", err)
		aiFeatures = AIFeatures{}
	}

	envConfig := &EnvConfig{
		RedisURL:              os.Getenv("REDIS_URL"),
		EventBusConsumerGroup: os.Getenv("EVENT_BUS_CONSUMER_GROUP"),
		S3Endpoint:            os.Getenv("S3_ENDPOINT"),
		S3Region:              defaultEnv("S3_REGION", "us-east-1"),
		S3AccessKeyID:         os.Getenv("S3_ACCESS_KEY_ID"),
		S3SecretAccessKey:     os.Getenv("S3_SECRET_ACCESS_KEY"),
		S3Bucket:              os.Getenv("S3_BUCKET"),
		S3PresignedURLExpiry:  defaultEnv("S3_PRESIGNED_URL_EXPIRY", "15m"),
		S3ManageBucketCORS:    os.Getenv("S3_MANAGE_BUCKET_CORS") == "true",
		SMTPHost:              os.Getenv("SMTP_HOST"),
		SMTPPort:              os.Getenv("SMTP_PORT"),
		AuthulaBaseURL:        os.Getenv("AUTHULA_BASE_URL"),
		AuthulaSecret:         os.Getenv("AUTHULA_SECRET"),
		ClientURL:             os.Getenv("CLIENT_URL"),
		ExtensionURL:          os.Getenv("EXTENSION_URL"),
		OpenAPISpecVersion:    defaultEnv("OPENAPI_SPEC_VERSION", "0.1.0"),
		DatabaseURL:           os.Getenv("DATABASE_URL"),
		StandaloneMode:        defaultEnv("STANDALONE_MODE", "true"),
		BaseURL:               os.Getenv("BASE_URL"),
		Port:                  defaultEnv("PORT", "8080"),
		GoEnvironment:         defaultEnv("GO_ENV", "development"),
		LogLevel:              defaultEnv("LOG_LEVEL", "debug"),
		OpenAIBaseURL:         defaultEnv("OPENAI_BASE_URL", "https://api.openai.com/v1"),
		OpenAIAPIKey:          os.Getenv("OPENAI_API_KEY"),
		OpenAIModel:           os.Getenv("OPENAI_MODEL"),
		AIModelSupportsVision: parseVisionOverride(),
		AIRequestTimeout:      parseAIRequestTimeout(),
		AIFeatures:            aiFeatures,
	}

	return envConfig
}

func parseVisionOverride() *bool {
	raw, ok := os.LookupEnv("AI_MODEL_SUPPORTS_VISION")
	if !ok {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true":
		return new(true)
	case "false":
		return new(false)
	default:
		return nil
	}
}

func parseAIRequestTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv("AI_REQUEST_TIMEOUT"))
	if raw == "" {
		return 60 * time.Second
	}
	timeout, err := time.ParseDuration(raw)
	if err != nil || timeout <= 0 {
		return 60 * time.Second
	}
	return timeout
}

func defaultEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
