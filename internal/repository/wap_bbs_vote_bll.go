package repository

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapBBSVoteDAL struct {
	instance   legacy.Text
	connection *WAPBLLConnection
}
type WAPBBSVoteBLL struct {
	dal *wapBBSVoteDAL
	ctx context.Context
}

func (r *WAPBLLRuntime) LastBBSVoteInstance() legacy.Text {
	if r != nil {
		if value := r.bbsVoteLast.Load(); value != nil {
			return *value
		}
	}
	return legacy.Text{}
}

// The original vote BLL static is independent of the forum and reply statics.
// The DAL saves its provider at construction; it does not query a vote table.
func (r *WAPBLLRuntime) NewBBSVoteBLL(ctx context.Context, instance legacy.Text) (*WAPBBSVoteBLL, error) {
	if r == nil {
		return nil, bbsVoteStoragePending("vote BLL runtime")
	}
	r.bbsVoteLast.Store(&instance)
	if r.Resolve == nil {
		return nil, bbsVoteStoragePending("vote connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPBBSVoteBLL{dal: &wapBBSVoteDAL{instance: instance, connection: connection}, ctx: ctx}, nil
}

func (b *WAPBBSVoteBLL) GetListVo(size, index int32, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSVoteList, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPBBSVoteGetListVo(size, index, where, fields, order, total, direction, auth.WAPBBSVoteListSteps{
		Formatting: auth.WAPBBSVoteFormattingZhCN(),
		Connection: func() (any, error) { return b.dal.connection, nil },
		ExecuteDataset: func(saved any, command int32, source legacy.Text, parameters []*auth.WAPBBSVoteParameter) (*auth.WAPCounterDataset, error) {
			connection, ok := saved.(*WAPBLLConnection)
			if !ok {
				return nil, bbsVoteStoragePending("saved vote command provider")
			}
			return connection.QueryWAPBBSVoteList(b.ctx, command, source, parameters)
		},
	})
}
