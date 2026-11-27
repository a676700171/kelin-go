package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceReactionSnapshot(ctx context.Context, db *sql.DB) ([]string, [][]sql.NullString, error) {
	rows, err := db.QueryContext(ctx, "SELECT * FROM wap_bbs ORDER BY id")
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, nil, err
	}
	var result [][]sql.NullString
	for rows.Next() {
		row := make([]sql.NullString, len(columns))
		dest := make([]any, len(row))
		for i := range row {
			dest[i] = &row[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, nil, err
		}
		result = append(result, row)
	}
	return columns, result, rows.Err()
}

// No restored business rows are copied or written. A fresh owned database
// contains only one cloned structure and synthetic rows; it is always dropped.
func TestWAPReferenceReactionOwnedNative(t *testing.T) {
	raw := os.Getenv("KELIN_REFERENCE_REACTION_NATIVE_DSN")
	if raw == "" {
		t.Skip("explicit local owned reaction native opt-in required")
	}
	cfg, err := mysql.ParseDSN(raw)
	if err != nil {
		t.Fatal("invalid native DSN")
	}
	const source = "kelin_runtime_work_a996309d38784182af838919cb9d3ae6"
	if cfg.Net != "tcp" || cfg.Addr != "127.0.0.1:13306" || cfg.DBName != source {
		t.Fatal("wrong native source")
	}
	cfg.ParseTime = false
	cfg.ClientFoundRows = true
	cfg.Timeout = 5 * time.Second
	cfg.ReadTimeout = 10 * time.Second
	cfg.WriteTimeout = 10 * time.Second
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
	defer cancel()
	var actual, uuid string
	var port int
	if err := admin.QueryRowContext(ctx, "SELECT DATABASE(),@@server_uuid,@@port").Scan(&actual, &uuid, &port); err != nil || actual != source || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || port != 13306 {
		t.Fatal("source identity", err)
	}
	var table, ddl string
	if err := admin.QueryRowContext(ctx, "SHOW CREATE TABLE wap_bbs").Scan(&table, &ddl); err != nil || !onlineBBSViewDDLProven(ddl) {
		t.Fatal("source DDL not witnessed", err)
	}
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	owned := "kelin_ref_reaction_" + hex.EncodeToString(random[:])
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE `"+owned+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	var db *sql.DB
	defer func() {
		if db != nil {
			if err := db.Close(); err != nil {
				t.Error(err)
			}
		}
		cleanup, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		if _, err := admin.ExecContext(cleanup, "DROP DATABASE `"+owned+"`"); err != nil {
			t.Error("owned cleanup failed", owned, err)
			return
		}
		var remains int
		if err := admin.QueryRowContext(cleanup, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", owned).Scan(&remains); err != nil || remains != 0 {
			t.Error("owned database removal not confirmed", owned, err)
		} else {
			t.Log("owned database dropped", owned)
		}
		var after string
		if err := admin.QueryRowContext(cleanup, "SHOW CREATE TABLE wap_bbs").Scan(&table, &after); err != nil || after != ddl {
			t.Error("source structure/allocator changed", err)
		}
	}()
	t.Log("owned database created", owned)
	if _, err := admin.ExecContext(ctx, "CREATE TABLE `"+owned+"`.`wap_bbs` LIKE `"+source+"`.`wap_bbs`"); err != nil {
		t.Fatal(err)
	}
	cfg.DBName = owned
	db, err = sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&actual); err != nil || actual != owned {
		t.Fatal("owned connection identity", err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO wap_bbs (id,userid,book_classid,book_title,book_pub,book_content,suport,oppose) VALUES (1,1000,873,'synthetic','0','owned fixture',2,5),(2,1000,873,'null counters','0','owned fixture',NULL,NULL),(3,1000,873,'overflow','0','owned fixture',9223372036854775807,9223372036854775807),(4,2000,873,'other owner','0','owned fixture',0,0)"); err != nil {
		t.Fatal(err)
	}
	columns, before, err := referenceReactionSnapshot(ctx, db)
	if err != nil || len(columns) != 37 || len(before) != 4 {
		t.Fatal("complete before witness", err)
	}
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		return &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}, nil
	}}
	x := legacy.TextFromString
	call := func(kind, id string) (int64, bool, error) {
		var output int64
		written := false
		p := runtime.BindReferenceAjax(ctx, auth.WAPReferenceAjaxSteps{Query: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "type" {
				return x(kind), nil
			}
			return x(id), nil
		}, WriteNumber: func(value int64) error { output, written = value, true; return nil }, Write: func(value legacy.Text) error {
			if len(value) != 0 {
				return errors.New("unexpected text")
			}
			written = true
			return nil
		}})
		err := auth.LoadWAPReferenceAjax(&auth.WAPReferenceAjaxState{InstanceName: x("saved")}, p)
		return output, written, err
	}
	for _, tc := range []struct {
		kind, id string
		want     int64
	}{{"good", "1", 3}, {"bad", "1", 6}, {"good", "2", 1}, {"bad", "2", 1}, {"good", "4", 1}} {
		got, written, err := call(tc.kind, tc.id)
		if err != nil || !written || got != tc.want {
			t.Fatal(tc, got, written, err)
		}
	}
	for _, kind := range []string{"good", "bad"} {
		_, written, err := call(kind, "3")
		var original *WAPBBSListSQLError
		if written || !errors.As(err, &original) || original.Number != 8115 {
			t.Fatal("overflow was not pre-response", kind, written, err)
		}
	}
	if _, written, err := call("good", "999"); err != nil || !written {
		t.Fatal("missing post", err, written)
	}
	b, err := runtime.NewBBSListBLL(ctx, x("saved"))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.UpdateReferenceReaction(x("999"), x("1"), x("1")); err != nil {
		t.Fatal("zero-match update", err)
	}
	const increments = 8
	errorsCh := make(chan error, increments)
	var wait sync.WaitGroup
	for i := 0; i < increments; i++ {
		wait.Add(1)
		go func() { defer wait.Done(); errorsCh <- b.UpdateReferenceReaction(x("1000"), x("1"), x("1")) }()
	}
	wait.Wait()
	close(errorsCh)
	for err := range errorsCh {
		if err != nil {
			t.Fatal("atomic increment", err)
		}
	}
	afterColumns, after, err := referenceReactionSnapshot(ctx, db)
	if err != nil || !reflect.DeepEqual(columns, afterColumns) || len(after) != len(before) {
		t.Fatal("complete after witness", err)
	}
	for row := range before {
		for col, name := range columns {
			want := before[row][col]
			if row == 0 && name == "suport" {
				want = sql.NullString{String: strconv.Itoa(3 + increments), Valid: true}
			}
			if row == 0 && name == "oppose" {
				want = sql.NullString{String: "6", Valid: true}
			}
			if row == 3 && name == "suport" {
				want = sql.NullString{String: "1", Valid: true}
			}
			if after[row][col] != want {
				t.Fatal("unexpected cell change", row, name, after[row][col], want)
			}
		}
	}
	t.Logf("owned native reaction: 4 complete 37-column rows, good/bad/NULL/overflow/missing/zero-match, %d concurrent increments; no source business DML or GRANT", increments)
}
