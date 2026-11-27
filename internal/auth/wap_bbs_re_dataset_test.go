package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// SOURCE-derived contract: reference/new-bbs-list-20261108/wap_bbs_DAL.cs
// lines 835-897. These are not new original-assembly oracle observations.
var wapBBSReSourceFields = []struct {
	name     string
	kind     byte
	optional bool
}{
	{"book_classid", 'n', false}, {"classname", 't', false}, {"id", 'n', false},
	{"book_title", 't', false}, {"book_click", 'n', false}, {"book_date", 'd', false},
	{"book_re", 'n', false}, {"book_author", 't', false}, {"book_pub", 't', false},
	{"book_top", 'n', false}, {"book_good", 'n', false}, {"suport", 'n', false}, {"oppose", 'n', false},
	{"topic", 'n', true}, {"islock", 'n', true}, {"ischeck", 'n', true}, {"isVote", 'n', true},
	{"sendMoney", 'n', true}, {"isdown", 'n', true}, {"freeMoney", 'n', true},
	{"book_img", 't', false}, {"MarkSixBetID", 'n', true}, {"MarkSixWin", 'n', true},
}

var wapBBSReSourceDate = legacy.CLRDateTimeValue{Ticks: 639297237670000000}

func wapBBSReSourceFormatting() WAPCounterFormatting {
	f := WAPBBSListFormattingZhCN()
	parse := f.ParseDate
	f.ParseDate = func(v legacy.Text) (legacy.CLRDateTimeValue, error) {
		if slices.Equal(v, legacy.TextFromString("source-date")) {
			return wapBBSReSourceDate, nil
		}
		return parse(v)
	}
	return f
}

func wapBBSReSourceRow() *WAPCounterRow {
	cells := map[string]any{}
	for i, field := range wapBBSReSourceFields {
		value := strconv.Itoa(i + 11)
		if field.kind == 't' {
			value = field.name + " raw &<"
		}
		cells[field.name] = legacy.TextFromString(value)
	}
	cells["book_date"] = legacy.TextFromString("source-date")
	cells["book_title"] = legacy.TextFromString("[img]face/1[/img]+[img]face/2[/img]")
	cells["book_pub"] = legacy.TextFromString(" \t77 \r\n")
	// HangBiaoShi is part of the SQL projection, not this DAL's model reads.
	return &WAPCounterRow{Cells: cells}
}

func wapBBSReSourceExpected() *WAPBBSReModel {
	return &WAPBBSReModel{
		WAPBBSModel: &WAPBBSModel{
			BookClassID: 11, ClassName: legacy.TextFromString("classname raw &<"), ID: 13,
			BookTitle: legacy.TextFromString("[img]/bbs/face/1[/img]+[img]/bbs/face/2[/img]"),
			BookClick: 15, BookDate: wapBBSReSourceDate, BookRe: 17,
			BookAuthor: legacy.TextFromString("book_author raw &<"), BookPub: legacy.TextFromString(" \t77 \r\n"),
			BookTop: 20, BookGood: 21, Suport: 22, Oppose: 23,
			Topic: 24, IsLock: 25, IsCheck: 26, IsVote: 27, SendMoney: 28, IsDown: 29, FreeMoney: 30,
		},
		BookImg: legacy.TextFromString("book_img raw &<"), MarkSixBetID: 32, MarkSixWin: 33,
	}
}

func wapBBSReSourceKeys(events []*WAPBBSListDatasetEvent) []string {
	keys := make([]string, len(events))
	for i, e := range events {
		keys[i] = e.Stage + ":" + e.Name
	}
	return keys
}

func wapBBSReSourceSequence(blankPub bool) []string {
	keys := []string{"tables:", "count:", "tables:", "table:", "rows:", "count:",
		"tables:", "table:", "rows:", "get-enumerator:", "move-next:", "current:", "new-model:"}
	for _, field := range wapBBSReSourceFields {
		keys = append(keys, "cell:"+field.name, "to-string:")
		if field.optional {
			keys = append(keys, "cell:"+field.name, "to-string:")
		}
		switch field.kind {
		case 'n':
			keys = append(keys, "parse-number:", "set-number:"+field.name)
		case 'd':
			keys = append(keys, "parse-date:", "set-date:"+field.name)
		default:
			if field.name == "book_title" {
				keys = append(keys, "replace-text:book_title")
			}
			keys = append(keys, "set-text:"+field.name)
			if field.name == "book_pub" {
				keys = append(keys, "get-text:book_pub", "trim-text:book_pub")
				if blankPub {
					keys = append(keys, "set-text:book_pub")
				}
			}
		}
	}
	return append(keys, "add:", "move-next:", "dispose:")
}

func wapBBSReSourceNumber(m *WAPBBSReModel, name string) int64 {
	switch name {
	case "MarkSixBetID":
		return m.MarkSixBetID
	case "MarkSixWin":
		return m.MarkSixWin
	}
	v := reflect.ValueOf(m.WAPBBSModel).Elem()
	for i := 0; i < v.NumField(); i++ {
		if v.Type().Field(i).Tag.Get("json") == name {
			return v.Field(i).Int()
		}
	}
	panic("unknown SOURCE number field: " + name)
}

func wapBBSReSourceAssertDefaults(t *testing.T, m *WAPBBSReModel) {
	t.Helper()
	if m == nil || m.WAPBBSModel == nil || reflect.TypeOf(*m.WAPBBSModel).NumField() != 33 ||
		!reflect.DeepEqual(*m.WAPBBSModel, WAPBBSModel{}) || m.BookImg != nil || m.MarkSixBetID != 0 || m.MarkSixWin != 0 {
		t.Fatal("new profile did not retain all 33 original CLR defaults and extension defaults")
	}
}

func wapBBSReSourceErrorIs(err, want error) bool {
	if want == legacy.ErrCLRInt64ArgumentNull {
		var typed interface{ CLRType() string }
		return errors.Is(err, want) || (errors.As(err, &typed) && typed.CLRType() == "System.ArgumentNullException")
	}
	return errors.Is(err, want)
}

func TestWAPBBSReDatasetSourceShapesAndDefaults(t *testing.T) {
	cases := []struct {
		name string
		data *WAPBBSListDataset
		fail bool
	}{
		{"nil_dataset", nil, false},
		{"no_tables", &WAPBBSListDataset{Tables: &WAPCounterTables{}}, false},
		{"no_rows", NewWAPCounterDataset(nil), false},
		{"empty_rows", NewWAPCounterDataset([]*WAPCounterRow{}), false},
		{"nil_tables", &WAPBBSListDataset{}, true},
		{"nil_table", &WAPBBSListDataset{Tables: &WAPCounterTables{Values: []*WAPCounterTable{nil}}}, true},
		{"nil_rows", &WAPBBSListDataset{Tables: &WAPCounterTables{Values: []*WAPCounterTable{{}}}}, true},
		{"nil_row", NewWAPCounterDataset([]*WAPCounterRow{nil}), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := MapWAPBBSReDataset(c.data, WAPBBSReDatasetOptions{})
			if got != nil || (c.fail && !errors.Is(err, legacy.ErrCLRNullString)) || (!c.fail && err != nil) {
				t.Fatalf("shape result=%v error=%v", got, err)
			}
		})
	}
	t.Run("new_model_defaults", func(t *testing.T) {
		calls := 0
		_, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{wapBBSReSourceRow()}), WAPBBSReDatasetOptions{
			Formatting: wapBBSReSourceFormatting(),
			NewModel:   func(m *WAPBBSReModel) { calls++; wapBBSReSourceAssertDefaults(t, m) },
		})
		if err != nil || calls != 1 {
			t.Fatal("model construction did not occur exactly once", calls, err)
		}
	})
}

func TestWAPBBSReDatasetSourceCompleteOrder(t *testing.T) {
	for _, blank := range []bool{false, true} {
		t.Run(strconv.FormatBool(blank), func(t *testing.T) {
			row := wapBBSReSourceRow()
			want := wapBBSReSourceExpected()
			if blank {
				row.Cells["book_pub"] = legacy.TextFromString(" \t\r\n")
				want.BookPub = legacy.TextFromString("0")
			}
			var events []*WAPBBSListDatasetEvent
			got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{
				Formatting: wapBBSReSourceFormatting(), Observe: func(e *WAPBBSListDatasetEvent) error {
					if e.Completed || e.Text != nil || e.Number != "" {
						t.Fatal("observer was not called before operation/result assignment")
					}
					events = append(events, e)
					return nil
				},
			})
			if err != nil || !reflect.DeepEqual(got, []*WAPBBSReModel{want}) {
				t.Fatalf("complete SOURCE mapping differs: result=%#v error=%v", got, err)
			}
			if keys := wapBBSReSourceKeys(events); !slices.Equal(keys, wapBBSReSourceSequence(blank)) {
				t.Fatalf("SOURCE operation order differs: %v", keys)
			}
			for _, e := range events {
				if !e.Completed {
					t.Fatal("successful operation was not marked complete", e.Stage, e.Name)
				}
				if e.Stage == "replace-text" && !slices.Equal(e.Text, want.BookTitle) {
					t.Fatal("replace result was not preserved")
				}
				if e.Stage == "set-number" && e.Number != strconv.FormatInt(wapBBSReSourceNumber(want, e.Name), 10) {
					t.Fatal("numeric setter result differs", e.Name, e.Number)
				}
			}
		})
	}
}

func TestWAPBBSReDatasetSourceText(t *testing.T) {
	titles := []struct{ name, input, want string }{
		{"multiple", "[img]face/a[/img][img]face/b[/img]", "[img]/bbs/face/a[/img][img]/bbs/face/b[/img]"},
		{"case_sensitive", "[IMG]face/a[/IMG][img]Face/b[/img]", "[IMG]face/a[/IMG][img]Face/b[/img]"},
		{"already_rooted", "[img]/bbs/face/a[/img]", "[img]/bbs/face/a[/img]"},
		{"empty", "", ""},
	}
	for _, c := range titles {
		t.Run("title_"+c.name, func(t *testing.T) {
			row := wapBBSReSourceRow()
			row.Cells["book_title"] = legacy.TextFromString(c.input)
			got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{Formatting: wapBBSReSourceFormatting()})
			if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0].BookTitle, legacy.TextFromString(c.want)) {
				t.Fatal("exact title replacement differs", err)
			}
		})
	}
	t.Run("title_raw_utf16", func(t *testing.T) {
		row := wapBBSReSourceRow()
		raw := append(legacy.Text{0xd800, 0}, legacy.TextFromString("[img]face/x")...)
		row.Cells["book_title"] = raw
		before := slices.Clone(raw)
		want := append(legacy.Text{0xd800, 0}, legacy.TextFromString("[img]/bbs/face/x")...)
		got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{Formatting: wapBBSReSourceFormatting()})
		if err != nil || len(got) != 1 || !slices.Equal(got[0].BookTitle, want) || !slices.Equal(raw, before) {
			t.Fatal("title replacement changed raw UTF16/input", err)
		}
	})
	pubs := []struct {
		name string
		box  any
		want legacy.Text
		sets int
	}{
		{"empty", legacy.Text{}, legacy.TextFromString("0"), 2},
		{"whitespace", legacy.TextFromString(" \t\r\n"), legacy.TextFromString("0"), 2},
		{"unicode_space", legacy.Text{0x00a0, 0x3000}, legacy.TextFromString("0"), 2},
		{"dbnull", &WAPCountDBNull{}, legacy.TextFromString("0"), 2},
		{"nonempty", legacy.TextFromString(" \t17 \n"), legacy.TextFromString(" \t17 \n"), 1},
		{"literal_zero", legacy.TextFromString("0"), legacy.TextFromString("0"), 1},
	}
	for _, c := range pubs {
		t.Run("pub_"+c.name, func(t *testing.T) {
			row := wapBBSReSourceRow()
			row.Cells["book_pub"] = c.box
			sets := 0
			got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{
				Formatting: wapBBSReSourceFormatting(), Observe: func(e *WAPBBSListDatasetEvent) error {
					if e.Stage == "set-text" && e.Name == "book_pub" {
						sets++
					}
					return nil
				},
			})
			if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0].BookPub, c.want) || sets != c.sets {
				t.Fatal("publisher assignment/trim branch differs", sets, err)
			}
		})
	}
}

func TestWAPBBSReDatasetSourceRequiredNumbers(t *testing.T) {
	for _, name := range []string{"book_classid", "id", "book_click", "book_re", "book_top", "book_good", "suport", "oppose"} {
		for _, value := range []struct {
			name string
			box  any
			want error
		}{
			{"dbnull", &WAPCountDBNull{}, legacy.ErrCLRFormat}, {"empty", legacy.Text{}, legacy.ErrCLRFormat},
			{"bad", legacy.TextFromString("bad"), legacy.ErrCLRFormat},
			{"overflow", legacy.TextFromString("9223372036854775808"), legacy.ErrCLROverflow},
			{"nil_object", nil, legacy.ErrCLRNullString}, {"null_text", legacy.Text(nil), legacy.ErrCLRInt64ArgumentNull},
		} {
			t.Run(name+"_"+value.name, func(t *testing.T) {
				row := wapBBSReSourceRow()
				row.Cells[name] = value.box
				var model *WAPBBSReModel
				sets, reads := 0, 0
				got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{
					Formatting: wapBBSReSourceFormatting(), NewModel: func(m *WAPBBSReModel) { model = m },
					Observe: func(e *WAPBBSListDatasetEvent) error {
						if e.Name == name && e.Stage == "set-number" {
							sets++
						}
						if e.Name == name && e.Stage == "cell" {
							reads++
						}
						return nil
					},
				})
				if got != nil || !wapBBSReSourceErrorIs(err, value.want) || model == nil || wapBBSReSourceNumber(model, name) != 0 || sets != 0 || reads != 1 {
					t.Fatal("required number failure/default/read count differs", name, reads, sets, err)
				}
			})
		}
	}
	for _, c := range []struct {
		name string
		box  any
		want error
	}{
		{"empty", legacy.Text{}, legacy.ErrCLRFormat}, {"dbnull", &WAPCountDBNull{}, legacy.ErrCLRFormat},
		{"bad", legacy.TextFromString("bad"), legacy.ErrCLRFormat},
		{"nil_object", nil, legacy.ErrCLRNullString}, {"null_text", legacy.Text(nil), legacy.ErrCLRInt64ArgumentNull},
	} {
		t.Run("book_date_"+c.name, func(t *testing.T) {
			row := wapBBSReSourceRow()
			row.Cells["book_date"] = c.box
			var model *WAPBBSReModel
			got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{
				Formatting: wapBBSReSourceFormatting(), NewModel: func(m *WAPBBSReModel) { model = m },
			})
			if got != nil || !wapBBSReSourceErrorIs(err, c.want) || model == nil || model.BookClick != 15 || model.BookDate != (legacy.CLRDateTimeValue{}) || model.BookRe != 0 {
				t.Fatal("required date NULL/empty/error prefix differs", err)
			}
		})
	}
}

func TestWAPBBSReDatasetSourceOptionalNumbers(t *testing.T) {
	for _, name := range []string{"topic", "islock", "ischeck", "isVote", "sendMoney", "isdown", "freeMoney", "MarkSixBetID", "MarkSixWin"} {
		for _, c := range []struct {
			name        string
			box         any
			want        error
			reads, sets int
		}{
			{"dbnull", &WAPCountDBNull{}, nil, 1, 0}, {"empty", legacy.Text{}, nil, 1, 0},
			{"zero", legacy.TextFromString("0"), nil, 2, 1},
			{"whitespace", legacy.TextFromString(" \t"), legacy.ErrCLRFormat, 2, 0},
			{"overflow", legacy.TextFromString("9223372036854775808"), legacy.ErrCLROverflow, 2, 0},
			{"nil_object", nil, legacy.ErrCLRNullString, 1, 0},
			{"null_text", legacy.Text(nil), legacy.ErrCLRInt64ArgumentNull, 2, 0},
		} {
			t.Run(name+"_"+c.name, func(t *testing.T) {
				row := wapBBSReSourceRow()
				row.Cells[name] = c.box
				var model *WAPBBSReModel
				reads, sets := 0, 0
				got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{
					Formatting: wapBBSReSourceFormatting(), NewModel: func(m *WAPBBSReModel) { model = m },
					Observe: func(e *WAPBBSListDatasetEvent) error {
						if e.Name == name && e.Stage == "cell" {
							reads++
						}
						if e.Name == name && e.Stage == "set-number" {
							sets++
						}
						return nil
					},
				})
				if (c.want == nil && (err != nil || len(got) != 1)) || (c.want != nil && (got != nil || !wapBBSReSourceErrorIs(err, c.want))) ||
					model == nil || wapBBSReSourceNumber(model, name) != 0 || reads != c.reads || sets != c.sets {
					t.Fatal("optional skip versus parse/read/setter branch differs", name, reads, sets, err)
				}
			})
		}
	}
	t.Run("second_read_is_observable", func(t *testing.T) {
		row := wapBBSReSourceRow()
		reads := 0
		got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{
			Formatting: wapBBSReSourceFormatting(), Observe: func(e *WAPBBSListDatasetEvent) error {
				if e.Stage == "cell" && e.Name == "MarkSixWin" {
					reads++
					if reads == 2 {
						row.Cells["MarkSixWin"] = legacy.TextFromString("71")
					}
				}
				return nil
			},
		})
		if err != nil || len(got) != 1 || got[0].MarkSixWin != 71 || reads != 2 {
			t.Fatal("optional branch cached its first cell value", reads, err)
		}
	})
}

func TestWAPBBSReDatasetSourceMissingAndTextNull(t *testing.T) {
	for _, field := range wapBBSReSourceFields {
		t.Run("missing_"+field.name, func(t *testing.T) {
			row := wapBBSReSourceRow()
			delete(row.Cells, field.name)
			var events []*WAPBBSListDatasetEvent
			got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{
				Formatting: wapBBSReSourceFormatting(), Observe: func(e *WAPBBSListDatasetEvent) error { events = append(events, e); return nil },
			})
			var column *WAPCounterDataColumnError
			if got != nil || !errors.As(err, &column) || !slices.Equal(column.Name, legacy.TextFromString(field.name)) || len(events) < 2 {
				t.Fatal("missing column was hidden/defaulted", field.name, err)
			}
			failure := events[len(events)-2]
			if failure.Stage != "cell" || failure.Name != field.name || failure.Completed || events[len(events)-1].Stage != "dispose" || !events[len(events)-1].Completed {
				t.Fatal("missing column failure prefix/disposal differs", wapBBSReSourceKeys(events))
			}
		})
	}
	for _, name := range []string{"book_title", "book_pub", "book_img"} {
		for _, boxedNull := range []bool{false, true} {
			t.Run(name+"_null_"+strconv.FormatBool(boxedNull), func(t *testing.T) {
				row := wapBBSReSourceRow()
				if boxedNull {
					row.Cells[name] = &WAPCountDBNull{}
				} else {
					row.Cells[name] = legacy.Text(nil)
				}
				got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{Formatting: wapBBSReSourceFormatting()})
				if !boxedNull && name != "book_img" {
					if got != nil || !errors.Is(err, legacy.ErrCLRNullString) {
						t.Fatal("CLR null title/pub did not fail at Replace/Trim", err)
					}
					return
				}
				if err != nil || len(got) != 1 {
					t.Fatal("string DBNull/null assignment differs", err)
				}
				var actual legacy.Text
				switch name {
				case "book_title":
					actual = got[0].BookTitle
				case "book_pub":
					actual = got[0].BookPub
				default:
					actual = got[0].BookImg
				}
				want := legacy.Text{}
				if name == "book_pub" {
					want = legacy.TextFromString("0")
				} else if !boxedNull {
					want = nil
				}
				if !reflect.DeepEqual(actual, want) {
					t.Fatal("empty string and CLR null were conflated", actual, want)
				}
			})
		}
	}
	t.Run("ascii_case_fold", func(t *testing.T) {
		row := wapBBSReSourceRow()
		upper := map[string]any{}
		for key, value := range row.Cells {
			upper[strings.ToUpper(key)] = value
		}
		row.Cells = upper
		got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{Formatting: wapBBSReSourceFormatting()})
		if err != nil || !reflect.DeepEqual(got, []*WAPBBSReModel{wapBBSReSourceExpected()}) {
			t.Fatal("ASCII column lookup changed", err)
		}
	})
	t.Run("ambiguous_fallback", func(t *testing.T) {
		row := wapBBSReSourceRow()
		delete(row.Cells, "suport")
		row.Cells["SUPORT"], row.Cells["Suport"] = legacy.TextFromString("1"), legacy.TextFromString("2")
		got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{Formatting: wapBBSReSourceFormatting()})
		var ambiguous *WAPBBSListAmbiguousColumnError
		if got != nil || !errors.As(err, &ambiguous) || ambiguous.Name != "suport" {
			t.Fatal("ambiguous lookup silently chose a column", err)
		}
	})
}

func TestWAPBBSReDatasetSourceObserverFailurePrefixes(t *testing.T) {
	sequence := wapBBSReSourceSequence(true)
	enumerator := slices.Index(sequence, "get-enumerator:")
	for failAt := range sequence {
		t.Run(strconv.Itoa(failAt+1)+"_"+sequence[failAt], func(t *testing.T) {
			row := wapBBSReSourceRow()
			row.Cells["book_pub"] = legacy.TextFromString(" \t\r\n")
			probe := errors.New("SOURCE observer failure")
			var events []*WAPBBSListDatasetEvent
			var model *WAPBBSReModel
			got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{
				Formatting: wapBBSReSourceFormatting(), NewModel: func(m *WAPBBSReModel) { model = m },
				Observe: func(e *WAPBBSListDatasetEvent) error {
					events = append(events, e)
					if len(events) == failAt+1 {
						return probe
					}
					return nil
				},
			})
			want := slices.Clone(sequence[:failAt+1])
			if failAt > enumerator && failAt < len(sequence)-1 {
				want = append(want, "dispose:")
			}
			if got != nil || !errors.Is(err, probe) || !slices.Equal(wapBBSReSourceKeys(events), want) {
				t.Fatal("observer failure prefix or returned partial list differs", wapBBSReSourceKeys(events), err)
			}
			for i, e := range events {
				if e.Completed != (i != failAt) {
					t.Fatal("failed event/result completion differs", i, e)
				}
			}
			if e := events[failAt]; e.Text != nil || e.Number != "" {
				t.Fatal("observer failure ran the operation", e)
			}
			if model != nil {
				if sequence[failAt] == "replace-text:book_title" || sequence[failAt] == "set-text:book_title" {
					if model.BookTitle != nil {
						t.Fatal("title setter ran after failure")
					}
				}
				if sequence[failAt] == "set-text:book_pub" && failAt > slices.Index(sequence, "trim-text:book_pub") && !slices.Equal(model.BookPub, legacy.TextFromString(" \t\r\n")) {
					t.Fatal("failed fallback pub setter lost original whitespace")
				}
				if strings.HasPrefix(sequence[failAt], "set-number:") && wapBBSReSourceNumber(model, strings.TrimPrefix(sequence[failAt], "set-number:")) != 0 {
					t.Fatal("numeric setter mutated before observer failure")
				}
			}
		})
	}
}

func TestWAPBBSReDatasetSourceMultipleRowsAndDispose(t *testing.T) {
	for _, name := range []string{"bad_second_number", "missing_second_img", "failed_second_add", "dispose_replaces_failure"} {
		t.Run(name, func(t *testing.T) {
			first, second := wapBBSReSourceRow(), wapBBSReSourceRow()
			if name == "bad_second_number" || name == "dispose_replaces_failure" {
				second.Cells["suport"] = legacy.TextFromString("bad")
			}
			if name == "missing_second_img" {
				delete(second.Cells, "book_img")
			}
			probe, dispose := errors.New("SOURCE add failure"), errors.New("SOURCE dispose failure")
			var models []*WAPBBSReModel
			adds, disposals := 0, 0
			got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{first, second}), WAPBBSReDatasetOptions{
				Formatting: wapBBSReSourceFormatting(), NewModel: func(m *WAPBBSReModel) { models = append(models, m) },
				Observe: func(e *WAPBBSListDatasetEvent) error {
					if e.Stage == "add" {
						adds++
						if name == "failed_second_add" && adds == 2 {
							return probe
						}
					}
					if e.Stage == "dispose" {
						disposals++
						if name == "dispose_replaces_failure" {
							return dispose
						}
					}
					return nil
				},
			})
			if got != nil || err == nil || len(models) != 2 || !reflect.DeepEqual(models[0], wapBBSReSourceExpected()) || disposals != 1 {
				t.Fatal("later row failure returned partial list/lost completed model", adds, disposals, err)
			}
			if name == "failed_second_add" && (!errors.Is(err, probe) || !reflect.DeepEqual(models[1], wapBBSReSourceExpected())) {
				t.Fatal("add failure did not preserve completed second model", err)
			}
			if name == "dispose_replaces_failure" && !errors.Is(err, dispose) {
				t.Fatal("dispose did not replace earlier error", err)
			}
			if name == "bad_second_number" && (!errors.Is(err, legacy.ErrCLRFormat) || models[1].Suport != 0 || models[1].BookGood != 21 || models[1].Oppose != 0) {
				t.Fatal("second model failure prefix differs", err)
			}
		})
	}
}

func TestWAPBBSReDatasetSourceLazyFormatting(t *testing.T) {
	for _, name := range []string{"parse_number", "parse_date", "boxed_number_text", "boxed_date_text"} {
		t.Run(name, func(t *testing.T) {
			row := wapBBSReSourceRow()
			format := wapBBSReSourceFormatting()
			stage := "parse-number"
			switch name {
			case "parse_number":
				format.ParseInt64 = nil
			case "parse_date":
				format.ParseDate = nil
				stage = "parse-date"
			case "boxed_number_text":
				row.Cells["book_classid"] = &WAPCountInt64{Value: 11}
				format.Int64Text = nil
				stage = "to-string"
			case "boxed_date_text":
				row.Cells["book_date"] = &WAPCounterDateTime{Value: wapBBSReSourceDate}
				format.DateText = nil
				stage = "to-string"
			}
			var events []*WAPBBSListDatasetEvent
			got, err := MapWAPBBSReDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), WAPBBSReDatasetOptions{
				Formatting: format, Observe: func(e *WAPBBSListDatasetEvent) error { events = append(events, e); return nil },
			})
			if got != nil || !errors.Is(err, ErrWAPCounterMapperPending) || len(events) < 2 || events[len(events)-2].Stage != stage || events[len(events)-2].Completed || events[len(events)-1].Stage != "dispose" || !events[len(events)-1].Completed {
				t.Fatal("missing format was eager/defaulted or missed reached stage", wapBBSReSourceKeys(events), err)
			}
		})
	}
}

func TestWAPBBSReDatasetSourceOldProfileIsolation(t *testing.T) {
	row := wapBBSReSourceRow()
	row.Cells["suport"], row.Cells["oppose"], row.Cells["book_img"], row.Cells["MarkSixBetID"], row.Cells["MarkSixWin"] = nil, nil, nil, nil, nil
	got, err := MapWAPBBSListDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), false, WAPBBSListDatasetOptions{Formatting: wapBBSReSourceFormatting()})
	if err != nil || len(got) != 1 || !slices.Equal(got[0].BookTitle, row.Cells["book_title"].(legacy.Text)) ||
		!slices.Equal(got[0].BookPub, row.Cells["book_pub"].(legacy.Text)) || got[0].Suport != 0 || got[0].Oppose != 0 || reflect.TypeOf(*NewWAPBBSModel()).NumField() != 33 {
		t.Fatal("new mapping rules leaked into original model/mapper", err)
	}
	row = wapBBSReSourceRow()
	row.Cells["book_date"] = &WAPCounterDateTime{Value: wapBBSReSourceDate}
	newGot, newErr := MapWAPBBSReList(NewWAPCounterDataset([]*WAPCounterRow{row}))
	if newErr != nil || len(newGot) != 1 || newGot[0].BookDate != wapBBSReSourceDate || newGot[0].MarkSixWin != 33 {
		t.Fatal("default ZhCN new-profile wrapper differs", newErr)
	}
}
