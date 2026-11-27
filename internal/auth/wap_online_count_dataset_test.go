package auth

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func buildWAPOnlineCountTypedTestData(profile int) *WAPOnlineCountDataset {
	if profile == 6 {
		return nil
	}
	value := int32(3)
	if profile == 1 {
		return NewWAPOnlineCountDataset(nil)
	}
	switch profile {
	case 2:
		value = 0
	case 3:
		value = 2147483647
	case 4:
		value = -2147483648
	case 5:
		value = -1
	}
	data := NewWAPOnlineCountDataset(&value)
	switch profile {
	case 7:
		data.Tables.Values = nil
	case 8:
		data.Tables.Values[0].Rows.Values = nil
	case 9:
		data.Tables.Values[0].Rows.Values[0].Cells = nil
	case 12:
		data.Tables.Values[0].Rows.Values = append(data.Tables.Values[0].Rows.Values, &WAPOnlineCountRow{Cells: []any{&WAPOnlineCountInt32{Value: 909}}})
	case 13:
		data.Tables.Values[0].Rows.Values = nil
		other := int32(909)
		data.Tables.Values = append(data.Tables.Values, NewWAPOnlineCountDataset(&other).Tables.Values[0])
	}
	return data
}

// Actual Framework results decide these expectations. Only the real COUNT
// Int32/DBNull/ordinal shape is covered, not widened/provider/custom cells.
func TestWAPOnlineCountTypedOriginalCountAndOrdinalShape(t *testing.T) {
	cases := 0
	for _, c := range loadWAPOnlineCountFixture(t) {
		if !strings.HasPrefix(c.Name, "data-0-") {
			continue
		}
		profile, err := strconv.Atoi(strings.TrimPrefix(c.Name, "data-0-"))
		if err != nil {
			t.Fatal(err)
		}
		if profile == 10 || profile == 11 || profile == 14 || profile == 15 {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			data := buildWAPOnlineCountTypedTestData(profile)
			p := WAPOnlineCountDatasetSteps(func(value int32) (legacy.Text, error) {
				digits := strconv.FormatInt(int64(value), 10)
				if value < 0 {
					return append(append(legacy.Text{}, c.NegativeSign...), legacy.TextFromString(digits[1:])...), nil
				}
				return legacy.TextFromString(digits), nil
			})
			p.Connection = func() (any, error) { return nil, nil }
			p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) {
				if data == nil {
					return nil, nil
				}
				return data, nil
			}
			result, err := GetWAPOnlineCount(c.Kind, c.Site, p)
			var kind *string
			if err != nil {
				var clr interface{ CLRType() string }
				if errors.As(err, &clr) {
					name := clr.CLRType()
					kind = &name
				}
			}
			var expected *string
			if c.Exception != nil {
				expected = &c.Exception.Type
			}
			if !reflect.DeepEqual(result, c.Result) || !reflect.DeepEqual(kind, expected) {
				t.Fatal("actual original ordinal DataSet shape differs", result, c.Result, err, expected)
			}
		})
		cases++
	}
	if cases != 12 {
		t.Fatal("typed original OnlineCount shape scope changed", cases)
	}
}

func TestWAPOnlineCountTypedRepeatedReadsAndLateToString(t *testing.T) {
	value, other := int32(3), int32(909)
	data := NewWAPOnlineCountDataset(&value)
	second := NewWAPOnlineCountDataset(&other).Tables.Values[0]
	loaded := second.Rows.Values[0].Cells[0]
	formats := 0
	p := WAPOnlineCountDatasetSteps(func(value int32) (legacy.Text, error) {
		formats++
		if value != other {
			t.Fatal("wrong boxed value")
		}
		return legacy.TextFromString("909"), nil
	})
	p.Connection = func() (any, error) { return nil, nil }
	p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) { return data, nil }
	count := p.Count
	p.Count = func(v any) (int32, error) { n, err := count(v); data.Tables.Values[0] = second; return n, err }
	cell := p.Cell
	p.Cell = func(v any, index int32) (any, error) {
		result, err := cell(v, index)
		if result != loaded || index != 0 || formats != 0 {
			t.Fatal("cached collections, named lookup or early formatting")
		}
		second.Rows.Values[0].Cells[0] = &WAPOnlineCountInt32{Value: -1}
		return result, err
	}
	if result, err := GetWAPOnlineCount(legacy.TextFromString("0"), legacy.TextFromString("1000"), p); err != nil || !reflect.DeepEqual(result, legacy.TextFromString("909")) || formats != 1 || second.Rows.Values[0].Cells[0] == loaded {
		t.Fatal("repeated-read/loaded-cell reference/late ToString differs", result, err, formats)
	}
	if _, err := FormatWAPOnlineCountInt32Nonnegative(-1); !errors.Is(err, ErrWAPOnlineCountPending) {
		t.Fatal("negative default formatter silently chose a culture", err)
	}
	if _, err := WAPOnlineCountDatasetSteps(nil).ToString(&WAPOnlineCountDBNull{}); err != nil {
		t.Fatal("DBNull reached unused formatter", err)
	}
	if _, err := WAPOnlineCountDatasetSteps(FormatWAPOnlineCountInt32Nonnegative).ToString(int64(2147483648)); !errors.Is(err, ErrWAPOnlineCountPending) {
		t.Fatal("widened BIGINT escaped typed COUNT boundary", err)
	}
}

type wapOnlineCountTestConnection struct {
	query func(context.Context, int32, legacy.Text) (*WAPOnlineCountDataset, error)
}

func (*wapOnlineCountTestConnection) QueryCodeWEB(context.Context, legacy.Text) (*WAPTitleDataset, error) {
	return nil, errors.New("unexpected CodeWEB")
}
func (c *wapOnlineCountTestConnection) QueryOnlineCount(ctx context.Context, command int32, source legacy.Text) (*WAPOnlineCountDataset, error) {
	return c.query(ctx, command, source)
}

func TestWAPOnlineCountSavedOwnerAndNoEarlyInitialization(t *testing.T) {
	provider, queries := 0, 0
	value := int32(3)
	owner := &wapOnlineCountTestConnection{query: func(_ context.Context, command int32, source legacy.Text) (*WAPOnlineCountDataset, error) {
		queries++
		if command != 1 || !reflect.DeepEqual(source, legacy.TextFromString("select  count(fid)  from fcount where  fuserid='1000' ")) {
			t.Fatal("saved owner SQL changed")
		}
		return NewWAPOnlineCountDataset(&value), nil
	}}
	r := &WAPCacheRuntime{
		Config:     func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil },
		Connection: func(legacy.Text) (WAPToolConnection, error) { provider++; return owner, nil },
		Clock:      func() (time.Time, error) { return time.Date(2000, 1, 2, 3, 4, 5, 0, legacy.Shanghai()), nil },
	}
	if provider != 0 {
		t.Fatal("connection eagerly initialized")
	}
	kind, site := legacy.TextFromString("0"), legacy.TextFromString("1000")
	if result, err := r.GetOnlineCount(context.Background(), kind, site); err != nil || !reflect.DeepEqual(result, legacy.TextFromString("3")) {
		t.Fatal(result, err)
	}
	if err := r.SetInstanceName(legacy.TextFromString("changed-css")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.GetOnlineCount(context.Background(), kind, site); err != nil || provider != 1 || queries != 2 {
		t.Fatal("mutable InstanceName re-resolved saved connection", err, provider, queries)
	}
}
