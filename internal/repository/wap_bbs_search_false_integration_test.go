package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Two independent fresh native receipts agreed byte-for-byte before freezing.
const bbsSearchFalseOracleRawSHA256 = "B39A0E57D7947E6AA24B0ECE4A3A07D23F9CFF48EFE6859B6EF573B6ED52CA17"
const bbsSearchFalseProcedureSHA256 = "0E3A1B68F566F065C22B02C5DC606878CD83AB6C2BB2A4E3EBF40B2596E12052"

type bbsSearchFalseOriginalCase struct {
	Name       string               `json:"name"`
	Kind       string               `json:"kind"`
	Diagnostic bool                 `json:"diagnostic"`
	Input      bbsPageOriginalInput `json:"input"`
	Expected   struct {
		Count          *string             `json:"count"`
		IDs            []string            `json:"ids"`
		Columns        []string            `json:"columns"`
		ColumnTypes    []string            `json:"column_types"`
		Rows           [][]json.RawMessage `json:"rows"`
		Exception      *string             `json:"exception"`
		InnerException *string             `json:"inner_exception"`
		ExceptionChain []string            `json:"exception_chain"`
		SQLNumber      *int                `json:"sql_number"`
	} `json:"expected"`
}

type bbsSearchFalseTypedCell struct {
	Kind   string      `json:"kind"`
	Number string      `json:"number,omitempty"`
	Text   legacy.Text `json:"utf16,omitempty"`
	Date   string      `json:"datetime,omitempty"`
}

func bbsSearchFalseAdjacentANDCase(tc bbsSearchFalseOriginalCase) bool {
	return tc.Diagnostic && (tc.Name == "diagnostic-adjacent-and-count" || tc.Name == "diagnostic-adjacent-and-page") && tc.Input.Where != nil && *tc.Input.Where == "1=2AND userid=1000"
}

func bbsSearchFalseOriginalFixture(t *testing.T) ([]bbsSearchFalseOriginalCase, []bbsPageFixtureRow) {
	t.Helper()
	if len(bbsSearchFalseOracleRawSHA256) != 64 {
		t.Fatal("search false native receipt must be independently fresh-pinned before replay")
	}
	raw, err := os.ReadFile("testdata/sql_wap_bbs_search_false_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), bbsSearchFalseOracleRawSHA256) {
		t.Fatal("search false native receipt raw SHA256 differs from the independent pin")
	}
	var fixture struct {
		Version      int                          `json:"version"`
		Identity     string                       `json:"identity"`
		ProcedureSHA string                       `json:"procedure_definition_sha256_utf8"`
		RecoveredSHA string                       `json:"recovered_definition_sha256_utf8"`
		OldFrozenSHA string                       `json:"old_page_frozen_sha256"`
		SourceBefore string                       `json:"source_before_count"`
		SourceAfter  string                       `json:"source_after_count"`
		CountCases   int                          `json:"count_case_count"`
		PageCases    int                          `json:"page_case_count"`
		Parameters   []json.RawMessage            `json:"procedure_parameters"`
		Cases        []bbsSearchFalseOriginalCase `json:"cases"`
		Rows         []bbsPageFixtureRow          `json:"fixture_rows"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" || fixture.ProcedureSHA != bbsSearchFalseProcedureSHA256 || fixture.RecoveredSHA != bbsSearchFalseProcedureSHA256 || fixture.SourceBefore != "0" || fixture.SourceAfter != "0" {
		t.Fatal("search false original engine/procedure/empty-source evidence changed")
	}
	if len(fixture.Cases) != 111 || fixture.CountCases != 12 || fixture.PageCases != 99 || len(fixture.Rows) != 12 || len(fixture.Parameters) != 10 {
		t.Fatal("search false original 111-case/12-row/10-parameter accounting changed")
	}
	oldRaw, err := os.ReadFile("testdata/sql_wap_bbs_page_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	oldSum := sha256.Sum256(oldRaw)
	if !strings.EqualFold(hex.EncodeToString(oldSum[:]), fixture.OldFrozenSHA) {
		t.Fatal("old 118-case frozen receipt changed")
	}
	_, oldSeed := bbsOriginalFixture(t)
	if !reflect.DeepEqual(fixture.Rows, oldSeed) {
		t.Fatal("new native receipt is not the same original 12-row fixture")
	}
	seen := make(map[string]bool)
	counts, pages := 0, 0
	for _, tc := range fixture.Cases {
		if tc.Name == "" || seen[tc.Name] {
			t.Fatal("duplicate/empty search false original case name")
		}
		seen[tc.Name] = true
		switch tc.Kind {
		case "count":
			counts++
		case "page":
			pages++
		default:
			t.Fatal("unexpected original search false case kind", tc.Name, tc.Kind)
		}
	}
	if counts != 12 || pages != 99 {
		t.Fatal("actual search false case kinds differ from receipt accounting")
	}
	return fixture.Cases, fixture.Rows
}

func bbsSearchFalseOriginalCells(t *testing.T, tc bbsSearchFalseOriginalCase) [][]bbsSearchFalseTypedCell {
	t.Helper()
	if len(tc.Expected.Columns) != len(tc.Expected.ColumnTypes) {
		t.Fatal("original column names/types width differs", tc.Name)
	}
	result := make([][]bbsSearchFalseTypedCell, len(tc.Expected.Rows))
	for i, row := range tc.Expected.Rows {
		if len(row) != len(tc.Expected.Columns) {
			t.Fatal("original complete row width differs", tc.Name)
		}
		result[i] = make([]bbsSearchFalseTypedCell, len(row))
		for j, raw := range row {
			cell := bbsSearchFalseTypedCell{Kind: tc.Expected.ColumnTypes[j]}
			if string(raw) == "null" {
				cell.Kind = "System.DBNull"
			} else {
				switch cell.Kind {
				case "System.Int64", "System.Int32", "System.Int16":
					if err := json.Unmarshal(raw, &cell.Number); err != nil {
						t.Fatal("original integer cell receipt", tc.Name, err)
					}
				case "System.String":
					if err := json.Unmarshal(raw, &cell.Text); err != nil || cell.Text == nil {
						t.Fatal("original UTF16 cell receipt", tc.Name, err)
					}
				case "System.DateTime":
					if err := json.Unmarshal(raw, &cell.Date); err != nil {
						t.Fatal("original datetime cell receipt", tc.Name, err)
					}
				default:
					t.Fatal("unrecognized original complete row type", tc.Name, cell.Kind)
				}
			}
			result[i][j] = cell
		}
	}
	return result
}

func bbsSearchFalseColumnType(column string) string {
	switch column {
	case "book_date", "redate":
		return "System.DateTime"
	case "classname", "book_title", "book_author", "book_pub", "book_content", "freerule":
		return "System.String"
	case "book_good", "book_top", "isvote", "sendmoney", "hangbiaoshi":
		return "System.Int32"
	case "islock", "ischeck", "isdown":
		return "System.Int16"
	case "id", "userid", "book_classid", "book_re", "book_click", "topic", "freemoney", "freeleftmoney":
		return "System.Int64"
	default:
		return ""
	}
}

func bbsSearchFalseDatasetCells(t *testing.T, dataset *auth.WAPCounterDataset, plan wapBBSListPlan, tc bbsSearchFalseOriginalCase) ([][]bbsSearchFalseTypedCell, error) {
	t.Helper()
	if dataset == nil || dataset.Tables == nil || len(dataset.Tables.Values) != 1 || dataset.Tables.Values[0] == nil || dataset.Tables.Values[0].Rows == nil {
		t.Fatal("actual search false DataSet shape", tc.Name)
	}
	if len(plan.columns) != len(tc.Expected.Columns) || len(plan.columns) != len(tc.Expected.ColumnTypes) {
		return nil, bbsListPending("original complete search false projection width")
	}
	for i, column := range plan.columns {
		// DataRow keys are compared case-insensitively, not metadata spelling.
		if column != strings.ToLower(tc.Expected.Columns[i]) || bbsSearchFalseColumnType(column) != tc.Expected.ColumnTypes[i] {
			return nil, bbsListPending("original complete search false column/type domain")
		}
	}
	rows := dataset.Tables.Values[0].Rows.Values
	result := make([][]bbsSearchFalseTypedCell, len(rows))
	for i, row := range rows {
		if row == nil || len(row.Cells) != len(plan.columns) {
			t.Fatal("actual search false complete DataRow shape", tc.Name)
		}
		result[i] = make([]bbsSearchFalseTypedCell, len(plan.columns))
		for j, column := range plan.columns {
			cell := bbsSearchFalseTypedCell{}
			switch value := row.Cells[column].(type) {
			case *auth.WAPCountDBNull:
				cell.Kind = "System.DBNull"
			case *auth.WAPCountInt64:
				if value == nil {
					return nil, bbsListPending("nil actual search false Int64 cell")
				}
				cell.Kind, cell.Number = "System.Int64", strconv.FormatInt(value.Value, 10)
			case *auth.WAPCounterInt32:
				if value == nil {
					return nil, bbsListPending("nil actual search false Int32 cell")
				}
				cell.Kind, cell.Number = "System.Int32", strconv.FormatInt(int64(value.Value), 10)
			case *auth.WAPBBSListInt16:
				if value == nil {
					return nil, bbsListPending("nil actual search false Int16 cell")
				}
				cell.Kind, cell.Number = "System.Int16", strconv.FormatInt(int64(value.Value), 10)
			case *auth.WAPCountString:
				if value == nil || value.Value == nil {
					return nil, bbsListPending("nil actual search false UTF16 cell")
				}
				cell.Kind, cell.Text = "System.String", value.Value
			case *auth.WAPCounterDateTime:
				if value == nil {
					return nil, bbsListPending("nil actual search false datetime cell")
				}
				civil := time.Unix(value.Value.Ticks/10000000-62135596800, value.Value.Ticks%10000000*100).UTC()
				cell.Kind, cell.Date = "System.DateTime", civil.Format("2006-01-02T15:04:05.000")
			default:
				return nil, bbsListPending("actual search false boxed cell domain")
			}
			result[i][j] = cell
		}
	}
	return result, nil
}

func TestMySQLBBSSearchFalseOriginalIsolatedReplay(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_SEARCH_FALSE_FIXTURES") != "1" || os.Getenv("KELIN_TEST_BBS_SEARCH_FALSE_ISOLATED") != "1" {
		t.Skip("requires authorized managed MySQL isolated search false fixtures")
	}
	cases, seed := bbsSearchFalseOriginalFixture(t)
	db, trace, witness := openBBSSearchFalseReplay(t)
	before := bbsSourceWitness(t, witness)
	if bbsSourceWitness(t, db) != before {
		t.Fatal("pinned and independent source full rows/DDL witnesses differ before replay")
	}
	var sourceCount int64
	if err := witness.QueryRow("SELECT COUNT(*) FROM `wap_bbs`").Scan(&sourceCount); err != nil || sourceCount != 0 {
		t.Fatal("original imported forum source must remain empty", sourceCount, err)
	}
	t.Cleanup(func() {
		if bbsSourceWitness(t, db) != before || bbsSourceWitness(t, witness) != before {
			t.Error("isolated database DROP/full source rows/DDL witness differs after cleanup")
		}
	})
	cleanupFixture := beginBBSSearchFalseFixture(t, db, witness)
	if _, err := db.Exec("INSERT INTO `class` (`classid`,`userid`,`childid`,`classname`) VALUES(42,1000,0,'fixture')"); err != nil {
		t.Fatal(err)
	}
	for _, row := range seed {
		var hang any
		if row.Hang != nil {
			hang = *row.Hang
		}
		if _, err := db.Exec("INSERT INTO `wap_bbs` (`id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`reDate`,`topic`,`islock`,`isVote`,`sendMoney`,`isdown`,`isCheck`,`HangBiaoShi`,`freeMoney`,`freeLeftMoney`,`freeRule`) VALUES(?,?,42,'fixture','','',0,?,'2020-01-01',0,?,?,0,0,0,0,0,0,?,0,0,'fixture')", row.ID, row.UserID, row.Click, row.Top, strings.ReplaceAll(row.Date, "T", " "), hang); err != nil {
			t.Fatal(err)
		}
	}
	var temporaryCount, classCount int64
	if err := db.QueryRow("SELECT COUNT(*) FROM `wap_bbs`").Scan(&temporaryCount); err != nil || temporaryCount != 12 {
		t.Fatal("temporary original fixture must contain exactly 12 forum rows", temporaryCount, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM `class`").Scan(&classCount); err != nil || classCount != 1 {
		t.Fatal("temporary synthetic class fixture must contain exactly one row", classCount, err)
	}
	fixtureBefore := bbsSourceWitness(t, db)
	runBBSSearchFalseCoreReplay(t, db, trace)
	if bbsSourceWitness(t, db) != fixtureBefore || bbsSourceWitness(t, witness) != before {
		t.Fatal("same-session Search core replay changed full source or temporary rows/DDL")
	}
	provider := &WAPBLLConnection{CommandDB: db}
	b := &WAPBBSListBLL{dal: &wapBBSListDAL{connection: provider}, ctx: context.Background()}
	matched, pending, executed, matchedCounts, matchedPages := 0, 0, 0, 0, 0
	expectedCommands := 0
	prequeryErrors := make(map[string]int)
	receipts := make([]map[string]any, 0, len(cases))
	for _, tc := range cases {
		if bbsSourceWitness(t, db) != fixtureBefore || bbsSourceWitness(t, witness) != before {
			t.Fatal("search false full source/temporary witness changed before case", tc.Name)
		}
		receipt := map[string]any{"name": tc.Name, "kind": tc.Kind, "original_count": tc.Expected.Count, "original_ids": tc.Expected.IDs, "original_columns": tc.Expected.Columns, "original_column_types": tc.Expected.ColumnTypes, "original_sql_number": tc.Expected.SQLNumber, "original_exception": tc.Expected.Exception, "original_exception_chain": tc.Expected.ExceptionChain}
		if tc.Diagnostic && !bbsSearchFalseAdjacentANDCase(tc) || tc.Input.Table != "#bbs_page" || tc.Input.Recount != 0 || tc.Input.Stat == nil || *tc.Input.Stat != "" {
			pending++
			reason := "explicit original projection/procedure diagnostic outside implemented Count/GetListVo domain"
			if strings.Contains(tc.Name, "missing-right-operand") {
				reason = "original missing-right-operand SQL 102/156 diagnostic remains pending; no synthetic SQL-number equivalence"
			}
			receipt["pending"], receipt["reason"], receipt["actual_commands"] = true, reason, []string{}
			receipts = append(receipts, receipt)
			continue
		}
		input := bbsOriginalQuery(t, tc.Input)
		var plan wapBBSListPlan
		var planErr error
		if tc.Kind == "count" {
			source := legacy.TextFromString("select count(id) FROM wap_bbs  where ")
			source = append(source, input.Where...)
			plan, planErr = planWAPBBSListCount(source)
		} else {
			plan, planErr = planWAPBBSListPage(input)
		}
		receipt["sql"], receipt["arguments"] = plan.query, plan.args
		if errors.Is(planErr, ErrWAPBBSListStoragePending) {
			pending++
			receipt["pending"], receipt["reason"] = true, planErr.Error()
			receipts = append(receipts, receipt)
			continue
		}
		if tc.Expected.SQLNumber == nil && tc.Expected.Exception == nil {
			expectedCommands++
		}
		traceBefore := len(trace.Snapshot())
		var data *auth.WAPCounterDataset
		var count int32
		var actualErr error
		if tc.Kind == "count" {
			count, actualErr = b.GetListCount(input.Where)
		} else {
			data, actualErr = provider.QueryWAPBBSListPage(context.Background(), input)
		}
		commands := trace.Snapshot()[traceBefore:]
		receipt["actual_commands"] = commands
		if planErr == nil {
			if !slices.Equal(commands, []string{plan.query}) {
				t.Fatal("one actual planned Count/Page command required; no zero/null shortcut or extra SELECT", tc.Name, commands, plan.query)
			}
			executed++
		} else if len(commands) != 0 {
			t.Fatal("parameter/arithmetic/projection plan error must precede actual SELECT", tc.Name, commands, planErr)
		}
		if bbsSourceWitness(t, db) != fixtureBefore || bbsSourceWitness(t, witness) != before {
			t.Fatal("search false case changed full source or temporary rows/DDL", tc.Name)
		}
		if errors.Is(actualErr, ErrWAPBBSListStoragePending) {
			pending++
			receipt["pending"], receipt["reason"] = true, actualErr.Error()
			receipts = append(receipts, receipt)
			continue
		}
		if tc.Expected.SQLNumber != nil {
			var native *WAPBBSListSQLError
			if !errors.As(actualErr, &native) || native.Number != *tc.Expected.SQLNumber {
				t.Fatal("original primary SQL number differs; full CLR chain not compared", tc.Name, actualErr, tc.Expected.SQLNumber)
			}
			receipt["comparison_boundary"] = "primary SQL number only, not full CLR exception chain"
			kind := "sql_" + strconv.Itoa(*tc.Expected.SQLNumber)
			prequeryErrors[kind]++
			receipt["prequery_error_kind"] = kind
		} else if tc.Expected.Exception != nil {
			originalOverflow := *tc.Expected.Exception == "System.OverflowException" || slices.Contains(tc.Expected.ExceptionChain, "System.OverflowException") || tc.Expected.InnerException != nil && *tc.Expected.InnerException == "System.OverflowException"
			if !originalOverflow || !errors.Is(actualErr, legacy.ErrCLROverflow) {
				t.Fatal("original provider Overflow classification differs; full CLR chain not compared", tc.Name, actualErr)
			}
			receipt["comparison_boundary"] = "provider Overflow classification only, not full CLR exception chain"
			prequeryErrors["provider_overflow"]++
			receipt["prequery_error_kind"] = "provider_overflow"
		} else {
			if actualErr != nil {
				t.Fatal("original successful search false case failed", tc.Name, actualErr)
			}
			originalCells := bbsSearchFalseOriginalCells(t, tc)
			var actualCells [][]bbsSearchFalseTypedCell
			if tc.Kind == "count" {
				if tc.Expected.Count == nil || strconv.FormatInt(int64(count), 10) != *tc.Expected.Count || !slices.Equal(tc.Expected.Columns, []string{""}) || !slices.Equal(tc.Expected.ColumnTypes, []string{"System.Int32"}) {
					t.Fatal("original typed Count result/schema differs", tc.Name, count)
				}
				actualCells = [][]bbsSearchFalseTypedCell{{{Kind: "System.Int32", Number: strconv.FormatInt(int64(count), 10)}}}
				receipt["count"] = count
			} else {
				if !slices.Equal(bbsDatasetIDs(t, data), tc.Expected.IDs) {
					t.Fatal("original search false page IDs differ", tc.Name)
				}
				actualCells, actualErr = bbsSearchFalseDatasetCells(t, data, plan, tc)
				if errors.Is(actualErr, ErrWAPBBSListStoragePending) {
					pending++
					receipt["pending"], receipt["reason"] = true, actualErr.Error()
					receipts = append(receipts, receipt)
					continue
				}
				if actualErr != nil {
					t.Fatal(tc.Name, actualErr)
				}
				if len(tc.Expected.IDs) == 0 {
					list, err := auth.MapWAPBBSList(data)
					if err != nil || list != nil {
						t.Fatal("actual empty original page mapper must return NULL only after the SELECT", tc.Name, err)
					}
					receipt["mapper_null_after_select"] = true
				}
				receipt["ids"], receipt["actual_columns"] = bbsDatasetIDs(t, data), plan.columns
			}
			if !reflect.DeepEqual(actualCells, originalCells) {
				t.Fatal("complete comparable typed cells differ from original schema/rows", tc.Name, actualCells, originalCells)
			}
			receipt["typed_cells"] = actualCells
			receipt["comparison_boundary"] = "complete typed result cells and normalized DataRow column keys; not metadata spelling, CLR chain or HTTP equivalence"
		}
		matched++
		if tc.Kind == "count" {
			matchedCounts++
		} else {
			matchedPages++
		}
		receipt["matched"] = true
		receipts = append(receipts, receipt)
	}
	// Including the two original adjacent-AND cases yields 41 successful
	// commands and 62 failures before SELECT. Core controls stay outside it.
	wantPrequery := map[string]int{"sql_102": 22, "sql_8115": 10, "sql_207": 4, "provider_overflow": 26}
	if matched != 103 || pending != 8 || len(receipts) != 111 || matchedCounts != 11 || matchedPages != 92 || expectedCommands != 41 || executed != expectedCommands || !reflect.DeepEqual(prequeryErrors, wantPrequery) {
		t.Fatal("search false complete original ledger or native positive/false controls missing", matched, pending, matchedCounts, matchedPages, executed, expectedCommands, prequeryErrors)
	}
	fixtureAfter := bbsSourceWitness(t, db)
	if fixtureAfter != fixtureBefore || bbsSourceWitness(t, witness) != before {
		t.Fatal("search false final full source/temporary witness changed")
	}
	cleanupFixture()
	after := bbsSourceWitness(t, witness)
	if after != before || bbsSourceWitness(t, db) != before {
		t.Fatal("isolated database DROP did not restore independently witnessed original full rows/DDL")
	}
	t.Logf("search false native ledger: %d matched (%d Count/%d Page), %d actual planned commands, %d explicit pending; source 0/fixture 12, full source/fixture rows+DDL and isolated database DROP verified; no full CLR-chain/HTTP equivalence claimed", matched, matchedCounts, matchedPages, executed, pending)
	if path := os.Getenv("KELIN_TEST_BBS_SEARCH_FALSE_REPORT"); path != "" {
		raw, err := json.MarshalIndent(map[string]any{"purpose": "independent fixed 1=2 isolated Count/Page replay, not full CLR-chain/HTTP equivalence", "oracle_raw_sha256": bbsSearchFalseOracleRawSHA256, "procedure_definition_sha256_utf8": bbsSearchFalseProcedureSHA256, "original_case_count": 111, "source_row_count": sourceCount, "fixture_row_count": temporaryCount, "fixture_class_row_count": classCount, "source_before_sha256": before, "source_after_sha256": after, "fixture_before_sha256": fixtureBefore, "fixture_after_sha256": fixtureAfter, "matched_cases": matched, "matched_count_cases": matchedCounts, "matched_page_cases": matchedPages, "actual_planned_commands": executed, "original_success_commands": expectedCommands, "prequery_errors": prequeryErrors, "pending_cases": pending, "isolated_database_drop_verified": true, "receipts": receipts}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(fmt.Errorf("search false replay receipt write: %w", err))
		}
	}
}
