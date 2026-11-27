package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func fcountFlagTypedOriginalProfile(profile int) (*WAPFcountSubMoneyFlagDataset, bool) {
	row := func(value any) *WAPFcountSubMoneyFlagRow {
		return &WAPFcountSubMoneyFlagRow{Cells: map[string]any{"SubMoneyFlag": value}}
	}
	text := func(value string) any { return &WAPCountString{Value: legacy.TextFromString(value)} }
	switch profile {
	case 0:
		return nil, true
	case 1:
		return &WAPFcountSubMoneyFlagDataset{Tables: &WAPFcountSubMoneyFlagTables{}}, true
	case 2:
		return NewWAPFcountSubMoneyFlagDataset(nil), true
	case 3:
		return NewWAPFcountSubMoneyFlagDataset([]*WAPFcountSubMoneyFlagRow{row(&WAPCountDBNull{})}), true
	case 4:
		return NewWAPFcountSubMoneyFlagDataset([]*WAPFcountSubMoneyFlagRow{row(text(""))}), true
	case 5:
		return NewWAPFcountSubMoneyFlagDataset([]*WAPFcountSubMoneyFlagRow{row(text("1"))}), true
	case 6:
		return NewWAPFcountSubMoneyFlagDataset([]*WAPFcountSubMoneyFlagRow{row(text("-1"))}), true
	case 13:
		return NewWAPFcountSubMoneyFlagDataset([]*WAPFcountSubMoneyFlagRow{row(text("first")), row(text("second"))}), true
	case 14:
		d := NewWAPFcountSubMoneyFlagDataset(nil)
		d.Tables.Values = append(d.Tables.Values, &WAPFcountSubMoneyFlagTable{Rows: &WAPFcountSubMoneyFlagRows{Values: []*WAPFcountSubMoneyFlagRow{row(text("second-table"))}}})
		return d, true
	case 16:
		return NewWAPFcountSubMoneyFlagDataset([]*WAPFcountSubMoneyFlagRow{row(&WAPCountString{Value: legacy.Text{'a', 0xd800, 0, 'b'}})}), true
	default:
		return nil, false
	}
}

func TestWAPFcountSubMoneyFlagTypedRealZhCNOriginalDomain(t *testing.T) {
	compared := 0
	for _, c := range loadFcountFlagOracle(t) {
		if c.Culture != 0 || c.FailAt != 0 || c.Mutation != "" {
			continue
		}
		data, supported := fcountFlagTypedOriginalProfile(c.Profile)
		if !supported {
			continue
		}
		compared++
		t.Run(c.Name, func(t *testing.T) {
			p := WAPFcountSubMoneyFlagDatasetSteps()
			p.ParseInt64, p.Int64Text = ParseWAPFcountSubMoneyFlagInt64ZhCN, legacy.FormatCLRMembershipInt64ZhCN
			p.Connection = func() (any, error) { return nil, nil }
			p.ExecuteDataset = func(any, int32, legacy.Text) (any, error) {
				if data == nil {
					return nil, nil
				}
				return data, nil
			}
			got, err := GetWAPFcountSubMoneyFlag(c.Site, c.User, c.IP, p)
			wantError := ""
			if c.Exception != nil {
				wantError = c.Exception.Type
			}
			if !reflect.DeepEqual(got, c.Result) || fcountFlagErrorType(err) != wantError {
				t.Fatal("typed dataset/real zh-CN original result differs", got, c.Result, err, wantError)
			}
		})
	}
	if compared != 84 {
		t.Fatal("typed original normal zh-CN domain incomplete", compared)
	}
}

func TestWAPFcountSubMoneyFlagTypedStrictColumnAndUnknownBoxes(t *testing.T) {
	p := WAPFcountSubMoneyFlagDatasetSteps()
	if _, err := p.Cell(&WAPFcountSubMoneyFlagRow{Cells: map[string]any{}}, legacy.TextFromString("SubMoneyFlag")); fcountFlagErrorType(err) != "System.ArgumentException" {
		t.Fatal("missing fixed column did not retain its original error", err)
	}
	if _, err := p.Cell(&WAPFcountSubMoneyFlagRow{Cells: map[string]any{"submoneyflag": &WAPCountDBNull{}}}, legacy.TextFromString("SubMoneyFlag")); !errors.Is(err, ErrWAPFcountSubMoneyFlagPending) {
		t.Fatal("general column casefold was invented", err)
	}
	if _, err := p.Cell(&WAPFcountSubMoneyFlagRow{Cells: map[string]any{"SubMoneyFlag": &WAPCountDBNull{}}}, legacy.TextFromString("submoneyflag")); !errors.Is(err, ErrWAPFcountSubMoneyFlagPending) {
		t.Fatal("non-original request column was accepted", err)
	}
	for _, v := range []any{&WAPCountInt64{Value: 1}, 1, "1", struct{}{}} {
		if _, err := p.ToString(v); !errors.Is(err, ErrWAPFcountSubMoneyFlagPending) {
			t.Fatal("non-storage box got fabricated ToString", v, err)
		}
	}
	if got, err := p.ToString(&WAPCountDBNull{}); err != nil || got == nil || len(got) != 0 {
		t.Fatal("DBNull did not return non-null empty string", got, err)
	}
	if _, err := p.Row(&WAPFcountSubMoneyFlagRows{}, 0); fcountFlagErrorType(err) != "System.IndexOutOfRangeException" {
		t.Fatal("empty row index was silently normalized", err)
	}
}

type fcountFlagOwnerProbe struct {
	query func(context.Context, int32, legacy.Text) (*WAPFcountSubMoneyFlagDataset, error)
}

func (p *fcountFlagOwnerProbe) QueryFcountSubMoneyFlag(ctx context.Context, command int32, source legacy.Text) (*WAPFcountSubMoneyFlagDataset, error) {
	return p.query(ctx, command, source)
}
func (*fcountFlagOwnerProbe) QueryCodeWEB(context.Context, legacy.Text) (*WAPTitleDataset, error) {
	panic("fcount flag must not query CodeWEB")
}

func TestWAPFcountSubMoneyFlagRuntimeSavedOwnerAndExplicitCulture(t *testing.T) {
	text := legacy.TextFromString
	ctx := context.WithValue(context.Background(), struct{}{}, "fcount-context")
	reads, alternateReads, resolves, parses, formats := 0, 0, 0, 0, 0
	initialData, _ := fcountFlagTypedOriginalProfile(5)
	alternateData, _ := fcountFlagTypedOriginalProfile(3)
	providerFailure := errors.New("controlled fcount flag provider failure")
	var alternateError error
	query := func(counter *int, data **WAPFcountSubMoneyFlagDataset, providerError *error) func(context.Context, int32, legacy.Text) (*WAPFcountSubMoneyFlagDataset, error) {
		return func(gotCtx context.Context, command int32, source legacy.Text) (*WAPFcountSubMoneyFlagDataset, error) {
			*counter++
			if gotCtx != ctx || command != 1 || source.String() != "select SubMoneyFlag from fcount where fip='a'b' and fuserid=7 and userid=8" {
				t.Fatal("saved owner received altered original SQL/context", command, source)
			}
			if providerError != nil && *providerError != nil {
				return nil, *providerError
			}
			return *data, nil
		}
	}
	initial := &fcountFlagOwnerProbe{query: query(&reads, &initialData, nil)}
	alternate := &fcountFlagOwnerProbe{query: query(&alternateReads, &alternateData, &alternateError)}
	r := &WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "InstanceName" {
				return text("initial"), nil
			}
			return legacy.Text{}, nil
		},
		Connection: func(name legacy.Text) (WAPToolConnection, error) {
			resolves++
			if name.String() != "initial" {
				t.Fatal("mutable InstanceName was re-resolved")
			}
			return initial, nil
		},
		Clock: func() (time.Time, error) { return time.Date(2026, 10, 31, 0, 0, 0, 0, legacy.Shanghai()), nil },
	}
	formatting := WAPFcountSubMoneyFlagSteps{
		ParseInt64:     func(value legacy.Text) (int64, error) { parses++; return ParseWAPFcountSubMoneyFlagInt64ZhCN(value) },
		Int64Text:      func(value int64) (legacy.Text, error) { formats++; return legacy.FormatCLRMembershipInt64ZhCN(value) },
		Connection:     func() (any, error) { panic("runtime must bind saved owner itself") },
		ObservedConcat: func(legacy.Text) error { panic("runtime only consumes the two supplied culture slots") },
	}
	get := func(p WAPFcountSubMoneyFlagSteps) (legacy.Text, error) {
		return r.GetFcountSubMoneyFlag(ctx, text(" +0007 "), text("008"), text("a'b"), p)
	}
	for i := 0; i < 2; i++ {
		if i == 1 {
			if err := r.SetInstanceName(text("changed")); err != nil {
				t.Fatal(err)
			}
		}
		got, err := get(formatting)
		if err != nil || got.String() != "1" {
			t.Fatal("saved owner original value changed", got, err)
		}
	}
	if reads != 2 || alternateReads != 0 || resolves != 1 || parses != 4 || formats != 4 {
		t.Fatal("runtime owner/parse/format evaluation changed", reads, alternateReads, resolves, parses, formats)
	}
	if err := r.SetConnectionHandle(alternate); err != nil {
		t.Fatal(err)
	}
	if got, err := get(formatting); err != nil || got == nil || len(got) != 0 || alternateReads != 1 {
		t.Fatal("explicit saved handle/DBNull result ignored", got, err)
	}
	alternateData = NewWAPFcountSubMoneyFlagDataset([]*WAPFcountSubMoneyFlagRow{{Cells: map[string]any{"SubMoneyFlag": &WAPCountInt64{Value: 1}}}})
	if got, err := get(formatting); got != nil || !errors.Is(err, ErrWAPFcountSubMoneyFlagPending) {
		t.Fatal("unknown provider box silently became output", got, err)
	}
	alternateError = providerFailure
	if got, err := get(formatting); got != nil || !errors.Is(err, providerFailure) {
		t.Fatal("provider error was swallowed", got, err)
	}
	uninitialized := &WAPCacheRuntime{}
	if _, err := uninitialized.GetFcountSubMoneyFlag(ctx, text("7"), text("8"), nil, WAPFcountSubMoneyFlagSteps{}); !errors.Is(err, ErrWAPFcountSubMoneyFlagPending) {
		t.Fatal("missing explicit parser initialized runtime", err)
	}
	if _, err := uninitialized.GetFcountSubMoneyFlag(ctx, text("7"), text("bad"), nil, WAPFcountSubMoneyFlagSteps{ParseInt64: ParseWAPFcountSubMoneyFlagInt64ZhCN}); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("bad user Parse reached formatting or runtime", err)
	}
	if _, err := uninitialized.GetFcountSubMoneyFlag(ctx, text("7"), text("8"), nil, WAPFcountSubMoneyFlagSteps{ParseInt64: ParseWAPFcountSubMoneyFlagInt64ZhCN}); !errors.Is(err, ErrWAPFcountSubMoneyFlagPending) {
		t.Fatal("missing explicit formatter reached saved owner", err)
	}
}
