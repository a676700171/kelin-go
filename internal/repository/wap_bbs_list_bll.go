package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapBBSListDAL struct {
	instance   legacy.Text
	connection *WAPBLLConnection
}

type WAPBBSListBLL struct {
	dal *wapBBSListDAL
	ctx context.Context
}

func (r *WAPBLLRuntime) LastBBSListInstance() legacy.Text {
	if r != nil {
		if value := r.bbsLast.Load(); value != nil {
			return *value
		}
	}
	return legacy.Text{}
}

// The retained BLL ctor assigns its own static before new DAL/provider;
// subsequent operations retain that DAL's connection, not the latest static.
func (r *WAPBLLRuntime) NewBBSListBLL(ctx context.Context, instance legacy.Text) (*WAPBBSListBLL, error) {
	if r == nil {
		return nil, bbsListPending("forum BLL runtime")
	}
	r.bbsLast.Store(&instance)
	if r.Resolve == nil {
		return nil, bbsListPending("forum connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPBBSListBLL{dal: &wapBBSListDAL{instance: instance, connection: connection}, ctx: ctx}, nil
}

func (b *WAPBBSListBLL) connection() (*WAPBLLConnection, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return b.dal.connection, nil
}

func (b *WAPBBSListBLL) GetListCount(where legacy.Text) (int32, error) {
	connection, err := b.connection()
	if err != nil {
		return 0, err
	}
	if where == nil {
		return 0, legacy.ErrCLRNullString // strWhere.Trim precedes DbHelper/Open.
	}
	source := legacy.TextFromString("select count(id) FROM wap_bbs ")
	if len(where.Trim()) != 0 {
		source = append(source, legacy.TextFromString(" where ")...)
		source = append(source, where...)
	}
	return connection.QueryWAPBBSListCount(b.ctx, source)
}

func (b *WAPBBSListBLL) GetListVoTop(where legacy.Text) ([]*auth.WAPBBSModel, error) {
	connection, err := b.connection()
	if err != nil {
		return nil, err
	}
	source := legacy.TextFromString("select  " + wapBBSListTopColumns + " from wap_bbs where ")
	source = append(source, where...)
	source = append(source, legacy.TextFromString(" order by book_top desc ")...)
	dataset, err := connection.QueryWAPBBSListTop(b.ctx, source)
	if err != nil {
		return nil, err
	}
	return auth.MapWAPBBSListTop(dataset)
}

func (b *WAPBBSListBLL) GetListVo(size, index int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPBBSModel, error) {
	connection, err := b.connection()
	if err != nil {
		return nil, err
	}
	dataset, err := connection.QueryWAPBBSListPage(b.ctx, WAPBBSPageQuery{Fields: fields, OrderField: order, Where: where, TotalCount: total, PageSize: size, PageIndex: index, OrderType: direction})
	if err != nil {
		return nil, err
	}
	return auth.MapWAPBBSList(dataset)
}
