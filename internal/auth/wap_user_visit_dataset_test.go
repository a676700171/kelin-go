package auth

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type userVisitDatasetTestConnection struct {
	query func(context.Context, int32, legacy.Text, []*WAPUserVisitParameter) (*WAPUserVisitDataset, error)
	exec  func(context.Context, legacy.Text) (int32, error)
}

func (c *userVisitDatasetTestConnection) QueryWAPUserVisit(ctx context.Context, command int32, sql legacy.Text, params []*WAPUserVisitParameter) (*WAPUserVisitDataset, error) {
	return c.query(ctx, command, sql, params)
}

func (c *userVisitDatasetTestConnection) ExecuteWAPUserVisitQuery(ctx context.Context, sql legacy.Text) (int32, error) {
	return c.exec(ctx, sql)
}

func TestWAPUserVisitTypedDatasetParametersRemainRawUntilProvider(t *testing.T) {
	text := legacy.TextFromString
	site, user, ip := legacy.Text(nil), legacy.Text{}, legacy.Text{0xd800, 0, 'x'}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	provider := &userVisitDatasetTestConnection{}
	calls := 0
	provider.query = func(gotCtx context.Context, command int32, sql legacy.Text, params []*WAPUserVisitParameter) (*WAPUserVisitDataset, error) {
		calls++
		if gotCtx != ctx || command != 1 || !reflect.DeepEqual(sql, text("select  top 1 fid  from fcount where fip=@ip and fuserid=@siteid and userid=@userid")) {
			t.Fatal("saved context or source query changed")
		}
		if len(params) != 3 {
			t.Fatal("parameter count changed")
		}
		for i, want := range []struct {
			name  string
			typ   int32
			value legacy.Text
		}{{"@ip", 12, ip}, {"@siteid", 0, site}, {"@userid", 0, user}} {
			p := params[i]
			if p == nil || p.Name.String() != want.name || p.Type != want.typ || !reflect.DeepEqual(p.Value, want.value) || p.AttachedNull {
				t.Fatal("typed parameters were reordered, coerced or attached before provider", i, p)
			}
		}
		// No fid is supplied: IsLogin must only inspect the returned row count.
		return NewWAPUserVisitDataset([]*WAPUserVisitRow{{}, {}}), nil
	}
	p := WAPUserVisitDatasetSteps(ctx, provider)
	p.Row = func(any, int32) (any, error) { t.Fatal("isLogin selected a row"); return nil, nil }
	p.Cell = func(any, legacy.Text) (any, error) { t.Fatal("isLogin selected fid"); return nil, nil }
	if value, err := IsLoginWAPUserDAL(site, user, ip, p); !value || err != nil || calls != 1 {
		t.Fatal("typed isLogin failed", value, err, calls)
	}
	parameter, err := p.NewParameter(text("@siteid"), 0)
	if err != nil {
		t.Fatal(err)
	}
	parameter.(*WAPUserVisitParameter).AttachedNull = true
	if err := p.SetValue(parameter, user); err != nil || parameter.(*WAPUserVisitParameter).Value == nil || parameter.(*WAPUserVisitParameter).AttachedNull {
		t.Fatal("Value assignment conflated empty with null or retained old attachment", err)
	}
}

func TestWAPUserVisitTypedDatasetInt32DBNullAndRepeatedGetters(t *testing.T) {
	for _, tc := range []struct {
		name        string
		box         any
		value       int64
		formatError bool
	}{
		{"min", &WAPCounterInt32{Value: math.MinInt32}, math.MinInt32, false},
		{"zero", &WAPCounterInt32{}, 0, false},
		{"max", &WAPCounterInt32{Value: math.MaxInt32}, math.MaxInt32, false},
		{"dbnull", &WAPCountDBNull{}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &userVisitDatasetTestConnection{query: func(context.Context, int32, legacy.Text, []*WAPUserVisitParameter) (*WAPUserVisitDataset, error) {
				return NewWAPUserVisitDataset([]*WAPUserVisitRow{{Cells: map[string]any{"n": tc.box}}}), nil
			}}
			p := WAPUserVisitDatasetSteps(context.Background(), provider)
			tables, table, rows := p.Tables, p.Table, p.Rows
			counts := [3]int{}
			p.Tables = func(v any) (any, error) { counts[0]++; return tables(v) }
			p.Table = func(v any, i int32) (any, error) { counts[1]++; return table(v, i) }
			p.Rows = func(v any) (any, error) { counts[2]++; return rows(v) }
			value, err := UserActionTimeWAPUserDAL(nil, nil, nil, legacy.TextFromString("n"), p)
			if counts != [3]int{2, 2, 2} {
				t.Fatal("positive Count reused cached table/rows", counts)
			}
			if tc.formatError {
				if !errors.Is(err, legacy.ErrCLRFormat) {
					t.Fatal("DBNull was not empty text followed by Parse failure", err)
				}
			} else if err != nil || value != tc.value {
				t.Fatal("boxed Int32 value changed", value, err)
			}
		})
	}
}

func TestWAPUserVisitTypedDatasetSavedProviderAndContextIsolation(t *testing.T) {
	type contextKey struct{}
	ctxA, ctxB := context.WithValue(context.Background(), contextKey{}, "A"), context.WithValue(context.Background(), contextKey{}, "B")
	for _, tc := range []struct {
		ctx   context.Context
		value int32
	}{{ctxA, -5}, {ctxB, 17}} {
		provider := &userVisitDatasetTestConnection{}
		provider.query = func(ctx context.Context, _ int32, _ legacy.Text, _ []*WAPUserVisitParameter) (*WAPUserVisitDataset, error) {
			if ctx != tc.ctx {
				t.Fatal("query used another request context")
			}
			return NewWAPUserVisitDataset([]*WAPUserVisitRow{{Cells: map[string]any{"n": &WAPCounterInt32{Value: tc.value}}}}), nil
		}
		provider.exec = func(ctx context.Context, sql legacy.Text) (int32, error) {
			if ctx != tc.ctx || sql != nil {
				t.Fatal("write context or nullable SQL changed")
			}
			return tc.value, nil
		}
		p := WAPUserVisitDatasetSteps(tc.ctx, provider)
		if saved, err := p.Connection(); saved != provider || err != nil {
			t.Fatal("saved provider replaced", err)
		}
		if value, err := UserActionTimeWAPUserDAL(nil, nil, nil, legacy.TextFromString("n"), p); value != int64(tc.value) || err != nil {
			t.Fatal(value, err)
		}
		if value, err := UpdateSQLWAPUserDAL(nil, p); value != int64(tc.value) || err != nil {
			t.Fatal(value, err)
		}
	}
	for _, unit := range []legacy.Text{nil, {}, legacy.TextFromString("N"), legacy.TextFromString("SS"), legacy.TextFromString("ss\x00")} {
		// A missing provider must not be required by the DAL's unknown-unit rule.
		if value, err := UserActionTimeWAPUserDAL(nil, nil, nil, unit, WAPUserVisitDatasetSteps(ctxA, nil)); value != 0 || err != nil {
			t.Fatal(value, err)
		}
	}
}

func TestWAPUserVisitTypedDatasetNullMissingAndShapeErrors(t *testing.T) {
	p := WAPUserVisitDatasetSteps(context.Background(), nil)
	for _, newParam := range []struct {
		name string
		typ  int32
	}{{"@siteid", 12}, {"@ip", 0}, {"@other", 0}} {
		if _, err := p.NewParameter(legacy.TextFromString(newParam.name), newParam.typ); !errors.Is(err, ErrWAPUserVisitDALPending) {
			t.Fatal("unknown parameter shape accepted", err)
		}
	}
	var param *WAPUserVisitParameter
	if err := p.SetValue(param, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := p.SetValue("wrong", nil); !errors.Is(err, ErrWAPUserVisitDALPending) {
		t.Fatal(err)
	}
	var data *WAPUserVisitDataset
	if _, err := p.Tables(data); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := p.Tables("wrong"); !errors.Is(err, ErrWAPUserVisitDALPending) {
		t.Fatal(err)
	}
	for _, index := range []int32{-1, 0, 1} {
		_, err := p.Table(&WAPUserVisitTables{}, index)
		var bounds *WAPCounterDataIndexError
		if !errors.As(err, &bounds) {
			t.Fatal("missing table bounds error", err)
		}
	}
	_, err := p.Cell(&WAPUserVisitRow{Cells: map[string]any{}}, legacy.TextFromString("n"))
	var column *WAPCounterDataColumnError
	if !errors.As(err, &column) {
		t.Fatal("missing n column was not original column error", err)
	}
	if _, err := p.Cell(&WAPUserVisitRow{}, legacy.TextFromString("fid")); !errors.Is(err, ErrWAPUserVisitDALPending) {
		t.Fatal("unobserved fid winner was fabricated", err)
	}
	if _, err := IsLoginWAPUserDAL(nil, nil, nil, p); !errors.Is(err, ErrWAPUserVisitDALPending) {
		t.Fatal("missing provider was not pending", err)
	}
	provider := &userVisitDatasetTestConnection{query: func(context.Context, int32, legacy.Text, []*WAPUserVisitParameter) (*WAPUserVisitDataset, error) {
		return nil, nil
	}}
	if _, err := IsLoginWAPUserDAL(nil, nil, nil, WAPUserVisitDatasetSteps(context.Background(), provider)); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil dataset became empty success", err)
	}
}
