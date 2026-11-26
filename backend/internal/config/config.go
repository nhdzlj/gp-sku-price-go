package config

import (
	"os"
	"strconv"
	"strings"
)

// Config holds application runtime settings loaded from environment variables.
type Config struct {
	Port         string
	MySQLHost    string
	MySQLPort    string
	MySQLDB      string
	MySQLUser    string
	MySQLPass    string
	RedisHost    string
	RedisPort    string
	CacheMode    string // "redis" or "memory"
	JWTSecret    string
	JWTExpireMs  int64
	AccountsFile string
	DefaultProxy string
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// Load reads Config from environment with sensible defaults.
func Load() *Config {
	expMs := int64(86400000)
	if v := strings.TrimSpace(os.Getenv("JWT_EXPIRATION_MS")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			expMs = n
		}
	}
	proxy := strings.TrimSpace(os.Getenv("HTTPS_PROXY"))
	if proxy == "" {
		proxy = strings.TrimSpace(os.Getenv("HTTP_PROXY"))
	}
	return &Config{
		Port:         envOr("PORT", "8080"),
		MySQLHost:    envOr("MYSQL_HOST", "mysql"),
		MySQLPort:    envOr("MYSQL_PORT", "3306"),
		MySQLDB:      envOr("MYSQL_DB", "gp_sku_price"),
		MySQLUser:    envOr("MYSQL_USER", "root"),
		MySQLPass:    envOr("MYSQL_PASSWORD", "change_me_mysql_123"),
		RedisHost:    envOr("REDIS_HOST", "redis"),
		RedisPort:    envOr("REDIS_PORT", "6379"),
		CacheMode:    strings.ToLower(envOr("CACHE_MODE", "redis")),
		JWTSecret:    envOr("JWT_SECRET", "gp-sku-price-checker-super-secret-key-2026-prod"),
		JWTExpireMs:  expMs,
		AccountsFile: envOr("ACCOUNTS_FILE", "/app/accounts.json"),
		DefaultProxy: proxy,
	}
}
