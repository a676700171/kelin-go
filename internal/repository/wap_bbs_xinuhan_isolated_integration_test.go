package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func wapBBSXiNuHanFullRows(t *testing.T, db *sql.DB) []map[string]sql.NullString {
	t.Helper()
	rows, err := db.Query("SELECT * FROM `wap_bbs` ORDER BY `id`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var result []map[string]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		row := make(map[string]sql.NullString)
		for i, name := range columns {
			row[name] = cells[i]
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestMySQLWAPBBSXiNuHanOriginalIsolatedReplay(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_XINUHAN_FIXTURES") != "1" {
		t.Skip("requires separately authorized local isolated forum XiNuHan write fixtures")
	}
	db, trace, witness := openBBSSearchFalseReplay(t)
	before := bbsSourceWitness(t, witness)
	cleanup := beginBBSSearchFalseFixture(t, db, witness)
	_, cases := loadWAPBBSXiNuHanOriginal(t)
	connection := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return connection, nil }}
	bll, err := runtime.NewBBSListBLL(context.Background(), legacy.TextFromString("saved-XiNuHan"))
	if err != nil {
		t.Fatal(err)
	}
	columns := []string{"id", "userid", "book_click", "suport", "oppose", "book_re"}
	var receipts []map[string]any
	updates, mutations := 0, 0
	for _, item := range cases {
		if _, err := db.Exec("DELETE FROM `wap_bbs`"); err != nil {
			t.Fatal("owned cloned fixture clear failed", err)
		}
		for _, row := range item.Before {
			var args []any
			for _, value := range row {
				if value == nil {
					args = append(args, nil)
					continue
				}
				n, err := strconv.ParseInt(*value, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				args = append(args, n)
			}
			if _, err := db.Exec("INSERT INTO `wap_bbs`(`id`,`userid`,`book_click`,`suport`,`oppose`,`book_re`) VALUES(?,?,?,?,?,?)", args...); err != nil {
				t.Fatal("owned cloned fixture seed failed", err)
			}
		}
		fullBefore := wapBBSXiNuHanFullRows(t, db)
		if len(fullBefore) != len(item.Before) || len(fullBefore) != 2 {
			t.Fatal("original owned fixture complete row count differs", item.Name)
		}
		expected := make([]map[string]sql.NullString, len(fullBefore))
		for i, row := range fullBefore {
			expected[i] = make(map[string]sql.NullString)
			for column, value := range row {
				expected[i][column] = value
			}
			for j, column := range columns {
				originalBefore := sql.NullString{}
				if value := item.Before[i][j]; value != nil {
					originalBefore = sql.NullString{String: *value, Valid: true}
				}
				if row[column] != originalBefore {
					t.Fatal("original owned fixture starting values differ", item.Name, column)
				}
				value := sql.NullString{}
				if original := item.After[i][j]; original != nil {
					value = sql.NullString{String: *original, Valid: true}
				}
				expected[i][column] = value
			}
		}
		start := len(trace.Snapshot())
		err := bll.UpdateXiNuHan(item.Original.SiteID, item.Original.ID, item.Original.Type)
		commands := trace.Snapshot()[start:]
		got, inner, number := wapBBSXiNuHanException(err)
		if got != item.Original.Error || inner != item.Original.Inner || !reflect.DeepEqual(number, item.Original.Number) {
			t.Fatal("original native XiNuHan error/parameter/syntax order differs", item.Name, got, inner, number, err)
		}
		var actualUpdates []string
		for _, command := range commands {
			if strings.HasPrefix(command, "UPDATE ") {
				actualUpdates = append(actualUpdates, command)
			}
			if strings.HasPrefix(command, "BEGIN") || strings.HasPrefix(command, "COMMIT") || strings.HasPrefix(command, "ROLLBACK") || strings.HasPrefix(command, "INSERT") || strings.HasPrefix(command, "DELETE") {
				t.Fatal("XiNuHan introduced a transaction or extra business write", item.Name, command)
			}
		}
		if got == "System.FormatException" || got == "System.OverflowException" {
			if len(commands) != 0 {
				t.Fatal("original parameter conversion did not precede metadata and UPDATE", item.Name, commands)
			}
		} else {
			var command wapBBSXiNuHanCommand
			if err := runWAPBBSXiNuHan(item.Original.SiteID, item.Original.ID, item.Original.Type, nil, func(c wapBBSXiNuHanCommand) (int64, error) { command = c; return 0, nil }); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(actualUpdates, []string{wapBBSXiNuHanNativeSQL(command)}) {
				t.Fatal("original XiNuHan did not execute exactly one translated statement", item.Name, actualUpdates)
			}
			if item.Original.Number != nil && *item.Original.Number == 156 && len(commands) != 1 {
				t.Fatal("invalid empty SET was masked by unrelated write readiness", item.Name, commands)
			}
		}
		fullAfter := wapBBSXiNuHanFullRows(t, db)
		if !reflect.DeepEqual(fullAfter, expected) {
			t.Fatal("all actual physical row cells differ from exact original mutation", item.Name, fullAfter, expected)
		}
		if !reflect.DeepEqual(fullBefore, fullAfter) {
			mutations++
		}
		updates += len(actualUpdates)
		receipts = append(receipts, map[string]any{"name": item.Name, "original_exception": item.Original.Error, "original_inner_exception": item.Original.Inner, "original_sql_number": item.Original.Number, "actual_commands": commands, "complete_rows_before": fullBefore, "complete_rows_after": fullAfter, "matched": true})
	}
	if len(receipts) != 23 || updates != 18 || mutations != 7 || bbsSourceWitness(t, witness) != before {
		t.Fatal("complete XiNuHan original write ledger/source witness differs", len(receipts), updates, mutations)
	}
	cleanup()
	after := bbsSourceWitness(t, witness)
	if after != before || bbsSourceWitness(t, db) != before {
		t.Fatal("owned XiNuHan fixture DROP did not restore independently witnessed source")
	}
	if path := os.Getenv("KELIN_TEST_BBS_XINUHAN_REPORT"); path != "" {
		raw, err := json.MarshalIndent(map[string]any{"purpose": "23 original XiNuHan native cases on authorized independent cloned fixture, not development-account permission or full Book_View HTTP proof", "oracle_raw_sha256": wapBBSXiNuHanOracleSHA, "source_before_sha256": before, "source_after_sha256": after, "original_case_count": 23, "matched_cases": len(receipts), "actual_update_attempts": updates, "exact_original_mutations": mutations, "isolated_database_drop_verified": true, "receipts": receipts}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Log("native XiNuHan: 23 original cases / 18 one-statement attempts / 7 exact mutations; complete physical rows checked; parameter/syntax/overflow order matched; full source rows/DDL unchanged and owned database DROP independently verified")
}
