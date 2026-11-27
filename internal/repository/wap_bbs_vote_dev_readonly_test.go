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
	"kelin-go/internal/legacy"
)

func TestWAPBBSVoteDevEmptySavedBLL(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_VOTE_DEV") != "1" {
		t.Skip("explicit read-only local vote acceptance only")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	output, err := filepath.Abs(os.Getenv("KELIN_TEST_BBS_VOTE_RECEIPT"))
	if err != nil || !strings.HasPrefix(strings.ToLower(output), strings.ToLower(filepath.Join(root, ".tools")+string(filepath.Separator))) || filepath.Base(output) != "developer-empty-receipt.json" {
		t.Fatal("receipt must remain in a fresh private vote-migration directory")
	}
	cfg, err := config.Load(filepath.Join(root, "config", "local.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || cfg.MySQL.Username != "kelin" {
		t.Fatal("only the actual local development account is accepted")
	}
	sourceExport := filepath.Join(root, ".tools", "legacy-db", "bbs-vote-data.json")
	sourceRaw, err := os.ReadFile(sourceExport)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(sourceRaw)) != "317BE58A75DAC73B48E2F2B7200141B8617F146C9A539FF8B46F90D25BD448FD" {
		t.Fatal("verified current original vote export changed", err)
	}
	var source struct {
		Tables []struct {
			Name  string            `json:"name"`
			Count int64             `json:"row_count"`
			Rows  []json.RawMessage `json:"rows"`
		} `json:"tables"`
	}
	if err := json.Unmarshal(sourceRaw, &source); err != nil || len(source.Tables) != 1 || source.Tables[0].Name != "wap_bbs_vote" || source.Tables[0].Count != 0 || len(source.Tables[0].Rows) != 0 {
		t.Fatal("this acceptance covers only the independently witnessed real empty source; nonempty replay pending", err)
	}
	var commands []string
	var commandsMu sync.Mutex
	guard := func(ctx context.Context, conn driver.Conn, query string) error {
		if query != "" && !strings.HasPrefix(query, "SELECT ") {
			return errors.New("developer vote acceptance is strictly read-only")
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
	type state struct {
		Rows, Next      int64
		Schema, Indexes []string
	}
	readState := func() state {
		t.Helper()
		var result state
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*),(SELECT AUTO_INCREMENT FROM information_schema.tables WHERE table_schema='kelin' AND table_name='wap_bbs_vote') FROM wap_bbs_vote").Scan(&result.Rows, &result.Next); err != nil || result.Rows != source.Tables[0].Count || result.Next != 1 {
			t.Fatal("real source/local full-row and allocator state differs", err)
		}
		queries := []string{
			"SELECT CONCAT_WS('|',COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,EXTRA,IFNULL(COLUMN_DEFAULT,'<NULL>'),IFNULL(COLLATION_NAME,'<NULL>')) FROM information_schema.columns WHERE table_schema='kelin' AND table_name='wap_bbs_vote' ORDER BY ORDINAL_POSITION",
			"SELECT CONCAT_WS('|',INDEX_NAME,NON_UNIQUE,SEQ_IN_INDEX,COLUMN_NAME,COLLATION,INDEX_TYPE,IS_VISIBLE,IFNULL(SUB_PART,'<NULL>'),IFNULL(EXPRESSION,'<NULL>')) FROM information_schema.statistics WHERE table_schema='kelin' AND table_name='wap_bbs_vote' ORDER BY INDEX_NAME,SEQ_IN_INDEX",
		}
		for i, query := range queries {
			rows, err := conn.QueryContext(ctx, query)
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for rows.Next() {
				var line string
				if err := rows.Scan(&line); err != nil {
					t.Fatal(err)
				}
				lines = append(lines, line)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			if err := rows.Close(); err != nil {
				t.Fatal(err)
			}
			if i == 0 {
				result.Schema = lines
			} else {
				result.Indexes = lines
			}
		}
		if len(result.Schema) != 8 || len(result.Indexes) != 3 {
			t.Fatal("actual full vote columns/indexes unavailable")
		}
		return result
	}
	before := readState()
	resolves := 0
	runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		return &WAPBLLConnection{CommandDB: db}, nil
	}}
	text := legacy.TextFromString
	bll, err := runtime.NewBBSVoteBLL(ctx, text("actual-vote-dev"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("vote BLL must use its constructor-saved real provider")
		return nil, nil
	}
	list, err := bll.GetListVo(100, 1, text(" siteid=1000 and id=101"), text("*"), text("vid"), 100, 0)
	if err != nil || list != nil || resolves != 1 || runtime.LastBBSVoteInstance().String() != "actual-vote-dev" {
		t.Fatal("actual developer saved vote BLL did not return original nil empty list", list, err, resolves)
	}
	after := readState()
	if !reflect.DeepEqual(before, after) {
		t.Fatal("read-only acceptance changed full data/schema/indexes/allocator")
	}
	commandsMu.Lock()
	actualCommands := slices.Clone(commands)
	commandsMu.Unlock()
	candidateSQL := "SELECT `vid` AS `vid`,`siteid` AS `siteid`,`id` AS `id`,`voteTitle` AS `voteTitle`,`voteClick` AS `voteClick`,`voteWho` AS `voteWho`,`HangBiaoShi` AS `HangBiaoShi`,`whoVote` AS `whoVote` FROM `wap_bbs_vote` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0)) ORDER BY `vid` ASC,`HangBiaoShi` ASC"
	if !slices.Contains(actualCommands, candidateSQL) {
		t.Fatal("actual saved driver did not reach the full vote candidate SELECT", actualCommands)
	}
	receipt := struct {
		Scope, Account, Database, UUID, SourceExport, SourceSHA256, CandidateSQL string
		ActualReadOnlyCommands                                                   []string
		Before, After                                                            state
		BeforeAfterEqual, ReadOnly, OriginalNilList                              bool
		ConstructorResolves                                                      int
	}{
		Scope:   "actual local developer saved vote BLL real empty read only; no nonempty/HTTP/vote POST compatibility claimed",
		Account: "kelin@localhost", Database: "kelin", UUID: "9389647c-d2a4-11f1-92c6-e43a6e12ac2d", SourceExport: sourceExport,
		SourceSHA256: fmt.Sprintf("%X", sha256.Sum256(sourceRaw)), CandidateSQL: candidateSQL, ActualReadOnlyCommands: actualCommands,
		Before: before, After: after, BeforeAfterEqual: true, ReadOnly: true, OriginalNilList: true, ConstructorResolves: resolves,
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
	t.Log("actual kelin@localhost saved vote BLL: original nil list from real empty source; full metadata/allocator unchanged")
}
