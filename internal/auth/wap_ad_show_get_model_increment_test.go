package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func advertiseGetModelIncrementRow() *WAPCounterRow {
	x := legacy.TextFromString
	return &WAPCounterRow{Cells: map[string]any{
		"id": x("17"), "siteid": x("1000"), "systype": x("link"),
		"secondShowTop": x("top2"), "secondShowDown": x("down2"),
		"threeShowTop": x("top3"), "threeShowDown": x("down3"),
	}}
}

// New finite mapper coverage only; not original CLR or SQL execution evidence.
func TestWAPAdShowGetModelIncrement(t *testing.T) {
	t.Run("empty-rows-return-null-without-empty-setters", func(t *testing.T) {
		var stages []string
		m, err := MapWAPAdShowGetModelDatasetWithOptions(NewWAPCounterDataset(nil), WAPAdShowDatasetOptions{
			Formatting: WAPCounterFormattingZhCN(),
			Observe:    func(e *WAPAdShowDatasetEvent) error { stages = append(stages, e.Stage); return nil },
		})
		if err != nil || m != nil || !slices.Equal(stages, []string{"new-model", "tables", "table", "rows", "count"}) {
			t.Fatal(m, err, stages)
		}
	})
	t.Run("missing-dataset-is-not-empty", func(t *testing.T) {
		if _, err := MapWAPAdShowGetModelDataset(nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	})
	t.Run("missing-tables-is-not-empty", func(t *testing.T) {
		if _, err := MapWAPAdShowGetModelDataset(&WAPCounterDataset{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	})
	t.Run("missing-rows-is-not-empty", func(t *testing.T) {
		d := NewWAPCounterDataset(nil)
		d.Tables.Values[0].Rows = nil
		if _, err := MapWAPAdShowGetModelDataset(d); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	})
	t.Run("complete-first-row-skips-hang-and-maker", func(t *testing.T) {
		first, second := advertiseGetModelIncrementRow(), advertiseGetModelIncrementRow()
		second.Cells["id"] = legacy.TextFromString("99")
		m, err := MapWAPAdShowGetModelDataset(NewWAPCounterDataset([]*WAPCounterRow{first, second}))
		if err != nil || m == nil || m.ID != 17 || m.SiteID != 1000 || m.HangBiaoShi != 0 || m.MakerID != 0 || m.SysType.String() != "link" || m.ThreeShowDown.String() != "down3" {
			t.Fatal(m, err)
		}
	})
	for _, name := range []string{"id", "siteid"} {
		t.Run("mandatory-"+name+"-dbnull-parse-fault", func(t *testing.T) {
			row := advertiseGetModelIncrementRow()
			row.Cells[name] = &WAPCountDBNull{}
			if _, err := MapWAPAdShowGetModelDataset(NewWAPCounterDataset([]*WAPCounterRow{row})); !errors.Is(err, legacy.ErrCLRFormat) {
				t.Fatal(err)
			}
		})
		t.Run("mandatory-"+name+"-empty-parse-fault", func(t *testing.T) {
			row := advertiseGetModelIncrementRow()
			row.Cells[name] = legacy.TextFromString("")
			if _, err := MapWAPAdShowGetModelDataset(NewWAPCounterDataset([]*WAPCounterRow{row})); !errors.Is(err, legacy.ErrCLRFormat) {
				t.Fatal(err)
			}
		})
	}
	t.Run("five-dbnull-texts-become-empty", func(t *testing.T) {
		row := advertiseGetModelIncrementRow()
		for _, name := range []string{"systype", "secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown"} {
			row.Cells[name] = &WAPCountDBNull{}
		}
		m, err := MapWAPAdShowGetModelDataset(NewWAPCounterDataset([]*WAPCounterRow{row}))
		if err != nil || m == nil {
			t.Fatal(m, err)
		}
		for _, value := range []legacy.Text{m.SysType, m.SecondShowTop, m.SecondShowDown, m.ThreeShowTop, m.ThreeShowDown} {
			if value == nil || len(value) != 0 {
				t.Fatal("DBNull ToString must be nonnull empty", value)
			}
		}
	})
	t.Run("mandatory-ids-read-once-then-text-set-order", func(t *testing.T) {
		var cells, setters []string
		_, err := MapWAPAdShowGetModelDatasetWithOptions(NewWAPCounterDataset([]*WAPCounterRow{advertiseGetModelIncrementRow()}), WAPAdShowDatasetOptions{
			Formatting: WAPCounterFormattingZhCN(),
			Observe: func(e *WAPAdShowDatasetEvent) error {
				if e.Stage == "cell" {
					cells = append(cells, e.Name)
				}
				if e.Stage == "set-number" || e.Stage == "set-text" {
					setters = append(setters, e.Name)
				}
				return nil
			},
		})
		want := []string{"id", "siteid", "systype", "secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown"}
		if err != nil || !slices.Equal(cells, want) || !slices.Equal(setters, want) {
			t.Fatal(err, cells, setters)
		}
	})
	t.Run("parse-failure-keeps-earlier-model-mutation", func(t *testing.T) {
		row := advertiseGetModelIncrementRow()
		row.Cells["siteid"] = legacy.TextFromString("bad")
		model := NewWAPAdShowModel()
		_, err := MapWAPAdShowGetModelDatasetWithOptions(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPAdShowDatasetOptions{
			Formatting: WAPCounterFormattingZhCN(), NewModel: func() (*WAPAdShowModel, error) { return model, nil },
		})
		if !errors.Is(err, legacy.ErrCLRFormat) || model.ID != 17 || model.SiteID != 0 || model.SysType != nil {
			t.Fatal(model, err)
		}
	})
	t.Run("constructor-failure-precedes-dataset", func(t *testing.T) {
		probe := errors.New("constructor failed")
		_, err := MapWAPAdShowGetModelDatasetWithOptions(nil, WAPAdShowDatasetOptions{NewModel: func() (*WAPAdShowModel, error) { return nil, probe }})
		if !errors.Is(err, probe) {
			t.Fatal(err)
		}
	})
	t.Run("constructor-defaults-stay-zero-with-empty-result", func(t *testing.T) {
		model := NewWAPAdShowModel()
		_, err := MapWAPAdShowGetModelDatasetWithOptions(NewWAPCounterDataset(nil), WAPAdShowDatasetOptions{NewModel: func() (*WAPAdShowModel, error) { return model, nil }})
		if err != nil || !reflect.DeepEqual(model, &WAPAdShowModel{}) {
			t.Fatal(model, err)
		}
	})
}
