package httpapp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"
	"unicode/utf16"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type adminIndexPositionOwnedReceipt struct {
	Name        string                    `json:"name"`
	Boundary    string                    `json:"boundary"`
	InputSHA256 string                    `json:"input_utf16_sha256"`
	SQLNumber   *int                      `json:"original_sql_number,omitempty"`
	Pending     bool                      `json:"raw_surrogate_storage_pending,omitempty"`
	Before      map[string]string         `json:"full_table_rows_ddl_before_sha256"`
	After       map[string]string         `json:"full_table_rows_ddl_after_sha256"`
	Prefixes    []homepageFullOwnedPrefix `json:"actual_native_exec_prefixes"`
}

// Original SQL Server assignment vectors are immutable expectations. Every
// write, including reset, uses the production DAL only in the owned database.
func adminIndexPositionOwnedAcceptance(t *testing.T, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard) []adminIndexPositionOwnedReceipt {
	t.Helper()
	if guard == nil || guard.base == nil || guard.base.source || !homepageChargeSchemaName.MatchString(guard.base.schema) {
		t.Fatal("position requires existing owned database guard")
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
	data, err := os.ReadFile("../repository/testdata/sql_wap_index_edit_position_v2.json")
	if err != nil || json.Unmarshal(data, &oracle) != nil || len(oracle.Cases) != 72 {
		t.Fatal("original native position oracle unavailable")
	}
	owner := &repository.WAPBLLConnection{CommandDB: commandDB, Identity: legacy.TextFromString("independent-class-DAL-position-owner")}
	build := func(site int64, value legacy.Text) auth.WapIndexEditPositionCommand {
		return auth.BuildWapIndexEditPositionCommand(owner.Identity, site, 0, value)
	}
	var absent int
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `user` WHERE userid=-9223372036854775808").Scan(&absent); err != nil || absent != 0 {
		t.Fatal("position absent-row prerequisite differs")
	}
	var receipts []adminIndexPositionOwnedReceipt
	for index, input := range oracle.Cases {
		if input.Width != 10 {
			continue
		}
		guard.caseName = fmt.Sprintf("position-native-reset:%d", index)
		if rows, err := owner.ExecuteWapIndexEditPosition(context.Background(), build(1000, legacy.TextFromString("left"))); err != nil || rows != 1 {
			t.Fatal("position production reset failed", index, rows, err)
		}
		before := homepageFullOwnedWitness(t, queryDB)
		start := len(guard.prefixes)
		name := fmt.Sprintf("root-position-original-sql-vector-%02d", index)
		guard.caseName = name
		site := int64(-9223372036854775808)
		if input.Matches {
			site = 1000
		}
		rows, executeErr := owner.ExecuteWapIndexEditPosition(context.Background(), build(site, input.Value))
		after := homepageFullOwnedWitness(t, queryDB)
		prefixes := slices.Clone(guard.prefixes[start:])
		item := adminIndexPositionOwnedReceipt{Name: name, Boundary: "Production root position DAL against original native SQL Server assignment vectors; independent provider identity and actual matched-row MySQL; no whole-original-HTTP or raw-surrogate storage equivalence claim", InputSHA256: homepageFullReadonlyJSONHash(input.Value), SQLNumber: input.SQLNumber, Before: homepageFullOwnedHashes(before), After: homepageFullOwnedHashes(after), Prefixes: prefixes}
		valid := true
		for i := 0; i < len(input.Value); i++ {
			unit := input.Value[i]
			if utf16.IsSurrogate(rune(unit)) {
				if unit > 0xdbff || i+1 >= len(input.Value) || input.Value[i+1] < 0xdc00 || input.Value[i+1] > 0xdfff {
					valid = false
					break
				}
				i++
			}
		}
		if !valid {
			item.Pending = true
			if !errors.Is(executeErr, repository.ErrWapIndexEditPositionWritePending) || len(prefixes) != 0 || !reflect.DeepEqual(before, after) {
				t.Fatal("raw surrogate pending wrote or claimed equivalence", index)
			}
		} else {
			if len(prefixes) != 1 || guard.observationError != nil {
				t.Fatal("position actual native prefix differs", index)
			}
			if input.SQLNumber != nil {
				var truncation *repository.WapIndexEditPositionTruncation
				if !errors.As(executeErr, &truncation) || truncation.SQLServerNumber() != *input.SQLNumber || prefixes[0].Error == "" || !reflect.DeepEqual(before, after) {
					t.Fatal("position original overflow outcome differs", index, executeErr)
				}
			} else if executeErr != nil || input.Rows == nil || rows != *input.Rows || prefixes[0].RowsAffected == nil || *prefixes[0].RowsAffected != int64(rows) || prefixes[0].Error != "" || prefixes[0].ResultError != "" {
				t.Fatal("position native rows/outcome differs", index, rows, executeErr)
			}
			var stored sql.NullString
			if err := queryDB.QueryRow("SELECT siteposition FROM `user` WHERE userid=1000").Scan(&stored); err != nil || stored.Valid != (input.Stored != nil) || stored.String != input.Stored.String() {
				t.Fatal("position native stored Unicode/null differs", index, err)
			}
			adminLayoutTipHTTPWitness(t, name, before, after, false, "siteposition")
			if !input.Matches && !reflect.DeepEqual(before, after) {
				t.Fatal("position zero-row write changed data", index)
			}
		}
		receipts = append(receipts, item)
	}
	if len(receipts) != 36 {
		t.Fatal("position root oracle count differs")
	}
	t.Log("position native DAL: 36 original SQL vectors; 32 executed and 4 raw-surrogate storage cases explicitly pending")
	return receipts
}
