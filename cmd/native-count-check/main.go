package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/repository"
)

func main() {
	path := flag.String("config", "", "existing runtime configuration")
	flag.Parse()
	os.Exit(check(*path))
}

// Exercise only the real Count connection/metadata guard; never call ReadDaily,
// which can perform duplicate cleanup, or any counter/account write operation.
func check(path string) int {
	stage := "config"
	started := time.Now()
	var err error
	defer func() {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"stage": stage, "read_only": true,
			"passed": err == nil, "failure_type": fmt.Sprintf("%T", err),
			"deadline_exceeded":   errors.Is(err, context.DeadlineExceeded),
			"storage_unavailable": errors.Is(err, repository.ErrNativeMemberCountUnavailable),
			"elapsed_ms":          time.Since(started).Milliseconds()})
	}()
	cfg, err := config.Load(path)
	if err != nil {
		return 1
	}
	stage = "command pool"
	db, err := database.OpenLegacyCommandPool(cfg.MySQL)
	if err != nil {
		return 1
	}
	defer db.Close()
	stage = "binding"
	var binding repository.NativeMemberCountBinding
	err = db.QueryRow("SELECT @@server_uuid,DATABASE(),CURRENT_USER()").Scan(&binding.ServerUUID, &binding.Schema, &binding.Actor)
	if err != nil {
		return 1
	}
	if binding.ServerUUID != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || binding.Schema != "kelin_runtime_work_a996309d38784182af838919cb9d3ae6" || binding.Actor != "kelin_actor_a996309d38784182@127.0.0.1" {
		err = errors.New("unexpected binding")
		return 1
	}
	stage = "Count metadata guard"
	op, err := (repository.NativeMemberCountRepository{DB: db, Timeout: cfg.MySQL.QueryTimeout, Binding: binding}).OpenNativeMemberCount(context.Background(), binding)
	if err != nil {
		return 1
	}
	stage = "Count connection close"
	err = op.Close()
	if err != nil {
		return 1
	}
	return 0
}
