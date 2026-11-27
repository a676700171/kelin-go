package database

import (
	"context"
	"os"
	"testing"

	"kelin-go/internal/config"
)

// Opt-in connector smoke test: no DDL, fixture users or business-row writes.
func TestMySQLReadOnlyConnection(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("set KELIN_TEST_MYSQL_CONFIG and the configured password environment variable")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), cfg.MySQL.QueryTimeout)
	defer cancel()
	if err := Ping(ctx, db, cfg.MySQL.QueryTimeout); err != nil {
		t.Fatalf("real connector ping: %v", err)
	}
	var name, client, connection, result, collation string
	err = db.QueryRowContext(ctx, "SELECT DATABASE(), @@character_set_client, @@character_set_connection, @@character_set_results, @@collation_connection").Scan(&name, &client, &connection, &result, &collation)
	if err != nil {
		t.Fatal(err)
	}
	if name != cfg.MySQL.Database || client != cfg.MySQL.Charset || connection != cfg.MySQL.Charset || result != cfg.MySQL.Charset || collation != cfg.MySQL.Collation {
		t.Fatalf("connection encoding mismatch: database=%q client=%q connection=%q results=%q collation=%q", name, client, connection, result, collation)
	}
}
