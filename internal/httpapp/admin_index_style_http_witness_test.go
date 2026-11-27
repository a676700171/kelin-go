package httpapp

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Stage 0 checks the whole original setter; stages 1/2 check each committed
// prefix. Every unrelated row/column and the complete DDL must stay identical.
func adminIndexStyleTargetWitness(t *testing.T, name string, before, after map[string]homepageChargeTableWitness, id, site int64, stage int) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatal("style witness table set differs", name)
	}
	for table, original := range before {
		current, exists := after[table]
		if !exists || original.DDL != current.DDL {
			t.Fatal("style changed DDL/table set", name, table)
		}
		if table != "wap2_style" {
			if !reflect.DeepEqual(original, current) {
				t.Fatal("style changed unrelated table", name, table)
			}
			continue
		}
		columns := original.Rows.Columns
		if !slices.Equal(columns, current.Rows.Columns) || len(original.Rows.Rows) != len(current.Rows.Rows) {
			t.Fatal("style changed row/column shape", name)
		}
		field := func(key string) int {
			for i, column := range columns {
				if strings.EqualFold(column, key) {
					return i
				}
			}
			t.Fatal("style witness key missing", key)
			return -1
		}
		idColumn, siteColumn, systemColumn, typeColumn := field("ID"), field("siteid"), field("isSystem"), field("style_type")
		positions := map[string]int{}
		for i, row := range current.Rows.Rows {
			if !row[idColumn].Valid {
				t.Fatal("style witness ID null")
			}
			if _, exists := positions[row[idColumn].String]; exists {
				t.Fatal("style witness duplicate ID")
			}
			positions[row[idColumn].String] = i
		}
		for _, row := range original.Rows.Rows {
			index, exists := positions[row[idColumn].String]
			if !exists {
				t.Fatal("style removed preexisting row", name)
			}
			actual := current.Rows.Rows[index]
			rowID, err1 := strconv.ParseInt(row[idColumn].String, 10, 64)
			rowSite, err2 := strconv.ParseInt(row[siteColumn].String, 10, 64)
			system, err3 := strconv.ParseInt(row[systemColumn].String, 10, 64)
			if err1 != nil || err2 != nil || err3 != nil {
				t.Fatal("style numeric witness differs", name)
			}
			eligible := site != 0 && rowSite == site && system != 1 || site == 0 && system == 1
			for column, cell := range row {
				want := cell
				if eligible && column == typeColumn {
					if rowID == id && stage != 2 {
						want.Valid, want.String = true, "1"
					}
					if rowID != id && stage != 1 {
						want.Valid, want.String = true, "0"
					}
				}
				if !reflect.DeepEqual(want, actual[column]) {
					t.Fatal("style changed wrong row/field/value", name, row[idColumn].String, columns[column])
				}
			}
		}
	}
}
