package auth

import (
	"context"
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPSigninReadQueryPending = errors.New("original signin read query dependency is pending")

const (
	WAPSigninTotalSignins2Select = "select Top 1 Total,LastSigninTime from wap_qiandao_total "
	WAPSigninDuserSelect         = "select top 1 nickname,password,moneyname from [user] "
	WAPSigninReadUserWhere       = " where userid=@userid "
	WAPSigninTotalSignins2SQL    = WAPSigninTotalSignins2Select + WAPSigninReadUserWhere
	WAPSigninDuserSQL            = WAPSigninDuserSelect + WAPSigninReadUserWhere
)

type WAPSigninReadQueryConnection interface {
	QueryWAPSigninRead(context.Context, int32, legacy.Text, []*WAPSigninListParameter) (*WAPCounterDataset, error)
}

type WAPSigninReadQueryEvent struct {
	Stage, Name string
	Text        legacy.Text
	Parameter   *WAPSigninListParameter
	Model       any
	Completed   bool
}

type WAPSigninReadQueryOptions struct {
	Dataset      WAPSigninSparseDatasetOptions
	Observe      func(*WAPSigninReadQueryEvent) error
	UserCreated  func(*WAPSigninUserModel)
	TotalCreated func(*WAPSigninTotalModel)
}

type WAPSigninReadDAL struct{ Connection WAPSigninReadQueryConnection }

func signinReadObserved[T any](options WAPSigninReadQueryOptions, event *WAPSigninReadQueryEvent, action func() (T, error), capture func(T)) (T, error) {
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
	if capture != nil {
		capture(value)
	}
	event.Completed = true
	return value, nil
}

func prepareSigninRead(userid int64, selectText string, options WAPSigninReadQueryOptions) (legacy.Text, []*WAPSigninListParameter, error) {
	builder, err := signinReadObserved(options, &WAPSigninReadQueryEvent{Stage: "new-builder"}, func() (legacy.Text, error) {
		return legacy.Text{}, nil
	}, nil)
	if err != nil {
		return nil, nil, err
	}
	for _, fragment := range []struct{ name, text string }{{"select", selectText}, {"where", WAPSigninReadUserWhere}} {
		text := legacy.TextFromString(fragment.text)
		builder, err = signinReadObserved(options, &WAPSigninReadQueryEvent{Stage: "append", Name: fragment.name, Text: text}, func() (legacy.Text, error) {
			return append(builder, text...), nil
		}, nil)
		if err != nil {
			return nil, nil, err
		}
	}
	parameters, err := signinReadObserved(options, &WAPSigninReadQueryEvent{Stage: "new-parameters"}, func() ([]*WAPSigninListParameter, error) {
		return make([]*WAPSigninListParameter, 1), nil
	}, nil)
	if err != nil {
		return nil, nil, err
	}
	event := &WAPSigninReadQueryEvent{Stage: "new-parameter", Name: "@userid"}
	parameter, err := signinReadObserved(options, event, func() (*WAPSigninListParameter, error) {
		return &WAPSigninListParameter{Name: legacy.TextFromString("@userid"), Type: 0}, nil
	}, func(p *WAPSigninListParameter) { event.Parameter = p })
	if err != nil {
		return nil, nil, err
	}
	parameters[0] = parameter
	_, err = signinReadObserved(options, &WAPSigninReadQueryEvent{Stage: "set-value", Name: "@userid", Parameter: parameter}, func() (bool, error) {
		parameter.Value = &WAPCountInt64{Value: userid}
		return true, nil
	}, nil)
	return builder, parameters, err
}

func (dal *WAPSigninReadDAL) execute(ctx context.Context, builder legacy.Text, parameters []*WAPSigninListParameter, options WAPSigninReadQueryOptions) (*WAPCounterDataset, error) {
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
		return dal.Connection.QueryWAPSigninRead(ctx, 1, command, parameters)
	}, nil)
}

func (dal *WAPSigninReadDAL) Duser(ctx context.Context, userid int64, options WAPSigninReadQueryOptions) (*WAPSigninUserModel, error) {
	if dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	builder, parameters, err := prepareSigninRead(userid, WAPSigninDuserSelect, options)
	if err != nil {
		return nil, err
	}
	event := &WAPSigninReadQueryEvent{Stage: "new-model", Name: "Duser"}
	model, err := signinReadObserved(options, event, func() (*WAPSigninUserModel, error) {
		return &WAPSigninUserModel{}, nil
	}, func(model *WAPSigninUserModel) {
		event.Model = model
		if options.UserCreated != nil {
			options.UserCreated(model)
		}
	})
	if err != nil {
		return nil, err
	}
	data, err := dal.execute(ctx, builder, parameters, options)
	if err != nil {
		return nil, err
	}
	ok, err := MapWAPSigninDuserDatasetInto(model, data, options.Dataset)
	if !ok || err != nil {
		return nil, err
	}
	return model, nil
}

func (dal *WAPSigninReadDAL) TotalSignins2(ctx context.Context, userid int64, options WAPSigninReadQueryOptions) (*WAPSigninTotalModel, error) {
	if dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	builder, parameters, err := prepareSigninRead(userid, WAPSigninTotalSignins2Select, options)
	if err != nil {
		return nil, err
	}
	event := &WAPSigninReadQueryEvent{Stage: "new-model", Name: "TotalSignins2"}
	model, err := signinReadObserved(options, event, func() (*WAPSigninTotalModel, error) {
		return &WAPSigninTotalModel{}, nil
	}, func(model *WAPSigninTotalModel) {
		event.Model = model
		if options.TotalCreated != nil {
			options.TotalCreated(model)
		}
	})
	if err != nil {
		return nil, err
	}
	data, err := dal.execute(ctx, builder, parameters, options)
	if err != nil {
		return nil, err
	}
	ok, err := MapWAPSigninTotalSignins2DatasetInto(model, data, options.Dataset)
	if !ok || err != nil {
		return nil, err
	}
	return model, nil
}
