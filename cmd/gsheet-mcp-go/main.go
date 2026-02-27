package main

import (
	"context"
	"log"
	"os"

	"github.com/joho/godotenv"
	"github.com/mark3labs/mcp-go/server"
	"github.com/rhty/gsheet-mcp-go/internal/audit"
	"github.com/rhty/gsheet-mcp-go/internal/config"
	"github.com/rhty/gsheet-mcp-go/internal/mcpserver"
	"github.com/rhty/gsheet-mcp-go/internal/safewrite"
	"github.com/rhty/gsheet-mcp-go/internal/sheets"
)

func main() {
	ctx := context.Background()
	loadDotEnv()

	cfg, err := config.FromEnv()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	sheetsClient, err := sheets.NewClient(ctx, cfg)
	if err != nil {
		log.Fatalf("failed to initialize google sheets client: %v", err)
	}

	auditLogger, err := audit.NewLogger(cfg.AuditLogPath)
	if err != nil {
		log.Fatalf("failed to initialize audit logger: %v", err)
	}

	pending := safewrite.NewManager(cfg.PendingTTL)
	mcpSrv := mcpserver.New(sheetsClient, auditLogger, pending)

	log.Printf("starting gsheet-safe-mcp server (audit_log=%s)", auditLogger.Path())
	if err := server.ServeStdio(mcpSrv); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func loadDotEnv() {
	for _, path := range []string{".env", ".env.local"} {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if err := godotenv.Load(path); err != nil {
			log.Fatalf("failed to load %s: %v", path, err)
		}
	}
}
