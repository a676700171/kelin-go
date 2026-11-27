package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func TestExistingReferenceGuestbookReadOnly(t *testing.T) {
	if os.Getenv("KELIN_REFERENCE_GUESTBOOK_READONLY") != "1" {
		t.Skip("explicit restored guestbook SELECT-only acceptance")
	}
	const path = `D:\kelin-go-runtime\layout-runtime-unified-20261109.yaml`
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "746CD0ED2749544657F62E3D0F7419A869877D2EE160FE8CA5F04972192766E1" {
		t.Fatal("runtime configuration differs")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != friendAcceptanceSource || cfg.MySQL.Username != "kelin_actor_a996309d38784182" {
		t.Fatal("not the restored working database")
	}
	guard := func(ctx context.Context, conn driver.Conn, query string) error {
		if query != "" {
			if (!strings.HasPrefix(query, "SELECT ") && !strings.HasPrefix(query, "WITH sourceRows AS (SELECT ")) || strings.Contains(query, ";") || strings.Contains(query, " INTO ") || strings.Contains(query, " FOR UPDATE") {
				return errors.New("guestbook read-only replay rejected command")
			}
			return nil
		}
		reader, ok := conn.(driver.QueryerContext)
		if !ok {
			return errors.New("missing native reader")
		}
		rows, err := reader.QueryContext(ctx, "SELECT DATABASE(),@@server_uuid,CURRENT_USER(),@@port", nil)
		if err != nil {
			return err
		}
		defer rows.Close()
		values := make([]driver.Value, 4)
		if err := rows.Next(values); err != nil {
			return err
		}
		text := func(v driver.Value) string {
			if b, ok := v.([]byte); ok {
				return string(b)
			}
			return fmt.Sprint(v)
		}
		if text(values[0]) != cfg.MySQL.Database || text(values[1]) != friendAcceptanceUUID || !strings.HasPrefix(text(values[2]), cfg.MySQL.Username+"@") || text(values[3]) != "13306" {
			return errors.New("database/session identity mismatch")
		}
		if err := rows.Close(); err != nil {
			return err
		}
		executor, ok := conn.(driver.ExecerContext)
		if !ok {
			return errors.New("missing native session initializer")
		}
		_, err = executor.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY", nil)
		return err
	}
	db, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, guard)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var count int64
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap2_userguessbook`").Scan(&count); err != nil || count != 0 {
		t.Fatal("restored empty-table baseline differs", count, err)
	}
	c := &WAPBLLConnection{CommandDB: db}
	for _, order := range []int32{0, 1} {
		for _, page := range []int64{1, 2, 100} {
			rows, err := c.ReferenceGuestbookPage(ctx, 1000, 1000, 20, page, order, func() (legacy.CLRDateTimeValue, error) {
				t.Fatal("empty table unexpectedly reached date fallback")
				return legacy.CLRDateTimeValue{}, nil
			})
			if err != nil || rows != nil {
				t.Fatal("bounded existing-table page differs", order, page, rows, err)
			}
			t.Logf("original CTE shape, direction=%d page=%d: nil list", order, page)
		}
	}
	var after int64
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap2_userguessbook`").Scan(&after); err != nil || after != count {
		t.Fatal("read-only baseline changed", after, err)
	}
}
