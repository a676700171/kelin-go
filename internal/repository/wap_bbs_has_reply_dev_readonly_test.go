package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

func TestWAPBBSHasReplyDevEmpty(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_REPLY_DEV") != "1" {
		t.Skip("explicit read-only local reply acceptance only")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	output, err := filepath.Abs(os.Getenv("KELIN_TEST_BBS_REPLY_RECEIPT"))
	if err != nil || !strings.HasPrefix(strings.ToLower(output), strings.ToLower(filepath.Join(root, ".tools")+string(filepath.Separator))) || filepath.Base(output) != "developer-empty-receipt.json" {
		t.Fatal("receipt must remain in the private reply-migration directory")
	}
	cfg, err := config.Load(filepath.Join(root, "config", "local.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || cfg.MySQL.Username != "kelin" {
		t.Fatal("only the actual local development account is accepted")
	}
	sourceExport := filepath.Join(root, ".tools", "legacy-db", "bbs-reply-data.json")
	sourceRaw, err := os.ReadFile(sourceExport)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(sourceRaw)) != "6893BAAA9F1AB760610BD2ADF14D6035BF967D17356DF399980B49E5171D075E" {
		t.Fatal("verified current original empty reply export changed", err)
	}
	var commands []string
	var commandsMu sync.Mutex
	guard := func(ctx context.Context, conn driver.Conn, query string) error {
		if query != "" && !strings.HasPrefix(query, "SELECT ") {
			return errors.New("developer reply acceptance is strictly read-only")
		}
		reader, ok := conn.(driver.QueryerContext)
		if !ok {
			return errors.New("actual developer driver metadata reader unavailable")
		}
		rows, err := reader.QueryContext(ctx, "SELECT CONCAT(VERSION(),'|',@@server_uuid,'|',@@port,'|',DATABASE(),'|',CURRENT_USER())", nil)
		if err != nil {
			return err
		}
		defer rows.Close()
		values := make([]driver.Value, 1)
		if err := rows.Next(values); err != nil {
			return err
		}
		var identity string
		switch value := values[0].(type) {
		case []byte:
			identity = string(value)
		case string:
			identity = value
		}
		if identity != "8.4.7|9389647c-d2a4-11f1-92c6-e43a6e12ac2d|13306|kelin|kelin@localhost" {
			return errors.New("actual per-command developer session identity differs")
		}
		if query != "" {
			commandsMu.Lock()
			commands = append(commands, query)
			commandsMu.Unlock()
		}
		return nil
	}
	db, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, guard)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var version, uuid, dbName, account string
	var port int
	if err := conn.QueryRowContext(ctx, "SELECT VERSION(),@@server_uuid,@@port,DATABASE(),CURRENT_USER()").Scan(&version, &uuid, &port, &dbName, &account); err != nil || version != "8.4.7" || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || port != 13306 || dbName != "kelin" || account != "kelin@localhost" {
		t.Fatal("actual development connection identity differs", err)
	}
	type state struct {
		Rows, Next int64
		Schema     []string
	}
	readState := func() state {
		t.Helper()
		var result state
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*),(SELECT AUTO_INCREMENT FROM information_schema.tables WHERE table_schema='kelin' AND table_name='wap_bbsre') FROM wap_bbsre").Scan(&result.Rows, &result.Next); err != nil || result.Rows != 0 || result.Next != 1 {
			t.Fatal("real empty source/local identity state differs", err)
		}
		rows, err := conn.QueryContext(ctx, "SELECT CONCAT_WS('|',COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,EXTRA,IFNULL(COLUMN_DEFAULT,'<NULL>'),IFNULL(COLLATION_NAME,'<NULL>')) FROM information_schema.columns WHERE table_schema='kelin' AND table_name='wap_bbsre' ORDER BY ORDINAL_POSITION")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			result.Schema = append(result.Schema, line)
		}
		if err := rows.Err(); err != nil || len(result.Schema) != 14 {
			t.Fatal("actual full reply schema unavailable", err)
		}
		return result
	}
	before := readState()
	source := bbsHasReplySource("1000", "23", "101")
	data, err := (&WAPBLLConnection{CommandDB: db}).QueryWAPBBSHasReply(ctx, 1, source)
	if err != nil || data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || data.Tables.Values[0] == nil || data.Tables.Values[0].Rows == nil || len(data.Tables.Values[0].Rows.Values) != 0 {
		t.Fatal("actual developer QueryWAPBBSHasReply did not produce a typed empty first table", err)
	}
	after := readState()
	if !reflect.DeepEqual(before, after) {
		t.Fatal("read-only acceptance changed data/schema/allocator")
	}
	commandsMu.Lock()
	actualCommands := slices.Clone(commands)
	commandsMu.Unlock()
	if !slices.Contains(actualCommands, wapBBSHasReplyCandidatesSQL) {
		t.Fatal("actual driver did not reach the reply candidate SELECT")
	}
	receipt := struct {
		Scope, Account, Database, Version, UUID, OriginalSQL, CandidateSQL, DatasetType string
		SourceExport, SourceExportSHA256                                                string
		ActualReadOnlyCommands                                                          []string
		Port, Tables, Rows                                                              int
		Before, After                                                                   state
		BeforeAfterEqual, ReadOnly                                                      bool
	}{
		Scope: "actual local developer read-only empty reply DAL only; no HTTP/POST/purchase success claimed", Account: account, Database: dbName, Version: version, UUID: uuid,
		Port: port, OriginalSQL: source.String(), CandidateSQL: wapBBSHasReplyCandidatesSQL, DatasetType: "*auth.WAPBBSReplyDataset", Tables: 1, Rows: 0,
		SourceExport: sourceExport, SourceExportSHA256: fmt.Sprintf("%X", sha256.Sum256(sourceRaw)), ActualReadOnlyCommands: actualCommands,
		Before: before, After: after, BeforeAfterEqual: true, ReadOnly: true,
	}
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("use a fresh developer acceptance receipt")
	}
	if err := os.WriteFile(output, append(raw, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("actual kelin@localhost QueryWAPBBSHasReply: typed first table=1, rows=0; before/after identical")
}
