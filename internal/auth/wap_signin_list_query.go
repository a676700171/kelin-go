package auth

import (
	"context"
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPSigninListQueryPending = errors.New("original signin list query dependency is pending")

const WAPSigninListPageCommand = "exec UP_GetRecordByPageOrder @tblName,@fldName,@OrderfldName,@StatfldName,@TotalCount,@PageSize,@PageIndex,@IsReCount,@OrderType,@strWhere"

// Type is SqlDbType's enum value, not a byte width. No Size, Direction or
// output/recount behavior is added. Value retains null and the CLR box type.
type WAPSigninListParameter struct {
	Name  legacy.Text
	Type  int32
	Value any
}

type WAPSigninListQueryConnection interface {
	QueryWAPSigninList(context.Context, int32, legacy.Text, []*WAPSigninListParameter) (*WAPCounterDataset, error)
}

type WAPSigninScalarQueryConnection interface {
	ScalarWAPSignin(context.Context, int32, legacy.Text) (any, error)
}

type WAPSigninListQueryEvent struct {
	Stage, Name string
	Index       int
	Type        int32
	Text        legacy.Text
	Parameter   *WAPSigninListParameter
	Completed   bool
}

type WAPSigninListQueryOptions struct {
	Dataset       WAPSigninListDatasetOptions
	TopText       func(int64) (legacy.Text, error)
	TrimEmpty     func(legacy.Text) (bool, error)
	ScalarText    func(any) (legacy.Text, error)
	ParseInt32    func(legacy.Text) (int32, error)
	Observe       func(*WAPSigninListQueryEvent) error
	BufferCreated func(*WAPSigninListBuffer)
}

type WAPSigninListDAL struct{ Connection WAPSigninListQueryConnection }

func signinQueryObserved[T any](options WAPSigninListQueryOptions, event *WAPSigninListQueryEvent, action func() (T, error), result func(T)) (T, error) {
	var zero T
	if options.Observe != nil {
		if err := options.Observe(event); err != nil {
			return zero, err
		}
	}
	value, err := action()
	if err != nil {
		return zero, err
	}
	if result != nil {
		result(value)
	}
	event.Completed = true
	return value, nil
}

func newSigninQueryBuilder(options WAPSigninListQueryOptions) (legacy.Text, error) {
	return signinQueryObserved(options, &WAPSigninListQueryEvent{Stage: "new-builder", Index: -1}, func() (legacy.Text, error) {
		return legacy.Text{}, nil
	}, nil)
}

func prepareSigninListQuery(options WAPSigninListQueryOptions) (legacy.Text, *WAPSigninListBuffer, error) {
	builder, err := newSigninQueryBuilder(options)
	if err != nil {
		return nil, nil, err
	}
	buffer, err := NewWAPSigninListBuffer(options.Dataset)
	if err != nil {
		return nil, nil, err
	}
	if options.BufferCreated != nil {
		options.BufferCreated(buffer)
	}
	return builder, buffer, nil
}

func appendSigninQueryText(options WAPSigninListQueryOptions, builder legacy.Text, name string, text legacy.Text) (legacy.Text, error) {
	return signinQueryObserved(options, &WAPSigninListQueryEvent{Stage: "append", Name: name, Index: -1, Text: text}, func() (legacy.Text, error) {
		return append(builder, text...), nil
	}, nil)
}

func signinQueryTrimEmpty(options WAPSigninListQueryOptions, name string, text legacy.Text) (bool, error) {
	return signinQueryObserved(options, &WAPSigninListQueryEvent{Stage: "trim-empty", Name: name, Index: -1, Text: text}, func() (bool, error) {
		if text == nil {
			return false, legacy.ErrCLRNullString
		}
		if options.TrimEmpty == nil {
			return false, ErrWAPSigninListQueryPending
		}
		return options.TrimEmpty(text)
	}, nil)
}

func (dal *WAPSigninListDAL) execute(ctx context.Context, options WAPSigninListQueryOptions, command legacy.Text, parameters []*WAPSigninListParameter) (*WAPCounterDataset, error) {
	return signinQueryObserved(options, &WAPSigninListQueryEvent{Stage: "execute-dataset", Index: -1, Type: 1, Text: command}, func() (*WAPCounterDataset, error) {
		// This interface is an injected transport, not the original DALc value
		// or a claim that SqlClient/Open/binding has already executed.
		if wapNullModelReference(dal.Connection) {
			return nil, ErrWAPSigninListQueryPending
		}
		return dal.Connection.QueryWAPSigninList(ctx, 1, command, parameters)
	}, nil)
}

func (dal *WAPSigninListDAL) direct(ctx context.Context, top int64, where, order legacy.Text, options WAPSigninListQueryOptions, hot bool) ([]*WAPSigninModel, error) {
	if dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	builder, buffer, err := prepareSigninListQuery(options)
	if err != nil {
		return nil, err
	}
	builder, err = appendSigninQueryText(options, builder, "select", legacy.TextFromString("select "))
	if err != nil {
		return nil, err
	}
	if top > 0 {
		text, err := signinQueryObserved(options, &WAPSigninListQueryEvent{Stage: "format-top", Index: -1}, func() (legacy.Text, error) {
			if options.TopText == nil {
				return nil, ErrWAPSigninListQueryPending
			}
			return options.TopText(top)
		}, nil)
		if err != nil {
			return nil, err
		}
		fragment := append(legacy.TextFromString(" top "), text...)
		builder, err = appendSigninQueryText(options, builder, "top", fragment)
		if err != nil {
			return nil, err
		}
	}
	builder, err = appendSigninQueryText(options, builder, "fields", legacy.TextFromString(" * "))
	if err != nil {
		return nil, err
	}
	table := " FROM wap_qiandao "
	if hot {
		table = " FROM wap_qiandao_total "
	}
	builder, err = appendSigninQueryText(options, builder, "table", legacy.TextFromString(table))
	if err != nil {
		return nil, err
	}
	for _, clause := range []struct {
		name, prefix string
		text         legacy.Text
	}{{"where", " where ", where}, {"order", " order by ", order}} {
		empty, err := signinQueryTrimEmpty(options, clause.name, clause.text)
		if err != nil {
			return nil, err
		}
		if !empty {
			fragment := append(legacy.TextFromString(clause.prefix), clause.text...)
			builder, err = appendSigninQueryText(options, builder, clause.name, fragment)
			if err != nil {
				return nil, err
			}
		}
	}
	data, err := dal.execute(ctx, options, builder, nil)
	if err != nil {
		return nil, err
	}
	if hot {
		return MapWAPSigninGetListHotDatasetInto(buffer, data, options.Dataset)
	}
	return MapWAPSigninGetListDatasetInto(buffer, data, options.Dataset)
}

func signinListStringValue(text legacy.Text) any {
	if text == nil {
		return nil
	}
	return text
}

func (dal *WAPSigninListDAL) paged(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32, options WAPSigninListQueryOptions, totals bool) ([]*WAPSigninModel, error) {
	if dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	builder, buffer, err := prepareSigninListQuery(options)
	if err != nil {
		return nil, err
	}
	builder, err = appendSigninQueryText(options, builder, "page-command", legacy.TextFromString(WAPSigninListPageCommand))
	if err != nil {
		return nil, err
	}
	names := [10]string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := [10]int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	parameters := make([]*WAPSigninListParameter, 10)
	for slot, name := range names {
		event := &WAPSigninListQueryEvent{Stage: "new-parameter", Name: name, Index: slot, Type: types[slot]}
		parameter, err := signinQueryObserved(options, event, func() (*WAPSigninListParameter, error) {
			return &WAPSigninListParameter{Name: legacy.TextFromString(name), Type: types[slot]}, nil
		}, func(value *WAPSigninListParameter) { event.Parameter = value })
		if err != nil {
			return nil, err
		}
		parameters[slot] = parameter
	}
	table := "wap_qiandao"
	if totals {
		table = "wap_qiandao_total"
	}
	for slot := range parameters {
		parameter := parameters[slot]
		event := &WAPSigninListQueryEvent{Stage: "set-value", Name: names[slot], Index: slot, Type: types[slot], Parameter: parameter}
		_, err := signinQueryObserved(options, event, func() (bool, error) {
			switch slot {
			case 0:
				parameter.Value = legacy.TextFromString(table)
			case 1:
				parameter.Value = signinListStringValue(fields)
			case 2:
				parameter.Value = signinListStringValue(order)
			case 3:
				parameter.Value = legacy.Text{}
			case 4:
				parameter.Value = &WAPCountInt64{Value: total}
			case 5:
				parameter.Value = &WAPCountInt64{Value: size}
			case 6:
				parameter.Value = &WAPCountInt64{Value: index}
			case 7:
				parameter.Value = &WAPCounterInt32{Value: 0}
			case 8:
				parameter.Value = &WAPCounterInt32{Value: direction}
			case 9:
				parameter.Value = signinListStringValue(where)
			}
			return true, nil
		}, nil)
		if err != nil {
			return nil, err
		}
	}
	data, err := dal.execute(ctx, options, builder, parameters)
	if err != nil {
		return nil, err
	}
	if totals {
		return MapWAPSigninGetListVo2DatasetInto(buffer, data, options.Dataset)
	}
	return MapWAPSigninGetListVoDatasetInto(buffer, data, options.Dataset)
}

func (dal *WAPSigninListDAL) GetList(ctx context.Context, top int64, where, filedOrder legacy.Text, options WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	return dal.direct(ctx, top, where, filedOrder, options, false)
}
func (dal *WAPSigninListDAL) GetListHot(ctx context.Context, top int64, where, filedOrder legacy.Text, options WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	return dal.direct(ctx, top, where, filedOrder, options, true)
}
func (dal *WAPSigninListDAL) GetListVo(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32, options WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	return dal.paged(ctx, size, index, where, fields, order, total, direction, options, false)
}
func (dal *WAPSigninListDAL) GetListVo2(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32, options WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	return dal.paged(ctx, size, index, where, fields, order, total, direction, options, true)
}

func (dal *WAPSigninListDAL) count(ctx context.Context, where legacy.Text, options WAPSigninListQueryOptions, totals bool) (int32, error) {
	if dal == nil {
		return 0, legacy.ErrCLRNullString
	}
	builder, err := newSigninQueryBuilder(options)
	if err != nil {
		return 0, err
	}
	builder, err = appendSigninQueryText(options, builder, "count", legacy.TextFromString("select count(*)"))
	if err != nil {
		return 0, err
	}
	table := " FROM wap_qiandao "
	if totals {
		table = " FROM wap_qiandao_total "
	}
	builder, err = appendSigninQueryText(options, builder, "table", legacy.TextFromString(table))
	if err != nil {
		return 0, err
	}
	empty, err := signinQueryTrimEmpty(options, "where", where)
	if err != nil {
		return 0, err
	}
	if !empty {
		builder, err = appendSigninQueryText(options, builder, "where", append(legacy.TextFromString(" where "), where...))
		if err != nil {
			return 0, err
		}
	}
	scalar, err := signinQueryObserved(options, &WAPSigninListQueryEvent{Stage: "execute-scalar", Index: -1, Type: 1, Text: builder}, func() (any, error) {
		if wapNullModelReference(dal.Connection) {
			return nil, ErrWAPSigninListQueryPending
		}
		connection, ok := dal.Connection.(WAPSigninScalarQueryConnection)
		if !ok {
			return nil, ErrWAPSigninListQueryPending
		}
		return connection.ScalarWAPSignin(ctx, 1, builder)
	}, nil)
	if err != nil {
		return 0, err
	}
	textEvent := &WAPSigninListQueryEvent{Stage: "scalar-to-string", Index: -1}
	text, err := signinQueryObserved(options, textEvent, func() (legacy.Text, error) {
		if wapNullModelReference(scalar) {
			return nil, legacy.ErrCLRNullString
		}
		if options.ScalarText == nil {
			return nil, ErrWAPSigninListQueryPending
		}
		return options.ScalarText(scalar)
	}, func(text legacy.Text) { textEvent.Text = text })
	if err != nil {
		return 0, err
	}
	return signinQueryObserved(options, &WAPSigninListQueryEvent{Stage: "parse-int32", Index: -1, Text: text}, func() (int32, error) {
		if options.ParseInt32 == nil {
			return 0, ErrWAPSigninListQueryPending
		}
		return options.ParseInt32(text)
	}, nil)
}

func (dal *WAPSigninListDAL) GetListCount(ctx context.Context, where legacy.Text, options WAPSigninListQueryOptions) (int32, error) {
	return dal.count(ctx, where, options, false)
}
func (dal *WAPSigninListDAL) GetListCount2(ctx context.Context, where legacy.Text, options WAPSigninListQueryOptions) (int32, error) {
	return dal.count(ctx, where, options, true)
}

type WAPSigninListDALReader interface {
	GetList(context.Context, int64, legacy.Text, legacy.Text, WAPSigninListQueryOptions) ([]*WAPSigninModel, error)
	GetListHot(context.Context, int64, legacy.Text, legacy.Text, WAPSigninListQueryOptions) ([]*WAPSigninModel, error)
	GetListVo(context.Context, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32, WAPSigninListQueryOptions) ([]*WAPSigninModel, error)
	GetListVo2(context.Context, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32, WAPSigninListQueryOptions) ([]*WAPSigninModel, error)
	GetListCount(context.Context, legacy.Text, WAPSigninListQueryOptions) (int32, error)
	GetListCount2(context.Context, legacy.Text, WAPSigninListQueryOptions) (int32, error)
}

type WAPSigninListBLL struct{ DAL WAPSigninListDALReader }

func (bll *WAPSigninListBLL) reader() (WAPSigninListDALReader, error) {
	if bll == nil || wapNullModelReference(bll.DAL) {
		return nil, legacy.ErrCLRNullString
	}
	return bll.DAL, nil
}
func (bll *WAPSigninListBLL) GetList(ctx context.Context, top int64, where, filedOrder legacy.Text, options WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	dal, err := bll.reader()
	if err != nil {
		return nil, err
	}
	return dal.GetList(ctx, top, where, filedOrder, options)
}
func (bll *WAPSigninListBLL) GetListHot(ctx context.Context, top int64, where, filedOrder legacy.Text, options WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	dal, err := bll.reader()
	if err != nil {
		return nil, err
	}
	return dal.GetListHot(ctx, top, where, filedOrder, options)
}
func (bll *WAPSigninListBLL) GetListVo(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32, options WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	dal, err := bll.reader()
	if err != nil {
		return nil, err
	}
	return dal.GetListVo(ctx, size, index, where, fields, order, total, direction, options)
}
func (bll *WAPSigninListBLL) GetListVo2(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32, options WAPSigninListQueryOptions) ([]*WAPSigninModel, error) {
	dal, err := bll.reader()
	if err != nil {
		return nil, err
	}
	return dal.GetListVo2(ctx, size, index, where, fields, order, total, direction, options)
}

func (bll *WAPSigninListBLL) GetListCount(ctx context.Context, where legacy.Text, options WAPSigninListQueryOptions) (int32, error) {
	dal, err := bll.reader()
	if err != nil {
		return 0, err
	}
	return dal.GetListCount(ctx, where, options)
}
func (bll *WAPSigninListBLL) GetListCount2(ctx context.Context, where legacy.Text, options WAPSigninListQueryOptions) (int32, error) {
	dal, err := bll.reader()
	if err != nil {
		return 0, err
	}
	return dal.GetListCount2(ctx, where, options)
}
