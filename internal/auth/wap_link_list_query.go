package auth

import (
	"context"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

const WAPLinkListPageCommand = "exec UP_GetRecordByPageOrder @tblName,@fldName,@OrderfldName,@StatfldName,@TotalCount,@PageSize,@PageIndex,@IsReCount,@OrderType,@strWhere"

// These are unconverted SqlParameter values. The transport must Open before
// provider coercion; this layer neither converts Int64 to Int32 nor pages SQL.
type WAPLinkListParameter struct {
	Name  legacy.Text
	Type  int32
	Value any
}

type WAPLinkListQueryConnection interface {
	QueryWAPLinkList(context.Context, int32, legacy.Text, []*WAPLinkListParameter) (*WAPLinkListDataset, error)
}

type WAPLinkCountQueryConnection interface {
	ScalarWAPLinkCount(context.Context, int32, legacy.Text) (any, error)
}

type WAPLinkListQueryEvent struct {
	Stage     string
	Index     int
	Text      legacy.Text
	Parameter *WAPLinkListParameter
	Completed bool
}

type WAPLinkListQueryOptions struct {
	Observe    func(*WAPLinkListQueryEvent) error
	TrimEmpty  func(legacy.Text) (bool, error)
	ScalarText func(any) (legacy.Text, error)
	ParseInt32 func(legacy.Text) (int32, error)
}

type WAPLinkListDAL struct{ Connection any }

func linkListQueryPending(stage string) error {
	return fmt.Errorf("%w: Link list query %s", ErrWAPLinkPending, stage)
}

func linkQueryObserved[T any](o WAPLinkListQueryOptions, event *WAPLinkListQueryEvent, fn func() (T, error)) (T, error) {
	var zero T
	if o.Observe != nil {
		if err := o.Observe(event); err != nil {
			return zero, err
		}
	}
	v, err := fn()
	if err == nil {
		event.Completed = true
	}
	return v, err
}

func linkQueryBuilder(o WAPLinkListQueryOptions) (legacy.Text, error) {
	return linkQueryObserved(o, &WAPLinkListQueryEvent{Stage: "new-builder", Index: -1}, func() (legacy.Text, error) { return legacy.Text{}, nil })
}

func linkQueryAppend(o WAPLinkListQueryOptions, builder legacy.Text, text legacy.Text) (legacy.Text, error) {
	return linkQueryObserved(o, &WAPLinkListQueryEvent{Stage: "append", Index: -1, Text: text}, func() (legacy.Text, error) { return append(builder, text...), nil })
}

func linkQueryCommand(o WAPLinkListQueryOptions, builder legacy.Text) (legacy.Text, error) {
	return linkQueryObserved(o, &WAPLinkListQueryEvent{Stage: "builder-to-string", Index: -1}, func() (legacy.Text, error) { return slices.Clone(builder), nil })
}

func (d *WAPLinkListDAL) GetListCount(ctx context.Context, where legacy.Text, o WAPLinkListQueryOptions) (int32, error) {
	if d == nil {
		return 0, legacy.ErrCLRNullString
	}
	builder, err := linkQueryBuilder(o)
	if err != nil {
		return 0, err
	}
	for _, text := range []string{"select count(*)", " FROM wap_link "} {
		builder, err = linkQueryAppend(o, builder, legacy.TextFromString(text))
		if err != nil {
			return 0, err
		}
	}
	empty, err := linkQueryObserved(o, &WAPLinkListQueryEvent{Stage: "trim-empty", Index: -1, Text: where}, func() (bool, error) {
		if where == nil {
			return false, legacy.ErrCLRNullString
		}
		if o.TrimEmpty == nil {
			return false, linkListQueryPending("Count String.Trim")
		}
		return o.TrimEmpty(where)
	})
	if err != nil {
		return 0, err
	}
	if !empty {
		fragment := append(legacy.TextFromString(" where "), where...)
		builder, err = linkQueryAppend(o, builder, fragment)
		if err != nil {
			return 0, err
		}
	}
	command, err := linkQueryCommand(o, builder)
	if err != nil {
		return 0, err
	}
	scalar, err := linkQueryObserved(o, &WAPLinkListQueryEvent{Stage: "execute-scalar", Index: -1, Text: command}, func() (any, error) {
		c, ok := d.Connection.(WAPLinkCountQueryConnection)
		if !ok || wapNullModelReference(c) {
			return nil, linkListQueryPending("Count saved transport")
		}
		return c.ScalarWAPLinkCount(ctx, 1, command)
	})
	if err != nil {
		return 0, err
	}
	text, err := linkQueryObserved(o, &WAPLinkListQueryEvent{Stage: "scalar-to-string", Index: -1}, func() (legacy.Text, error) {
		if wapNullModelReference(scalar) {
			return nil, legacy.ErrCLRNullString
		}
		if o.ScalarText == nil {
			return nil, linkListQueryPending("Count scalar.ToString")
		}
		return o.ScalarText(scalar)
	})
	if err != nil {
		return 0, err
	}
	return linkQueryObserved(o, &WAPLinkListQueryEvent{Stage: "parse-int32", Index: -1, Text: text}, func() (int32, error) {
		if o.ParseInt32 == nil {
			return 0, linkListQueryPending("Count int.Parse")
		}
		return o.ParseInt32(text)
	})
}

// Raw GetList, not GetListVo: no model/list ctor, dataset guard or mapper runs
// here. Nullable dataset identity is returned unchanged after the transport.
func (d *WAPLinkListDAL) GetList(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32, o WAPLinkListQueryOptions) (*WAPLinkListDataset, error) {
	if d == nil {
		return nil, legacy.ErrCLRNullString
	}
	builder, err := linkQueryBuilder(o)
	if err != nil {
		return nil, err
	}
	return d.linkListDataset(ctx, builder, size, index, where, fields, order, total, direction, o)
}

// The raw and model-returning DAL paths share only command construction. Vo
// supplies the already-created builder after constructing its single List.
func (d *WAPLinkListDAL) linkListDataset(ctx context.Context, builder legacy.Text, size, index int64, where, fields, order legacy.Text, total int64, direction int32, o WAPLinkListQueryOptions) (*WAPLinkListDataset, error) {
	var err error
	builder, err = linkQueryAppend(o, builder, legacy.TextFromString(WAPLinkListPageCommand))
	if err != nil {
		return nil, err
	}
	parameters, err := linkQueryObserved(o, &WAPLinkListQueryEvent{Stage: "new-parameters", Index: -1}, func() ([]*WAPLinkListParameter, error) { return make([]*WAPLinkListParameter, 10), nil })
	if err != nil {
		return nil, err
	}
	names := [10]string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := [10]int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	for i, name := range names {
		event := &WAPLinkListQueryEvent{Stage: "new-parameter", Index: i}
		p, err := linkQueryObserved(o, event, func() (*WAPLinkListParameter, error) {
			p := &WAPLinkListParameter{Name: legacy.TextFromString(name), Type: types[i]}
			event.Parameter = p
			return p, nil
		})
		if err != nil {
			return nil, err
		}
		parameters[i] = p
	}
	values := [10]any{legacy.TextFromString("wap_link_view"), linkListStringValue(fields), linkListStringValue(order), legacy.Text{}, &WAPCountInt64{Value: total}, &WAPCountInt64{Value: size}, &WAPCountInt64{Value: index}, &WAPCounterInt32{Value: 0}, &WAPCounterInt32{Value: direction}, linkListStringValue(where)}
	for i, p := range parameters {
		_, err := linkQueryObserved(o, &WAPLinkListQueryEvent{Stage: "set-value", Index: i, Parameter: p}, func() (bool, error) { p.Value = values[i]; return true, nil })
		if err != nil {
			return nil, err
		}
	}
	command, err := linkQueryCommand(o, builder)
	if err != nil {
		return nil, err
	}
	return linkQueryObserved(o, &WAPLinkListQueryEvent{Stage: "execute-dataset", Index: -1, Text: command}, func() (*WAPLinkListDataset, error) {
		c, ok := d.Connection.(WAPLinkListQueryConnection)
		if !ok || wapNullModelReference(c) {
			return nil, linkListQueryPending("GetList saved transport")
		}
		data, err := c.QueryWAPLinkList(ctx, 1, command, parameters)
		if err != nil {
			return nil, err
		}
		return data, nil
	})
}

func linkListStringValue(text legacy.Text) any {
	if text == nil {
		return nil
	}
	return slices.Clone(text)
}
