// Package config loads application configuration from environment variables.
package config

import "os"

// Service holds the configuration for a list checker service.
type Service struct {
	Port      string
	RedisAddr string
}

// Bloom holds Bloom filter specific tuning parameters.
type Bloom struct {
	ExpectedItems uint
	FPRate        float64
}

// LoadService reads service config from environment with sensible defaults.
func LoadService(defaultPort string) Service {
	return Service{
		Port:      envOr("PORT", defaultPort),
		RedisAddr: envOr("REDIS_ADDR", "redis:6379"),
	}
}

// DefaultBloom returns default Bloom filter parameters.
// 1M expected items, 1% false positive rate.
func DefaultBloom() Bloom {
	return Bloom{
		ExpectedItems: 1_000_000,
		FPRate:        0.01,
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
