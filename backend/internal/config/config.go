// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime settings.
type Config struct {
	Env             string
	ListenAddr      string
	DatabaseURL     string
	DBWaitTimeout   time.Duration
	ReconnectGrace  time.Duration
	AllowedOrigins  []string
	CookieSecure    bool
	TrustProxy      bool
	SessionTTL      time.Duration
	WSMaxMessage    int64
	LogLevel        string
	ShutdownTimeout time.Duration
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	c := Config{
		Env:             env("APP_ENV", "development"),
		ListenAddr:      env("LISTEN_ADDR", ":8000"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		AllowedOrigins:  splitList(os.Getenv("ALLOWED_ORIGINS")),
		LogLevel:        env("LOG_LEVEL", "info"),
		ShutdownTimeout: 15 * time.Second,
	}
	var err error
	if c.DBWaitTimeout, err = seconds("DB_WAIT_TIMEOUT_SECONDS", 60); err != nil {
		return c, err
	}
	if c.ReconnectGrace, err = seconds("RECONNECT_GRACE_SECONDS", 120); err != nil {
		return c, err
	}
	hours, err := intEnv("SESSION_TTL_HOURS", 24*30)
	if err != nil {
		return c, err
	}
	c.SessionTTL = time.Duration(hours) * time.Hour
	maxMsg, err := intEnv("WS_MAX_MESSAGE_BYTES", 8192)
	if err != nil {
		return c, err
	}
	c.WSMaxMessage = int64(maxMsg)
	if c.CookieSecure, err = boolEnv("COOKIE_SECURE", false); err != nil {
		return c, err
	}
	if c.TrustProxy, err = boolEnv("TRUST_PROXY", true); err != nil {
		return c, err
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	return c, nil
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func intEnv(key string, def int) (int, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer", key)
	}
	return n, nil
}

func seconds(key string, def int) (time.Duration, error) {
	n, err := intEnv(key, def)
	return time.Duration(n) * time.Second, err
}

func boolEnv(key string, def bool) (bool, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean", key)
	}
	return b, nil
}

func splitList(v string) []string {
	var out []string
	for s := range strings.SplitSeq(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
