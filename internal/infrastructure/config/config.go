package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/spf13/viper"
)

type Config struct {
	AppEnv               string        `mapstructure:"APP_ENV"`
	Port                 string        `mapstructure:"PORT"`
	DBHost               string        `mapstructure:"DB_HOST"`
	DBPort               string        `mapstructure:"DB_PORT"`
	DBUser               string        `mapstructure:"DB_USER"`
	DBPassword           string        `mapstructure:"DB_PASSWORD"`
	DBName               string        `mapstructure:"DB_NAME"`
	DBSSLMode            string        `mapstructure:"DB_SSLMODE"`
	DBMaxOpenConns       int           `mapstructure:"DB_MAX_OPEN_CONNS"`
	DBMaxIdleConns       int           `mapstructure:"DB_MAX_IDLE_CONNS"`
	DBConnMaxLifetime    time.Duration `mapstructure:"DB_CONN_MAX_LIFETIME"`
	DBConnMaxIdleTime    time.Duration `mapstructure:"DB_CONN_MAX_IDLE_TIME"`
	TokenSymmetricKey    string        `mapstructure:"TOKEN_SYMMETRIC_KEY"`
	TokenDuration        time.Duration `mapstructure:"TOKEN_DURATION"`
	RefreshTokenDuration time.Duration `mapstructure:"REFRESH_TOKEN_DURATION"`
	OTPExpiration        time.Duration `mapstructure:"OTP_EXPIRATION"`
	OTPCooldown          time.Duration `mapstructure:"OTP_COOLDOWN"`
	MaxLoginAttempts     int           `mapstructure:"MAX_LOGIN_ATTEMPTS"`
	LoginLockoutDuration time.Duration `mapstructure:"LOGIN_LOCKOUT_DURATION"`
	SMTPHost             string        `mapstructure:"SMTP_HOST"`
	SMTPPort             string        `mapstructure:"SMTP_PORT"`
	SMTPUsername         string        `mapstructure:"SMTP_USERNAME"`
	SMTPUser             string        `mapstructure:"SMTP_USER"`
	SMTPPassword         string        `mapstructure:"SMTP_PASSWORD"`
	SMTPPass             string        `mapstructure:"SMTP_PASS"`
	SMTPFrom             string        `mapstructure:"SMTP_FROM"`
	SMTPFromName         string        `mapstructure:"SMTP_FROM_NAME"`
	SMTPSSL              bool          `mapstructure:"SMTP_SSL"`
	OTPEncryptionKey     string        `mapstructure:"OTP_ENCRYPTION_KEY"`
	RedisHost            string        `mapstructure:"REDIS_HOST"`
	RedisPort            string        `mapstructure:"REDIS_PORT"`
	RedisPassword        string        `mapstructure:"REDIS_PASSWORD"`
	RedisDB              int           `mapstructure:"REDIS_DB"`
	RedisPoolSize        int           `mapstructure:"REDIS_POOL_SIZE"`
	RedisMinIdleConns    int           `mapstructure:"REDIS_MIN_IDLE_CONNS"`
	MaxUserSessions        int           `mapstructure:"MAX_USER_SESSIONS"`
	MaxWorkspacesPerUser   int           `mapstructure:"MAX_WORKSPACES_PER_USER"`
	MaxMembersPerWorkspace int           `mapstructure:"MAX_MEMBERS_PER_WORKSPACE"`
	GRPCPort             string        `mapstructure:"GRPC_PORT"`
	GRPCHost             string        `mapstructure:"GRPC_HOST"`
	DuitkuMerchantCode   string        `mapstructure:"DUITKU_MERCHANT_CODE"`
	DuitkuAPIKey         string        `mapstructure:"DUITKU_API_KEY"`
	DuitkuSandbox        bool          `mapstructure:"DUITKU_SANDBOX"`
	DutikuSandbox        bool          `mapstructure:"DUTIKU_SANDBOX"`
	DuitkuCallbackURL    string        `mapstructure:"DUITKU_CALLBACK_URL"`
	DuitkuReturnURL      string        `mapstructure:"DUITKU_RETURN_URL"`
	SentryDSN            string        `mapstructure:"SENTRY_DSN"`
	S3Endpoint           string        `mapstructure:"S3_ENDPOINT"`
	S3Region             string        `mapstructure:"S3_REGION"`
	S3Bucket             string        `mapstructure:"S3_BUCKET"`
	S3AccessKeyID        string        `mapstructure:"S3_ACCESS_KEY_ID"`
	S3SecretAccessKey    string        `mapstructure:"S3_SECRET_ACCESS_KEY"`
	S3UsePathStyle       bool          `mapstructure:"S3_USE_PATH_STYLE"`
	S3PresignExpiry      time.Duration `mapstructure:"S3_PRESIGN_EXPIRY"`
	ReleasePublishSecret string        `mapstructure:"RELEASE_PUBLISH_SECRET"`
	GoogleClientID        string        `mapstructure:"GOOGLE_CLIENT_ID"`
	GoogleClientSecret    string        `mapstructure:"GOOGLE_CLIENT_SECRET"`
	GoogleAndroidClientID string        `mapstructure:"GOOGLE_ANDROID_CLIENT_ID"`
	GoogleIOSClientID     string        `mapstructure:"GOOGLE_IOS_CLIENT_ID"`
	GitHubClientID        string        `mapstructure:"GITHUB_CLIENT_ID"`
	GitHubClientSecret    string        `mapstructure:"GITHUB_CLIENT_SECRET"`
}

func LoadConfig(path string) (*Config, error) {
	viper.AddConfigPath(path)
	viper.SetConfigName(".env")
	viper.SetConfigType("env")

	viper.AutomaticEnv()

	viper.SetDefault("APP_ENV", "development")
	viper.SetDefault("PORT", "8080")
	viper.SetDefault("DB_HOST", "localhost")
	viper.SetDefault("DB_PORT", "5432")
	viper.SetDefault("DB_USER", "postgres")
	viper.SetDefault("DB_PASSWORD", "postgres")
	viper.SetDefault("DB_NAME", "koda_api")
	viper.SetDefault("DB_SSLMODE", "disable")
	viper.SetDefault("DB_MAX_OPEN_CONNS", 100)
	viper.SetDefault("DB_MAX_IDLE_CONNS", 50)
	viper.SetDefault("DB_CONN_MAX_LIFETIME", "15m")
	viper.SetDefault("DB_CONN_MAX_IDLE_TIME", "5m")
	viper.SetDefault("TOKEN_SYMMETRIC_KEY", "12345678901234567890123456789012") // Must be 32 chars for PASETO v2
	viper.SetDefault("TOKEN_DURATION", "24h")
	viper.SetDefault("REFRESH_TOKEN_DURATION", "48h")
	viper.SetDefault("SMTP_HOST", "smtp.sumopod.com")
	viper.SetDefault("SMTP_PORT", "465")
	viper.SetDefault("SMTP_USERNAME", "")
	viper.SetDefault("SMTP_USER", "")
	viper.SetDefault("SMTP_PASSWORD", "")
	viper.SetDefault("SMTP_PASS", "")
	viper.SetDefault("SMTP_FROM", "noreply@kodahq.cloud")
	viper.SetDefault("SMTP_FROM_NAME", "Koda API")
	viper.SetDefault("SMTP_SSL", true)
	viper.SetDefault("OTP_ENCRYPTION_KEY", "12345678901234567890123456789012") // 32-byte key for AES-256-GCM
	viper.SetDefault("REDIS_HOST", "localhost")
	viper.SetDefault("REDIS_PORT", "6379")
	viper.SetDefault("REDIS_PASSWORD", "")
	viper.SetDefault("REDIS_DB", 0)
	viper.SetDefault("REDIS_POOL_SIZE", 100)
	viper.SetDefault("REDIS_MIN_IDLE_CONNS", 20)
	viper.SetDefault("OTP_EXPIRATION", "10m")
	viper.SetDefault("OTP_COOLDOWN", "3m")
	viper.SetDefault("MAX_LOGIN_ATTEMPTS", 3)
	viper.SetDefault("LOGIN_LOCKOUT_DURATION", "5m")
	viper.SetDefault("MAX_USER_SESSIONS", 3)
	viper.SetDefault("MAX_WORKSPACES_PER_USER", 20)
	viper.SetDefault("MAX_MEMBERS_PER_WORKSPACE", 100)
	viper.SetDefault("GRPC_PORT", "50051")
	viper.SetDefault("GRPC_HOST", "0.0.0.0")
	viper.SetDefault("DUITKU_MERCHANT_CODE", "")
	viper.SetDefault("DUITKU_API_KEY", "")
	viper.SetDefault("DUITKU_SANDBOX", true)
	viper.SetDefault("DUTIKU_SANDBOX", true)
	viper.SetDefault("DUITKU_CALLBACK_URL", "")
	viper.SetDefault("DUITKU_RETURN_URL", "")
	viper.SetDefault("SENTRY_DSN", "")
	viper.SetDefault("S3_ENDPOINT", "")
	viper.SetDefault("S3_REGION", "us-east-1")
	viper.SetDefault("S3_BUCKET", "")
	viper.SetDefault("S3_ACCESS_KEY_ID", "")
	viper.SetDefault("S3_SECRET_ACCESS_KEY", "")
	viper.SetDefault("S3_USE_PATH_STYLE", true)
	viper.SetDefault("S3_PRESIGN_EXPIRY", "15m")
	viper.SetDefault("RELEASE_PUBLISH_SECRET", "")
	viper.SetDefault("GOOGLE_CLIENT_ID", "")
	viper.SetDefault("GOOGLE_CLIENT_SECRET", "")
	viper.SetDefault("GOOGLE_ANDROID_CLIENT_ID", "")
	viper.SetDefault("GOOGLE_IOS_CLIENT_ID", "")
	viper.SetDefault("GITHUB_CLIENT_ID", "")
	viper.SetDefault("GITHUB_CLIENT_SECRET", "")

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			log.Warn().Msg("No .env file found, using environment variables and defaults")
		} else {
			return nil, fmt.Errorf("error reading config file: %w", err)
		}
	}

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unable to decode into struct: %w", err)
	}

	// Resolve alias for MAX_SESSIONS if MAX_USER_SESSIONS wasn't explicitly set
	if viper.IsSet("MAX_SESSIONS") && !viper.IsSet("MAX_USER_SESSIONS") {
		cfg.MaxUserSessions = viper.GetInt("MAX_SESSIONS")
	}
	if cfg.MaxUserSessions <= 0 {
		cfg.MaxUserSessions = 3
	}

	// Resolve aliases for SMTP User and Password
	if cfg.SMTPUsername == "" && cfg.SMTPUser != "" {
		cfg.SMTPUsername = cfg.SMTPUser
	}
	if cfg.SMTPPassword == "" && cfg.SMTPPass != "" {
		cfg.SMTPPassword = cfg.SMTPPass
	}
	if cfg.SMTPFromName == "" {
		cfg.SMTPFromName = "Koda API"
	}

	// Resolve alias for DUITKU_SANDBOX / DUTIKU_SANDBOX
	if viper.IsSet("DUTIKU_SANDBOX") && !viper.IsSet("DUITKU_SANDBOX") {
		cfg.DuitkuSandbox = cfg.DutikuSandbox
	}

	const defaultInsecureKey = "12345678901234567890123456789012"
	env := strings.ToLower(strings.TrimSpace(cfg.AppEnv))
	if env != "" && env != "development" && env != "dev" && env != "test" {
		if cfg.TokenSymmetricKey == defaultInsecureKey || len(cfg.TokenSymmetricKey) != 32 {
			return nil, fmt.Errorf("TOKEN_SYMMETRIC_KEY must be set to a unique 32-character secret in %s", cfg.AppEnv)
		}
		if cfg.OTPEncryptionKey == defaultInsecureKey || len(cfg.OTPEncryptionKey) != 32 {
			return nil, fmt.Errorf("OTP_ENCRYPTION_KEY must be set to a unique 32-character secret in %s", cfg.AppEnv)
		}
	}

	return &cfg, nil
}

func (c *Config) DSN() string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s timezone=UTC",
		c.DBHost, c.DBPort, c.DBUser, c.DBPassword, c.DBName, c.DBSSLMode)
}

func (c *Config) MigrationURL() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s&timezone=UTC",
		c.DBUser, c.DBPassword, c.DBHost, c.DBPort, c.DBName, c.DBSSLMode)
}

func (c *Config) DuitkuBaseURL() string {
	if c.DuitkuSandbox {
		return "https://sandbox.duitku.com"
	}
	return "https://passport.duitku.com"
}

