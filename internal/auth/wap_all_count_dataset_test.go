package auth

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

// The immutable fixture supplies actual zh-CN Int64/DBNull results. This does
// not prove a production CurrentCulture binding or general DataSet behavior.
func TestWAPAllCountTypedOriginalInt64AndDBNull(t *testing.T) {
	fixture := loadWAPAllCountFixture(t)
	cases := 0
	for _, c := range fixture.Cases {
		if c.Name != "dbnull" && !strings.HasPrefix(c.Name, "int64-") {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			var value *int64
			if c.Name != "dbnull" {
				n, err := strconv.ParseInt(strings.TrimPrefix(c.Name, "int64-"), 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				value = &n
			}
			data := NewWAPAllCountDataset(value)
			owner := &struct{}{}
			formatCalls := 0
			p := WAPAllCountDatasetSteps(func(n int64) (legacy.Text, error) {
				formatCalls++
				return legacy.TextFromString(strconv.FormatInt(n, 10)), nil
			})
			p.Connection = func() (any, error) { return owner, nil }
			p.ExecuteDataset = func(conn any, command int32, source legacy.Text) (any, error) {
				if conn != owner || command != 1 || !reflect.DeepEqual(source, fixture.SQL) {
					t.Fatal("original execution boundary differs")
				}
				return data, nil
			}
			result, err := GetWAPAllCount(p)
			wantCalls := 1
			if value == nil {
				wantCalls = 0
			}
			if err != nil || !reflect.DeepEqual(result, c.Result) || formatCalls != wantCalls {
				t.Fatal("typed Int64/DBNull differs from original", result, c.Result, err, formatCalls)
			}
		})
		cases++
	}
	if cases != 7 {
		t.Fatal("original typed SUM result coverage changed", cases)
	}
}

func TestWAPAllCountTypedRepeatedReadsAndDelayedFormatting(t *testing.T) {
	initial := int64(7)
	data := NewWAPAllCountDataset(&initial)
	other := int64(909)
	second := NewWAPAllCountDataset(&other).Tables.Values[0]
	loadedCell := second.Rows.Values[0].MM
	formatCalls := 0
	p := WAPAllCountDatasetSteps(func(value int64) (legacy.Text, error) {
		formatCalls++
		if value != other {
			t.Fatal("formatter did not receive the loaded boxed value", value)
		}
		return legacy.TextFromString("formatted-late"), nil
	})
	p.Connection = func() (any, error) { return nil, nil }
	p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) { return data, nil }
	count := p.Count
	p.Count = func(v any) (int32, error) {
		n, err := count(v)
		data.Tables.Values[0] = second
		return n, err
	}
	cell := p.Cell
	p.Cell = func(v any, name legacy.Text) (any, error) {
		result, err := cell(v, name)
		if result != loadedCell || formatCalls != 0 {
			t.Fatal("cell read used cached table or formatted early")
		}
		second.Rows.Values[0].MM = &WAPAllCountInt64{Value: -1}
		return result, err
	}
	result, err := GetWAPAllCount(p)
	if err != nil || !reflect.DeepEqual(result, legacy.TextFromString("formatted-late")) || formatCalls != 1 || second.Rows.Values[0].MM == loadedCell {
		t.Fatal("repeated read/cell identity/late formatter differs", result, err, formatCalls)
	}
}

func TestWAPAllCountTypedReachedFailures(t *testing.T) {
	p := WAPAllCountDatasetSteps(nil)
	if result, err := p.ToString(&WAPAllCountDBNull{}); err != nil || result == nil || len(result) != 0 {
		t.Fatal("DBNull reached unused formatter or returned null", result, err)
	}
	if _, err := p.ToString(&WAPAllCountInt64{Value: math.MinInt64}); !errors.Is(err, ErrWAPAllCountPending) {
		t.Fatal("missing CurrentCulture formatter was silently assumed", err)
	}
	if _, err := p.ToString("9223372036854775808"); !errors.Is(err, ErrWAPAllCountPending) {
		t.Fatal("widened/preformatted value was accepted", err)
	}
	if _, err := p.Cell(&WAPAllCountRow{}, legacy.TextFromString("MM")); !errors.Is(err, ErrWAPAllCountPending) {
		t.Fatal("unsupported culture-sensitive column lookup was invented", err)
	}
	_, err := p.Table(&WAPAllCountTables{}, 0)
	var index *WAPAllCountDataIndexError
	if !errors.As(err, &index) || index.CLRType() != "System.IndexOutOfRangeException" {
		t.Fatal("zero tables were treated as zero rows", err)
	}
	failure := errors.New("number format boundary failed")
	p = WAPAllCountDatasetSteps(func(int64) (legacy.Text, error) { return nil, failure })
	if result, err := p.ToString(&WAPAllCountInt64{Value: 1}); result != nil || err != failure {
		t.Fatal("formatter failure was wrapped or swallowed", result, err)
	}
}

type wapAllCountTestConnection struct {
	query func(context.Context, int32, legacy.Text) (*WAPAllCountDataset, error)
}

func (*wapAllCountTestConnection) QueryCodeWEB(context.Context, legacy.Text) (*WAPTitleDataset, error) {
	return nil, errors.New("unexpected CodeWEB call")
}
func (c *wapAllCountTestConnection) QueryAllCount(ctx context.Context, command int32, source legacy.Text) (*WAPAllCountDataset, error) {
	return c.query(ctx, command, source)
}

func TestWAPAllCountSavedOwnerAndReachedInitialization(t *testing.T) {
	firstCalls, secondCalls, providerCalls, configCalls := 0, 0, 0, 0
	value := int64(748)
	first := &wapAllCountTestConnection{query: func(context.Context, int32, legacy.Text) (*WAPAllCountDataset, error) {
		firstCalls++
		return NewWAPAllCountDataset(&value), nil
	}}
	second := &wapAllCountTestConnection{query: func(_ context.Context, command int32, source legacy.Text) (*WAPAllCountDataset, error) {
		secondCalls++
		if command != 1 || !reflect.DeepEqual(source, legacy.TextFromString("select  sum(vtotal) as mm  from vcount")) {
			t.Fatal("saved owner did not receive exact original SQL/command")
		}
		return nil, nil
	}}
	r := &WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			configCalls++
			if reflect.DeepEqual(name, legacy.TextFromString("InstanceName")) {
				return legacy.TextFromString("initial"), nil
			}
			return legacy.Text{}, nil
		},
		Connection: func(name legacy.Text) (WAPToolConnection, error) {
			providerCalls++
			if !reflect.DeepEqual(name, legacy.TextFromString("initial")) {
				t.Fatal("mutable InstanceName re-resolved connection")
			}
			return first, nil
		},
		Clock: func() (time.Time, error) { return time.Date(2026, 10, 30, 0, 0, 0, 0, legacy.Shanghai()), nil },
	}
	if configCalls != 0 || providerCalls != 0 {
		t.Fatal("test unexpectedly initialized runtime before reached leaf")
	}
	format := func(n int64) (legacy.Text, error) { return legacy.TextFromString(strconv.FormatInt(n, 10)), nil }
	if result, err := r.GetAllCount(context.Background(), format); err != nil || !reflect.DeepEqual(result, legacy.TextFromString("748")) {
		t.Fatal("cold reached saved connection failed", result, err)
	}
	if err := r.SetInstanceName(legacy.TextFromString("changed-css")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.GetAllCount(context.Background(), format); err != nil || firstCalls != 2 || providerCalls != 1 || configCalls != 6 {
		t.Fatal("InstanceName mutation changed saved owner", err, firstCalls, providerCalls, configCalls)
	}
	if err := r.SetConnectionHandle(second); err != nil {
		t.Fatal(err)
	}
	if result, err := r.GetAllCount(context.Background(), nil); err != nil || !reflect.DeepEqual(result, legacy.TextFromString("0")) || secondCalls != 1 {
		t.Fatal("null DataSet from replaced owner was not normalized", result, err, secondCalls)
	}
}
