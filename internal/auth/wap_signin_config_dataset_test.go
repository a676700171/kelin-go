package auth

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func signinConfigFixture() (*WAPCounterDataset, *WAPCounterRow) {
	row := &WAPCounterRow{Cells: map[string]any{
		"coin": &WAPCountInt64{Value: math.MinInt64}, "experience": &WAPCountInt64{Value: math.MaxInt64},
		"face": legacy.TextFromString("face-value"), "SigninCap": &WAPCountInt64{Value: -3},
		"SigninFloor": &WAPCountInt64{Value: 4}, "CoinIncrease": legacy.TextFromString("coin-ratio"),
		"ExperienceIncrease": legacy.TextFromString("not-a-number"), "NewSigninTop": &WAPCountInt64{Value: 5},
		"StarSigninTop": &WAPCountInt64{Value: 6}, "FirstSigninCoin": &WAPCountInt64{Value: 7},
		"FirstSigninExperience": &WAPCountInt64{Value: 8}, "ALLFirstSigninCoin": &WAPCountInt64{Value: 9},
		"ALLFirstSigninExperience": &WAPCountInt64{Value: 10}, "ALLCoinIncrease": &WAPCountInt64{Value: 11},
		"Sitename": legacy.TextFromString("site-value"), "Greetings": legacy.TextFromString("greetings-value"),
		"DLLKEY": legacy.TextFromString("key-value"), "id": struct{}{}, "siteid": struct{}{},
	}}
	return NewWAPCounterDataset([]*WAPCounterRow{row, {Cells: map[string]any{"coin": struct{}{}}}}), row
}

func signinConfigSentinel() WAPSigninConfigModel {
	return WAPSigninConfigModel{
		ID: 42, SiteID: 43, Coin: -101, Experience: -102, SigninCap: -103, SigninFloor: -104,
		NewSigninTop: -105, StarSigninTop: -106, FirstSigninCoin: -107, FirstSigninExperience: -108,
		ALLFirstSigninCoin: -109, ALLFirstSigninExperience: -110, ALLCoinIncrease: -111,
		Face: legacy.TextFromString("old-face"), CoinIncrease: legacy.TextFromString("old-coin-ratio"),
		ExperienceIncrease: legacy.TextFromString("old-exp-ratio"), SiteName: legacy.TextFromString("old-site"),
		Greetings: legacy.TextFromString("old-greetings"), DLLKEY: legacy.TextFromString("old-key"),
	}
}

func signinConfigEvents(events []*WAPBBSListDatasetEvent, stage string) []*WAPBBSListDatasetEvent {
	var result []*WAPBBSListDatasetEvent
	for _, event := range events {
		if event.Stage == stage {
			result = append(result, event)
		}
	}
	return result
}

func TestWAPSigninConfigDatasetSequence(t *testing.T) {
	data, _ := signinConfigFixture()
	target := signinConfigSentinel()
	var events []*WAPBBSListDatasetEvent
	ok, err := MapWAPSigninConfigDatasetInto(&target, data, WAPSigninConfigDatasetOptions{
		Formatting: WAPCounterFormattingZhCN(), Observe: func(e *WAPBBSListDatasetEvent) error {
			if e.Completed {
				t.Fatal("observer was invoked after completion")
			}
			events = append(events, e)
			return nil
		},
	})
	if !ok || err != nil {
		t.Fatalf("map = %v, %v", ok, err)
	}
	want := WAPSigninConfigModel{
		ID: 42, SiteID: 43, Coin: math.MinInt64, Experience: math.MaxInt64, SigninCap: -3, SigninFloor: 4,
		NewSigninTop: 5, StarSigninTop: 6, FirstSigninCoin: 7, FirstSigninExperience: 8,
		ALLFirstSigninCoin: 9, ALLFirstSigninExperience: 10, ALLCoinIncrease: 11,
		Face: legacy.TextFromString("face-value"), CoinIncrease: legacy.TextFromString("coin-ratio"),
		ExperienceIncrease: legacy.TextFromString("not-a-number"), SiteName: legacy.TextFromString("site-value"),
		Greetings: legacy.TextFromString("greetings-value"), DLLKEY: legacy.TextFromString("key-value"),
	}
	if !reflect.DeepEqual(target, want) {
		t.Fatalf("target = %+v, want %+v", target, want)
	}
	wantStages := []string{"tables/", "table/", "rows/", "count/"}
	read := func(name string) {
		wantStages = append(wantStages, "tables/", "table/", "rows/", "row/"+name, "cell/"+name, "to-string/")
	}
	// Independent source-derived order; never use the implementation's field list.
	for _, field := range []struct {
		name   string
		number bool
	}{
		{"coin", true}, {"experience", true}, {"experience", true}, {"face", false},
		{"SigninCap", true}, {"SigninFloor", true}, {"CoinIncrease", false}, {"ExperienceIncrease", false},
		{"NewSigninTop", true}, {"StarSigninTop", true}, {"FirstSigninCoin", true},
		{"FirstSigninExperience", true}, {"ALLFirstSigninCoin", true}, {"ALLFirstSigninExperience", true},
		{"ALLCoinIncrease", true}, {"Sitename", false}, {"Greetings", false}, {"DLLKEY", false},
	} {
		read(field.name)
		if field.number {
			read(field.name)
			wantStages = append(wantStages, "parse-number/"+field.name, "set-number/"+field.name)
		} else {
			wantStages = append(wantStages, "set-text/"+field.name)
		}
	}
	var actual []string
	for _, e := range events {
		actual = append(actual, e.Stage+"/"+e.Name)
		if !e.Completed {
			t.Fatalf("successful event is incomplete: %+v", e)
		}
	}
	if !reflect.DeepEqual(actual, wantStages) || len(events) != 214 {
		t.Fatalf("event sequence mismatch: got %d, want %d", len(events), len(wantStages))
	}
	for stage, count := range map[string]int{"count": 1, "row": 30, "cell": 30, "to-string": 30, "parse-number": 12, "set-number": 12, "set-text": 6} {
		if got := len(signinConfigEvents(events, stage)); got != count {
			t.Fatalf("%s count = %d, want %d", stage, got, count)
		}
	}
}

func TestWAPSigninConfigDatasetEmptyNumbers(t *testing.T) {
	for _, name := range []string{"dbnull", "empty-text"} {
		t.Run(name, func(t *testing.T) {
			data, row := signinConfigFixture()
			for key := range row.Cells {
				if key == "id" || key == "siteid" {
					continue
				}
				if name == "dbnull" {
					row.Cells[key] = &WAPCountDBNull{}
				} else {
					row.Cells[key] = legacy.Text{}
				}
			}
			target, want := signinConfigSentinel(), signinConfigSentinel()
			want.Face, want.CoinIncrease, want.ExperienceIncrease = legacy.Text{}, legacy.Text{}, legacy.Text{}
			want.SiteName, want.Greetings, want.DLLKEY = legacy.Text{}, legacy.Text{}, legacy.Text{}
			var events []*WAPBBSListDatasetEvent
			ok, err := MapWAPSigninConfigDatasetInto(&target, data, WAPSigninConfigDatasetOptions{
				Observe: func(e *WAPBBSListDatasetEvent) error { events = append(events, e); return nil },
			})
			if !ok || err != nil || !reflect.DeepEqual(target, want) {
				t.Fatalf("map = %v, %v, target=%+v", ok, err, target)
			}
			for stage, count := range map[string]int{"count": 1, "cell": 18, "to-string": 18, "parse-number": 0, "set-number": 0, "set-text": 6} {
				if got := len(signinConfigEvents(events, stage)); got != count {
					t.Fatalf("%s count = %d, want %d", stage, got, count)
				}
			}
		})
	}
}

func TestWAPSigninConfigDatasetRepeatedExperience(t *testing.T) {
	for _, name := range []string{"overwrite", "skip-second", "fail-second"} {
		t.Run(name, func(t *testing.T) {
			data, row := signinConfigFixture()
			row.Cells["coin"], row.Cells["experience"] = legacy.TextFromString("7"), legacy.TextFromString("21")
			target := signinConfigSentinel()
			reads := 0
			var events []*WAPBBSListDatasetEvent
			ok, err := MapWAPSigninConfigDatasetInto(&target, data, WAPSigninConfigDatasetOptions{
				Formatting: WAPCounterFormattingZhCN(), Observe: func(e *WAPBBSListDatasetEvent) error {
					events = append(events, e)
					if e.Stage == "cell" && e.Name == "experience" {
						reads++
						if reads == 3 {
							switch name {
							case "overwrite":
								row.Cells["experience"] = legacy.TextFromString("22")
							case "skip-second":
								row.Cells["experience"] = legacy.Text{}
							case "fail-second":
								row.Cells["experience"] = legacy.TextFromString("bad")
							}
						}
					}
					return nil
				},
			})
			if target.Coin != 7 {
				t.Fatal("completed coin assignment was lost")
			}
			want := int64(21)
			if name == "overwrite" {
				want = 22
			}
			if target.Experience != want {
				t.Fatalf("experience = %d, want %d", target.Experience, want)
			}
			if name == "fail-second" {
				if ok || !errors.Is(err, legacy.ErrCLRFormat) || !reflect.DeepEqual(target.Face, legacy.TextFromString("old-face")) || target.SigninCap != -103 {
					t.Fatalf("failed second round did not preserve partial target: %v, %v, %+v", ok, err, target)
				}
				last := events[len(events)-1]
				if last.Stage != "parse-number" || last.Name != "experience" || last.Completed {
					t.Fatalf("events continued beyond failure: %+v", last)
				}
			} else if !ok || err != nil {
				t.Fatalf("map = %v, %v", ok, err)
			}
			wantReads := 4
			if name == "skip-second" {
				wantReads = 3
			}
			if reads != wantReads {
				t.Fatalf("experience reads = %d, want %d", reads, wantReads)
			}
			wantParses, wantSets := 2, 2
			if name == "skip-second" {
				wantParses, wantSets = 1, 1
			} else if name == "fail-second" {
				wantSets = 1
			}
			for stage, wantCount := range map[string]int{"parse-number": wantParses, "set-number": wantSets} {
				count := 0
				for _, event := range signinConfigEvents(events, stage) {
					if event.Name == "experience" {
						count++
					}
				}
				if count != wantCount {
					t.Fatalf("experience %s = %d, want %d", stage, count, wantCount)
				}
			}
		})
	}
}

func TestWAPSigninConfigDatasetFreshReads(t *testing.T) {
	for _, name := range []string{"cell", "rows", "tables", "rows-cleared"} {
		t.Run(name, func(t *testing.T) {
			data, row := signinConfigFixture()
			row.Cells["coin"] = legacy.TextFromString("1")
			target := signinConfigSentinel()
			reads := 0
			var events []*WAPBBSListDatasetEvent
			ok, err := MapWAPSigninConfigDatasetInto(&target, data, WAPSigninConfigDatasetOptions{
				Formatting: WAPCounterFormattingZhCN(), Observe: func(e *WAPBBSListDatasetEvent) error {
					events = append(events, e)
					if e.Stage == "to-string" {
						reads++
						if reads == 1 {
							fresh := &WAPCounterRow{Cells: make(map[string]any)}
							for k, v := range row.Cells {
								fresh.Cells[k] = v
							}
							fresh.Cells["coin"] = legacy.TextFromString("9")
							switch name {
							case "cell":
								row.Cells["coin"] = legacy.TextFromString("9")
							case "rows":
								data.Tables.Values[0].Rows = &WAPCounterRows{Values: []*WAPCounterRow{fresh}}
							case "tables":
								data.Tables = NewWAPCounterDataset([]*WAPCounterRow{fresh}).Tables
							case "rows-cleared":
								data.Tables.Values[0].Rows.Values = nil
							}
						}
					}
					return nil
				},
			})
			if len(signinConfigEvents(events, "count")) != 1 {
				t.Fatal("fresh expression introduced an extra Count")
			}
			strings := signinConfigEvents(events, "to-string")
			if len(strings) == 0 || !reflect.DeepEqual(strings[0].Text, legacy.TextFromString("1")) {
				t.Fatal("guard did not observe the original value")
			}
			if name == "rows-cleared" {
				if len(strings) != 1 {
					t.Fatal("cleared row was converted after the failed fresh read")
				}
				var index *WAPCounterDataIndexError
				if ok || !errors.As(err, &index) || index.Collection != "rows" || index.Index != 0 || target.Coin != -101 {
					t.Fatalf("cleared rows = %v, %v, target=%+v", ok, err, target)
				}
				last := events[len(events)-1]
				if last.Stage != "row" || last.Completed {
					t.Fatal("failure was swallowed or later work ran")
				}
			} else if !ok || err != nil || target.Coin != 9 {
				t.Fatalf("fresh read = %v, %v, coin=%d", ok, err, target.Coin)
			} else if len(strings) < 2 || !reflect.DeepEqual(strings[1].Text, legacy.TextFromString("9")) {
				t.Fatal("parse read did not observe the replacement value")
			}
		})
	}
}

func TestWAPSigninConfigDatasetContainers(t *testing.T) {
	for _, name := range []string{"nil-dataset", "nil-tables", "no-tables", "nil-table", "nil-rows", "zero-rows", "nil-row"} {
		t.Run(name, func(t *testing.T) {
			data, _ := signinConfigFixture()
			switch name {
			case "nil-dataset":
				data = nil
			case "nil-tables":
				data.Tables = nil
			case "no-tables":
				data.Tables.Values = nil
			case "nil-table":
				data.Tables.Values[0] = nil
			case "nil-rows":
				data.Tables.Values[0].Rows = nil
			case "zero-rows":
				data.Tables.Values[0].Rows.Values = nil
			case "nil-row":
				data.Tables.Values[0].Rows.Values[0] = nil
			}
			target, before := signinConfigSentinel(), signinConfigSentinel()
			var events []*WAPBBSListDatasetEvent
			ok, err := MapWAPSigninConfigDatasetInto(&target, data, WAPSigninConfigDatasetOptions{
				Formatting: WAPCounterFormattingZhCN(), Observe: func(e *WAPBBSListDatasetEvent) error { events = append(events, e); return nil },
			})
			if ok || !reflect.DeepEqual(target, before) {
				t.Fatal("container failure/no row mutated target")
			}
			if name == "zero-rows" {
				if err != nil || len(events) != 4 || len(signinConfigEvents(events, "cell")) != 0 {
					t.Fatalf("zero rows = %v, events=%d", err, len(events))
				}
			} else if name == "no-tables" {
				var index *WAPCounterDataIndexError
				if !errors.As(err, &index) || index.Collection != "tables" || index.Index != 0 {
					t.Fatalf("no tables = %v", err)
				}
			} else if !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatalf("nil container = %v", err)
			}
		})
	}
}

func TestWAPSigninConfigDatasetNulls(t *testing.T) {
	for _, name := range []string{"raw-null", "number-null", "null-then-value", "text-null"} {
		t.Run(name, func(t *testing.T) {
			data, row := signinConfigFixture()
			row.Cells["coin"] = legacy.Text(nil)
			if name == "raw-null" {
				row.Cells["coin"] = nil
			}
			if name == "text-null" {
				row.Cells["coin"], row.Cells["face"] = legacy.TextFromString("1"), legacy.Text(nil)
			}
			target := signinConfigSentinel()
			reads := 0
			var events []*WAPBBSListDatasetEvent
			ok, err := MapWAPSigninConfigDatasetInto(&target, data, WAPSigninConfigDatasetOptions{
				Formatting: WAPCounterFormattingZhCN(), Observe: func(e *WAPBBSListDatasetEvent) error {
					events = append(events, e)
					if e.Stage == "cell" && e.Name == "coin" {
						reads++
						if name == "null-then-value" && reads == 2 {
							row.Cells["coin"] = legacy.TextFromString("7")
						}
					}
					return nil
				},
			})
			switch name {
			case "raw-null":
				if ok || !errors.Is(err, legacy.ErrCLRNullString) || len(signinConfigEvents(events, "to-string")) != 0 || target.Coin != -101 {
					t.Fatalf("raw null = %v, %v", ok, err)
				}
			case "number-null":
				var null *WAPFcountSubMoneyFlagNullArgumentError
				if ok || !errors.As(err, &null) || reads != 2 || target.Coin != -101 || len(signinConfigEvents(events, "parse-number")) != 1 {
					t.Fatalf("ToString null = %v, %v, reads=%d", ok, err, reads)
				}
			case "null-then-value":
				if !ok || err != nil || reads != 2 || target.Coin != 7 {
					t.Fatalf("null guard then value = %v, %v, reads=%d", ok, err, reads)
				}
			case "text-null":
				if !ok || err != nil || target.Face != nil {
					t.Fatalf("direct text null = %v, %v, face=%v", ok, err, target.Face)
				}
			}
		})
	}
}

func TestWAPSigninConfigDatasetNumbers(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		want        int64
		err         error
	}{
		{"signed-space", " \t+42\r\n", 42, nil},
		{"whitespace", " \t\r\n", 0, legacy.ErrCLRFormat},
		{"decimal", "1.2", 0, legacy.ErrCLRFormat},
		{"overflow", "9223372036854775808", 0, legacy.ErrCLROverflow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, row := signinConfigFixture()
			row.Cells["SigninCap"] = legacy.TextFromString(tc.input)
			target := signinConfigSentinel()
			var events []*WAPBBSListDatasetEvent
			ok, err := MapWAPSigninConfigDatasetInto(&target, data, WAPSigninConfigDatasetOptions{
				Formatting: WAPCounterFormattingZhCN(), Observe: func(e *WAPBBSListDatasetEvent) error { events = append(events, e); return nil },
			})
			if tc.err == nil {
				if !ok || err != nil || target.SigninCap != tc.want {
					t.Fatalf("parse = %v, %v, cap=%d", ok, err, target.SigninCap)
				}
			} else {
				if ok || !errors.Is(err, tc.err) || target.SigninCap != -103 || target.SigninFloor != -104 || target.Coin != math.MinInt64 || target.Experience != math.MaxInt64 || !reflect.DeepEqual(target.Face, legacy.TextFromString("face-value")) {
					t.Fatalf("failure did not retain partial state: %v, %v, %+v", ok, err, target)
				}
				last := events[len(events)-1]
				if last.Stage != "parse-number" || last.Name != "SigninCap" || last.Completed {
					t.Fatalf("events continued after parse failure: %+v", last)
				}
			}
		})
	}
}

func TestWAPSigninConfigDatasetPartial(t *testing.T) {
	for _, name := range []string{"missing-face", "observer", "missing-parser", "nil-target"} {
		t.Run(name, func(t *testing.T) {
			data, row := signinConfigFixture()
			target, before := signinConfigSentinel(), signinConfigSentinel()
			var events []*WAPBBSListDatasetEvent
			injected := errors.New("test observer stops setter")
			options := WAPSigninConfigDatasetOptions{Formatting: WAPCounterFormattingZhCN(),
				Observe: func(e *WAPBBSListDatasetEvent) error {
					events = append(events, e)
					if name == "observer" && e.Stage == "set-text" && e.Name == "face" {
						return injected
					}
					return nil
				},
			}
			if name == "missing-face" {
				delete(row.Cells, "face")
			}
			if name == "missing-parser" {
				options.Formatting.ParseInt64 = nil
			}
			receiver := &target
			if name == "nil-target" {
				receiver = nil
			}
			ok, err := MapWAPSigninConfigDatasetInto(receiver, data, options)
			if ok || err == nil {
				t.Fatal("expected mapping failure")
			}
			switch name {
			case "missing-face":
				var column *WAPCounterDataColumnError
				if !errors.As(err, &column) || !reflect.DeepEqual(column.Name, legacy.TextFromString("face")) {
					t.Fatalf("missing column = %v", err)
				}
			case "observer":
				if err != injected {
					t.Fatalf("observer error replaced: %v", err)
				}
			case "missing-parser":
				if !errors.Is(err, ErrWAPSigninConfigMapperPending) || events[len(events)-1].Stage != "parse-number" || events[len(events)-1].Name != "coin" {
					t.Fatalf("missing parser = %v", err)
				}
			case "nil-target":
				if !errors.Is(err, legacy.ErrCLRNullString) || events[len(events)-1].Stage != "set-number" || events[len(events)-1].Name != "coin" {
					t.Fatalf("nil target = %v", err)
				}
			}
			if name == "missing-face" || name == "observer" {
				before.Coin, before.Experience = math.MinInt64, math.MaxInt64
			}
			if !reflect.DeepEqual(target, before) {
				t.Fatalf("partial target = %+v, want %+v", target, before)
			}
			if events[len(events)-1].Completed {
				t.Fatal("failed event was marked complete")
			}
		})
	}
}
