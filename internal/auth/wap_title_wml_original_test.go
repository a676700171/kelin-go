package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

type titleWMLOracleCell struct {
	DBNull bool        `json:"dbnull"`
	UTF16  legacy.Text `json:"utf16"`
}

type titleWMLOracleTable struct {
	Columns []string                        `json:"columns"`
	Rows    []map[string]titleWMLOracleCell `json:"rows"`
}

func titleWMLOracleDataset(t *testing.T, tables []titleWMLOracleTable) *WAPTitleDataset {
	t.Helper()
	if tables == nil {
		return nil
	}
	data := &WAPTitleDataset{Tables: make([][]map[string]legacy.Text, len(tables))}
	for i, table := range tables {
		data.Tables[i] = make([]map[string]legacy.Text, len(table.Rows))
		for j, row := range table.Rows {
			if len(row) != len(table.Columns) {
				t.Fatal("original a3 DataRow projection incomplete")
			}
			values := make(map[string]legacy.Text, len(row))
			for _, name := range table.Columns {
				cell, ok := row[name]
				if !ok || cell.DBNull != (cell.UTF16 == nil) {
					t.Fatal("original a3 DBNull/String shape changed")
				}
				value := slices.Clone(cell.UTF16)
				if cell.DBNull {
					value = legacy.Text{}
				}
				values[name] = value
			}
			data.Tables[i][j] = values
		}
	}
	return data
}

func TestWAPTitleWMLOriginalA3(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_title_wml.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "E2F03FA7F646FE2C992CA418205BF934DA38926D10DD67CD7A49D0F95A5B80D8" {
		t.Fatal("original a3 evidence changed")
	}
	var fixture struct {
		Version   int    `json:"schema_version"`
		Assembly  string `json:"original_assembly_sha256"`
		Culture   string `json:"culture"`
		UICulture string `json:"ui_culture"`
		Count     int    `json:"case_count"`
		DB        bool   `json:"db_access"`
		HTTP      bool   `json:"http_access"`
		SIDRead   bool   `json:"sid_parameter_read"`
		Cases     []struct {
			Label                string `json:"label"`
			Ver, ID, SID, Result legacy.Text
			Before               []titleWMLOracleTable `json:"dataset_before"`
			After                []titleWMLOracleTable `json:"dataset_after"`
			Unchanged            bool                  `json:"dataset_unchanged"`
			QueryCount           int                   `json:"query_count"`
			Calls                []struct {
				Connection legacy.Text `json:"connection"`
				Command    int         `json:"command_type"`
				SQL        legacy.Text `json:"sql"`
				Ordinal    int         `json:"ordinal"`
			} `json:"calls"`
			Exception *string `json:"exception"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Culture != "zh-CN" || fixture.UICulture != "zh-CN" || fixture.Count != 1220 || len(fixture.Cases) != fixture.Count || fixture.DB || fixture.HTTP || fixture.SIDRead {
		t.Fatal("original a3 corpus scope changed")
	}
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires original NLS table; no ordinal body-marker fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	index := NewWAPCultureSteps(engine).IndexOf
	queryFailure := errors.New("original a3 injected query failure")
	saved := map[string]int{}
	for n, c := range fixture.Cases {
		if !c.Unchanged || !reflect.DeepEqual(c.Before, c.After) || c.QueryCount != len(c.Calls) || c.QueryCount > 1 {
			t.Fatalf("case %d: original DataSet/query evidence inconsistent", n)
		}
		data := titleWMLOracleDataset(t, c.Before)
		before := titleWMLOracleDataset(t, c.Before)
		calls := 0
		got, err := GetWAPTitleWML(c.Ver, c.ID, c.SID, WAPTitleWMLSteps{
			IndexOf: index,
			Query: func(source legacy.Text) (*WAPTitleDataset, error) {
				if calls >= len(c.Calls) {
					t.Fatalf("case %d: unexpected query", n)
				}
				want := c.Calls[calls]
				calls++
				if want.Connection.String() != "probe-connection" || want.Command != 1 || want.Ordinal != calls || !reflect.DeepEqual(source, want.SQL) {
					t.Fatalf("case %d: original SQL/command boundary differs", n)
				}
				if c.Exception != nil && *c.Exception == "oracle.query_injected_failure" {
					return nil, queryFailure
				}
				return data, nil
			},
		})
		var exception *string
		if errors.Is(err, queryFailure) {
			value := "oracle.query_injected_failure"
			exception = &value
		} else {
			exception = wapTitleException(err)
		}
		if calls != c.QueryCount || !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(data, before) {
			t.Fatalf("case %d/%s: original a3 result, exception, query count or DataSet mutation differs: %v", n, c.Label, err)
		}
		if c.Label == "saved:299" || c.Label == "saved:301" || c.Label == "saved:305" {
			saved[c.Label]++
		}
	}
	if !reflect.DeepEqual(saved, map[string]int{"saved:299": 4, "saved:301": 4, "saved:305": 4}) {
		t.Fatal("original saved online fragment cases missing", saved)
	}
}
