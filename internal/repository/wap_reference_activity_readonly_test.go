package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func TestExistingReferenceActivityReadOnly(t *testing.T) {
	if os.Getenv("KELIN_REFERENCE_ACTIVITY_READONLY") != "1" {
		t.Skip("explicit restored database read-only qualification only")
	}
	const path = `D:\kelin-go-runtime\layout-runtime-unified-20261109.yaml`
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "746CD0ED2749544657F62E3D0F7419A869877D2EE160FE8CA5F04972192766E1" {
		t.Fatal("runtime config differs")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin_runtime_work_a996309d38784182af838919cb9d3ae6" || cfg.MySQL.Username != "kelin_actor_a996309d38784182" {
		t.Fatal("unexpected database")
	}
	guard := func(ctx context.Context, conn driver.Conn, query string) error {
		if query != "" {
			if !strings.HasPrefix(query, "SELECT ") || strings.Contains(query, ";") || strings.Contains(query, " INTO ") || strings.Contains(query, " FOR UPDATE") {
				return errors.New("non-read statement")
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
		if err = rows.Next(values); err != nil {
			return err
		}
		str := func(v driver.Value) string {
			if b, ok := v.([]byte); ok {
				return string(b)
			}
			return fmt.Sprint(v)
		}
		if str(values[0]) != cfg.MySQL.Database || str(values[1]) != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || str(values[2]) != cfg.MySQL.Username+"@127.0.0.1" || str(values[3]) != "13306" {
			return errors.New("database/session identity mismatch")
		}
		if err = rows.Close(); err != nil {
			return err
		}
		executor, ok := conn.(driver.ExecerContext)
		if !ok {
			return errors.New("missing session initializer")
		}
		_, err = executor.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY", nil)
		return err
	}
	db, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, guard)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	runtime := NewWAPBLLRuntimeWithCommands(Users{DB: db, Timeout: 15 * time.Second}, db, time.Now)
	b, err := runtime.NewReferenceActivityBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	var target, total int64
	err = db.QueryRowContext(ctx, "SELECT oper_userid,COUNT(*) FROM wap_log WHERE siteid=1000 AND oper_type=1 GROUP BY oper_userid ORDER BY COUNT(*) DESC,oper_userid LIMIT 1").Scan(&target, &total)
	if err != nil || total < 1 {
		t.Fatal("nonempty original rows required", err, total)
	}
	q := activityQuery(1, 1, total)
	q.Where = legacy.TextFromString(fmt.Sprintf(" siteid=1000 and oper_type=1 and oper_userid=%d", target))
	count, err := b.Count(ctx, q.Where)
	if err != nil || int64(count) != total {
		t.Fatal(count, total, err)
	}
	readIDs := func() []int64 {
		rows, err := db.QueryContext(ctx, "SELECT id FROM wap_log WHERE siteid=1000 AND oper_type=1 AND oper_userid=? ORDER BY id DESC,HangBiaoShi ASC LIMIT 3", target)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var ids []int64
		for rows.Next() {
			var id int64
			if err = rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		if err = rows.Err(); err != nil {
			t.Fatal(err)
		}
		return ids
	}
	before := readIDs()
	for i, id := range before {
		q.Page = int64(i + 1)
		rows, err := b.List(ctx, q)
		if err != nil || len(rows) != 1 || rows[0].ID != id || rows[0].OperUserID != target || rows[0].SiteID != 1000 || rows[0].HangBiaoShi != 0 {
			t.Fatal("real one-row page mismatch", i, rows, err)
		}
	}
	q.Size, q.Page, q.Total = 3, 1, 1
	stale, err := b.List(ctx, q)
	if err != nil || len(stale) != 1 || stale[0].ID != before[len(before)-1] {
		t.Fatal("stale count tail differs", stale, err)
	}
	q.Where = legacy.TextFromString("siteid=1000 and oper_type=1 and oper_userid in(select frienduserid from wap_friends where siteid=1000 and friendtype=0 and userid=1000) ")
	friendCount, err := b.Count(ctx, q.Where)
	if err != nil {
		t.Fatal(err)
	}
	q.Size, q.Page, q.Total = 10, 1, int64(friendCount)
	if friendCount == 0 {
		q.Page = 0
	}
	friends, err := b.List(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	if friendCount == 0 && friends != nil {
		t.Fatal("zero friend rows must map null")
	}
	if after := readIDs(); !reflect.DeepEqual(before, after) {
		t.Fatal("observed rows changed during read")
	}
	t.Logf("target=%d total=%d verified_one_row_pages=%d stale_tail=%d friends=%d; native session READ ONLY and SELECT guard", target, total, len(before), stale[0].ID, friendCount)
}
