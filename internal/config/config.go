package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL string
	HTTPAddr    string
	LogLevel    string

	ReportingKeyFile  string
	AuthOwnerID       string
	PlatformURL       string
	AuthIssuer        string
	AuthAudience      string
	AuthPublicKeyFile string

	CatalogURL              string
	ExtensionsDir           string
	ExtensionPolicyFile     string
	ExtensionsPublicKeyFile string

	DBMaxOpenConns    int
	DBMaxIdleConns    int
	DBConnMaxLifetime time.Duration
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		HTTPAddr:    getEnvDefault("HTTP_ADDR", ":8080"),
		LogLevel:    getEnvDefault("LOG_LEVEL", "info"),

		ReportingKeyFile:  strings.TrimSpace(os.Getenv("INSTANCE_REPORTING_KEY_FILE")),
		PlatformURL:       strings.TrimRight(strings.TrimSpace(os.Getenv("PLATFORM_URL")), "/"),
		AuthOwnerID:       strings.TrimSpace(os.Getenv("AUTH_OWNER_ID")),
		AuthIssuer:        os.Getenv("AUTH_ISSUER"),
		AuthAudience:      os.Getenv("AUTH_AUDIENCE"),
		AuthPublicKeyFile: os.Getenv("AUTH_PUBLIC_KEY_FILE"),

		CatalogURL:              strings.TrimSpace(os.Getenv("EXTENSIONS_CATALOG_URL")),
		ExtensionsDir:           strings.TrimSpace(os.Getenv("EXTENSIONS_DIR")),
		ExtensionPolicyFile:     strings.TrimSpace(os.Getenv("EXTENSIONS_POLICY_FILE")),
		ExtensionsPublicKeyFile: strings.TrimSpace(os.Getenv("EXTENSIONS_PUBLIC_KEY_FILE")),

		DBMaxOpenConns:    getEnvIntDefault("DB_MAX_OPEN_CONNS", 25),
		DBMaxIdleConns:    getEnvIntDefault("DB_MAX_IDLE_CONNS", 5),
		DBConnMaxLifetime: getEnvDurationDefault("DB_CONN_MAX_LIFETIME", 5*time.Minute),
	}

	if file := strings.TrimSpace(os.Getenv("DATABASE_URL_FILE")); file != "" {
		if cfg.DatabaseURL != "" {
			return nil, fmt.Errorf("configure only one of DATABASE_URL and DATABASE_URL_FILE")
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("read DATABASE_URL_FILE: %w", err)
		}
		cfg.DatabaseURL = strings.TrimSpace(string(raw))
	}
	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	if strings.TrimSpace(cfg.AuthIssuer) == "" ||
		strings.TrimSpace(cfg.AuthAudience) == "" ||
		strings.TrimSpace(cfg.AuthPublicKeyFile) == "" {
		return nil, fmt.Errorf("AUTH_ISSUER, AUTH_AUDIENCE and AUTH_PUBLIC_KEY_FILE are required")
	}
	if (cfg.ExtensionsDir == "") != (cfg.ExtensionsPublicKeyFile == "") {
		return nil, fmt.Errorf("EXTENSIONS_DIR and EXTENSIONS_PUBLIC_KEY_FILE must be configured together")
	}

	if cfg.ReportingKeyFile != "" && cfg.PlatformURL == "" {
		return nil, fmt.Errorf("INSTANCE_REPORTING_KEY_FILE requires PLATFORM_URL")
	}
	if cfg.PlatformURL != "" {
		u, err := url.Parse(cfg.PlatformURL)
		if cfg.AuthOwnerID == "" || err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || (u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())) {
			return nil, fmt.Errorf("PLATFORM_URL requires AUTH_OWNER_ID and an HTTPS origin or loopback HTTP")
		}
	}
	if cfg.CatalogURL == "platform" && cfg.ReportingKeyFile == "" {
		return nil, fmt.Errorf("platform catalog requires INSTANCE_REPORTING_KEY_FILE")
	}
	if cfg.CatalogURL != "" && cfg.ExtensionsDir == "" {
		return nil, fmt.Errorf("store requires EXTENSIONS_DIR and EXTENSIONS_PUBLIC_KEY_FILE")
	}
	return cfg, nil
}

func getEnvDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvIntDefault(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func getEnvDurationDefault(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
