package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceBookListDataRow() *WAPCounterRow {
	x := legacy.TextFromString
	cells := map[string]any{
		"book_classid": x("7"), "classname": x("board"), "id": x("499"), "book_title": x("title"),
		"book_click": x("99"), "book_date": x("2006/1/2 15:04:00"), "book_re": x("5"),
		"book_author": x("author"), "book_pub": x("42"), "book_top": x("1"), "book_good": x("0"),
		"freeLeftMoney": x("6"), "freeRule": x("rule"), "book_img": legacy.Text{0xd800, 'x'},
		"MarkSixBetID": x("12"), "MarkSixWin": x("1"),
	}
	for _, name := range []string{"topic", "islock", "ischeck", "isVote", "sendMoney", "isdown", "freeMoney"} {
		cells[name] = &WAPCountDBNull{}
	}
	return &WAPCounterRow{Cells: cells}
}

func TestWAPReferenceBookListDataSourceOrderAndBeforeAdd(t *testing.T) {
	for _, top := range []bool{false, true} {
		t.Run(strconv.FormatBool(top), func(t *testing.T) {
			row := referenceBookListDataRow()
			row.Cells["freeMoney"] = legacy.TextFromString("8")
			var sequence []string
			var model *WAPBBSModel
			options := WAPBBSListDatasetOptions{
				Formatting: WAPBBSListFormattingZhCN(),
				NewModel:   func(m *WAPBBSModel) { model = m },
				Observe: func(e *WAPBBSListDatasetEvent) error {
					sequence = append(sequence, e.Stage+":"+e.Name)
					return nil
				},
				BeforeAdd: func(source *WAPCounterRow, m *WAPBBSModel) error {
					if source != row || m != model || m.BookTitle.String() != "title" || m.BookRe != 5 || m.FreeMoney != 8 ||
						(top && (m.FreeLeftMoney != 6 || m.FreeRule.String() != "rule")) || (!top && m.ClassName.String() != "board") {
						t.Fatal("prior hook ran before all retained assignments")
					}
					sequence = append(sequence, "prior")
					return nil
				},
			}
			list, err := MapWAPReferenceBBSListDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), top, options)
			if err != nil || list == nil || len(list.Rows) != 1 || list.Rows[0] != model {
				t.Fatal("reference map replaced the prepared model", list, err)
			}
			first := slices.Index(sequence, "cell:book_img")
			want := []string{"cell:book_img", "to-string:", "set-text:book_img",
				"cell:MarkSixBetID", "to-string:", "cell:MarkSixBetID", "to-string:", "parse-number:", "set-number:MarkSixBetID",
				"cell:MarkSixWin", "to-string:", "cell:MarkSixWin", "to-string:", "parse-number:", "set-number:MarkSixWin",
				"prior", "add:", "move-next:", "dispose:"}
			if first < 1 || !slices.Equal(sequence[first:], want) {
				t.Fatal("source extra assignments/prior/Add/Dispose order changed", sequence)
			}
			lastOld := "set-number:freeMoney"
			if top {
				lastOld = "set-text:freeRule"
			}
			if sequence[first-1] != lastOld {
				t.Fatal("reference extras interrupted retained fields", sequence[first-1])
			}
			data, err := ReadWAPReferenceBookListData(list, model)
			if err != nil || data.MarkSixBetID != 12 || data.MarkSixWin != 1 || !reflect.DeepEqual(data.BookImg, legacy.Text{0xd800, 'x'}) || data.MyGetMoney != 0 {
				t.Fatal("reference fields/defaults/raw UTF16 changed", data, err)
			}
		})
	}
}

func TestWAPReferenceBookListDataNumericAndDBNullDomain(t *testing.T) {
	for _, tc := range []struct {
		name string
		cell any
		want int64
	}{
		{"dbnull", &WAPCountDBNull{}, 0}, {"empty-string", legacy.Text{}, 0},
		{"negative", legacy.TextFromString("-9"), -9}, {"zero", legacy.TextFromString("0"), 0},
		{"one", legacy.TextFromString("1"), 1}, {"two", legacy.TextFromString("2"), 2},
		{"signed-padded", legacy.TextFromString(" +0001 "), 1},
		{"boxed-int64", &WAPCountInt64{Value: 1}, 1}, {"boxed-int16", &WAPBBSListInt16{Value: -3}, -3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := referenceBookListDataRow()
			row.Cells["MarkSixBetID"], row.Cells["MarkSixWin"], row.Cells["book_img"] = tc.cell, tc.cell, &WAPCountDBNull{}
			list, err := MapWAPReferenceBBSListDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), false,
				WAPBBSListDatasetOptions{Formatting: WAPBBSListFormattingZhCN()})
			if err != nil || list == nil {
				t.Fatal(err)
			}
			data, err := ReadWAPReferenceBookListData(list, list.Rows[0])
			if err != nil || data.MarkSixBetID != tc.want || data.MarkSixWin != tc.want || data.BookImg == nil || len(data.BookImg) != 0 {
				t.Fatal("DBNull/number domain became fake boolean or null", data, err)
			}
			value, err := ReadWAPReferenceBookListMarkSixWin(&WAPBookListState{List: list}, list.Rows[0])
			if err != nil || value != tc.want || (value == 1) != (tc.want == 1) {
				t.Fatal("renderer ==1 contract was normalized", value, err)
			}
		})
	}
}

func TestWAPReferenceBookListDataListCacheAndPointerIdentity(t *testing.T) {
	list, err := MapWAPReferenceBBSListDataset(NewWAPCounterDataset([]*WAPCounterRow{referenceBookListDataRow()}), false,
		WAPBBSListDatasetOptions{Formatting: WAPBBSListFormattingZhCN()})
	if err != nil || list == nil {
		t.Fatal(err)
	}
	model := list.Rows[0]
	data, err := ReadWAPReferenceBookListData(list, model)
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	runtime := wapCacheRuntimeFixture(&events)
	cache, err := runtime.BookListCache()
	if err != nil {
		t.Fatal(err)
	}
	key := legacy.TextFromString("reference-book-list-v1:identity")
	if err := cache.Add(key, list); err != nil {
		t.Fatal(err)
	}
	var cached *WAPBBSList
	if err := cache.Get(key, &cached); err != nil || cached != list || cached.Rows[0] != model {
		t.Fatal("cache copied reference list or model", cached, err)
	}
	got, err := ReadWAPReferenceBookListData(cached, model)
	if err != nil || got != data {
		t.Fatal("sidecar pointer detached from cached list", got, err)
	}
	data.MarkSixWin = -7
	state := &WAPBookListState{ListTop: cached}
	if value, err := ReadWAPReferenceBookListMarkSixWin(state, model); err != nil || value != -7 {
		t.Fatal("top reader did not consume actual cached map", value, err)
	}
	clone := *model
	if _, err := ReadWAPReferenceBookListData(list, &clone); !errors.Is(err, ErrWAPBookListPending) {
		t.Fatal("ID-equal replacement model reused old data", err)
	}
	state.ListTop = &WAPBBSList{Rows: []*WAPBBSModel{model}}
	if _, err := ReadWAPReferenceBookListMarkSixWin(state, model); !errors.Is(err, ErrWAPBookListPending) {
		t.Fatal("detached sidecar survived through a global registry", err)
	}
}

func TestWAPReferenceBookListDataMissingNullAndParseErrors(t *testing.T) {
	for _, name := range []string{"book_img", "MarkSixBetID", "MarkSixWin"} {
		for _, profile := range []string{"missing", "null-object", "typed-null", "null-text", "bad-number", "overflow"} {
			if name == "book_img" && (profile == "bad-number" || profile == "overflow" || profile == "null-text") {
				continue
			}
			t.Run(name+"/"+profile, func(t *testing.T) {
				row := referenceBookListDataRow()
				wantType := "System.NullReferenceException"
				switch profile {
				case "missing":
					delete(row.Cells, name)
					wantType = "System.ArgumentException"
				case "null-object":
					row.Cells[name] = nil
				case "typed-null":
					row.Cells[name] = (*WAPCountDBNull)(nil)
				case "null-text":
					row.Cells[name] = legacy.Text(nil)
					wantType = "System.ArgumentNullException"
				case "bad-number":
					row.Cells[name] = legacy.TextFromString("1.0")
					wantType = "System.FormatException"
				case "overflow":
					row.Cells[name] = legacy.TextFromString("9223372036854775808")
					wantType = "System.OverflowException"
				}
				var model *WAPBBSModel
				var stages []string
				list, err := MapWAPReferenceBBSListDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), false, WAPBBSListDatasetOptions{
					Formatting: WAPBBSListFormattingZhCN(), NewModel: func(m *WAPBBSModel) { model = m },
					Observe: func(e *WAPBBSListDatasetEvent) error { stages = append(stages, e.Stage); return nil },
				})
				if list != nil || wapBBSExceptionType(err) != wantType || model == nil || model.BookTitle.String() != "title" ||
					slices.Contains(stages, "add") || stages[len(stages)-1] != "dispose" {
					t.Fatal("reference failure escaped or changed prior model/Dispose", list, err, stages)
				}
			})
		}
	}
}

func TestWAPReferenceBookListDataPartialSidecarAtEveryBoundary(t *testing.T) {
	stop := errors.New("extra assignment boundary")
	for failAt := 1; failAt <= 15; failAt++ {
		t.Run(strconv.Itoa(failAt), func(t *testing.T) {
			data := &WAPReferenceBookData{}
			calls := 0
			err := assignWAPReferenceBookListData(referenceBookListDataRow(), data, WAPBBSListDatasetOptions{
				Formatting: WAPBBSListFormattingZhCN(), Observe: func(*WAPBBSListDatasetEvent) error {
					calls++
					if calls == failAt {
						return stop
					}
					return nil
				},
			})
			if !errors.Is(err, stop) || calls != failAt || (data.BookImg != nil) != (failAt > 3) ||
				(data.MarkSixBetID == 12) != (failAt > 9) || data.MarkSixWin != 0 {
				t.Fatal("partial extra assignments were reordered or reverted", failAt, data, err, calls)
			}
		})
	}
}

func TestWAPReferenceBookListDataRepeatedCellsAndEmptyGuard(t *testing.T) {
	row := referenceBookListDataRow()
	reads := map[string]int{}
	options := WAPBBSListDatasetOptions{Formatting: WAPBBSListFormattingZhCN(), Observe: func(e *WAPBBSListDatasetEvent) error {
		if e.Stage == "cell" {
			reads[e.Name]++
			if e.Name == "MarkSixBetID" && reads[e.Name] == 2 {
				row.Cells[e.Name] = legacy.TextFromString("-20")
			}
		}
		return nil
	}}
	row.Cells["MarkSixWin"] = &WAPCountDBNull{}
	data := &WAPReferenceBookData{}
	if err := assignWAPReferenceBookListData(row, data, options); err != nil || data.MarkSixBetID != -20 || data.MarkSixWin != 0 ||
		reads["book_img"] != 1 || reads["MarkSixBetID"] != 2 || reads["MarkSixWin"] != 1 {
		t.Fatal("guard/value reused a stale cell or parsed DBNull", reads, data, err)
	}
	options.Formatting.ParseInt64 = nil
	row.Cells["MarkSixBetID"] = &WAPCountDBNull{}
	if err := assignWAPReferenceBookListData(row, &WAPReferenceBookData{}, options); err != nil {
		t.Fatal("DBNull required an unreached parser", err)
	}
	row.Cells["MarkSixBetID"] = legacy.TextFromString("1")
	if err := assignWAPReferenceBookListData(row, &WAPReferenceBookData{}, options); !errors.Is(err, ErrWAPBookListPending) {
		t.Fatal("missing reached parser was not explicit Pending", err)
	}
}

func TestWAPReferenceBookListDataNullToStringImageIsRawAssignment(t *testing.T) {
	row := referenceBookListDataRow()
	row.Cells["book_img"] = legacy.Text(nil)
	data := &WAPReferenceBookData{BookImg: legacy.TextFromString("before")}
	if err := assignWAPReferenceBookListData(row, data, WAPBBSListDatasetOptions{Formatting: WAPBBSListFormattingZhCN()}); err != nil || data.BookImg != nil || data.MarkSixWin != 1 {
		t.Fatal("raw null ToString result was confused with null object", data, err)
	}
}

func TestWAPReferenceBookListDataHookFailureAndDisposeOverride(t *testing.T) {
	stop, dispose := errors.New("prior hook failed"), errors.New("dispose failed")
	for _, disposeFails := range []bool{false, true} {
		var stages []string
		list, err := MapWAPReferenceBBSListDataset(NewWAPCounterDataset([]*WAPCounterRow{referenceBookListDataRow()}), false,
			WAPBBSListDatasetOptions{Formatting: WAPBBSListFormattingZhCN(),
				BeforeAdd: func(*WAPCounterRow, *WAPBBSModel) error { stages = append(stages, "prior"); return stop },
				Observe: func(e *WAPBBSListDatasetEvent) error {
					stages = append(stages, e.Stage+":"+e.Name)
					if e.Stage == "dispose" && disposeFails {
						return dispose
					}
					return nil
				},
			})
		want := stop
		if disposeFails {
			want = dispose
		}
		if list != nil || !errors.Is(err, want) || !slices.Equal(stages[len(stages)-3:], []string{"set-number:MarkSixWin", "prior", "dispose:"}) ||
			slices.Contains(stages, "add:") {
			t.Fatal("prior hook order/failure or Dispose precedence changed", list, err, stages)
		}
	}
}

func TestWAPReferenceBookListDataNilEmptyAndReaderGuards(t *testing.T) {
	for _, dataset := range []*WAPBBSListDataset{nil, {Tables: &WAPCounterTables{}}, NewWAPCounterDataset(nil)} {
		if list, err := MapWAPReferenceBBSListDataset(dataset, false, WAPBBSListDatasetOptions{}); list != nil || err != nil {
			t.Fatal("nil/empty original list was fabricated or required formatting", list, err)
		}
	}
	model := NewWAPBBSModel()
	for _, state := range []*WAPBookListState{{}, {List: &WAPBBSList{Rows: []*WAPBBSModel{model}}}} {
		if _, err := ReadWAPReferenceBookListMarkSixWin(state, model); !errors.Is(err, ErrWAPBookListPending) {
			t.Fatal("missing load/row returned fake zero", err)
		}
	}
	if _, err := ReadWAPReferenceBookListMarkSixWin(nil, model); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null state", err)
	}
	if _, err := ReadWAPReferenceBookListMarkSixWin(&WAPBookListState{}, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null model", err)
	}
	if _, err := ReadWAPReferenceBookListData(nil, model); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null list", err)
	}
	if err := assignWAPReferenceBookListData(referenceBookListDataRow(), nil, WAPBBSListDatasetOptions{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null sidecar", err)
	}
}

func TestWAPReferenceBookListDataNilHookRetainsOriginalOracle(t *testing.T) {
	fixture := loadWAPBBSOracle(t)
	for _, top := range []bool{false, true} {
		name := "profile-" + map[bool]string{false: "False", true: "True"}[top] + "-0"
		found := false
		for _, item := range fixture.Cases {
			if item.Name != name {
				continue
			}
			found = true
			rows := []*WAPCounterRow{}
			for _, values := range item.Rows {
				row := &WAPCounterRow{Cells: map[string]any{}}
				for i, value := range values {
					number, _ := strconv.ParseInt(value.Number, 10, 64)
					var cell any
					switch value.Kind {
					case "dbnull":
						cell = &WAPCountDBNull{}
					case "text":
						cell = &WAPCountString{Value: value.Text}
					case "number":
						cell = &WAPCountInt64{Value: number}
					case "int32":
						cell = &WAPCounterInt32{Value: int32(number)}
					case "int16":
						cell = &WAPBBSListInt16{Value: int16(number)}
					case "date":
						cell = &WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: number}}
					case "null-box":
						cell = legacy.Text(nil)
					default:
						t.Fatal("unknown original fixture box", value.Kind)
					}
					row.Cells[item.ColumnNames[i]] = cell
				}
				rows = append(rows, row)
			}
			var events []*WAPBBSListDatasetEvent
			result, err := MapWAPBBSListDataset(NewWAPCounterDataset(rows), top, WAPBBSListDatasetOptions{
				Formatting: WAPBBSListFormattingZhCN(), BeforeAdd: nil,
				Observe: func(e *WAPBBSListDatasetEvent) error { events = append(events, e); return nil },
			})
			if wapBBSExceptionType(err) != item.Exception {
				t.Fatal("nil hook changed original exception", err, item.Exception)
			}
			actual := make([]wapBBSOracleEvent, len(events))
			for i, event := range events {
				actual[i] = wapBBSOracleEvent{event.Stage, event.Name, event.Number, event.Text, event.Completed}
			}
			var models []map[string]wapBBSOracleValue
			for _, model := range result {
				models = append(models, wapBBSModelSnapshot(model))
			}
			if !reflect.DeepEqual(actual, item.Events) || !reflect.DeepEqual(models, item.Result) {
				t.Fatal("nil BeforeAdd changed saved original events or complete models", name)
			}
		}
		if !found {
			t.Fatal("required frozen original oracle case missing", name)
		}
	}
}
