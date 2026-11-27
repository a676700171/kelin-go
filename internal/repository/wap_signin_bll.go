package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapSigninDAL struct {
	page       *auth.WAPLoadBodyState
	instance   legacy.Text
	connection *WAPBLLConnection
	list       auth.WAPSigninListDAL
	read       auth.WAPSigninReadDAL
	prefix     auth.WAPSigninPrefixReadDAL
}

type WAPSigninBLL struct {
	dal  *wapSigninDAL
	list auth.WAPSigninListBLL
}

func (r *WAPBLLRuntime) NewSigninBLL(instance legacy.Text) (*WAPSigninBLL, error) {
	if r == nil {
		return nil, auth.ErrWAPSigninReadQueryPending
	}
	// F stores static82 before DAL construction. A provider error does not
	// restore the previous instance; other BLL types have independent statics.
	r.signinLast.Store(&instance)
	dal := &wapSigninDAL{}
	dal.page = auth.NewWAPSigninDALPageState()
	dal.instance = instance
	if r.Resolve == nil {
		return nil, auth.ErrWAPSigninReadQueryPending
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	// Resolve is the existing lazy named-connection mapping. No SQL is opened
	// here. Both query families retain this same saved DAL connection owner.
	dal.connection = connection
	dal.list.Connection, dal.read.Connection = connection, connection
	dal.prefix.Connection = connection
	return &WAPSigninBLL{dal: dal, list: auth.WAPSigninListBLL{DAL: &dal.list}}, nil
}

func (b *WAPSigninBLL) Duser(ctx context.Context, userid int64, options auth.WAPSigninReadQueryOptions) (*auth.WAPSigninUserModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return b.dal.read.Duser(ctx, userid, options)
}

func (b *WAPSigninBLL) TotalSignins2(ctx context.Context, userid int64, options auth.WAPSigninReadQueryOptions) (*auth.WAPSigninTotalModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return b.dal.read.TotalSignins2(ctx, userid, options)
}

// Bind only the saved BLL calls. Request reads, filtering, page correction,
// manager/version lookup and image processing still belong to the live page.
func (b *WAPSigninBLL) BindPage(p auth.WAPSigninPageSteps, options auth.WAPSigninListQueryOptions) auth.WAPSigninPageSteps {
	p.GetListCount = func(ctx context.Context, where legacy.Text) (int32, error) {
		if b == nil || b.dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return b.list.GetListCount(ctx, where, options)
	}
	p.GetListCount2 = func(ctx context.Context, where legacy.Text) (int32, error) {
		if b == nil || b.dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return b.list.GetListCount2(ctx, where, options)
	}
	p.GetListVo = func(ctx context.Context, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPSigninModel, error) {
		if b == nil || b.dal == nil {
			return nil, legacy.ErrCLRNullString
		}
		return b.list.GetListVo(ctx, size, page, where, fields, order, total, direction, options)
	}
	p.GetListVo2 = func(ctx context.Context, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPSigninModel, error) {
		if b == nil || b.dal == nil {
			return nil, legacy.ErrCLRNullString
		}
		return b.list.GetListVo2(ctx, size, page, where, fields, order, total, direction, options)
	}
	return p
}

func (b *WAPSigninBLL) BindRender(p auth.WAPSigninRenderSteps, options auth.WAPSigninReadQueryOptions) auth.WAPSigninRenderSteps {
	p.Duser = func(ctx context.Context, userid int64) (*auth.WAPSigninUserModel, error) {
		return b.Duser(ctx, userid, options)
	}
	p.TotalSignins2 = func(ctx context.Context, userid int64) (*auth.WAPSigninTotalModel, error) {
		return b.TotalSignins2(ctx, userid, options)
	}
	return p
}
