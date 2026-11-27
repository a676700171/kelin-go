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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// This opt-in test cannot prove the nonempty native ordering/tie winner.
func TestWAPBBSPreNextDevEmpty(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_PRE_NEXT_DEV") != "1" {
		t.Skip("explicit local developer read-only empty pre-next acceptance only")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	output, err := filepath.Abs(os.Getenv("KELIN_TEST_BBS_PRE_NEXT_RECEIPT"))
	if err != nil || !strings.HasPrefix(strings.ToLower(output), strings.ToLower(filepath.Join(root, ".tools")+string(filepath.Separator))) || filepath.Base(output) != "developer-pre-next-empty-receipt.json" {
		t.Fatal("use a fresh project .tools developer pre-next receipt")
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("developer receipt must not overwrite earlier evidence")
	}
	class := os.Getenv("KELIN_TEST_BBS_PRE_NEXT_CLASSID")
	classID, err := strconv.ParseInt(class, 10, 64)
	if err != nil || strconv.FormatInt(classID, 10) != class {
		t.Fatal("explicit canonical empty test class id required")
	}
	cfg, err := config.Load(filepath.Join(root, "config", "local.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || cfg.MySQL.Username != "kelin" {
		t.Fatal("only the actual local development account is accepted")
	}
	const identity = "8.4.7|9389647c-d2a4-11f1-92c6-e43a6e12ac2d|13306|kelin|kelin@localhost"
	var commands []string
	var mu sync.Mutex
	guard := func(ctx context.Context, conn driver.Conn, query string) error {
		if query != "" && !strings.HasPrefix(query, "SELECT ") {
			return errors.New("developer pre-next acceptance is strictly read-only")
		}
		reader, ok := conn.(driver.QueryerContext)
		if !ok {
			return errors.New("actual developer metadata reader unavailable")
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
		var actual string
		switch value := values[0].(type) {
		case []byte:
			actual = string(value)
		case string:
			actual = value
		}
		if actual != identity {
			return errors.New("actual per-command developer identity differs")
		}
		if query != "" {
			mu.Lock()
			commands = append(commands, query)
			mu.Unlock()
		}
		return nil
	}
	db, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, guard)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	type state struct {
		Rows                    int
		RowsSHA256, Next, Table string
		Columns, Indexes        []string
	}
	readState := func() state {
		t.Helper()
		var result state
		if err := conn.QueryRowContext(ctx, "SELECT COALESCE(CAST(AUTO_INCREMENT AS CHAR),'<NULL>'),CONCAT_WS('|',ENGINE,ROW_FORMAT,TABLE_COLLATION,CREATE_OPTIONS,TABLE_COMMENT) FROM information_schema.tables WHERE table_schema='kelin' AND table_name='wap_bbs'").Scan(&result.Next, &result.Table); err != nil {
			t.Fatal(err)
		}
		columns, err := conn.QueryContext(ctx, "SELECT COLUMN_NAME,CONCAT_WS('|',COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,EXTRA,IFNULL(COLUMN_DEFAULT,'<NULL>'),IFNULL(COLLATION_NAME,'<NULL>')) FROM information_schema.columns WHERE table_schema='kelin' AND table_name='wap_bbs' ORDER BY ORDINAL_POSITION")
		if err != nil {
			t.Fatal(err)
		}
		var projection []string
		identifier := regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
		for columns.Next() {
			var name, line string
			if err := columns.Scan(&name, &line); err != nil || !identifier.MatchString(name) {
				t.Fatal("actual column metadata unavailable", err)
			}
			result.Columns = append(result.Columns, line)
			projection = append(projection, "IFNULL(HEX(`"+name+"`),'~')")
		}
		if err := columns.Err(); err != nil || len(projection) == 0 {
			t.Fatal("complete actual forum columns unavailable", err)
		}
		if err := columns.Close(); err != nil {
			t.Fatal(err)
		}
		indexes, err := conn.QueryContext(ctx, "SELECT CONCAT_WS('|',INDEX_NAME,NON_UNIQUE,SEQ_IN_INDEX,COLUMN_NAME,IFNULL(COLLATION,'<NULL>'),IFNULL(SUB_PART,-1),INDEX_TYPE,IS_VISIBLE) FROM information_schema.statistics WHERE table_schema='kelin' AND table_name='wap_bbs' ORDER BY INDEX_NAME,SEQ_IN_INDEX")
		if err != nil {
			t.Fatal(err)
		}
		for indexes.Next() {
			var line string
			if err := indexes.Scan(&line); err != nil {
				t.Fatal(err)
			}
			result.Indexes = append(result.Indexes, line)
		}
		if err := indexes.Err(); err != nil {
			t.Fatal(err)
		}
		if err := indexes.Close(); err != nil {
			t.Fatal(err)
		}
		rows, err := conn.QueryContext(ctx, "SELECT CONCAT_WS('|',"+strings.Join(projection, ",")+") FROM `wap_bbs`")
		if err != nil {
			t.Fatal(err)
		}
		var data []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			data = append(data, line)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
		slices.Sort(data)
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		result.Rows, result.RowsSHA256 = len(data), fmt.Sprintf("%X", sha256.Sum256(raw))
		return result
	}
	before := readState()
	var candidates int64
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_bbs` WHERE `userid`=1000 AND `book_classid`=?", classID).Scan(&candidates); err != nil || candidates != 0 {
		t.Fatal("explicit test class is not empty; no data or alternate class will be created", candidates, err)
	}
	owner := &WAPBLLConnection{CommandDB: db}
	var originalSQL, adaptedSQL []string
	text := legacy.TextFromString
	result, err := auth.WAPBBSGetPreNextTitle(text("2"), text("zh"), text("/fixture"), text("1000"), text(class), text("101"), text("desc"), auth.WAPBBSPreNextSteps{
		Formatting: auth.WAPBBSListFormattingZhCN(),
		Connection: func() (any, error) { return owner, nil },
		ExecuteDataset: func(saved any, command int32, source legacy.Text, parameters []*auth.WAPCounterParameter) (*auth.WAPCounterDataset, error) {
			if saved != owner {
				t.Fatal("actual saved DAL owner replaced")
			}
			originalSQL = append(originalSQL, source.String())
			plan, err := planWAPBBSPreNext(source)
			if err != nil {
				return nil, err
			}
			adaptedSQL = append(adaptedSQL, plan.query)
			data, err := owner.QueryWAPBBSPreNext(ctx, command, source, parameters)
			if err != nil || data == nil || data.Tables == nil || len(data.Tables.Values) != 1 || data.Tables.Values[0] == nil || data.Tables.Values[0].Rows == nil || len(data.Tables.Values[0].Rows.Values) != 0 {
				t.Fatal("actual developer DAL did not produce one typed empty table", err)
			}
			return data, nil
		},
	})
	if err != nil || result == nil || len(result) != 0 || len(originalSQL) != 2 {
		t.Fatal("actual pure leaf/two empty dataset flow differs", result, err)
	}
	after := readState()
	if !reflect.DeepEqual(before, after) {
		t.Fatal("read-only acceptance observed a forum data/metadata/allocator change")
	}
	mu.Lock()
	actualCommands := slices.Clone(commands)
	mu.Unlock()
	for _, query := range adaptedSQL {
		if !slices.Contains(actualCommands, query) {
			t.Fatal("actual guarded driver did not reach both adapted SELECTs")
		}
	}
	receipt := struct {
		Scope, Identity, ClassID                  string
		OriginalSQL, AdaptedSQL, ReadOnlyCommands []string
		Before, After                             state
		BeforeAfterEqual, ReadOnly                bool
		TablesPerQuery, RowsPerQuery              int
	}{
		Scope:    "actual local developer pre-next two-query empty DAL only; nonempty native order/tie and HTTP not verified",
		Identity: identity, ClassID: class, OriginalSQL: originalSQL, AdaptedSQL: adaptedSQL, ReadOnlyCommands: actualCommands,
		Before: before, After: after, BeforeAfterEqual: true, ReadOnly: true, TablesPerQuery: 1, RowsPerQuery: 0,
	}
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(append(raw, '\n')); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	t.Log("actual kelin@localhost pre-next two SELECTs: each one typed table/zero rows; full forum HEX multiset, column/index/table metadata and allocator before/after identical")
}
