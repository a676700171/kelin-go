package httpapp

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const adminIndexClassOwnedFirst int64 = 9000001
const adminIndexClassOwnedSecond int64 = 9000002
const adminIndexClassOwnedOther int64 = 9000003

type adminIndexClassOwnedReceipt struct {
	Name                string                    `json:"name"`
	Boundary            string                    `json:"boundary"`
	InputSHA256         string                    `json:"input_sha256"`
	OracleSHA256        string                    `json:"original_sql_oracle_sha256,omitempty"`
	SQLNumber           *int                      `json:"original_sql_number,omitempty"`
	RawSurrogatePending bool                      `json:"raw_surrogate_storage_pending,omitempty"`
	SecondOpenFailure   bool                      `json:"controlled_second_open_failure,omitempty"`
	Outcome             string                    `json:"outcome"`
	Before              map[string]string         `json:"full_eight_tables_before_sha256"`
	After               map[string]string         `json:"full_eight_tables_after_sha256"`
	Prefixes            []homepageFullOwnedPrefix `json:"actual_native_exec_prefixes"`
}

func adminIndexClassOwnedRowMap(t *testing.T, table homepageChargeTableWitness) map[string][]sql.NullString {
	t.Helper()
	key := slices.IndexFunc(table.Rows.Columns, func(name string) bool { return strings.EqualFold(name, "classid") })
	if key < 0 {
		t.Fatal("owned class key missing")
	}
	result := map[string][]sql.NullString{}
	for _, row := range table.Rows.Rows {
		if !row[key].Valid || result[row[key].String] != nil {
			t.Fatal("owned class key NULL/duplicate")
		}
		result[row[key].String] = row
	}
	return result
}

func adminIndexClassOwnedWitness(t *testing.T, name string, before, after map[string]homepageChargeTableWitness, allowed map[int64][]string) {
	t.Helper()
	if len(before) != 8 || len(after) != 8 {
		t.Fatal("class full eight-table boundary differs", name)
	}
	for table, old := range before {
		current, ok := after[table]
		if !ok || old.DDL != current.DDL || !reflect.DeepEqual(old.Rows.Columns, current.Rows.Columns) {
			t.Fatal("class UPDATE changed DDL/table/columns", name, table)
		}
		if table != "class" {
			if !reflect.DeepEqual(old, current) {
				t.Fatal("class UPDATE changed unrelated table", name, table)
			}
			continue
		}
		oldRows, newRows := adminIndexClassOwnedRowMap(t, old), adminIndexClassOwnedRowMap(t, current)
		if len(oldRows) != len(newRows) {
			t.Fatal("class UPDATE inserted/deleted rows", name)
		}
		for key, row := range oldRows {
			actual, ok := newRows[key]
			if !ok || len(actual) != len(row) {
				t.Fatal("class UPDATE removed/reshaped row", name, key)
			}
			id := adminIndexStyleOwnedInt64(t, key)
			for column, cell := range row {
				if slices.ContainsFunc(allowed[id], func(field string) bool { return strings.EqualFold(field, old.Rows.Columns[column]) }) {
					continue
				}
				if !reflect.DeepEqual(cell, actual[column]) {
					t.Fatal("class UPDATE changed unrelated row/cell", name, key, old.Rows.Columns[column])
				}
			}
		}
	}
}

func adminIndexClassOwnedCell(t *testing.T, witness homepageChargeTableWitness, id int64, column string) sql.NullString {
	t.Helper()
	row, ok := adminIndexClassOwnedRowMap(t, witness)[strconv.FormatInt(id, 10)]
	index := slices.IndexFunc(witness.Rows.Columns, func(name string) bool { return strings.EqualFold(name, column) })
	if !ok || index < 0 {
		t.Fatal("owned class requested fixture cell missing", id, column)
	}
	return row[index]
}

func adminIndexClassOwnedPrepare(t *testing.T, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard) {
	t.Helper()
	var existing, root int
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `class` WHERE `classid` IN (9000001,9000002,9000003)").Scan(&existing); err != nil || existing != 0 {
		t.Fatal("owned class fixture IDs must be absent", err, existing)
	}
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `class` WHERE `userid`=1000 AND `childid`=0").Scan(&root); err != nil || root != 0 {
		t.Fatal("owned 1000 root class scope must be empty", err, root)
	}
	var typeID int64
	var typePath string
	if err := queryDB.QueryRow("SELECT `typeid`,`typepath` FROM `systype` WHERE `typeid` IS NOT NULL AND `typename` IS NOT NULL AND `typepath` IS NOT NULL ORDER BY CASE WHEN `typepath`='null/index.' THEN 0 ELSE 1 END,`typeid` ASC LIMIT 1").Scan(&typeID, &typePath); err != nil {
		t.Fatal("owned real INNER JOIN systype fixture unavailable", err)
	}
	before := homepageFullOwnedWitness(t, queryDB)
	previous := adminIndexStyleOwnedCapture(guard, false)
	defer adminIndexStyleOwnedCapture(guard, previous)
	for index, id := range []int64{adminIndexClassOwnedFirst, adminIndexClassOwnedSecond, adminIndexClassOwnedOther} {
		site := int64(1000)
		if id == adminIndexClassOwnedOther {
			site = 2000
		}
		_, err := commandDB.Exec("INSERT INTO `class` (`classid`,`childid`,`userid`,`classname`,`typeid`,`position`,`smallimg`,`siteimg`,`sitelist`,`siterowremark`,`sitedowntip`,`hits`,`articlenum`,`adminusername`,`introduce`,`rank`,`creatdate`,`ismodel`,`ishidden`,`password`,`needMoney`,`subMoney`,`allowUser`,`topicID`,`bbsFace`,`bbsType`,`total`,`HangBiaoShi`,`isCheck`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
			id, int64(0), site, fmt.Sprintf("owned-class-%d", index+1), typeID, "left", "", "", 1, fmt.Sprintf("owned-row-%d", id), "", int64(5), 0, "owned", "", int64(index+1), "2026-11-01 12:34:00", 0, 0, "", "0", "0", "", "", "", "", int64(0), 99, 0)
		if err != nil {
			t.Fatal("owned full mapped class fixture insert failed", err)
		}
	}
	after := homepageFullOwnedWitness(t, queryDB)
	if len(before) != 8 || len(after) != 8 {
		t.Fatal("owned class prepare table count differs")
	}
	for table, old := range before {
		current, ok := after[table]
		if !ok {
			t.Fatal("class prepare removed table", table)
		}
		if table != "class" {
			if !reflect.DeepEqual(old, current) {
				t.Fatal("class prepare changed unrelated table", table)
			}
			continue
		}
		if adminIndexStyleOwnedAllocator.ReplaceAllString(old.DDL, "") != adminIndexStyleOwnedAllocator.ReplaceAllString(current.DDL, "") || !reflect.DeepEqual(old.Rows.Columns, current.Rows.Columns) {
			t.Fatal("class prepare changed original mapped DDL")
		}
		oldRows, newRows := adminIndexClassOwnedRowMap(t, old), adminIndexClassOwnedRowMap(t, current)
		if len(newRows) != len(oldRows)+3 {
			t.Fatal("class prepare inserted wrong number of fixture rows")
		}
		for key, row := range oldRows {
			if !reflect.DeepEqual(row, newRows[key]) {
				t.Fatal("class prepare changed existing row", key)
			}
			delete(newRows, key)
		}
		for _, id := range []int64{adminIndexClassOwnedFirst, adminIndexClassOwnedSecond, adminIndexClassOwnedOther} {
			key := strconv.FormatInt(id, 10)
			if newRows[key] == nil {
				t.Fatal("class prepared fixture key absent", key)
			}
			delete(newRows, key)
		}
		if len(newRows) != 0 {
			t.Fatal("class prepare inserted unrelated row")
		}
	}
	var joined int
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `class` c INNER JOIN `systype` s ON c.typeid=s.typeid WHERE c.classid IN (9000001,9000002,9000003) AND c.childid=0").Scan(&joined); err != nil || joined != 3 {
		t.Fatal("class real INNER JOIN fixture did not reproduce", err, joined)
	}
	t.Logf("owned class fixture: exactly three new IDs, real systype ID=%d path=%s; full mapped DDL/all seven other tables unchanged", typeID, typePath)
}

func adminIndexClassOwnedReset(t *testing.T, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard) {
	t.Helper()
	before := homepageFullOwnedWitness(t, queryDB)
	previous := adminIndexStyleOwnedCapture(guard, false)
	defer adminIndexStyleOwnedCapture(guard, previous)
	allowed := map[int64][]string{}
	for index, id := range []int64{adminIndexClassOwnedFirst, adminIndexClassOwnedSecond, adminIndexClassOwnedOther} {
		site := int64(1000)
		if id == adminIndexClassOwnedOther {
			site = 2000
		}
		result, err := commandDB.Exec("UPDATE `class` SET `position`=?,`rank`=? WHERE `classid`=? AND `userid`=?", "left", int64(index+1), id, site)
		if err != nil {
			t.Fatal("owned class final/baseline fixture reset failed", err)
		}
		rows, err := result.RowsAffected()
		if err != nil || rows != 1 {
			t.Fatal("owned class reset must match precisely one row", rows, err)
		}
		allowed[id] = []string{"position", "rank"}
	}
	after := homepageFullOwnedWitness(t, queryDB)
	adminIndexClassOwnedWitness(t, "fixture-baseline-reset", before, after, allowed)
	for index, id := range []int64{adminIndexClassOwnedFirst, adminIndexClassOwnedSecond, adminIndexClassOwnedOther} {
		position, rank := adminIndexClassOwnedCell(t, after["class"], id, "position"), adminIndexClassOwnedCell(t, after["class"], id, "rank")
		if !position.Valid || position.String != "left" || !rank.Valid || rank.String != strconv.Itoa(index+1) {
			t.Fatal("class fixture baseline/readback differs", id)
		}
	}
}

func adminIndexClassOwnedValidUTF16(value legacy.Text) bool {
	for index := 0; index < len(value); index++ {
		if utf16.IsSurrogate(rune(value[index])) {
			if value[index] > 0xdbff || index+1 >= len(value) || value[index+1] < 0xdc00 || value[index+1] > 0xdfff {
				return false
			}
			index++
		}
	}
	return true
}

func adminIndexClassOwnedAcceptance(t *testing.T, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard, isolated config.MySQL) []adminIndexClassOwnedReceipt {
	t.Helper()
	if queryDB == nil || commandDB == nil || guard == nil || guard.base == nil || guard.base.source || !homepageChargeSchemaName.MatchString(guard.base.schema) || isolated.Database != guard.base.schema {
		t.Fatal("class requires existing owned random database boundary")
	}
	guard.mu.Lock()
	capture, observation := guard.capture, guard.observationError
	guard.mu.Unlock()
	if !capture || observation != nil || !database.LegacyCommandUsesMatchedRows(commandDB) {
		t.Fatal("class native capture/matched rows unavailable")
	}
	for _, db := range []*sql.DB{queryDB, commandDB} {
		var schema, uuid string
		if err := db.QueryRow("SELECT DATABASE(),@@server_uuid").Scan(&schema, &uuid); err != nil || schema != isolated.Database || uuid != guard.base.serverUUID {
			t.Fatal("class owned provider identity differs", err)
		}
	}
	adminIndexClassOwnedPrepare(t, queryDB, commandDB, guard)
	defer adminIndexClassOwnedReset(t, queryDB, commandDB, guard)
	data, err := os.ReadFile("../repository/testdata/sql_wap_index_edit_position_v2.json")
	if err != nil {
		t.Fatal(err)
	}
	oracleHash := homepageFullReadonlyHash(data)
	if !strings.EqualFold(oracleHash, "4D1E0E21D3686181A87F0A5CC5DB7A529453F8E3EEFC46EC5D39809E756D9507") {
		t.Fatal("class original position SQL fixture hash differs")
	}
	var oracle struct {
		Cases []struct {
			Width     int         `json:"width"`
			Value     legacy.Text `json:"value"`
			Matches   bool        `json:"matches"`
			Rows      *int        `json:"rows"`
			SQLNumber *int        `json:"sql_number"`
			Stored    legacy.Text `json:"stored"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &oracle); err != nil || len(oracle.Cases) != 72 {
		t.Fatal("class original position native vectors unavailable", err)
	}
	owner := &repository.WAPBLLConnection{CommandDB: commandDB, Identity: legacy.TextFromString("independent-class-position-owned-provider")}
	var receipts []adminIndexClassOwnedReceipt
	raw, executed := 0, 0
	for index, input := range oracle.Cases {
		if input.Width != 50 {
			continue
		}
		if rows, err := owner.ExecuteWapIndexEditPosition(context.Background(), auth.BuildWapIndexEditPositionCommand(owner.Identity, 1000, adminIndexClassOwnedFirst, legacy.TextFromString("left"))); err != nil || rows != 1 {
			t.Fatal("class position production baseline reset failed", rows, err)
		}
		before := homepageFullOwnedWitness(t, queryDB)
		baseline := adminIndexClassOwnedCell(t, before["class"], adminIndexClassOwnedFirst, "position")
		if !baseline.Valid || baseline.String != "left" {
			t.Fatal("class original left baseline did not store before vector", index)
		}
		name := fmt.Sprintf("class-position-original-sql-vector-%02d", index)
		guard.mu.Lock()
		guard.caseName = name
		start := len(guard.prefixes)
		guard.mu.Unlock()
		site := int64(-9223372036854775808)
		if input.Matches {
			site = 1000
		}
		rows, executeErr := owner.ExecuteWapIndexEditPosition(context.Background(), auth.BuildWapIndexEditPositionCommand(owner.Identity, site, adminIndexClassOwnedFirst, input.Value))
		after := homepageFullOwnedWitness(t, queryDB)
		guard.mu.Lock()
		prefixes, observation := slices.Clone(guard.prefixes[start:]), guard.observationError
		guard.mu.Unlock()
		item := adminIndexClassOwnedReceipt{Name: name, Boundary: "Production non-root class position DAL in owned schema against original SQL Server nvarchar(50) assignment vectors; full eight-table and unrelated-row witness. No original HTTP/Config/whole DAL claim; raw surrogate storage remains pending.", InputSHA256: homepageFullReadonlyJSONHash(input), OracleSHA256: oracleHash, SQLNumber: input.SQLNumber, Before: homepageFullOwnedHashes(before), After: homepageFullOwnedHashes(after), Prefixes: prefixes, Outcome: "native-executed"}
		if !adminIndexClassOwnedValidUTF16(input.Value) {
			raw++
			item.RawSurrogatePending = true
			item.Outcome = "raw-surrogate-storage-pending"
			if !errors.Is(executeErr, repository.ErrWapIndexEditPositionWritePending) || len(prefixes) != 0 || !reflect.DeepEqual(before, after) {
				t.Fatal("class raw surrogate pending wrote/claimed equivalence", index, executeErr)
			}
		} else {
			executed++
			if len(prefixes) != 1 || observation != nil || prefixes[0].NativeSQL != "UPDATE `class` SET `position`=? WHERE `userid`=? AND `classid`=?" || !reflect.DeepEqual(prefixes[0].Before, homepageFullOwnedHashes(before)) || !reflect.DeepEqual(prefixes[0].After, homepageFullOwnedHashes(after)) {
				t.Fatal("class position actual native prefix differs", index, observation)
			}
			if input.SQLNumber != nil {
				var truncation *repository.WapIndexEditPositionTruncation
				if !errors.As(executeErr, &truncation) || truncation.SQLServerNumber() != *input.SQLNumber || prefixes[0].Error == "" || !reflect.DeepEqual(before, after) {
					t.Fatal("class original overflow outcome differs", index, executeErr)
				}
			} else if executeErr != nil || input.Rows == nil || rows != *input.Rows || prefixes[0].RowsAffected == nil || *prefixes[0].RowsAffected != int64(rows) || prefixes[0].Error != "" || prefixes[0].ResultError != "" {
				t.Fatal("class native position rows/outcome differs", index, rows, executeErr)
			}
			stored := adminIndexClassOwnedCell(t, after["class"], adminIndexClassOwnedFirst, "position")
			if stored.Valid != (input.Stored != nil) || stored.String != input.Stored.String() {
				t.Fatal("class original native position storage differs", index)
			}
			adminIndexClassOwnedWitness(t, name, before, after, map[int64][]string{adminIndexClassOwnedFirst: {"position"}})
			if !input.Matches && !reflect.DeepEqual(before, after) {
				t.Fatal("class zero-row position changed data", index)
			}
		}
		receipts = append(receipts, item)
	}
	if len(receipts) != 36 || executed != 32 || raw != 4 {
		t.Fatal("class width50 native/pending accounting differs")
	}
	for _, input := range []struct {
		name, move, site, kind string
		rows                   []int64
		ranks                  [2]int64
	}{
		{"order-pair", "9000001_1_9000002_2", "1000", "complete", []int64{1, 1}, [2]int64{2, 1}},
		{"order-same-value", "9000001_2_9000002_1", "1000", "complete", []int64{1, 1}, [2]int64{1, 2}},
		{"order-zero-match", "9000001_1_9000002_2", "-9223372036854775808", "complete", []int64{0, 0}, [2]int64{1, 2}},
		{"order-second-parse-failure", "9000001_bad_9000002_2", "1000", "parse-second", []int64{1}, [2]int64{2, 2}},
		{"order-first-parse-failure", "9000001_1_9000002_bad", "1000", "parse-first", []int64{}, [2]int64{1, 2}},
		{"order-second-open-failure", "9000001_1_9000002_2", "1000", "open-second", []int64{1}, [2]int64{2, 2}},
	} {
		adminIndexClassOwnedReset(t, queryDB, commandDB, guard)
		before := homepageFullOwnedWitness(t, queryDB)
		useGuard, useDB := guard, commandDB
		if input.kind == "open-second" {
			useGuard = &homepageFullOwnedCommandGuard{base: &homepageChargeSession{schema: guard.base.schema, serverUUID: guard.base.serverUUID}, capture: true}
			useDB, err = database.OpenGuardedLegacyCommandPool(isolated, useGuard.check, useGuard.observe)
			if err != nil {
				t.Fatal("class order independent child pool failed", err)
			}
			defer useDB.Close()
			useDB.SetMaxOpenConns(1)
			useDB.SetMaxIdleConns(1)
			if err := useDB.PingContext(context.Background()); err != nil {
				t.Fatal("class order child actual identity failed", err)
			}
		}
		orderOwner := &repository.WAPBLLConnection{CommandDB: useDB, Identity: legacy.TextFromString("independent-original-order-owned-provider")}
		useGuard.mu.Lock()
		useGuard.caseName = input.name
		start := len(useGuard.prefixes)
		useGuard.mu.Unlock()
		stopCSS := errors.New("class owned mutation prefix CSS sentinel")
		requests := map[string]legacy.Text{"classid": legacy.TextFromString("0"), "childid": legacy.TextFromString("0"), "action": legacy.TextFromString("order"), "moveid": legacy.TextFromString(input.move)}
		state := &auth.WapIndexEditState{Base: auth.BasePageState{Connection: orderOwner.Identity}}
		attempts, cssCalls, managerCalls := 0, 0, 0
		var attempted []legacy.Text
		var afterFirst map[string]homepageChargeTableWitness
		coreErr := auth.LoadWapIndexEdit(state, auth.WapIndexEditSteps{
			CheckManager: func(level legacy.Text) error {
				managerCalls++
				if level.String() != "01" {
					t.Fatal("class order original manager level differs")
				}
				return nil
			},
			GetRequestValue: func(key legacy.Text) (legacy.Text, error) {
				value, ok := requests[key.String()]
				if !ok {
					t.Fatal("class order fixture unexpected request", key.String())
				}
				return value, nil
			},
			Numeric:   legacy.CLRIsNumericZhCN,
			SiteID:    func() (legacy.Text, error) { return legacy.TextFromString(input.site), nil },
			ClearTemp: func(legacy.Text) error { return nil }, ClearClass: func(legacy.Text) error { return nil },
			SiteCSS: func(legacy.Text, legacy.Text) (*auth.WAPTextBuffer, error) { cssCalls++; return nil, stopCSS },
			Execute: func(connection legacy.Text, commandType int64, source legacy.Text) (int64, error) {
				attempts++
				attempted = append(attempted, append(legacy.Text{}, source...))
				target, rank := adminIndexClassOwnedFirst, int64(2)
				if attempts == 2 {
					target, rank = adminIndexClassOwnedSecond, 1
				}
				if input.name == "order-same-value" {
					rank = int64(attempts)
				}
				wantSource := "update [class] set rank=" + strconv.FormatInt(rank, 10) + " where userid=" + input.site + " and classid=" + strconv.FormatInt(target, 10)
				if source.String() != wantSource || commandType != 1 || !reflect.DeepEqual(connection, orderOwner.Identity) {
					t.Fatal("class original rank source/provider/argument order differs", input.name, attempts)
				}
				at := homepageFullOwnedWitness(t, queryDB)
				useGuard.mu.Lock()
				prefixStart := len(useGuard.prefixes)
				useGuard.mu.Unlock()
				rows, executeErr := orderOwner.ExecuteWapIndexEditOrder(context.Background(), connection, commandType, source)
				after := homepageFullOwnedWitness(t, queryDB)
				useGuard.mu.Lock()
				prefixes, observation := slices.Clone(useGuard.prefixes[prefixStart:]), useGuard.observationError
				useGuard.mu.Unlock()
				if input.kind == "open-second" && attempts == 2 {
					if executeErr == nil || executeErr.Error() != "sql: database is closed" || len(prefixes) != 0 || !reflect.DeepEqual(at, after) {
						t.Fatal("class order second Open reached SQL/changed data", executeErr)
					}
					return rows, executeErr
				}
				if executeErr != nil || attempts > len(input.rows) || rows != input.rows[attempts-1] || len(prefixes) != 1 || observation != nil {
					t.Fatal("class order actual native row/result differs", input.name, attempts, rows, executeErr)
				}
				adminIndexClassOwnedWitness(t, input.name, at, after, map[int64][]string{target: {"rank"}})
				args := []driver.NamedValue{{Ordinal: 1, Value: rank}, {Ordinal: 2, Value: adminIndexStyleOwnedInt64(t, input.site)}, {Ordinal: 3, Value: target}}
				if prefixes[0].NativeSQL != "UPDATE `class` SET `rank`=? WHERE `userid`=? AND `classid`=?" || prefixes[0].RowsAffected == nil || *prefixes[0].RowsAffected != rows || prefixes[0].Error != "" || prefixes[0].ResultError != "" || !reflect.DeepEqual(prefixes[0].Before, homepageFullOwnedHashes(at)) || !reflect.DeepEqual(prefixes[0].After, homepageFullOwnedHashes(after)) {
					t.Fatal("class order actual native SQL/prefix chain differs", input.name)
				}
				if prefixes[0].ArgumentsSHA256 != homepageFullReadonlyJSONHash(args) {
					t.Fatal("class order actual BigInt rank/site/class argument order differs", input.name)
				}
				if input.kind == "open-second" && attempts == 1 {
					afterFirst = after
					if err := useDB.Close(); err != nil {
						t.Fatal("class order controlled child close failed", err)
					}
				}
				return rows, nil
			},
		})
		after := homepageFullOwnedWitness(t, queryDB)
		useGuard.mu.Lock()
		prefixes, observation := slices.Clone(useGuard.prefixes[start:]), useGuard.observationError
		useGuard.mu.Unlock()
		if managerCalls != 1 || observation != nil || len(prefixes) != len(input.rows) {
			t.Fatal("class order original prefix accounting differs", input.name)
		}
		if input.kind == "complete" {
			if !errors.Is(coreErr, stopCSS) || cssCalls != 1 || attempts != 2 {
				t.Fatal("class order did not reach original post-pair CSS boundary", input.name, coreErr)
			}
		} else if input.kind == "parse-first" || input.kind == "parse-second" {
			if !errors.Is(coreErr, legacy.ErrCLRFormat) || cssCalls != 0 || attempts != len(input.rows) {
				t.Fatal("class order Parse exception order differs", input.name, coreErr)
			}
		} else if coreErr == nil || coreErr.Error() != "sql: database is closed" || attempts != 2 || cssCalls != 0 || !reflect.DeepEqual(afterFirst, after) || reflect.DeepEqual(before, after) {
			t.Fatal("class order first commit lost after second Open failure", coreErr)
		}
		for index, id := range []int64{adminIndexClassOwnedFirst, adminIndexClassOwnedSecond} {
			rank := adminIndexClassOwnedCell(t, after["class"], id, "rank")
			if !rank.Valid || rank.String != strconv.FormatInt(input.ranks[index], 10) {
				t.Fatal("class order exact final rank differs", input.name, id)
			}
		}
		adminIndexClassOwnedWitness(t, input.name, before, after, map[int64][]string{adminIndexClassOwnedFirst: {"rank"}, adminIndexClassOwnedSecond: {"rank"}})
		if input.kind == "parse-first" || input.name == "order-same-value" || input.name == "order-zero-match" {
			if !reflect.DeepEqual(before, after) {
				t.Fatal("class order no-change branch mutated data", input.name)
			}
		}
		for index := 1; index < len(prefixes); index++ {
			if !reflect.DeepEqual(prefixes[index-1].After, prefixes[index].Before) {
				t.Fatal("class order two separate native prefixes lost sequential chain", input.name)
			}
		}
		if err := commandDB.PingContext(context.Background()); err != nil {
			t.Fatal("class order child failure closed shared pool", err)
		}
		receipts = append(receipts, adminIndexClassOwnedReceipt{Name: input.name, Boundary: "Original LoadWapIndexEdit order mutation prefix with Manager/request/cache fixtures and post-pair CSS sentinel; actual independent production rank DAL and owned MySQL writes. No complete HTTP/render/cache/auth equivalence claim; child-close is controlled provider failure only.", InputSHA256: homepageFullReadonlyJSONHash(struct {
			Move, Site string
			Attempted  []legacy.Text
		}{input.move, input.site, attempted}), Before: homepageFullOwnedHashes(before), After: homepageFullOwnedHashes(after), Prefixes: prefixes, SecondOpenFailure: input.kind == "open-second", Outcome: input.kind})
	}
	if len(receipts) != 42 {
		t.Fatal("class position/order receipt accounting differs")
	}
	t.Log("class owned native: 36 nvarchar(50) vectors (32 Exec/4 raw pending), six production order-prefix cases; three fixtures retained and reset for subsequent real HTTP")
	return receipts
}
