// Package config reads the few server-level settings that live in the environment.
// Everything else is configured in the app itself (first-run wizard, admin settings).
package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type Config struct {
	// Addr is the listen address for plain HTTP (default ":8080").
	Addr string
	// DataDir holds the database, uploaded files, keys and local backups.
	DataDir string
	// Domain enables built-in Let's Encrypt (autocert) when set together with TLS=autocert.
	Domain string
	// TLSMode: "off" (behind a reverse proxy or plain HTTP) or "autocert".
	TLSMode string
	// PublicURL is the external base URL used in e-mailed links, e.g. https://grades.example.com.
	PublicURL string
	// TrustProxy honours X-Forwarded-For / X-Forwarded-Proto from a reverse proxy.
	TrustProxy bool
	// Location is the server time zone used for "today", edit windows and schedules.
	Location *time.Location
}

func FromEnv() (*Config, error) {
	c := &Config{
		Addr:      env("SR_ADDR", ":8080"),
		DataDir:   env("SR_DATA_DIR", "./data"),
		Domain:    os.Getenv("SR_DOMAIN"),
		TLSMode:   strings.ToLower(env("SR_TLS", "off")),
		PublicURL: strings.TrimRight(os.Getenv("SR_PUBLIC_URL"), "/"),
	}
	c.TrustProxy = os.Getenv("SR_TRUST_PROXY") == "1" || strings.EqualFold(os.Getenv("SR_TRUST_PROXY"), "true")
	tz := env("TZ", "Europe/Moscow")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("unknown time zone %q: %w", tz, err)
	}
	c.Location = loc
	switch c.TLSMode {
	case "off":
	case "autocert":
		if c.Domain == "" {
			return nil, fmt.Errorf("SR_TLS=autocert requires SR_DOMAIN")
		}
		if c.PublicURL == "" {
			c.PublicURL = "https://" + c.Domain
		}
	default:
		return nil, fmt.Errorf("SR_TLS must be off or autocert, got %q", c.TLSMode)
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
