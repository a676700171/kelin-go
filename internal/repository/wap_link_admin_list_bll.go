package repository

import (
	"context"
	"math"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// This wrapper uses the already-constructed Link DAL connection. It never
// changes the public connection's grammar or resolves an instance again.
type wapLinkAdminListConnection struct{ saved *WAPBLLConnection }

type wapLinkAdminList00Connection struct{ saved *WAPBLLConnection }

func (b *WAPLinkBLL) GetAdminList00Count(ctx context.Context, where legacy.Text) (int32, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	dal := auth.WAPLinkListDAL{Connection: &wapLinkAdminList00Connection{saved: b.connection}}
	return dal.GetListCount(ctx, where, linkListBLLQueryOptions())
}

func (b *WAPLinkBLL) GetAdminList00Vo(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPLinkModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	dal := auth.WAPLinkListDAL{Connection: &wapLinkAdminList00Connection{saved: b.connection}}
	return dal.GetListVo(ctx, size, index, where, fields, order, total, direction,
		auth.WAPLinkListVoOptions{Mapper: auth.WAPLinkListDatasetSteps(auth.WAPCounterFormattingZhCN())})
}

func (b *WAPLinkBLL) GetAdminListCount(ctx context.Context, where legacy.Text) (int32, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	dal := auth.WAPLinkListDAL{Connection: &wapLinkAdminListConnection{saved: b.connection}}
	return dal.GetListCount(ctx, where, linkListBLLQueryOptions())
}

func (b *WAPLinkBLL) GetAdminListVo(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPLinkModel, error) {
	return b.GetAdminListVoWithOptions(ctx, size, index, where, fields, order, total, direction, auth.WAPLinkListVoOptions{Mapper: auth.WAPLinkListDatasetSteps(auth.WAPCounterFormattingZhCN())})
}

func (b *WAPLinkBLL) GetAdminListVoWithOptions(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32, options auth.WAPLinkListVoOptions) ([]*auth.WAPLinkModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	dal := auth.WAPLinkListDAL{Connection: &wapLinkAdminListConnection{saved: b.connection}}
	return dal.GetListVo(ctx, size, index, where, fields, order, total, direction, options)
}

func (c *wapLinkAdminListConnection) ScalarWAPLinkCount(ctx context.Context, kind int32, source legacy.Text) (any, error) {
	if c == nil {
		return nil, legacy.ErrCLRNullString
	}
	return scalarWAPLinkAdminCount(ctx, c.saved, kind, source, planWAPLinkAdminListCount)
}

func (c *wapLinkAdminList00Connection) ScalarWAPLinkCount(ctx context.Context, kind int32, source legacy.Text) (any, error) {
	if c == nil {
		return nil, legacy.ErrCLRNullString
	}
	return scalarWAPLinkAdminCount(ctx, c.saved, kind, source, planWAPLinkAdminList00Count)
}

func scalarWAPLinkAdminCount(ctx context.Context, saved *WAPBLLConnection, kind int32, source legacy.Text, compile func(legacy.Text) (wapLinkListPlan, error)) (any, error) {
	conn, err := saved.linkListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if kind != 1 {
		return nil, linkListStoragePending("Admin scalar CommandType.Text")
	}
	plan, err := compile(source)
	if err != nil {
		return nil, err
	}
	if err := guardWAPLinkList(ctx, conn, false); err != nil {
		return nil, err
	}
	if plan.search != nil {
		n, err := countLinkListSearch(ctx, conn, plan)
		if err != nil {
			return nil, err
		}
		return &auth.WAPCounterInt32{Value: n}, nil
	}
	var n int64
	if err := conn.QueryRowContext(ctx, plan.query, plan.args...).Scan(&n); err != nil {
		return nil, err
	}
	if n < 0 || n > math.MaxInt32 {
		return nil, linkListStoragePending("Admin native SQL COUNT Int32 overflow")
	}
	return &auth.WAPCounterInt32{Value: int32(n)}, nil
}

func (c *wapLinkAdminListConnection) QueryWAPLinkList(ctx context.Context, kind int32, source legacy.Text, params []*auth.WAPLinkListParameter) (*auth.WAPLinkListDataset, error) {
	if c == nil {
		return nil, legacy.ErrCLRNullString
	}
	return queryWAPLinkAdminPage(ctx, c.saved, kind, source, params, planWAPLinkAdminListPage)
}

func (c *wapLinkAdminList00Connection) QueryWAPLinkList(ctx context.Context, kind int32, source legacy.Text, params []*auth.WAPLinkListParameter) (*auth.WAPLinkListDataset, error) {
	if c == nil {
		return nil, legacy.ErrCLRNullString
	}
	return queryWAPLinkAdminPage(ctx, c.saved, kind, source, params, planWAPLinkAdminList00Page)
}

func queryWAPLinkAdminPage(ctx context.Context, saved *WAPBLLConnection, kind int32, source legacy.Text, params []*auth.WAPLinkListParameter, compile func(legacy.Text, []*auth.WAPLinkListParameter) (wapLinkListPlan, error)) (*auth.WAPLinkListDataset, error) {
	conn, err := saved.linkListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if kind != 1 {
		return nil, linkListStoragePending("Admin CommandType.Text")
	}
	plan, err := compile(source, params)
	if err != nil {
		return nil, err
	}
	if err := guardWAPLinkList(ctx, conn, true); err != nil {
		return nil, err
	}
	if plan.search != nil {
		return queryLinkListSearch(ctx, conn, plan)
	}
	return queryWAPLinkListDataset(ctx, conn, plan)
}
