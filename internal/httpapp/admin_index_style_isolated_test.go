package httpapp

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type adminIndexStyleOwnedRow struct {
	ID        string  `json:"id"`
	SiteID    *string `json:"siteid"`
	StyleType int     `json:"style_type"`
	IsSystem  *string `json:"is_system"`
	Marker    string  `json:"marker"`
}

type adminIndexStyleOwnedOracleStep struct {
	Invocation  int                       `json:"invocation"`
	Stage       int                       `json:"stage"`
	OriginalSQL string                    `json:"original_sql"`
	Rows        *int                      `json:"rows"`
	Exception   *string                   `json:"exception"`
	Before      []adminIndexStyleOwnedRow `json:"before"`
	After       []adminIndexStyleOwnedRow `json:"after"`
}

type adminIndexStyleOwnedOracleCase struct {
	Name           string                           `json:"name"`
	ID             string                           `json:"id"`
	Site           string                           `json:"site"`
	DiagnosticNull bool                             `json:"diagnostic_null"`
	Before         []adminIndexStyleOwnedRow        `json:"before"`
	After          []adminIndexStyleOwnedRow        `json:"after"`
	Steps          []adminIndexStyleOwnedOracleStep `json:"steps"`
	Input          struct {
		Twice      bool   `json:"twice"`
		Constraint string `json:"diagnostic_constraint"`
	} `json:"input"`
}

type adminIndexStyleOwnedStepReceipt struct {
	Invocation   int                     `json:"invocation"`
	Stage        int                     `json:"stage"`
	ExpectedRows int                     `json:"original_sqlserver_rows"`
	Before       map[string]string       `json:"full_eight_tables_before_sha256"`
	After        map[string]string       `json:"full_eight_tables_after_sha256"`
	Prefix       homepageFullOwnedPrefix `json:"actual_native_exec_prefix"`
}

type adminIndexStyleOwnedReceipt struct {
	Name                string                            `json:"name"`
	Boundary            string                            `json:"boundary"`
	InputSHA256         string                            `json:"input_sha256"`
	OracleSHA256        string                            `json:"original_sql_oracle_sha256"`
	Before              map[string]string                 `json:"full_eight_tables_before_sha256"`
	After               map[string]string                 `json:"full_eight_tables_after_sha256"`
	Steps               []adminIndexStyleOwnedStepReceipt `json:"steps,omitempty"`
	Prefixes            []homepageFullOwnedPrefix         `json:"actual_native_exec_prefixes"`
	SecondOpenFailure   bool                              `json:"controlled_second_open_failure,omitempty"`
	OpenFailure         string                            `json:"controlled_open_error,omitempty"`
	SharedPoolStillOpen bool                              `json:"shared_command_pool_still_open,omitempty"`
}

func adminIndexStyleOwnedInt64(t *testing.T, text string) int64 {
	t.Helper()
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		t.Fatal("style signed64 fixture differs", err)
	}
	return value
}

func adminIndexStyleOwnedProjection(t *testing.T, witness homepageChargeTableWitness) []adminIndexStyleOwnedRow {
	t.Helper()
	column := func(name string) int {
		index := slices.IndexFunc(witness.Rows.Columns, func(value string) bool { return strings.EqualFold(value, name) })
		if index < 0 {
			t.Fatal("style projection column missing", name)
		}
		return index
	}
	id, site, kind, system, marker := column("id"), column("siteid"), column("style_type"), column("issystem"), column("style")
	result := make([]adminIndexStyleOwnedRow, 0, len(witness.Rows.Rows))
	for _, row := range witness.Rows.Rows {
		if !row[id].Valid || !row[kind].Valid || !row[marker].Valid {
			t.Fatal("style mandatory projection NULL")
		}
		value, err := strconv.Atoi(row[kind].String)
		if err != nil {
			t.Fatal("style native type projection", err)
		}
		projected := adminIndexStyleOwnedRow{ID: row[id].String, StyleType: value, Marker: row[marker].String}
		if row[site].Valid {
			value := row[site].String
			projected.SiteID = &value
		}
		if row[system].Valid {
			value := row[system].String
			projected.IsSystem = &value
		}
		result = append(result, projected)
	}
	sort.Slice(result, func(i, j int) bool {
		return adminIndexStyleOwnedInt64(t, result[i].ID) < adminIndexStyleOwnedInt64(t, result[j].ID)
	})
	return result
}

// All original mapped columns and all unrelated rows/tables remain witnessed;
// only style_type is allowed to change during an admitted UPDATE.
func adminIndexStyleOwnedWitness(t *testing.T, name string, before, after map[string]homepageChargeTableWitness) {
	t.Helper()
	if len(before) != 8 || len(after) != 8 {
		t.Fatal("style full eight-table boundary differs", name)
	}
	for table, old := range before {
		current, ok := after[table]
		if !ok || old.DDL != current.DDL || !reflect.DeepEqual(old.Rows.Columns, current.Rows.Columns) {
			t.Fatal("style UPDATE changed table/DDL/columns", name, table)
		}
		if table != "wap2_style" {
			if !reflect.DeepEqual(old, current) {
				t.Fatal("style UPDATE changed unrelated table", name, table)
			}
			continue
		}
		id := slices.IndexFunc(old.Rows.Columns, func(value string) bool { return strings.EqualFold(value, "id") })
		kind := slices.IndexFunc(old.Rows.Columns, func(value string) bool { return strings.EqualFold(value, "style_type") })
		if id < 0 || kind < 0 {
			t.Fatal("style witness key/type missing")
		}
		mapped := map[string][]sql.NullString{}
		for _, row := range current.Rows.Rows {
			if !row[id].Valid || mapped[row[id].String] != nil {
				t.Fatal("style native key invalid", name)
			}
			mapped[row[id].String] = row
		}
		for _, row := range old.Rows.Rows {
			actual, exists := mapped[row[id].String]
			if !exists || len(actual) != len(row) {
				t.Fatal("style existing row removed/reshaped", name)
			}
			for column, cell := range row {
				if column != kind && !reflect.DeepEqual(cell, actual[column]) {
					t.Fatal("style unrelated cell changed", name, row[id].String, old.Rows.Columns[column])
				}
			}
			delete(mapped, row[id].String)
		}
		if len(mapped) != 0 {
			t.Fatal("style UPDATE inserted rows", name)
		}
	}
}

var adminIndexStyleOwnedAllocator = regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)

func adminIndexStyleOwnedFixtureBoundary(t *testing.T, before, after map[string]homepageChargeTableWitness) {
	t.Helper()
	if len(before) != 8 || len(after) != 8 {
		t.Fatal("style fixture table boundary differs")
	}
	for table, old := range before {
		current, ok := after[table]
		if !ok {
			t.Fatal("style fixture removed table", table)
		}
		if table != "wap2_style" {
			if !reflect.DeepEqual(old, current) {
				t.Fatal("style fixture changed unrelated table", table)
			}
		} else if adminIndexStyleOwnedAllocator.ReplaceAllString(old.DDL, "") != adminIndexStyleOwnedAllocator.ReplaceAllString(current.DDL, "") || !reflect.DeepEqual(old.Rows.Columns, current.Rows.Columns) {
			t.Fatal("style fixture changed original mapped DDL")
		}
	}
}

func adminIndexStyleOwnedCapture(guard *homepageFullOwnedCommandGuard, enabled bool) bool {
	guard.mu.Lock()
	defer guard.mu.Unlock()
	previous := guard.capture
	guard.capture = enabled
	return previous
}

func adminIndexStyleOwnedSeed(t *testing.T, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard, rows []adminIndexStyleOwnedRow) {
	t.Helper()
	before := homepageFullOwnedWitness(t, queryDB)
	previous := adminIndexStyleOwnedCapture(guard, false)
	defer adminIndexStyleOwnedCapture(guard, previous)
	if _, err := commandDB.Exec("DELETE FROM `wap2_style`"); err != nil {
		t.Fatal("owned style fixture reset failed", err)
	}
	for _, row := range rows {
		if row.SiteID == nil || row.IsSystem == nil {
			t.Fatal("NULL diagnostic cannot seed original mapped style table")
		}
		_, err := commandDB.Exec("INSERT INTO `wap2_style` (`ID`,`siteid`,`style_name`,`style`,`style_type`,`style_color`,`rank`,`create_user`,`create_time`,`isSystem`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?,?,?)",
			adminIndexStyleOwnedInt64(t, row.ID), adminIndexStyleOwnedInt64(t, *row.SiteID), "owned-style", row.Marker, row.StyleType, "#000000", int64(7), int64(1000), "2026-11-01 12:34:56", adminIndexStyleOwnedInt64(t, *row.IsSystem), int64(99))
		if err != nil {
			t.Fatal("owned style mandatory fixture insert failed", err)
		}
	}
	after := homepageFullOwnedWitness(t, queryDB)
	adminIndexStyleOwnedFixtureBoundary(t, before, after)
	if !reflect.DeepEqual(adminIndexStyleOwnedProjection(t, after["wap2_style"]), rows) {
		t.Fatal("style seeded native projection differs")
	}
}

func adminIndexStyleOwnedRestore(t *testing.T, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard, original homepageChargeTableWitness) {
	t.Helper()
	before := homepageFullOwnedWitness(t, queryDB)
	previous := adminIndexStyleOwnedCapture(guard, false)
	defer adminIndexStyleOwnedCapture(guard, previous)
	if _, err := commandDB.Exec("DELETE FROM `wap2_style`"); err != nil {
		t.Fatal("owned style fixture restore reset failed", err)
	}
	columns := make([]string, len(original.Rows.Columns))
	for i, column := range original.Rows.Columns {
		if strings.ContainsAny(column, "`\x00") {
			t.Fatal("style fixture column unsafe")
		}
		columns[i] = "`" + column + "`"
	}
	statement := "INSERT INTO `wap2_style` (" + strings.Join(columns, ",") + ") VALUES (" + strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",") + ")"
	for _, row := range original.Rows.Rows {
		values := make([]any, len(row))
		for i, cell := range row {
			if cell.Valid {
				values[i] = cell.String
			}
		}
		if _, err := commandDB.Exec(statement, values...); err != nil {
			t.Fatal("owned style original-row restore failed", err)
		}
	}
	after := homepageFullOwnedWitness(t, queryDB)
	adminIndexStyleOwnedFixtureBoundary(t, before, after)
	if !reflect.DeepEqual(original.Rows, after["wap2_style"].Rows) {
		t.Fatal("owned style rows did not restore exactly")
	}
}

func adminIndexStyleOwnedPrefix(t *testing.T, expected adminIndexStyleOwnedOracleStep, id, site int64, prefix homepageFullOwnedPrefix, before, after map[string]homepageChargeTableWitness) {
	t.Helper()
	native := map[string]string{
		auth.WapIndexEditStyleSelectSiteSQL:   "UPDATE `wap2_style` SET `style_type`=1 WHERE `ID`=? AND `siteid`=? AND `issystem`<>1",
		auth.WapIndexEditStyleClearSiteSQL:    "UPDATE `wap2_style` SET `style_type`=0 WHERE `ID`<>? AND `siteid`=? AND `issystem`<>1",
		auth.WapIndexEditStyleSelectSystemSQL: "UPDATE `wap2_style` SET `style_type`=1 WHERE `ID`=? AND `issystem`=1",
		auth.WapIndexEditStyleClearSystemSQL:  "UPDATE `wap2_style` SET `style_type`=0 WHERE `ID`<>? AND `issystem`=1",
	}[expected.OriginalSQL]
	arguments := []driver.NamedValue{{Ordinal: 1, Value: id}}
	if site != 0 {
		arguments = append(arguments, driver.NamedValue{Ordinal: 2, Value: site})
	}
	if native == "" || prefix.NativeSQL != native || prefix.ArgumentsSHA256 != homepageFullReadonlyJSONHash(arguments) || prefix.RowsAffected == nil || expected.Rows == nil || *prefix.RowsAffected != int64(*expected.Rows) || prefix.Error != "" || prefix.ResultError != "" {
		t.Fatal("style exact native SQL/BigInt arguments/rows/result differs", expected.Invocation, expected.Stage)
	}
	if !reflect.DeepEqual(prefix.Before, homepageFullOwnedHashes(before)) || !reflect.DeepEqual(prefix.After, homepageFullOwnedHashes(after)) {
		t.Fatal("style actual native prefix lost snapshot chain")
	}
}

func adminIndexStyleOwnedAcceptance(t *testing.T, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard, isolated config.MySQL) []adminIndexStyleOwnedReceipt {
	t.Helper()
	if queryDB == nil || commandDB == nil || guard == nil || guard.base == nil || guard.base.source || !homepageChargeSchemaName.MatchString(guard.base.schema) || isolated.Database != guard.base.schema {
		t.Fatal("style requires existing owned random database boundary")
	}
	guard.mu.Lock()
	capture, observation := guard.capture, guard.observationError
	guard.mu.Unlock()
	if !capture || observation != nil || !database.LegacyCommandUsesMatchedRows(commandDB) {
		t.Fatal("style owned native capture/matched-row prerequisites differ")
	}
	for _, db := range []*sql.DB{queryDB, commandDB} {
		var schema, uuid string
		if err := db.QueryRow("SELECT DATABASE(),@@server_uuid").Scan(&schema, &uuid); err != nil || schema != isolated.Database || uuid != guard.base.serverUUID {
			t.Fatal("style pool owned identity differs", err)
		}
	}
	data, err := os.ReadFile("../repository/testdata/sql_wap_index_edit_style_v2.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []adminIndexStyleOwnedOracleCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &oracle); err != nil || len(oracle.Cases) != 34 {
		t.Fatal("style original native oracle unavailable", err)
	}
	oracleHash := homepageFullReadonlyHash(data)
	if !strings.EqualFold(oracleHash, "111CBF9FAE4C3F2963761B08E9B167D25CDA10B46908080E265B45E68C81C0DA") {
		t.Fatal("style original native oracle frozen hash differs")
	}
	original := homepageFullOwnedWitness(t, queryDB)["wap2_style"]
	defer adminIndexStyleOwnedRestore(t, queryDB, commandDB, guard, original)
	owner := &repository.WAPBLLConnection{CommandDB: commandDB, Identity: legacy.TextFromString("independent-style-DAL-owned-provider")}
	var receipts []adminIndexStyleOwnedReceipt
	var failureCase *adminIndexStyleOwnedOracleCase
	nulls, constraints := 0, 0
	for index := range oracle.Cases {
		input := &oracle.Cases[index]
		if input.DiagnosticNull {
			nulls++
			continue
		}
		if input.Input.Constraint != "" {
			constraints++
			continue
		}
		if input.Name == "custom-select" {
			failureCase = input
		}
		adminIndexStyleOwnedSeed(t, queryDB, commandDB, guard, input.Before)
		id, site := adminIndexStyleOwnedInt64(t, input.ID), adminIndexStyleOwnedInt64(t, input.Site)
		before := homepageFullOwnedWitness(t, queryDB)
		item := adminIndexStyleOwnedReceipt{Name: input.Name, Boundary: "Original native SQL Server non-NULL/no-CHECK vectors -> production style core and independent saved-owner MySQL DAL only in owned schema; exact per-step matched rows, SQL, BigInt arguments and all eight tables. NULL/CHECK diagnostics excluded; no original whole HTTP/helper/config equivalence claim.", InputSHA256: homepageFullReadonlyJSONHash(input), OracleSHA256: oracleHash, Before: homepageFullOwnedHashes(before), Steps: []adminIndexStyleOwnedStepReceipt{}, Prefixes: []homepageFullOwnedPrefix{}}
		stepAt := 0
		invocations := 1
		if input.Input.Twice {
			invocations = 2
		}
		for invocation := 1; invocation <= invocations; invocation++ {
			err := auth.RunWapIndexEditStyle(owner.Identity, id, site, auth.WapIndexEditStyleSteps{Execute: func(command auth.WapIndexEditStyleCommand) (int, error) {
				if stepAt >= len(input.Steps) {
					t.Fatal("style produced extra original step")
				}
				expected := input.Steps[stepAt]
				if expected.Invocation != invocation || expected.Stage != stepAt%2+1 || expected.Rows == nil || expected.Exception != nil || command.SQL.String() != expected.OriginalSQL || !reflect.DeepEqual(command.Connection, owner.Identity) {
					t.Fatal("style original execution/provider ordering differs", input.Name, stepAt)
				}
				at := homepageFullOwnedWitness(t, queryDB)
				if !reflect.DeepEqual(adminIndexStyleOwnedProjection(t, at["wap2_style"]), expected.Before) {
					t.Fatal("style original before-step projection differs", input.Name, stepAt)
				}
				guard.mu.Lock()
				guard.caseName = fmt.Sprintf("style-native:%s:%d:%d", input.Name, expected.Invocation, expected.Stage)
				start := len(guard.prefixes)
				guard.mu.Unlock()
				rows, executeErr := owner.ExecuteWapIndexEditStyle(context.Background(), command)
				after := homepageFullOwnedWitness(t, queryDB)
				guard.mu.Lock()
				prefixes, observation := slices.Clone(guard.prefixes[start:]), guard.observationError
				guard.mu.Unlock()
				if executeErr != nil || rows != *expected.Rows || len(prefixes) != 1 || observation != nil {
					t.Fatal("style actual native execution differs", input.Name, stepAt, rows, executeErr, observation)
				}
				if !reflect.DeepEqual(adminIndexStyleOwnedProjection(t, after["wap2_style"]), expected.After) {
					t.Fatal("style original after-step projection differs", input.Name, stepAt)
				}
				adminIndexStyleOwnedWitness(t, input.Name, at, after)
				adminIndexStyleOwnedPrefix(t, expected, id, site, prefixes[0], at, after)
				if stepAt > 0 && !reflect.DeepEqual(item.Prefixes[len(item.Prefixes)-1].After, prefixes[0].Before) {
					t.Fatal("style independent native execution prefix chain differs", input.Name)
				}
				item.Steps = append(item.Steps, adminIndexStyleOwnedStepReceipt{Invocation: expected.Invocation, Stage: expected.Stage, ExpectedRows: *expected.Rows, Before: homepageFullOwnedHashes(at), After: homepageFullOwnedHashes(after), Prefix: prefixes[0]})
				item.Prefixes = append(item.Prefixes, prefixes[0])
				stepAt++
				return rows, nil
			}})
			if err != nil {
				t.Fatal("style original void completion differs", input.Name, err)
			}
		}
		after := homepageFullOwnedWitness(t, queryDB)
		if stepAt != len(input.Steps) || !reflect.DeepEqual(adminIndexStyleOwnedProjection(t, after["wap2_style"]), input.After) {
			t.Fatal("style original final projection/steps differs", input.Name)
		}
		adminIndexStyleOwnedWitness(t, input.Name, before, after)
		item.After = homepageFullOwnedHashes(after)
		receipts = append(receipts, item)
	}
	if len(receipts) != 26 || nulls != 4 || constraints != 4 || failureCase == nil {
		t.Fatal("style normal/diagnostic case accounting differs")
	}
	adminIndexStyleOwnedSeed(t, queryDB, commandDB, guard, failureCase.Before)
	before := homepageFullOwnedWitness(t, queryDB)
	childGuard := &homepageFullOwnedCommandGuard{base: &homepageChargeSession{schema: guard.base.schema, serverUUID: guard.base.serverUUID}, capture: true, caseName: "style-controlled-second-open-failure"}
	childDB, err := database.OpenGuardedLegacyCommandPool(isolated, childGuard.check, childGuard.observe)
	if err != nil {
		t.Fatal("style independent child command pool failed", err)
	}
	defer childDB.Close()
	childDB.SetMaxOpenConns(1)
	childDB.SetMaxIdleConns(1)
	if err := childDB.PingContext(context.Background()); err != nil || !database.LegacyCommandUsesMatchedRows(childDB) {
		t.Fatal("style child pool actual owned identity failed", err)
	}
	childOwner := &repository.WAPBLLConnection{CommandDB: childDB, Identity: legacy.TextFromString("independent-style-second-open-failure-provider")}
	id, site := adminIndexStyleOwnedInt64(t, failureCase.ID), adminIndexStyleOwnedInt64(t, failureCase.Site)
	var afterFirst map[string]homepageChargeTableWitness
	attempts := 0
	executeErr := auth.RunWapIndexEditStyle(childOwner.Identity, id, site, auth.WapIndexEditStyleSteps{Execute: func(command auth.WapIndexEditStyleCommand) (int, error) {
		attempts++
		rows, err := childOwner.ExecuteWapIndexEditStyle(context.Background(), command)
		if attempts == 1 {
			if err != nil || failureCase.Steps[0].Rows == nil || rows != *failureCase.Steps[0].Rows {
				t.Fatal("style child first real commit failed", err)
			}
			afterFirst = homepageFullOwnedWitness(t, queryDB)
			if !reflect.DeepEqual(adminIndexStyleOwnedProjection(t, afterFirst["wap2_style"]), failureCase.Steps[0].After) {
				t.Fatal("style child first commit projection differs")
			}
			if err := childDB.Close(); err != nil {
				t.Fatal("style child controlled pool close failed", err)
			}
		}
		return rows, err
	}})
	after := homepageFullOwnedWitness(t, queryDB)
	childGuard.mu.Lock()
	prefixes, observation := slices.Clone(childGuard.prefixes), childGuard.observationError
	childGuard.mu.Unlock()
	if executeErr == nil || executeErr.Error() != "sql: database is closed" || attempts != 2 || len(prefixes) != 1 || observation != nil || !reflect.DeepEqual(afterFirst, after) || reflect.DeepEqual(before, after) {
		t.Fatal("style second Open failure rolled back/missed actual first commit", executeErr, attempts, observation)
	}
	adminIndexStyleOwnedWitness(t, "style-controlled-second-open-failure", before, after)
	adminIndexStyleOwnedPrefix(t, failureCase.Steps[0], id, site, prefixes[0], before, afterFirst)
	if err := commandDB.PingContext(context.Background()); err != nil {
		t.Fatal("style controlled child failure closed shared command pool", err)
	}
	receipts = append(receipts, adminIndexStyleOwnedReceipt{Name: "controlled-second-open-failure", Boundary: "Production style core + independent guarded child command pool; first actual MySQL UPDATE commits, then only childDB is closed and second DAL Conn/Open fails before SQL. This is controlled provider failure, not original SQL Server connection-error equivalence or CHECK diagnostic.", InputSHA256: homepageFullReadonlyJSONHash(failureCase), OracleSHA256: oracleHash, Before: homepageFullOwnedHashes(before), After: homepageFullOwnedHashes(after), Prefixes: prefixes, SecondOpenFailure: true, OpenFailure: executeErr.Error(), SharedPoolStillOpen: true})
	t.Log("style native DAL: 26 non-NULL/no-CHECK original SQL vectors including repeated steps; one controlled independent second-Open failure; first commit retained, shared pool usable")
	return receipts
}
