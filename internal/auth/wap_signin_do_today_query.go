package auth

import (
	"context"

	"kelin-go/internal/legacy"
)

const WAPSigninDoTodaySelect = "select top 1 id from wap_qiandao "

// DoTodaySign shares the saved DAL connection, but not DayStar's site/order
// predicate or projection. One fresh clock supplies all three date parts.
func (dal *WAPSigninPrefixReadDAL) DoTodaySign(ctx context.Context, userid int64, options WAPSigninPrefixQueryOptions) (*WAPSigninModel, error) {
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
	builder, err = appendSigninPrefixRead(builder, "select", legacy.TextFromString(WAPSigninDoTodaySelect), options.Read)
	if err != nil {
		return nil, err
	}
	parts := []any{legacy.TextFromString(" where year(date)= "), nil, legacy.TextFromString("  and month(date)= "), nil,
		legacy.TextFromString(" and day(date)= "), nil, legacy.TextFromString(" and userid=@userid ")}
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
	builder, parameters, err := prepareSigninPrefixParameter(builder, userid, "@userid", options.Read)
	if err != nil {
		return nil, err
	}
	model, err := newSigninPrefixModel("DoTodaySign", options)
	if err != nil {
		return nil, err
	}
	data, err := dal.execute(ctx, builder, parameters, options.Read)
	if err != nil {
		return nil, err
	}
	ok, err := MapWAPSigninDoTodaySignDatasetInto(model, data, options.Read.Dataset)
	if !ok || err != nil {
		return nil, err
	}
	return model, nil
}
