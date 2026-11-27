package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"path/filepath"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

func main() {
	path := flag.String("config", filepath.Join("config", "local.yaml"), "YAML configuration path")
	flag.Parse()
	cfg, err := config.Load(*path)
	if err != nil {
		slog.Error("configuration invalid", "error", err)
		os.Exit(1)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		slog.Error("MySQL initialization failed; check the password environment variable")
		os.Exit(1)
	}
	defer db.Close()
	if err := database.Ping(context.Background(), db, cfg.MySQL.QueryTimeout); err != nil {
		slog.Error("MySQL connection check failed; verify service, host, database, credentials and TLS locally")
		os.Exit(1)
	}
	slog.Info("MySQL connection verified; no schema or data changes performed")
}
