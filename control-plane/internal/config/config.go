// Package config loads control-plane configuration from environment
// variables. Everything has a development-friendly default so the binary
// runs locally with no setup; production deployments set these in the
// systemd unit or compose file.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Tier describes a purchasable hardware tier. Resource limits are applied
// to the user's container; DiskGB is enforced by the volume quota where the
// node filesystem supports it (and is otherwise advisory in the MVP).
type Tier struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	CPUs       float64 `json:"cpus"`
	MemoryGB   float64 `json:"memory_gb"`
	DiskGB     int     `json:"disk_gb"`
	PriceUSDMo float64 `json:"price_usd_mo"`
}

// DefaultTiers is the starting catalogue. Override with TEPSI_TIERS_JSON.
var DefaultTiers = []Tier{
	{ID: "starter", Name: "Starter", CPUs: 1, MemoryGB: 2, DiskGB: 10, PriceUSDMo: 9},
	{ID: "pro", Name: "Pro", CPUs: 2, MemoryGB: 4, DiskGB: 25, PriceUSDMo: 19},
	{ID: "power", Name: "Power", CPUs: 4, MemoryGB: 8, DiskGB: 60, PriceUSDMo: 39},
}

type Config struct {
	// Addr is the listen address for the HTTP API and dashboard.
	Addr string
	// DBPath is the SQLite database file.
	DBPath string
	// BaseDomain is the wildcard domain instances are served under,
	// e.g. "app.example.com" gives users https://<slug>.app.example.com.
	BaseDomain string
	// ControlPlaneURL is the externally reachable URL of this service,
	// used in magic-link emails and login redirects.
	ControlPlaneURL string
	// InternalURL is how Traefik reaches this service on the private
	// network (forward-auth calls must not loop back through Traefik).
	InternalURL string
	// AppImage is the product container image to provision for users.
	AppImage string
	// AppPort is the port the product listens on inside the container.
	AppPort int
	// Secret signs session and magic-link tokens. Required in production.
	Secret string
	// AdminToken authenticates node-management endpoints. Admin API is
	// disabled when empty.
	AdminToken string
	// Tiers is the hardware tier catalogue.
	Tiers []Tier

	// SMTP settings for magic-link mail. If SMTPHost is empty, links are
	// logged to stdout instead (development mode).
	SMTPHost string
	SMTPPort int
	SMTPUser string
	SMTPPass string
	MailFrom string

	// ResticRepository enables backups when set, e.g.
	// "s3:s3.eu-central-1.wasabisys.com/tepsijash-backups".
	// Credentials travel via the standard restic env vars
	// (RESTIC_PASSWORD, AWS_ACCESS_KEY_ID, ...) which are passed through.
	ResticRepository string
	// BackupInterval is how often running instances are snapshotted.
	BackupInterval time.Duration
	// IdleSuspendAfter stops instances with no traffic for this long.
	// Zero disables idle suspension.
	IdleSuspendAfter time.Duration
	// DeleteGracePeriod is how long a deleted instance's data is retained
	// before it is purged.
	DeleteGracePeriod time.Duration
}

func Load() (*Config, error) {
	c := &Config{
		Addr:              getenv("TEPSI_ADDR", ":8080"),
		DBPath:            getenv("TEPSI_DB", "tepsijash.db"),
		BaseDomain:        getenv("TEPSI_BASE_DOMAIN", "app.localhost"),
		ControlPlaneURL:   getenv("TEPSI_URL", "http://localhost:8080"),
		InternalURL:       getenv("TEPSI_INTERNAL_URL", "http://control-plane:8080"),
		AppImage:          getenv("TEPSI_APP_IMAGE", "ghcr.io/acenasir/tepsijash:latest"),
		AppPort:           getenvInt("TEPSI_APP_PORT", 3000),
		Secret:            os.Getenv("TEPSI_SECRET"),
		AdminToken:        os.Getenv("TEPSI_ADMIN_TOKEN"),
		SMTPHost:          os.Getenv("TEPSI_SMTP_HOST"),
		SMTPPort:          getenvInt("TEPSI_SMTP_PORT", 587),
		SMTPUser:          os.Getenv("TEPSI_SMTP_USER"),
		SMTPPass:          os.Getenv("TEPSI_SMTP_PASS"),
		MailFrom:          getenv("TEPSI_MAIL_FROM", "no-reply@localhost"),
		ResticRepository:  os.Getenv("RESTIC_REPOSITORY"),
		BackupInterval:    getenvDuration("TEPSI_BACKUP_INTERVAL", 6*time.Hour),
		IdleSuspendAfter:  getenvDuration("TEPSI_IDLE_SUSPEND_AFTER", 72*time.Hour),
		DeleteGracePeriod: getenvDuration("TEPSI_DELETE_GRACE", 14*24*time.Hour),
		Tiers:             DefaultTiers,
	}
	if raw := os.Getenv("TEPSI_TIERS_JSON"); raw != "" {
		var tiers []Tier
		if err := json.Unmarshal([]byte(raw), &tiers); err != nil {
			return nil, fmt.Errorf("parse TEPSI_TIERS_JSON: %w", err)
		}
		if len(tiers) == 0 {
			return nil, fmt.Errorf("TEPSI_TIERS_JSON must define at least one tier")
		}
		c.Tiers = tiers
	}
	if c.Secret == "" {
		return nil, fmt.Errorf("TEPSI_SECRET must be set (any long random string)")
	}
	return c, nil
}

// TierByID returns the tier with the given id, or nil.
func (c *Config) TierByID(id string) *Tier {
	for i := range c.Tiers {
		if c.Tiers[i].ID == id {
			return &c.Tiers[i]
		}
	}
	return nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getenvDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
