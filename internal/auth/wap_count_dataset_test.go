package auth

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

// Build inputs from captured CLR snapshots, not a duplicated profile generator.
func wapCountTypedFixtureData(t *testing.T, c wapCountCase) (*WAPCountDataset, bool) {
	t.Helper()
	var state struct {
		Dataset *struct {
			Tables []struct {
				Columns []string `json:"columns"`
				Rows    []struct {
					Cells []wapAllCountValue `json:"cells"`
				} `json:"rows"`
			} `json:"tables"`
		} `json:"dataset"`
	}
	if err := json.Unmarshal(c.Before, &state); err != nil {
		t.Fatal(err)
	}
	if state.Dataset == nil {
		return nil, true
	}
	data := &WAPCountDataset{Tables: &WAPCountTables{}}
	for _, source := range state.Dataset.Tables {
		for _, name := range source.Columns {
			switch name {
			case "vtoday", "vyestaday", "vtotal", "vmonth", "vweek":
			default:
				return nil, false // General culture-sensitive name lookup is not implemented.
			}
		}
		table := &WAPCountTable{Rows: &WAPCountRows{}}
		for _, input := range source.Rows {
			if len(input.Cells) != len(source.Columns) {
				t.Fatal("invalid captured GetCount row")
			}
			row := &WAPCountRow{Cells: map[string]any{}}
			for n, value := range input.Cells {
				var cell any
				switch value.Kind {
				case "System.DBNull":
					cell = &WAPCountDBNull{}
				case "System.String":
					cell = &WAPCountString{Value: value.Text}
				case "System.Int64":
					v, err := strconv.ParseInt(value.Scalar, 10, 64)
					if err != nil {
						t.Fatal(err)
					}
					cell = &WAPCountInt64{Value: v}
				default:
					return nil, false // Int32/custom test boxes are not real vcount storage.
				}
				row.Cells[source.Columns[n]] = cell
			}
			table.Rows.Values = append(table.Rows.Values, row)
		}
		data.Tables.Values = append(data.Tables.Values, table)
	}
	return data, true
}

func wapCountFixtureFormat(sign legacy.Text) WAPCountInt64Formatter {
	return func(value int64) (legacy.Text, error) {
		digits := strconv.FormatInt(value, 10)
		if value < 0 {
			return concatWAPGateText(sign, legacy.TextFromString(digits[1:])), nil
		}
		return legacy.TextFromString(digits), nil
	}
}

func TestWAPCountTypedOriginalShapesAndValues(t *testing.T) {
	cases, columns := 0, map[string]bool{}
	for _, c := range loadWAPCountFixture(t) {
		if c.FailAt != "" || c.Mutation != "" || (!strings.HasPrefix(c.Name, "data-") && !strings.HasPrefix(c.Name, "culture-")) {
			continue
		}
		data, supported := wapCountTypedFixtureData(t, c)
		if !supported {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			p := WAPCountDatasetSteps(wapCountFixtureFormat(c.NegativeSign))
			p.Connection = func() (any, error) { return nil, nil }
			p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) {
				if data == nil {
					return nil, nil
				}
				return data, nil
			}
			result, err := GetWAPCount(c.Kind, c.Site, p)
			var actual, expected string
			if err != nil {
				var clr interface{ CLRType() string }
				if !errors.As(err, &clr) {
					t.Fatal("typed adapter error has no CLR type", err)
				}
				actual = clr.CLRType()
			}
			if c.Exception != nil {
				expected = c.Exception.Type
			}
			if !reflect.DeepEqual(result, c.Result) || actual != expected {
				t.Fatal("typed GetCount differs from original Framework", result, c.Result, err, expected)
			}
		})
		cases++
		if c.Kind != nil && c.Exception == nil {
			columns[c.Kind.String()] = true
		}
	}
	for _, column := range []string{"vtoday", "vyestaday", "vtotal", "vmonth", "vweek"} {
		if !columns[column] {
			t.Fatal("missing typed original branch", column)
		}
	}
	if cases < 100 {
		t.Fatal("typed original GetCount scope was narrowed", cases)
	}
	t.Logf("%d captured original typed states compared; no SQL provider or general DataColumn lookup claim", cases)
}

type wapCountOwnerProbe struct {
	Query func(context.Context, int32, legacy.Text) (*WAPCountDataset, error)
}

func (p *wapCountOwnerProbe) QueryCount(ctx context.Context, command int32, source legacy.Text) (*WAPCountDataset, error) {
	return p.Query(ctx, command, source)
}
func (p *wapCountOwnerProbe) QueryCodeWEB(context.Context, legacy.Text) (*WAPTitleDataset, error) {
	panic("GetCount must not fall back to GetCodeWEB")
}

func TestWAPCountSavedConnectionOwnerAndReachedFormatter(t *testing.T) {
	fixtures := map[string]wapCountCase{}
	for _, c := range loadWAPCountFixture(t) {
		fixtures[c.Name] = c
	}
	initialCase, alternateCase := fixtures["data-vtoday-0"], fixtures["data-vtoday-2"]
	initialData, initialOK := wapCountTypedFixtureData(t, initialCase)
	alternateData, alternateOK := wapCountTypedFixtureData(t, alternateCase)
	if !initialOK || !alternateOK || initialData == nil || alternateData == nil {
		t.Fatal("saved-owner test original cases are missing")
	}
	initialReads, alternateReads, resolves := 0, 0, 0
	query := func(reads *int, data *WAPCountDataset) func(context.Context, int32, legacy.Text) (*WAPCountDataset, error) {
		return func(_ context.Context, command int32, source legacy.Text) (*WAPCountDataset, error) {
			*reads = *reads + 1
			if command != 1 || source.String() != "select top 1 vtoday,vyestaday,vtotal,vmonth,vweek from vcount where vuser='1000'" {
				t.Fatal("saved owner received different original command/SQL", command, source)
			}
			return data, nil
		}
	}
	initial := &wapCountOwnerProbe{Query: query(&initialReads, initialData)}
	alternate := &wapCountOwnerProbe{Query: query(&alternateReads, alternateData)}
	r := &WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "InstanceName" {
				return legacy.TextFromString("initial"), nil
			}
			return legacy.Text{}, nil
		},
		Connection: func(name legacy.Text) (WAPToolConnection, error) {
			resolves++
			if name.String() != "initial" {
				t.Fatal("GetCount re-resolved mutable InstanceName", name)
			}
			return initial, nil
		},
		Clock: func() (time.Time, error) { return time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai()), nil },
	}
	ctx := context.Background()
	check := func(expected wapCountCase) {
		t.Helper()
		got, err := r.GetCount(ctx, expected.Kind, expected.Site, wapCountFixtureFormat(expected.NegativeSign))
		if err != nil || !reflect.DeepEqual(got, expected.Result) {
			t.Fatal("cache GetCount differs from original typed result", got, expected.Result, err)
		}
	}
	check(initialCase)
	if err := r.SetInstanceName(legacy.TextFromString("changed")); err != nil {
		t.Fatal(err)
	}
	check(initialCase)
	if initialReads != 2 || alternateReads != 0 || resolves != 1 {
		t.Fatal("InstanceName changed saved GetCount owner", initialReads, alternateReads, resolves)
	}
	if err := r.SetConnectionHandle(alternate); err != nil {
		t.Fatal(err)
	}
	check(alternateCase)
	if initialReads != 2 || alternateReads != 1 || resolves != 1 {
		t.Fatal("explicit saved-owner replacement was not used", initialReads, alternateReads, resolves)
	}
	// Unknown types still query and count rows, but cannot reach missing formatting.
	unknown := fixtures["data-unknown-2"]
	got, err := r.GetCount(ctx, unknown.Kind, unknown.Site, nil)
	if err != nil || !reflect.DeepEqual(got, unknown.Result) || alternateReads != 2 {
		t.Fatal("unknown CountType reached unused formatter or skipped query", got, err, alternateReads)
	}
	if got, err := r.GetCount(ctx, alternateCase.Kind, alternateCase.Site, nil); got != nil || !errors.Is(err, ErrWAPCountPending) {
		t.Fatal("reached missing Int64 culture silently became a result", got, err)
	}
}
