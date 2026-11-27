package repository

import (
	"context"
	"crypto/sha256"
	"encoding/json"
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

const bbsViewNativeOracleSHA = "F9480F6EB4D024E5E03D8610DC642B8DF5C70817B9B294DE8D07436735F99818"

type bbsViewNativeCell struct {
	Kind, Number, Type string
	Text               legacy.Text
}

type bbsViewNativeTable struct {
	Columns     []string
	ColumnTypes []string `json:"column_types"`
	Rows        [][]bbsViewNativeCell
}

type bbsViewNativeCase struct {
	Name, ID string
	Dataset  bbsViewNativeTable
	Original struct {
		ID, Exception string
		Result        map[string]bbsViewModelOracleValue
	}
}

func bbsViewNativeFixture(t *testing.T) (bbsViewNativeTable, []bbsViewNativeCase) {
	t.Helper()
	raw, err := os.ReadFile("testdata/sql_wap_bbs_view_model_v1.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != bbsViewNativeOracleSHA {
		t.Fatal("independent original native ViewModel receipt changed", err)
	}
	var fixture struct {
		Version  int
		Identity string
		ClassSHA string `json:"class_sha256"`
		Before   string `json:"source_before_witness_sha256"`
		After    string `json:"source_after_witness_sha256"`
		Same     bool   `json:"same_session_verified"`
		Removed  bool   `json:"temporary_fixture_removed"`
		Absent   bool   `json:"independent_physical_fixture_absent"`
		Count    int    `json:"case_count"`
		Fixture  bbsViewNativeTable
		Cases    []bbsViewNativeCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" || fixture.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Before != "5FE29B711D871778E77B5CA4D74933918B30FA88F417437260421F65625A15C1" || fixture.After != fixture.Before || !fixture.Same || !fixture.Removed || !fixture.Absent || fixture.Count != 6 || len(fixture.Cases) != 6 || len(fixture.Fixture.Rows) != 2 || len(fixture.Fixture.ColumnTypes) != 33 || !slices.Equal(fixture.Fixture.Columns, strings.Split(wapBBSViewModelColumns, ",")) {
		t.Fatal("original native ViewModel engine/owned fixture/source ledger changed")
	}
	for _, item := range fixture.Cases {
		if item.ID != item.Original.ID || item.Original.Exception != "" || !slices.Equal(item.Dataset.Columns, fixture.Fixture.Columns) || !slices.Equal(item.Dataset.ColumnTypes, fixture.Fixture.ColumnTypes) {
			t.Fatal("original native ViewModel query/mapper provenance changed", item.Name)
		}
	}
	return fixture.Fixture, fixture.Cases
}

func TestWAPBBSViewModelNativeOriginalFrozenLedger(t *testing.T) {
	fixture, cases := bbsViewNativeFixture(t)
	for i, name := range fixture.Columns {
		if name == "reShow" || name == "hasMoney" {
			if fixture.ColumnTypes[i] != "System.Int32" {
				t.Fatal("original native int32 type changed", name)
			}
		} else if name == "viewtype" && fixture.ColumnTypes[i] != "System.Int16" {
			t.Fatal("original native viewtype int16 changed")
		}
	}
	if len(cases[0].Original.Result) != 33 || len(cases[1].Original.Result) != 33 || cases[1].Original.Result["userid"].Number != "2000" || cases[1].Original.Result["ischeck"].Number != "1" || cases[0].Original.Result["classname"].Text != nil || cases[1].Original.Result["classname"].Text != nil {
		t.Fatal("original GetModel must not filter site/check state or read classname")
	}
}

func bbsViewNativeActualCells(t *testing.T, data *auth.WAPCounterDataset, columns []string) [][]bbsViewNativeCell {
	t.Helper()
	result := make([][]bbsViewNativeCell, 0)
	for _, row := range data.Tables.Values[0].Rows.Values {
		var cells []bbsViewNativeCell
		for _, column := range columns {
			var cell bbsViewNativeCell
			switch value := row.Cells[column].(type) {
			case *auth.WAPCountDBNull:
				cell.Kind = "dbnull"
			case *auth.WAPCountString:
				cell.Kind, cell.Text = "text", value.Value
			case *auth.WAPCounterDateTime:
				cell.Kind, cell.Number = "date", strconv.FormatInt(value.Value.Ticks, 10)
			case *auth.WAPBBSListInt16:
				cell.Kind, cell.Number, cell.Type = "number", strconv.FormatInt(int64(value.Value), 10), "System.Int16"
			case *auth.WAPCounterInt32:
				cell.Kind, cell.Number, cell.Type = "number", strconv.FormatInt(int64(value.Value), 10), "System.Int32"
			case *auth.WAPCountInt64:
				cell.Kind, cell.Number, cell.Type = "number", strconv.FormatInt(value.Value, 10), "System.Int64"
			default:
				t.Fatal("unrecognized actual native ViewModel cell", column, value)
			}
			cells = append(cells, cell)
		}
		result = append(result, cells)
	}
	return result
}

func TestMySQLWAPBBSViewModelOriginalIsolatedReplay(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_VIEW_MODEL_FIXTURES") != "1" {
		t.Skip("requires separately authorized local isolated forum ViewModel fixtures")
	}
	db, trace, witness := openBBSSearchFalseReplay(t)
	before := bbsSourceWitness(t, witness)
	cleanup := beginBBSSearchFalseFixture(t, db, witness)
	fixture, cases := bbsViewNativeFixture(t)
	var placeholders, quoted []string
	for _, column := range fixture.Columns {
		placeholders = append(placeholders, "?")
		quoted = append(quoted, "`"+column+"`")
	}
	insert := "INSERT INTO `wap_bbs`(" + strings.Join(quoted, ",") + ") VALUES(" + strings.Join(placeholders, ",") + ")"
	for _, row := range fixture.Rows {
		var values []any
		for _, cell := range row {
			switch cell.Kind {
			case "dbnull":
				values = append(values, nil)
			case "text":
				values = append(values, cell.Text.String())
			case "number":
				n, err := strconv.ParseInt(cell.Number, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				values = append(values, n)
			case "date":
				ticks, err := strconv.ParseInt(cell.Number, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				d := time.Unix(ticks/10000000-62135596800, ticks%10000000*100).UTC()
				values = append(values, d.Format("2006-01-02 15:04:05.999"))
			default:
				t.Fatal("unrecognized original fixture cell", cell.Kind)
			}
		}
		if _, err := db.Exec(insert, values...); err != nil {
			t.Fatal("owned cloned fixture INSERT failed", err)
		}
	}
	fixtureBefore := bbsSourceWitness(t, db)
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		return &WAPBLLConnection{CommandDB: db}, nil
	}}
	bll, err := runtime.NewBBSListBLL(context.Background(), legacy.TextFromString("saved-native-view"))
	if err != nil {
		t.Fatal(err)
	}
	var receipts []map[string]any
	for _, item := range cases {
		id, err := strconv.ParseInt(item.ID, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		start := len(trace.Snapshot())
		data, err := bll.dal.connection.QueryWAPBBSViewModel(context.Background(), id)
		if err != nil {
			t.Fatal("actual native ViewModel query failed", item.Name, err)
		}
		cells := bbsViewNativeActualCells(t, data, fixture.Columns)
		if !reflect.DeepEqual(cells, item.Dataset.Rows) {
			t.Fatal("all 33 actual native boxed cells differ from original", item.Name, cells, item.Dataset.Rows)
		}
		model, err := bll.GetModel(id)
		if err != nil || !reflect.DeepEqual(bbsViewModelSnapshot(model), item.Original.Result) {
			t.Fatal("all 33 original GetModel fields/CLR null differ", item.Name, model, err)
		}
		commands := trace.Snapshot()[start:]
		if !slices.Equal(commands, []string{wapBBSViewModelNativeSQL(), wapBBSViewModelNativeSQL()}) {
			t.Fatal("actual GetModel query/API executed unexpected commands", item.Name, commands)
		}
		receipts = append(receipts, map[string]any{"name": item.Name, "id": item.ID, "typed_cells": cells, "model": bbsViewModelSnapshot(model), "actual_commands": commands, "matched": true})
	}
	fixtureAfter := bbsSourceWitness(t, db)
	if fixtureAfter != fixtureBefore || bbsSourceWitness(t, witness) != before {
		t.Fatal("native ViewModel queries changed complete source/fixture rows or DDL")
	}
	cleanup()
	after := bbsSourceWitness(t, witness)
	if after != before || bbsSourceWitness(t, db) != before {
		t.Fatal("owned fixture DROP did not restore independently witnessed source")
	}
	if path := os.Getenv("KELIN_TEST_BBS_VIEW_MODEL_REPORT"); path != "" {
		raw, err := json.MarshalIndent(map[string]any{"purpose": "original native id-only GetModel/BLL 33-column boxing and model replay, not full Book_View HTTP equivalence", "oracle_raw_sha256": bbsViewNativeOracleSHA, "source_before_sha256": before, "source_after_sha256": after, "fixture_before_sha256": fixtureBefore, "fixture_after_sha256": fixtureAfter, "fixture_row_count": 2, "original_case_count": 6, "matched_cases": len(receipts), "actual_query_count": len(receipts) * 2, "isolated_database_drop_verified": true, "receipts": receipts}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Log("native ViewModel: 6 original cases / 12 actual queries; complete 33 boxed cells and 33 model fields including cross-site unchecked row; cloned source DDL and full row witnesses unchanged; owned database DROP independently verified")
}
