package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type signinSparseTestCase struct {
	name, field, kind string
	protected         bool
	target            func() any
	mapInto           func(any, *WAPCounterDataset, WAPSigninSparseDatasetOptions) (bool, error)
}

func signinSparseMainTarget() any {
	return &WAPSigninModel{ID: -1, UserID: -2, SiteID: -3, Total: -4, IDNum: -5,
		Content: legacy.TextFromString("old-content"), Date: legacy.CLRDateTimeValue{Ticks: 101, Kind: 1},
		LastSigninTime: legacy.CLRDateTimeValue{Ticks: 102, Kind: 2}}
}

func signinSparseTotalTarget() any {
	return &WAPSigninTotalModel{IDNum: -5, LastSigninTime: legacy.CLRDateTimeValue{Ticks: 102, Kind: 2}}
}

func signinSparseUserTarget() any {
	return &WAPSigninUserModel{UserID: -2, SiteID: -3, Nickname: legacy.TextFromString("old-name"),
		Password: legacy.TextFromString("old-password"), MoneyName: legacy.TextFromString("old-money")}
}

func signinSparseCases() []signinSparseTestCase {
	return []signinSparseTestCase{
		{"total", "idnum", "number", false, signinSparseMainTarget,
			func(m any, d *WAPCounterDataset, o WAPSigninSparseDatasetOptions) (bool, error) {
				return MapWAPSigninTotalSigninDatasetInto(m.(*WAPSigninModel), d, o)
			}},
		{"last", "LastSigninTime", "date", true, signinSparseTotalTarget,
			func(m any, d *WAPCounterDataset, o WAPSigninSparseDatasetOptions) (bool, error) {
				return MapWAPSigninTotalSigninsDatasetInto(m.(*WAPSigninTotalModel), d, o)
			}},
		{"streak", "Total", "number", true, signinSparseTotalTarget,
			func(m any, d *WAPCounterDataset, o WAPSigninSparseDatasetOptions) (bool, error) {
				return MapWAPSigninTotalSignins2DatasetInto(m.(*WAPSigninTotalModel), d, o)
			}},
		{"star", "userid", "number", false, signinSparseMainTarget,
			func(m any, d *WAPCounterDataset, o WAPSigninSparseDatasetOptions) (bool, error) {
				return MapWAPSigninDayStarDatasetInto(m.(*WAPSigninModel), d, o)
			}},
		{"today", "id", "number", false, signinSparseMainTarget,
			func(m any, d *WAPCounterDataset, o WAPSigninSparseDatasetOptions) (bool, error) {
				return MapWAPSigninDoTodaySignDatasetInto(m.(*WAPSigninModel), d, o)
			}},
		{"user", "", "text", false, signinSparseUserTarget,
			func(m any, d *WAPCounterDataset, o WAPSigninSparseDatasetOptions) (bool, error) {
				return MapWAPSigninDuserDatasetInto(m.(*WAPSigninUserModel), d, o)
			}},
	}
}

func signinSparseFixture(tc signinSparseTestCase) (*WAPCounterDataset, *WAPCounterRow) {
	row := &WAPCounterRow{Cells: map[string]any{}}
	for _, name := range []string{"idnum", "LastSigninTime", "Total", "userid", "id", "nickname", "password", "moneyname", "siteid", "content", "date"} {
		row.Cells[name] = struct{}{}
	}
	switch tc.name {
	case "total":
		row.Cells[tc.field] = &WAPCountInt64{Value: 11}
	case "streak":
		row.Cells[tc.field] = &WAPCountInt64{Value: 22}
	case "star":
		row.Cells[tc.field] = &WAPCountInt64{Value: 33}
	case "today":
		row.Cells[tc.field] = &WAPCountInt64{Value: 44}
	case "last":
		row.Cells[tc.field] = &WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: 123456789, Kind: 2}}
	case "user":
		row.Cells["nickname"] = legacy.TextFromString("raw&/[x]")
		row.Cells["password"] = legacy.TextFromString("password-value")
		row.Cells["moneyname"] = legacy.TextFromString("money-value")
	}
	return NewWAPCounterDataset([]*WAPCounterRow{row, {Cells: map[string]any{}}}), row
}

func signinSparseOptions() WAPSigninSparseDatasetOptions {
	format := WAPCounterFormattingZhCN()
	format.DateText = func(legacy.CLRDateTimeValue) (legacy.Text, error) { return legacy.TextFromString("date-marker"), nil }
	format.ParseDate = func(legacy.Text) (legacy.CLRDateTimeValue, error) {
		return legacy.CLRDateTimeValue{Ticks: 987654321, Kind: 1}, nil
	}
	return WAPSigninSparseDatasetOptions{Formatting: format}
}

func signinSparseVector(events []*WAPBBSListDatasetEvent) [6]int {
	var result [6]int
	for _, event := range events {
		for i, stage := range []string{"tables", "table", "rows", "tables-count", "count", "row"} {
			if event.Stage == stage {
				result[i]++
			}
		}
	}
	return result
}

func signinSparseStage(events []*WAPBBSListDatasetEvent, stage string) []*WAPBBSListDatasetEvent {
	var result []*WAPBBSListDatasetEvent
	for _, event := range events {
		if event.Stage == stage {
			result = append(result, event)
		}
	}
	return result
}

func TestWAPSigninSparseDatasetSequence(t *testing.T) {
	for _, tc := range signinSparseCases() {
		t.Run(tc.name, func(t *testing.T) {
			data, _ := signinSparseFixture(tc)
			target, want := tc.target(), tc.target()
			switch tc.name {
			case "total":
				want.(*WAPSigninModel).IDNum = 11
			case "last":
				want.(*WAPSigninTotalModel).LastSigninTime = legacy.CLRDateTimeValue{Ticks: 987654321, Kind: 1}
			case "streak":
				want.(*WAPSigninTotalModel).IDNum = 22
			case "star":
				want.(*WAPSigninModel).UserID = 33
			case "today":
				want.(*WAPSigninModel).ID = 44
			case "user":
				m := want.(*WAPSigninUserModel)
				m.Nickname, m.Password, m.MoneyName = legacy.TextFromString("raw&/[x]"), legacy.TextFromString("password-value"), legacy.TextFromString("money-value")
			}
			options := signinSparseOptions()
			if tc.kind != "number" {
				options.Formatting.ParseInt64 = nil
			}
			if tc.kind != "date" {
				options.Formatting.DateText, options.Formatting.ParseDate = nil, nil
			}
			var events []*WAPBBSListDatasetEvent
			options.Observe = func(e *WAPBBSListDatasetEvent) error {
				if e.Completed {
					t.Fatal("observer ran after completion")
				}
				events = append(events, e)
				return nil
			}
			ok, err := tc.mapInto(target, data, options)
			if !ok || err != nil || !reflect.DeepEqual(target, want) {
				t.Fatalf("map = %v, %v, target=%+v, want=%+v", ok, err, target, want)
			}
			wantEvents := []string{"tables/", "table/", "rows/", "count/"}
			vector := [6]int{2, 2, 2, 0, 1, 1}
			if tc.protected {
				wantEvents = append([]string{"tables/", "tables-count/", "tables/", "table/", "rows/", "count/"}, wantEvents...)
				vector = [6]int{4, 3, 3, 1, 2, 1}
			}
			read := func(name string) {
				wantEvents = append(wantEvents, "tables/", "table/", "rows/", "row/"+name, "cell/"+name, "to-string/")
			}
			if tc.kind == "text" {
				vector = [6]int{4, 4, 4, 0, 1, 3}
				for _, name := range []string{"nickname", "password", "moneyname"} {
					read(name)
					wantEvents = append(wantEvents, "set-text/"+name)
				}
			} else {
				read(tc.field)
				wantEvents = append(wantEvents, "parse-"+tc.kind+"/"+tc.field, "set-"+tc.kind+"/"+tc.field)
			}
			var actual []string
			for _, e := range events {
				actual = append(actual, e.Stage+"/"+e.Name)
				if !e.Completed {
					t.Fatalf("successful event incomplete: %+v", e)
				}
			}
			if !reflect.DeepEqual(actual, wantEvents) || signinSparseVector(events) != vector {
				t.Fatalf("sequence/vector mismatch: %v, want %v", actual, wantEvents)
			}
		})
	}
}

func TestWAPSigninSparseDatasetProtection(t *testing.T) {
	for _, tc := range signinSparseCases() {
		for _, state := range []string{"nil-dataset", "no-tables", "zero-rows"} {
			t.Run(tc.name+"-"+state, func(t *testing.T) {
				data, _ := signinSparseFixture(tc)
				switch state {
				case "nil-dataset":
					data = nil
				case "no-tables":
					data.Tables.Values = nil
				case "zero-rows":
					data.Tables.Values[0].Rows.Values = nil
				}
				target, before := tc.target(), tc.target()
				var events []*WAPBBSListDatasetEvent
				options := signinSparseOptions()
				options.Observe = func(e *WAPBBSListDatasetEvent) error { events = append(events, e); return nil }
				ok, err := tc.mapInto(target, data, options)
				if ok || !reflect.DeepEqual(target, before) {
					t.Fatal("no row/failure mutated target")
				}
				var vector [6]int
				if tc.protected {
					if err != nil {
						t.Fatalf("protected short circuit = %v", err)
					}
					if state == "no-tables" {
						vector = [6]int{1, 0, 0, 1, 0, 0}
					} else if state == "zero-rows" {
						vector = [6]int{2, 1, 1, 1, 1, 0}
					}
				} else {
					switch state {
					case "nil-dataset":
						vector = [6]int{1, 0, 0, 0, 0, 0}
						if !errors.Is(err, legacy.ErrCLRNullString) {
							t.Fatalf("direct null = %v", err)
						}
					case "no-tables":
						vector = [6]int{1, 1, 0, 0, 0, 0}
						var index *WAPCounterDataIndexError
						if !errors.As(err, &index) || index.Collection != "tables" || index.Index != 0 {
							t.Fatalf("direct no tables = %v", err)
						}
					case "zero-rows":
						vector = [6]int{1, 1, 1, 0, 1, 0}
						if err != nil {
							t.Fatalf("zero rows = %v", err)
						}
					}
				}
				if signinSparseVector(events) != vector || len(signinSparseStage(events, "cell")) != 0 {
					t.Fatalf("short circuit vector = %v, want %v", signinSparseVector(events), vector)
				}
			})
		}
	}
	for _, index := range []int{0, 1} {
		tc := signinSparseCases()[index]
		for _, state := range []string{"nil-tables", "nil-table", "nil-rows", "nil-row"} {
			t.Run(tc.name+"-"+state, func(t *testing.T) {
				data, _ := signinSparseFixture(tc)
				switch state {
				case "nil-tables":
					data.Tables = nil
				case "nil-table":
					data.Tables.Values[0] = nil
				case "nil-rows":
					data.Tables.Values[0].Rows = nil
				case "nil-row":
					data.Tables.Values[0].Rows.Values[0] = nil
				}
				target, before := tc.target(), tc.target()
				ok, err := tc.mapInto(target, data, signinSparseOptions())
				if ok || !errors.Is(err, legacy.ErrCLRNullString) || !reflect.DeepEqual(target, before) {
					t.Fatalf("deep null = %v, %v", ok, err)
				}
			})
		}
	}
}

func TestWAPSigninSparseDatasetGuardRefresh(t *testing.T) {
	for _, name := range []string{"replace-rows", "replace-tables"} {
		t.Run(name, func(t *testing.T) {
			tc := signinSparseCases()[1]
			data, _ := signinSparseFixture(tc)
			data.Tables.Values[0].Rows.Values = data.Tables.Values[0].Rows.Values[:1]
			target, before := tc.target(), tc.target()
			var events []*WAPBBSListDatasetEvent
			options := signinSparseOptions()
			accesses := 0
			options.Observe = func(e *WAPBBSListDatasetEvent) error {
				events = append(events, e)
				if e.Stage == "tables" {
					accesses++
					if accesses == 3 {
						if name == "replace-rows" {
							data.Tables.Values[0].Rows = &WAPCounterRows{}
						} else {
							data.Tables = NewWAPCounterDataset(nil).Tables
						}
					}
				}
				return nil
			}
			ok, err := tc.mapInto(target, data, options)
			if ok || err != nil || !reflect.DeepEqual(target, before) || signinSparseVector(events) != ([6]int{3, 2, 2, 1, 2, 0}) {
				t.Fatalf("second guard = %v, %v, vector=%v", ok, err, signinSparseVector(events))
			}
			counts := signinSparseStage(events, "count")
			if len(counts) != 2 || counts[0].Number != "1" || counts[1].Number != "0" || len(signinSparseStage(events, "cell")) != 0 {
				t.Fatal("second Count did not observe the replacement")
			}
		})
	}
}

func TestWAPSigninSparseDatasetNumbers(t *testing.T) {
	for _, tc := range signinSparseCases() {
		if tc.kind != "number" {
			continue
		}
		t.Run(tc.name+"-dbnull", func(t *testing.T) {
			data, row := signinSparseFixture(tc)
			row.Cells[tc.field] = &WAPCountDBNull{}
			target, before := tc.target(), tc.target()
			var events []*WAPBBSListDatasetEvent
			options := signinSparseOptions()
			options.Observe = func(e *WAPBBSListDatasetEvent) error { events = append(events, e); return nil }
			ok, err := tc.mapInto(target, data, options)
			if ok || !errors.Is(err, legacy.ErrCLRFormat) || !reflect.DeepEqual(target, before) {
				t.Fatalf("mandatory DBNull = %v, %v", ok, err)
			}
			if len(signinSparseStage(events, "cell")) != 1 || len(signinSparseStage(events, "parse-number")) != 1 || events[len(events)-1].Completed {
				t.Fatal("mandatory value was skipped or reread")
			}
		})
	}
	for _, name := range []string{"returned-null", "bad-format"} {
		t.Run(name, func(t *testing.T) {
			tc := signinSparseCases()[0]
			data, row := signinSparseFixture(tc)
			row.Cells[tc.field] = legacy.Text(nil)
			if name == "bad-format" {
				row.Cells[tc.field] = legacy.TextFromString("bad")
			}
			target, before := tc.target(), tc.target()
			ok, err := tc.mapInto(target, data, signinSparseOptions())
			if ok || !reflect.DeepEqual(target, before) {
				t.Fatal("bad mandatory input mutated target")
			}
			if name == "bad-format" {
				if !errors.Is(err, legacy.ErrCLRFormat) {
					t.Fatalf("format = %v", err)
				}
			} else {
				var null *WAPFcountSubMoneyFlagNullArgumentError
				if !errors.As(err, &null) {
					t.Fatalf("null parse = %v", err)
				}
			}
		})
	}
}

func TestWAPSigninSparseDatasetDates(t *testing.T) {
	for _, name := range []string{"marker", "dbnull", "returned-null", "parse-error", "missing-formatter", "missing-parser"} {
		t.Run(name, func(t *testing.T) {
			tc := signinSparseCases()[1]
			data, row := signinSparseFixture(tc)
			target, before := tc.target(), tc.target()
			if name == "dbnull" {
				row.Cells[tc.field] = &WAPCountDBNull{}
			} else if name == "returned-null" {
				row.Cells[tc.field] = legacy.Text(nil)
			}
			formatCalls, parseCalls := 0, 0
			var seen legacy.Text
			injected := errors.New("injected date parser rejection")
			options := WAPSigninSparseDatasetOptions{Formatting: WAPCounterFormatting{
				DateText: func(date legacy.CLRDateTimeValue) (legacy.Text, error) {
					formatCalls++
					if date != (legacy.CLRDateTimeValue{Ticks: 123456789, Kind: 2}) {
						t.Fatal("boxed date changed before ToString")
					}
					return legacy.TextFromString("independent-marker"), nil
				},
				ParseDate: func(text legacy.Text) (legacy.CLRDateTimeValue, error) {
					parseCalls++
					seen = text
					if name == "dbnull" || name == "returned-null" || name == "parse-error" {
						return legacy.CLRDateTimeValue{}, injected
					}
					return legacy.CLRDateTimeValue{Ticks: 987654321, Kind: 1}, nil
				},
			}}
			if name == "missing-formatter" {
				options.Formatting.DateText = nil
			} else if name == "missing-parser" {
				options.Formatting.ParseDate = nil
			}
			var events []*WAPBBSListDatasetEvent
			options.Observe = func(e *WAPBBSListDatasetEvent) error { events = append(events, e); return nil }
			ok, err := tc.mapInto(target, data, options)
			if name == "marker" {
				want := tc.target().(*WAPSigninTotalModel)
				want.LastSigninTime = legacy.CLRDateTimeValue{Ticks: 987654321, Kind: 1}
				if !ok || err != nil || !reflect.DeepEqual(target, want) || !reflect.DeepEqual(seen, legacy.TextFromString("independent-marker")) {
					t.Fatalf("injected date chain = %v, %v", ok, err)
				}
			} else {
				if ok || err == nil || !reflect.DeepEqual(target, before) || events[len(events)-1].Completed {
					t.Fatalf("date failure = %v, %v", ok, err)
				}
				switch name {
				case "missing-formatter":
					if !errors.Is(err, ErrWAPCounterMapperPending) {
						t.Fatalf("formatter dependency = %v", err)
					}
				case "missing-parser":
					if !errors.Is(err, ErrWAPSigninSparseMapperPending) {
						t.Fatalf("parser dependency = %v", err)
					}
				default:
					if err != injected {
						t.Fatalf("injected error changed: %v", err)
					}
				}
			}
			wantFormats, wantParses := 1, 1
			if name == "dbnull" || name == "returned-null" {
				wantFormats = 0
			}
			if name == "missing-formatter" {
				wantFormats, wantParses = 0, 0
			} else if name == "missing-parser" {
				wantParses = 0
			}
			if formatCalls != wantFormats || parseCalls != wantParses {
				t.Fatalf("format/parse calls = %d/%d, want %d/%d", formatCalls, parseCalls, wantFormats, wantParses)
			}
			if name == "dbnull" && (seen == nil || len(seen) != 0) {
				t.Fatal("DBNull did not reach parser as nonnil empty text")
			}
			if name == "returned-null" && seen != nil {
				t.Fatal("ToString-null did not reach parser as nil")
			}
		})
	}
}

func TestWAPSigninSparseDatasetDuserNullable(t *testing.T) {
	tc := signinSparseCases()[5]
	data, row := signinSparseFixture(tc)
	row.Cells["password"], row.Cells["moneyname"] = &WAPCountDBNull{}, legacy.Text(nil)
	target, want := tc.target(), tc.target().(*WAPSigninUserModel)
	want.Nickname, want.Password, want.MoneyName = legacy.TextFromString("raw&/[x]"), legacy.Text{}, nil
	ok, err := tc.mapInto(target, data, WAPSigninSparseDatasetOptions{})
	if !ok || err != nil || !reflect.DeepEqual(target, want) {
		t.Fatalf("nullable Duser = %v, %v, target=%+v", ok, err, target)
	}
}

func TestWAPSigninSparseDatasetDuserFresh(t *testing.T) {
	for _, name := range []string{"replace-rows", "replace-tables", "password-null", "money-missing"} {
		t.Run(name, func(t *testing.T) {
			tc := signinSparseCases()[5]
			data, row := signinSparseFixture(tc)
			if name == "password-null" {
				row.Cells["password"] = nil
			} else if name == "money-missing" {
				delete(row.Cells, "moneyname")
			}
			target, want := tc.target(), tc.target().(*WAPSigninUserModel)
			want.Nickname = legacy.TextFromString("raw&/[x]")
			options := WAPSigninSparseDatasetOptions{}
			var events []*WAPBBSListDatasetEvent
			changed := false
			options.Observe = func(e *WAPBBSListDatasetEvent) error {
				events = append(events, e)
				if e.Stage == "set-text" && e.Name == "nickname" && !changed {
					changed = true
					fresh := &WAPCounterRow{Cells: map[string]any{"nickname": struct{}{},
						"password": legacy.TextFromString("new-password"), "moneyname": legacy.TextFromString("new-money")}}
					if name == "replace-rows" {
						data.Tables.Values[0].Rows = &WAPCounterRows{Values: []*WAPCounterRow{fresh}}
					} else if name == "replace-tables" {
						data.Tables = NewWAPCounterDataset([]*WAPCounterRow{fresh}).Tables
					}
				}
				return nil
			}
			ok, err := tc.mapInto(target, data, options)
			if name == "replace-rows" || name == "replace-tables" {
				want.Password, want.MoneyName = legacy.TextFromString("new-password"), legacy.TextFromString("new-money")
				if !ok || err != nil || signinSparseVector(events) != ([6]int{4, 4, 4, 0, 1, 3}) {
					t.Fatalf("fresh Duser = %v, %v, vector=%v", ok, err, signinSparseVector(events))
				}
			} else if name == "password-null" {
				if ok || !errors.Is(err, legacy.ErrCLRNullString) || events[len(events)-1].Stage != "cell" || events[len(events)-1].Name != "password" || len(signinSparseStage(events, "set-text")) != 1 {
					t.Fatalf("password null = %v, %v", ok, err)
				}
			} else {
				want.Password = legacy.TextFromString("password-value")
				var column *WAPCounterDataColumnError
				if ok || !errors.As(err, &column) || !reflect.DeepEqual(column.Name, legacy.TextFromString("moneyname")) || events[len(events)-1].Stage != "cell" || events[len(events)-1].Completed || len(signinSparseStage(events, "set-text")) != 2 {
					t.Fatalf("missing money = %v, %v", ok, err)
				}
			}
			if !reflect.DeepEqual(target, want) {
				t.Fatalf("Duser partial/fresh target=%+v, want=%+v", target, want)
			}
		})
	}
}

func TestWAPSigninSparseDatasetDependencies(t *testing.T) {
	for _, name := range []string{"number-parser", "number-observer", "number-target", "date-target", "user-target", "user-observer"} {
		t.Run(name, func(t *testing.T) {
			tc := signinSparseCases()[0]
			if name == "date-target" {
				tc = signinSparseCases()[1]
			} else if name == "user-target" || name == "user-observer" {
				tc = signinSparseCases()[5]
			}
			data, _ := signinSparseFixture(tc)
			target, want := tc.target(), tc.target()
			if name == "number-target" {
				target = (*WAPSigninModel)(nil)
				want = (*WAPSigninModel)(nil)
			} else if name == "date-target" {
				target = (*WAPSigninTotalModel)(nil)
				want = (*WAPSigninTotalModel)(nil)
			} else if name == "user-target" {
				target = (*WAPSigninUserModel)(nil)
				want = (*WAPSigninUserModel)(nil)
			} else if name == "user-observer" {
				want.(*WAPSigninUserModel).Nickname = legacy.TextFromString("raw&/[x]")
			}
			options := signinSparseOptions()
			injected := errors.New("observer rejects assignment")
			if name == "number-parser" {
				options.Formatting.ParseInt64 = nil
			}
			var events []*WAPBBSListDatasetEvent
			options.Observe = func(e *WAPBBSListDatasetEvent) error {
				events = append(events, e)
				if name == "number-observer" && e.Stage == "set-number" || name == "user-observer" && e.Stage == "set-text" && e.Name == "password" {
					return injected
				}
				return nil
			}
			ok, err := tc.mapInto(target, data, options)
			if ok || err == nil || !reflect.DeepEqual(target, want) || events[len(events)-1].Completed {
				t.Fatalf("dependency/receiver = %v, %v, target=%+v", ok, err, target)
			}
			last := events[len(events)-1]
			switch name {
			case "number-parser":
				if !errors.Is(err, ErrWAPSigninSparseMapperPending) || last.Stage != "parse-number" || last.Name != "idnum" {
					t.Fatalf("number parser = %v, last=%+v", err, last)
				}
			case "number-observer", "user-observer":
				if err != injected {
					t.Fatalf("observer error replaced: %v", err)
				}
			default:
				wantStage, wantField := "set-number", "idnum"
				if name == "date-target" {
					wantStage, wantField = "set-date", "LastSigninTime"
				} else if name == "user-target" {
					wantStage, wantField = "set-text", "nickname"
				}
				if !errors.Is(err, legacy.ErrCLRNullString) || last.Stage != wantStage || last.Name != wantField {
					t.Fatalf("nil receiver = %v, last=%+v", err, last)
				}
			}
		})
	}
}
