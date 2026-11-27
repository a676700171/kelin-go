package auth

import (
	"context"

	"kelin-go/internal/legacy"
)

const (
	WAPSigninConfigSelect      = "select * from wap_qiandao_config "
	WAPSigninConfigWhere       = " where siteid=@siteid "
	WAPSigninConfigSQL         = WAPSigninConfigSelect + WAPSigninConfigWhere
	WAPSigninTotalSigninSelect = "select count(id) as idnum from wap_qiandao "
	WAPSigninTotalSigninSQL    = WAPSigninTotalSigninSelect + WAPSigninReadUserWhere
	WAPSigninDayStarSelect     = "select top 1 userid from wap_qiandao "
)

type WAPSigninPrefixQueryConnection interface {
	QueryWAPSigninPrefixRead(context.Context, int32, legacy.Text, []*WAPSigninListParameter) (*WAPCounterDataset, error)
}

type WAPSigninPrefixQueryOptions struct {
	Read          WAPSigninReadQueryOptions
	ConfigDataset WAPSigninConfigDatasetOptions
	ConfigCreated func(*WAPSigninConfigModel)
	ModelCreated  func(*WAPSigninModel)
	Now           func() (legacy.CLRDateTimeValue, error)
	DatePart      func(legacy.CLRDateTimeValue, string) (int32, error)
	ObjectConcat  func([]any) (legacy.Text, error)
}

type WAPSigninPrefixReadDAL struct {
	Connection WAPSigninPrefixQueryConnection
}

// Only the parameter name varies. Its BigInt constructor, Value box and
// allocation position stay identical to the original four DAL methods.
func prepareSigninPrefixParameter(builder legacy.Text, id int64, name string, options WAPSigninReadQueryOptions) (legacy.Text, []*WAPSigninListParameter, error) {
	parameters, err := signinReadObserved(options, &WAPSigninReadQueryEvent{Stage: "new-parameters"}, func() ([]*WAPSigninListParameter, error) {
		return make([]*WAPSigninListParameter, 1), nil
	}, nil)
	if err != nil {
		return nil, nil, err
	}
	event := &WAPSigninReadQueryEvent{Stage: "new-parameter", Name: name}
	parameter, err := signinReadObserved(options, event, func() (*WAPSigninListParameter, error) {
		return &WAPSigninListParameter{Name: legacy.TextFromString(name), Type: 0}, nil
	}, func(value *WAPSigninListParameter) { event.Parameter = value })
	if err != nil {
		return nil, nil, err
	}
	parameters[0] = parameter
	_, err = signinReadObserved(options, &WAPSigninReadQueryEvent{Stage: "set-value", Name: name, Parameter: parameter}, func() (bool, error) {
		parameter.Value = &WAPCountInt64{Value: id}
		return true, nil
	}, nil)
	return builder, parameters, err
}

func appendSigninPrefixRead(builder legacy.Text, name string, text legacy.Text, options WAPSigninReadQueryOptions) (legacy.Text, error) {
	return signinReadObserved(options, &WAPSigninReadQueryEvent{Stage: "append", Name: name, Text: text}, func() (legacy.Text, error) {
		return append(builder, text...), nil
	}, nil)
}

func (dal *WAPSigninPrefixReadDAL) execute(ctx context.Context, builder legacy.Text, parameters []*WAPSigninListParameter, options WAPSigninReadQueryOptions) (*WAPCounterDataset, error) {
	command, err := signinReadObserved(options, &WAPSigninReadQueryEvent{Stage: "builder-to-string"}, func() (legacy.Text, error) {
		return append(legacy.Text{}, builder...), nil
	}, nil)
	if err != nil {
		return nil, err
	}
	return signinReadObserved(options, &WAPSigninReadQueryEvent{Stage: "execute-dataset", Text: command}, func() (*WAPCounterDataset, error) {
		if wapNullModelReference(dal.Connection) {
			return nil, ErrWAPSigninReadQueryPending
		}
		return dal.Connection.QueryWAPSigninPrefixRead(ctx, 1, command, parameters)
	}, nil)
}

func (dal *WAPSigninPrefixReadDAL) Config(ctx context.Context, siteid int64, options WAPSigninPrefixQueryOptions) (*WAPSigninConfigModel, error) {
	if dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	builder, err := signinReadObserved(options.Read, &WAPSigninReadQueryEvent{Stage: "new-builder"}, func() (legacy.Text, error) {
		return legacy.Text{}, nil
	}, nil)
	if err != nil {
		return nil, err
	}
	for _, fragment := range []struct{ name, text string }{{"select", WAPSigninConfigSelect}, {"where", WAPSigninConfigWhere}} {
		builder, err = appendSigninPrefixRead(builder, fragment.name, legacy.TextFromString(fragment.text), options.Read)
		if err != nil {
			return nil, err
		}
	}
	builder, parameters, err := prepareSigninPrefixParameter(builder, siteid, "@siteid", options.Read)
	if err != nil {
		return nil, err
	}
	event := &WAPSigninReadQueryEvent{Stage: "new-model", Name: "Config"}
	model, err := signinReadObserved(options.Read, event, func() (*WAPSigninConfigModel, error) {
		return &WAPSigninConfigModel{}, nil
	}, func(model *WAPSigninConfigModel) {
		event.Model = model
		if options.ConfigCreated != nil {
			options.ConfigCreated(model)
		}
	})
	if err != nil {
		return nil, err
	}
	data, err := dal.execute(ctx, builder, parameters, options.Read)
	if err != nil {
		return nil, err
	}
	ok, err := MapWAPSigninConfigDatasetInto(model, data, options.ConfigDataset)
	if !ok || err != nil {
		return nil, err
	}
	return model, nil
}

func (dal *WAPSigninPrefixReadDAL) TotalSignin(ctx context.Context, userid int64, options WAPSigninPrefixQueryOptions) (*WAPSigninModel, error) {
	if dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	builder, parameters, err := prepareSigninRead(userid, WAPSigninTotalSigninSelect, options.Read)
	if err != nil {
		return nil, err
	}
	model, err := newSigninPrefixModel("TotalSignin", options)
	if err != nil {
		return nil, err
	}
	data, err := dal.execute(ctx, builder, parameters, options.Read)
	if err != nil {
		return nil, err
	}
	ok, err := MapWAPSigninTotalSigninDatasetInto(model, data, options.Read.Dataset)
	if !ok || err != nil {
		return nil, err
	}
	return model, nil
}

func (dal *WAPSigninPrefixReadDAL) TotalSignins(ctx context.Context, userid int64, options WAPSigninPrefixQueryOptions) (*WAPSigninTotalModel, error) {
	if dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	// The SQL matches TotalSignins2, but this method maps only the date.
	builder, parameters, err := prepareSigninRead(userid, WAPSigninTotalSignins2Select, options.Read)
	if err != nil {
		return nil, err
	}
	event := &WAPSigninReadQueryEvent{Stage: "new-model", Name: "TotalSignins"}
	model, err := signinReadObserved(options.Read, event, func() (*WAPSigninTotalModel, error) {
		return &WAPSigninTotalModel{}, nil
	}, func(model *WAPSigninTotalModel) {
		event.Model = model
		if options.Read.TotalCreated != nil {
			options.Read.TotalCreated(model)
		}
	})
	if err != nil {
		return nil, err
	}
	data, err := dal.execute(ctx, builder, parameters, options.Read)
	if err != nil {
		return nil, err
	}
	ok, err := MapWAPSigninTotalSigninsDatasetInto(model, data, options.Read.Dataset)
	if !ok || err != nil {
		return nil, err
	}
	return model, nil
}

func newSigninPrefixModel(name string, options WAPSigninPrefixQueryOptions) (*WAPSigninModel, error) {
	event := &WAPSigninReadQueryEvent{Stage: "new-model", Name: name}
	return signinReadObserved(options.Read, event, func() (*WAPSigninModel, error) {
		return &WAPSigninModel{}, nil
	}, func(model *WAPSigninModel) {
		event.Model = model
		if options.ModelCreated != nil {
			options.ModelCreated(model)
		}
	})
}

func (dal *WAPSigninPrefixReadDAL) DayStar(ctx context.Context, siteid int64, options WAPSigninPrefixQueryOptions) (*WAPSigninModel, error) {
	if dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	builder, err := signinReadObserved(options.Read, &WAPSigninReadQueryEvent{Stage: "new-builder"}, func() (legacy.Text, error) {
		return legacy.Text{}, nil
	}, nil)
	if err != nil {
		return nil, err
	}
	clock, err := signinReadObserved(options.Read, &WAPSigninReadQueryEvent{Stage: "now"}, func() (legacy.CLRDateTimeValue, error) {
		if options.Now == nil {
			return legacy.CLRDateTimeValue{}, ErrWAPSigninReadQueryPending
		}
		return options.Now()
	}, nil)
	if err != nil {
		return nil, err
	}
	builder, err = appendSigninPrefixRead(builder, "select", legacy.TextFromString(WAPSigninDayStarSelect), options.Read)
	if err != nil {
		return nil, err
	}
	parts := []any{legacy.TextFromString(" where year(date)= "), nil, legacy.TextFromString("  and month(date)= "), nil,
		legacy.TextFromString(" and day(date)= "), nil, legacy.TextFromString(" and siteid=@siteid order by id asc ")}
	for i, name := range []string{"Year", "Month", "Day"} {
		part, err := signinReadObserved(options.Read, &WAPSigninReadQueryEvent{Stage: "date-part", Name: name}, func() (int32, error) {
			if options.DatePart == nil {
				return 0, ErrWAPSigninReadQueryPending
			}
			return options.DatePart(clock, name)
		}, nil)
		if err != nil {
			return nil, err
		}
		parts[1+2*i] = part
	}
	where, err := signinReadObserved(options.Read, &WAPSigninReadQueryEvent{Stage: "object-concat"}, func() (legacy.Text, error) {
		if options.ObjectConcat == nil {
			return nil, ErrWAPSigninReadQueryPending
		}
		return options.ObjectConcat(parts)
	}, nil)
	if err != nil {
		return nil, err
	}
	builder, err = appendSigninPrefixRead(builder, "where", where, options.Read)
	if err != nil {
		return nil, err
	}
	builder, parameters, err := prepareSigninPrefixParameter(builder, siteid, "@siteid", options.Read)
	if err != nil {
		return nil, err
	}
	model, err := newSigninPrefixModel("DayStar", options)
	if err != nil {
		return nil, err
	}
	data, err := dal.execute(ctx, builder, parameters, options.Read)
	if err != nil {
		return nil, err
	}
	ok, err := MapWAPSigninDayStarDatasetInto(model, data, options.Read.Dataset)
	if !ok || err != nil {
		return nil, err
	}
	return model, nil
}
