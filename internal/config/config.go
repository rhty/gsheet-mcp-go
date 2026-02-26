package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAuditLogPath = "./logs/audit.jsonl"
	defaultPendingTTL   = 15 * time.Minute
)

// Config represents runtime configuration for the MCP server.
type Config struct {
	CredentialsFile string
	CredentialsJSON string
	ImpersonateUser string
	AuditLogPath    string
	PendingTTL      time.Duration
}

// FromEnv loads configuration from environment variables.
//
// Required (either one):
//   - GOOGLE_APPLICATION_CREDENTIALS
//   - GOOGLE_SERVICE_ACCOUNT_JSON
//
// Optional:
//   - GOOGLE_IMPERSONATE_USER
//   - GSHEET_MCP_AUDIT_LOG_PATH
//   - GSHEET_MCP_PENDING_TTL_SECONDS
func FromEnv() (Config, error) {
	cfg := Config{
		CredentialsFile: strings.TrimSpace(os.Getenv("GOOGLE_APPLICATION_CREDENTIALS")),
		CredentialsJSON: strings.TrimSpace(os.Getenv("GOOGLE_SERVICE_ACCOUNT_JSON")),
		ImpersonateUser: strings.TrimSpace(os.Getenv("GOOGLE_IMPERSONATE_USER")),
		AuditLogPath:    strings.TrimSpace(os.Getenv("GSHEET_MCP_AUDIT_LOG_PATH")),
		PendingTTL:      defaultPendingTTL,
	}

	if cfg.AuditLogPath == "" {
		cfg.AuditLogPath = defaultAuditLogPath
	}

	if cfg.CredentialsFile == "" && cfg.CredentialsJSON == "" {
		return Config{}, errors.New("missing credentials: set GOOGLE_APPLICATION_CREDENTIALS or GOOGLE_SERVICE_ACCOUNT_JSON")
	}

	ttlRaw := strings.TrimSpace(os.Getenv("GSHEET_MCP_PENDING_TTL_SECONDS"))
	if ttlRaw == "" {
		return cfg, nil
	}

	ttlSec, err := strconv.Atoi(ttlRaw)
	if err != nil {
		return Config{}, fmt.Errorf("invalid GSHEET_MCP_PENDING_TTL_SECONDS: %w", err)
	}
	if ttlSec <= 0 {
		return Config{}, errors.New("GSHEET_MCP_PENDING_TTL_SECONDS must be > 0")
	}

	cfg.PendingTTL = time.Duration(ttlSec) * time.Second
	return cfg, nil
}
