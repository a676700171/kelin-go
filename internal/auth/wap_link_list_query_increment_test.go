package auth

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type linkListQueryProbe struct {
	scalar func(context.Context, int32, legacy.Text) (any, error)
	query  func(context.Context, int32, legacy.Text, []*WAPLinkListParameter) (*WAPLinkListDataset, error)
}

func (p *linkListQueryProbe) ScalarWAPLinkCount(c context.Context, kind int32, command legacy.Text) (any, error) {
	return p.scalar(c, kind, command)
}
func (p *linkListQueryProbe) QueryWAPLinkList(c context.Context, kind int32, command legacy.Text, parameters []*WAPLinkListParameter) (*WAPLinkListDataset, error) {
	return p.query(c, kind, command, parameters)
}

func linkListCountQueryOptions() WAPLinkListQueryOptions {
	return WAPLinkListQueryOptions{
		// Only the fixture's ASCII trim/decimal profile is exercised here.
		TrimEmpty:  func(v legacy.Text) (bool, error) { return strings.Trim(v.String(), " \t\r\n\v\f") == "", nil },
		ScalarText: WAPLinkListDatasetSteps(WAPCounterFormattingZhCN()).ToString,
		ParseInt32: func(v legacy.Text) (int32, error) {
			n, err := strconv.ParseInt(v.String(), 10, 32)
			return int32(n), err
		},
	}
}

func TestWAPLinkListQueryIncrement(t *testing.T) {
	ctx := context.Background()
	t.Run("count-raw-unicode", func(t *testing.T) {
		where := legacy.Text{32, 9, 'b', '=', '\'', 0xd800, 0x4e2d, '\'', 32}
		calls := 0
		d := &WAPLinkListDAL{Connection: &linkListQueryProbe{scalar: func(c context.Context, k int32, sql legacy.Text) (any, error) {
			calls++
			want := append(legacy.TextFromString("select count(*) FROM wap_link  where "), where...)
			if c != ctx || k != 1 || !reflect.DeepEqual(sql, want) {
				t.Fatal("Count raw UTF16 command changed", k, sql)
			}
			return &WAPCounterInt32{Value: 7}, nil
		}}}
		if n, err := d.GetListCount(ctx, where, linkListCountQueryOptions()); err != nil || n != 7 || calls != 1 {
			t.Fatal(n, calls, err)
		}
	})
	t.Run("count-empty-without-where", func(t *testing.T) {
		for _, where := range []legacy.Text{{}, legacy.TextFromString(" \t\r\n")} {
			d := &WAPLinkListDAL{Connection: &linkListQueryProbe{scalar: func(_ context.Context, k int32, sql legacy.Text) (any, error) {
				if k != 1 || sql.String() != "select count(*) FROM wap_link " {
					t.Fatal(sql)
				}
				return &WAPCounterInt32{}, nil
			}}}
			if n, err := d.GetListCount(ctx, where, linkListCountQueryOptions()); err != nil || n != 0 {
				t.Fatal(n, err)
			}
		}
	})
	t.Run("count-null-before-transport", func(t *testing.T) {
		o := linkListCountQueryOptions()
		o.TrimEmpty = func(legacy.Text) (bool, error) { t.Fatal("null reached trim dependency"); return false, nil }
		d := &WAPLinkListDAL{Connection: &linkListQueryProbe{scalar: func(context.Context, int32, legacy.Text) (any, error) {
			t.Fatal("null opened transport")
			return nil, nil
		}}}
		var stages []string
		o.Observe = func(e *WAPLinkListQueryEvent) error { stages = append(stages, e.Stage); return nil }
		if _, err := d.GetListCount(ctx, nil, o); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(stages, []string{"new-builder", "append", "append", "trim-empty"}) {
			t.Fatal(stages)
		}
	})
	t.Run("count-late-scalar-conversion", func(t *testing.T) {
		for _, scalar := range []any{nil, &WAPCountDBNull{}, &WAPCountInt64{Value: int64(math.MaxInt32) + 1}} {
			closed := false
			d := &WAPLinkListDAL{Connection: &linkListQueryProbe{scalar: func(context.Context, int32, legacy.Text) (any, error) { closed = true; return scalar, nil }}}
			o := linkListCountQueryOptions()
			text := o.ScalarText
			o.ScalarText = func(v any) (legacy.Text, error) {
				if !closed {
					t.Fatal("conversion precedes transport return")
				}
				return text(v)
			}
			if _, err := d.GetListCount(ctx, legacy.Text{}, o); err == nil || errors.Is(err, ErrWAPLinkPending) {
				t.Fatal("scalar conversion was normalized", err)
			}
		}
	})
	t.Run("count-transport-error-prefix", func(t *testing.T) {
		stop := errors.New("scalar transport failed")
		d := &WAPLinkListDAL{Connection: &linkListQueryProbe{scalar: func(context.Context, int32, legacy.Text) (any, error) { return &WAPCounterInt32{Value: 5}, stop }}}
		o := linkListCountQueryOptions()
		o.ScalarText = func(any) (legacy.Text, error) {
			t.Fatal("failed ExecuteScalar converted partial scalar")
			return nil, nil
		}
		if n, err := d.GetListCount(ctx, legacy.Text{}, o); n != 0 || err != stop {
			t.Fatal(n, err)
		}
	})
	t.Run("list-ten-typed-parameters", func(t *testing.T) {
		var events []*WAPLinkListQueryEvent
		o := WAPLinkListQueryOptions{Observe: func(e *WAPLinkListQueryEvent) error { events = append(events, e); return nil }}
		where := legacy.TextFromString("userid=1000 and book_classid=891")
		d := &WAPLinkListDAL{Connection: &linkListQueryProbe{query: func(c context.Context, k int32, sql legacy.Text, p []*WAPLinkListParameter) (*WAPLinkListDataset, error) {
			if c != ctx || k != 1 || sql.String() != WAPLinkListPageCommand || len(p) != 10 {
				t.Fatal(k, sql, p)
			}
			names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
			types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
			for i := range p {
				if p[i].Name.String() != names[i] || p[i].Type != types[i] {
					t.Fatal(i, p[i])
				}
			}
			if p[0].Value.(legacy.Text).String() != "wap_link_view" || p[1].Value.(legacy.Text).String() != "*" || p[2].Value.(legacy.Text).String() != "book_top desc,last_time" || p[3].Value.(legacy.Text) == nil || len(p[3].Value.(legacy.Text)) != 0 || p[4].Value.(*WAPCountInt64).Value != 23 || p[5].Value.(*WAPCountInt64).Value != 10 || p[6].Value.(*WAPCountInt64).Value != 3 || p[7].Value.(*WAPCounterInt32).Value != 0 || p[8].Value.(*WAPCounterInt32).Value != 1 || !reflect.DeepEqual(p[9].Value, where) {
				t.Fatal("typed box values changed", p)
			}
			return nil, nil
		}}}
		if data, err := d.GetList(ctx, 10, 3, where, legacy.TextFromString("*"), legacy.TextFromString("book_top desc,last_time"), 23, 1, o); data != nil || err != nil {
			t.Fatal(data, err)
		}
		var stages []string
		for _, e := range events {
			if !e.Completed {
				t.Fatal("uncompleted event", e)
			}
			stages = append(stages, e.Stage)
		}
		want := []string{"new-builder", "append", "new-parameters"}
		for i := 0; i < 10; i++ {
			want = append(want, "new-parameter")
		}
		for i := 0; i < 10; i++ {
			want = append(want, "set-value")
		}
		want = append(want, "builder-to-string", "execute-dataset")
		if !reflect.DeepEqual(stages, want) {
			t.Fatal(stages)
		}
	})
	t.Run("list-raw-null-and-unbounded-inputs", func(t *testing.T) {
		for _, text := range []legacy.Text{nil, {}, legacy.TextFromString(strings.Repeat("\u4e2d", 1100))} {
			d := &WAPLinkListDAL{Connection: &linkListQueryProbe{query: func(_ context.Context, _ int32, _ legacy.Text, p []*WAPLinkListParameter) (*WAPLinkListDataset, error) {
				for _, i := range []int{1, 2, 9} {
					if text == nil {
						if p[i].Value != nil {
							t.Fatal("null was changed to DBNull/empty early", p[i])
						}
					} else if !reflect.DeepEqual(p[i].Value, text) {
						t.Fatal("raw text truncated", i)
					}
				}
				if p[4].Value.(*WAPCountInt64).Value != math.MaxInt64 || p[5].Value.(*WAPCountInt64).Value != math.MinInt64 || p[6].Value.(*WAPCountInt64).Value != -1 || p[8].Value.(*WAPCounterInt32).Value != 2 {
					t.Fatal("early provider conversion/clamp")
				}
				return nil, nil
			}}}
			if _, err := d.GetList(ctx, math.MinInt64, -1, text, text, text, math.MaxInt64, 2, WAPLinkListQueryOptions{}); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Run("list-construction-failure-prefix", func(t *testing.T) {
		for failAt := 0; failAt < 25; failAt++ {
			stop := errors.New("construction stopped")
			var events []*WAPLinkListQueryEvent
			o := WAPLinkListQueryOptions{Observe: func(e *WAPLinkListQueryEvent) error {
				events = append(events, e)
				if len(events)-1 == failAt {
					return stop
				}
				return nil
			}}
			d := &WAPLinkListDAL{Connection: &linkListQueryProbe{query: func(context.Context, int32, legacy.Text, []*WAPLinkListParameter) (*WAPLinkListDataset, error) {
				t.Fatal("failure prefix reached transport", failAt)
				return nil, nil
			}}}
			if data, err := d.GetList(ctx, 1, 1, nil, nil, nil, 0, 0, o); data != nil || err != stop || len(events) != failAt+1 {
				t.Fatal(failAt, data, err)
			}
			for i, e := range events {
				if e.Completed != (i < failAt) {
					t.Fatal("event completion crossed error", failAt, i)
				}
			}
		}
	})
	t.Run("list-dataset-identity-no-map", func(t *testing.T) {
		for _, data := range []*WAPLinkListDataset{nil, {}, NewWAPCounterDataset([]*WAPCounterRow{nil})} {
			d := &WAPLinkListDAL{Connection: &linkListQueryProbe{query: func(context.Context, int32, legacy.Text, []*WAPLinkListParameter) (*WAPLinkListDataset, error) {
				return data, nil
			}}}
			if got, err := d.GetList(ctx, 0, 0, nil, nil, nil, 0, 0, WAPLinkListQueryOptions{}); got != data || err != nil {
				t.Fatal("raw dataset mapped or normalized", got, err)
			}
		}
		stop := errors.New("Fill failed")
		d := &WAPLinkListDAL{Connection: &linkListQueryProbe{query: func(context.Context, int32, legacy.Text, []*WAPLinkListParameter) (*WAPLinkListDataset, error) {
			return &WAPLinkListDataset{}, stop
		}}}
		if got, err := d.GetList(ctx, 10, 1, nil, nil, nil, 0, 0, WAPLinkListQueryOptions{}); got != nil || err != stop {
			t.Fatal(got, err)
		}
	})
	t.Run("missing-dependencies-lazy", func(t *testing.T) {
		var d *WAPLinkListDAL
		if _, err := d.GetListCount(ctx, nil, WAPLinkListQueryOptions{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if _, err := d.GetList(ctx, 1, 1, nil, nil, nil, 0, 0, WAPLinkListQueryOptions{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		d = &WAPLinkListDAL{}
		if _, err := d.GetListCount(ctx, nil, WAPLinkListQueryOptions{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if _, err := d.GetListCount(ctx, legacy.Text{}, WAPLinkListQueryOptions{}); !errors.Is(err, ErrWAPLinkPending) {
			t.Fatal(err)
		}
		if _, err := d.GetList(ctx, 1, 1, nil, nil, nil, 0, 0, WAPLinkListQueryOptions{}); !errors.Is(err, ErrWAPLinkPending) {
			t.Fatal(err)
		}
		var probe *linkListQueryProbe
		d.Connection = probe
		if _, err := d.GetList(ctx, 1, 1, nil, nil, nil, 0, 0, WAPLinkListQueryOptions{}); !errors.Is(err, ErrWAPLinkPending) {
			t.Fatal("typed null transport", err)
		}
	})
}
