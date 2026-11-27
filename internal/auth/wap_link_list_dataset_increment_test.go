package auth

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func linkListDatasetRow(t *testing.T) *WAPCounterRow {
	t.Helper()
	date, err := legacy.CLRBusinessDateTime(time.Date(2000, 1, 2, 3, 4, 5, 765432100, time.UTC), 0)
	if err != nil {
		t.Fatal(err)
	}
	return &WAPCounterRow{Cells: map[string]any{
		"userid": &WAPCountInt64{Value: 1000}, "book_classid": &WAPCountInt64{Value: 891}, "classname": &WAPCountString{Value: legacy.TextFromString("\u53cb\u60c5\u94fe\u63a5")},
		"id": &WAPCountInt64{Value: 42}, "book_title": &WAPCountString{Value: legacy.TextFromString("\u4e2d\u6587\U0001f642")}, "book_re": &WAPCountInt64{Value: 3}, "book_click": &WAPCountInt64{Value: 7},
		"book_date": &WAPCounterDateTime{Value: date}, "book_good": &WAPCounterInt32{Value: 1}, "book_top": &WAPCounterInt32{Value: 2}, "ishidden": &WAPLinkListInt16{Value: 1}, "smalltype": &WAPCountInt64{Value: 9},
		// Invalid extra view values are intentionally never consumed by GetListVo.
		"book_author": nil, "book_pub": nil, "book_content": nil, "last_time": nil, "MakerID": nil, "HangBiaoShi": nil, "PV": nil,
	}}
}

func TestWAPLinkListDatasetIncrement(t *testing.T) {
	steps := func() WAPLinkListMapperSteps { return WAPLinkListDatasetSteps(WAPCounterFormattingZhCN()) }
	t.Run("typed-order-date-and-defaults", func(t *testing.T) {
		row := linkListDatasetRow(t)
		p := steps()
		cell := p.Cell
		var reads []string
		p.Cell = func(row *WAPCounterRow, name string) (any, error) {
			reads = append(reads, name)
			return cell(row, name)
		}
		list, err := MapWAPLinkListDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), p)
		if err != nil || len(list) != 1 {
			t.Fatal(list, err)
		}
		m := list[0]
		date := row.Cells["book_date"].(*WAPCounterDateTime).Value
		if m.UserID != 1000 || m.ClassID != 891 || m.ID != 42 || m.Re != 3 || m.Click != 7 || m.Good != 1 || m.Top != 2 || m.Hidden != 1 || m.SmallType != 9 || m.BookDate.Ticks != date.Ticks-date.Ticks%10000000 || m.BookDate.Kind != 0 || m.ClassName.String() != "\u53cb\u60c5\u94fe\u63a5" || m.Title.String() != "\u4e2d\u6587\U0001f642" {
			t.Fatal("original typed projections differ", m)
		}
		if m.Author != nil || m.Pub != nil || m.Content != nil || m.LastTime.Ticks != 0 || m.MakerID != 0 || m.HangBiaoShi != 0 {
			t.Fatal("mapper read unassigned view fields", m)
		}
		if !reflect.DeepEqual(reads, []string{"userid", "book_classid", "classname", "id", "book_title", "book_re", "book_click", "book_date", "book_good", "book_top", "ishidden", "smalltype", "smalltype"}) {
			t.Fatal("setter/Cell order changed", reads)
		}
	})
	t.Run("dataset-null-and-zero-gates", func(t *testing.T) {
		p := steps()
		p.Enumerator = func(*WAPCounterRows) (*WAPLinkListEnumerator, error) {
			t.Fatal("no-row gate enumerated")
			return nil, nil
		}
		for _, d := range []*WAPLinkListDataset{nil, {Tables: &WAPCounterTables{}}, NewWAPCounterDataset(nil), NewWAPCounterDataset([]*WAPCounterRow{})} {
			if list, err := MapWAPLinkListDataset(d, p); err != nil || list != nil {
				t.Fatal("no dataset/table/rows must return null", list, err)
			}
		}
		for _, d := range []*WAPLinkListDataset{{}, {Tables: &WAPCounterTables{Values: []*WAPCounterTable{nil}}}, {Tables: &WAPCounterTables{Values: []*WAPCounterTable{{}}}}} {
			if _, err := MapWAPLinkListDataset(d, p); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal("malformed null collection became no-row success", err)
			}
		}
	})
	t.Run("smalltype-null-empty-repeat-lookup", func(t *testing.T) {
		for _, empty := range []any{&WAPCountDBNull{}, &WAPCountString{Value: legacy.Text{}}} {
			row := linkListDatasetRow(t)
			row.Cells["smalltype"] = empty
			row.Cells["classname"] = &WAPCountDBNull{}
			row.Cells["book_title"] = &WAPCountDBNull{}
			p := steps()
			cell := p.Cell
			count := 0
			p.Cell = func(row *WAPCounterRow, name string) (any, error) {
				if name == "smalltype" {
					count++
				}
				return cell(row, name)
			}
			list, err := MapWAPLinkListDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), p)
			if err != nil || len(list) != 1 || list[0].SmallType != 0 || list[0].ClassName == nil || list[0].Title == nil || len(list[0].ClassName) != 0 || len(list[0].Title) != 0 || count != 1 {
				t.Fatal("DBNull string or empty smalltype changed", list, count, err)
			}
		}
		row := linkListDatasetRow(t)
		p := steps()
		cell := p.Cell
		count := 0
		p.Cell = func(row *WAPCounterRow, name string) (any, error) {
			if name == "smalltype" {
				count++
				if count == 2 {
					return &WAPCountInt64{Value: 77}, nil
				}
			}
			return cell(row, name)
		}
		list, err := MapWAPLinkListDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), p)
		if err != nil || list[0].SmallType != 77 || count != 2 {
			t.Fatal("smalltype used first cell twice", list, count, err)
		}
	})
	t.Run("failure-prefix-partial-model", func(t *testing.T) {
		row := linkListDatasetRow(t)
		delete(row.Cells, "book_date")
		p := steps()
		var m *WAPLinkModel
		p.NewModel = func() (*WAPLinkModel, error) { m = &WAPLinkModel{}; return m, nil }
		if list, err := MapWAPLinkListDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), p); err == nil || list != nil || m == nil || m.Click != 7 || m.ClassName == nil || m.BookDate.Ticks != 0 || m.Good != 0 {
			t.Fatal("row getter failure crossed assignments", list, m, err)
		}
		row = linkListDatasetRow(t)
		row.Cells["smalltype"] = &WAPCountString{Value: legacy.TextFromString("not-an-int")}
		p.NewModel = func() (*WAPLinkModel, error) { m = &WAPLinkModel{SmallType: 555}; return m, nil }
		if _, err := MapWAPLinkListDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), p); err == nil || m.Hidden != 1 || m.SmallType != 555 {
			t.Fatal("failed smalltype Parse assigned a property", m, err)
		}
	})
	t.Run("later-row-failure-no-partial-result", func(t *testing.T) {
		second := linkListDatasetRow(t)
		second.Cells["userid"] = &WAPCountDBNull{}
		list, err := MapWAPLinkListDataset(NewWAPCounterDataset([]*WAPCounterRow{linkListDatasetRow(t), second}), steps())
		if err == nil || list != nil || errors.Is(err, ErrWAPLinkPending) {
			t.Fatal("later parse failure returned first row/pending", list, err)
		}
	})
	t.Run("positive-count-empty-enumerator", func(t *testing.T) {
		p := steps()
		disposed := 0
		p.Enumerator = func(*WAPCounterRows) (*WAPLinkListEnumerator, error) {
			return &WAPLinkListEnumerator{MoveNext: func() (bool, error) { return false, nil }, Current: func() (*WAPCounterRow, error) { t.Fatal("false MoveNext read Current"); return nil, nil }, Dispose: func() error { disposed++; return nil }}, nil
		}
		list, err := MapWAPLinkListDataset(NewWAPCounterDataset([]*WAPCounterRow{linkListDatasetRow(t)}), p)
		if err != nil || list == nil || len(list) != 0 || disposed != 1 {
			t.Fatal("enumerator empty list became no-row null", list, disposed, err)
		}
	})
	t.Run("enumerator-error-dispose-priority", func(t *testing.T) {
		stop, cleanup := errors.New("MoveNext failed"), errors.New("IDisposable failed")
		for _, disposeError := range []error{nil, cleanup} {
			p := steps()
			disposed := 0
			p.Enumerator = func(*WAPCounterRows) (*WAPLinkListEnumerator, error) {
				return &WAPLinkListEnumerator{MoveNext: func() (bool, error) { return false, stop }, Dispose: func() error { disposed++; return disposeError }}, nil
			}
			wanted := stop
			if disposeError != nil {
				wanted = disposeError
			}
			if list, err := MapWAPLinkListDataset(NewWAPCounterDataset([]*WAPCounterRow{linkListDatasetRow(t)}), p); list != nil || err != wanted || disposed != 1 {
				t.Fatal("finally disposal exception priority changed", list, disposed, err)
			}
		}
	})
	t.Run("formatting-dependencies-deferred", func(t *testing.T) {
		row := linkListDatasetRow(t)
		p := WAPLinkListDatasetSteps(WAPCounterFormatting{})
		if _, err := MapWAPLinkListDataset(nil, p); err != nil {
			t.Fatal("no data prechecked formatting", err)
		}
		if _, err := MapWAPLinkListDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), p); !errors.Is(err, ErrWAPLinkPending) {
			t.Fatal("missing formatter became Parse/success", err)
		}
	})
}
