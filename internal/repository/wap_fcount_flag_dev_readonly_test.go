package repository

import (
	"context"
	"os"
	"testing"
	"time"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

// Read the existing development rows through the saved command adapter. This
// probe never submits a login, creates fixtures or changes flags or passwords.
func TestWAPFcountFlagDevelopmentReadOnly(t *testing.T) {
	if os.Getenv("KELIN_TEST_FCOUNT_FLAG_DEV_READONLY") != "1" {
		t.Skip("explicit existing-development read-only probe required")
	}
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Fatal("local configuration prerequisite missing")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal("local configuration unavailable")
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || cfg.MySQL.Username != "kelin" {
		t.Fatal("unexpected development target")
	}
	db, err := database.OpenLegacyCommandPool(cfg.MySQL)
	if err != nil {
		t.Fatal("saved command pool unavailable")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, wapFcountFlagSQL, int64(1000), int64(0))
	if err != nil {
		t.Fatal("read-only flag SELECT unavailable")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		rows.Close()
		t.Fatal("flag projection metadata unavailable")
	}
	for _, typ := range types {
		nullable, known := typ.Nullable()
		t.Logf("column=%s wire_type=%s nullable=%t known=%t", typ.Name(), typ.DatabaseTypeName(), nullable, known)
	}
	if err := rows.Close(); err != nil {
		t.Fatal("read-only projection close failed")
	}
	flag, err := replayFcountFlag(t, &WAPBLLConnection{CommandDB: db}, "1000", "0", "127.0.0.1")
	if err != nil {
		t.Fatal("existing guest FcountFlag boundary:", err)
	}
	t.Logf("saved FcountFlag reader returned successfully; flag_utf16_length=%d (contents withheld)", len(flag))
	t.Run("login-SID-admission", func(t *testing.T) {
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal("saved login connection unavailable")
		}
		defer conn.Close()
		if err := guardAdminLayoutTipUserWrite(ctx, conn); err != nil {
			t.Fatal("read-only login SID write admission:", err)
		}
		t.Log("existing login SID metadata/permission admission passed; SID UPDATE not executed")
	})
}
