package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (b *WAPSigninBLL) Config(ctx context.Context, siteid int64, options auth.WAPSigninPrefixQueryOptions) (*auth.WAPSigninConfigModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return b.dal.prefix.Config(ctx, siteid, options)
}

func (b *WAPSigninBLL) TotalSignin(ctx context.Context, userid int64, options auth.WAPSigninPrefixQueryOptions) (*auth.WAPSigninModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return b.dal.prefix.TotalSignin(ctx, userid, options)
}

func (b *WAPSigninBLL) TotalSignins(ctx context.Context, userid int64, options auth.WAPSigninPrefixQueryOptions) (*auth.WAPSigninTotalModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return b.dal.prefix.TotalSignins(ctx, userid, options)
}

func (b *WAPSigninBLL) DayStar(ctx context.Context, siteid int64, options auth.WAPSigninPrefixQueryOptions) (*auth.WAPSigninModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return b.dal.prefix.DayStar(ctx, siteid, options)
}

func (b *WAPSigninBLL) PrefixCalls(read auth.WAPSigninPrefixQueryOptions, list auth.WAPSigninListQueryOptions) *auth.WAPSigninPrefixBLL {
	return &auth.WAPSigninPrefixBLL{
		Config: func(ctx context.Context, id int64) (*auth.WAPSigninConfigModel, error) {
			return b.Config(ctx, id, read)
		},
		GetList: func(ctx context.Context, top int64, where, order legacy.Text) ([]*auth.WAPSigninModel, error) {
			if b == nil || b.dal == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.list.GetList(ctx, top, where, order, list)
		},
		GetListHot: func(ctx context.Context, top int64, where, order legacy.Text) ([]*auth.WAPSigninModel, error) {
			if b == nil || b.dal == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.list.GetListHot(ctx, top, where, order, list)
		},
		TotalSignin: func(ctx context.Context, id int64) (*auth.WAPSigninModel, error) { return b.TotalSignin(ctx, id, read) },
		TotalSignins2: func(ctx context.Context, id int64) (*auth.WAPSigninTotalModel, error) {
			return b.TotalSignins2(ctx, id, read.Read)
		},
		TotalSignins: func(ctx context.Context, id int64) (*auth.WAPSigninTotalModel, error) {
			return b.TotalSignins(ctx, id, read)
		},
		DayStar: func(ctx context.Context, id int64) (*auth.WAPSigninModel, error) { return b.DayStar(ctx, id, read) },
	}
}

// The page supplies the saved instance field at the original construction
// point. MainBll.UpdateSQL remains the page's separate dependency.
func (r *WAPBLLRuntime) BindSigninPrefix(p auth.WAPSigninPrefixSteps, read auth.WAPSigninPrefixQueryOptions, list auth.WAPSigninListQueryOptions) auth.WAPSigninPrefixSteps {
	p.NewBLL = func(instance legacy.Text) (*auth.WAPSigninPrefixBLL, error) {
		b, err := r.NewSigninBLL(instance)
		if err != nil {
			return nil, err
		}
		return b.PrefixCalls(read, list), nil
	}
	return p
}
