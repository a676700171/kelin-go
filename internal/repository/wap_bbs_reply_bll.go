package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapBBSReplyDAL struct {
	instance   legacy.Text
	connection *WAPBLLConnection
}

type WAPBBSReplyBLL struct {
	dal *wapBBSReplyDAL
	ctx context.Context
}

func (r *WAPBLLRuntime) LastBBSReplyInstance() legacy.Text {
	if r != nil {
		if value := r.bbsReplyLast.Load(); value != nil {
			return *value
		}
	}
	return legacy.Text{}
}

// The reply BLL owns a separate original static and one saved DAL/provider.
// Its constructor does not open a connection or query a reply table.
func (r *WAPBLLRuntime) NewBBSReplyBLL(ctx context.Context, instance legacy.Text) (*WAPBBSReplyBLL, error) {
	if r == nil {
		return nil, bbsReplyStoragePending("reply BLL runtime")
	}
	r.bbsReplyLast.Store(&instance)
	if r.Resolve == nil {
		return nil, bbsReplyStoragePending("reply connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPBBSReplyBLL{dal: &wapBBSReplyDAL{instance: instance, connection: connection}, ctx: ctx}, nil
}

func (b *WAPBBSReplyBLL) GetListVo(size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSReplyList, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPBBSReplyGetListVo(size, index, where, fields, order, total, direction, auth.WAPBBSReplyListSteps{
		Formatting: auth.WAPBBSListFormattingZhCN(),
		Connection: func() (any, error) { return b.dal.connection, nil },
		ExecuteDataset: func(saved any, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (*auth.WAPCounterDataset, error) {
			connection, ok := saved.(*WAPBLLConnection)
			if !ok {
				return nil, bbsReplyStoragePending("saved reply command provider")
			}
			return connection.QueryWAPBBSReplyList(b.ctx, command, source, parameters)
		},
	})
}

func (b *WAPBBSReplyBLL) Add(model *auth.WAPBBSReplyModel) (int64, error) {
	return b.AddControlled(model, auth.WAPBBSReplyAddSteps{})
}
