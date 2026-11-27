package repository

import (
	"context"
	"sync"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var wapAttachmentInstances sync.Map

type WAPAttachmentBLL struct {
	ctx        context.Context
	instance   legacy.Text
	connection *WAPBLLConnection
}

func (r *WAPBLLRuntime) LastAttachmentInstance() legacy.Text {
	if value, ok := wapAttachmentInstances.Load(r); ok {
		return value.(legacy.Text)
	}
	return legacy.Text{}
}

func (r *WAPBLLRuntime) NewAttachmentBLL(ctx context.Context, instance legacy.Text) (*WAPAttachmentBLL, error) {
	if r == nil {
		return nil, attachmentStoragePending("BLL runtime")
	}
	wapAttachmentInstances.Store(r, instance)
	if r.Resolve == nil {
		return nil, attachmentStoragePending("connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPAttachmentBLL{ctx: ctx, instance: instance, connection: connection}, nil
}

func (b *WAPAttachmentBLL) GetListVo(where legacy.Text) (*auth.WAPAttachmentList, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPAttachmentGetListVo(where, auth.WAPAttachmentListSteps{
		Formatting: auth.WAPAttachmentFormattingZhCN(),
		Connection: func() (any, error) { return b.connection, nil },
		ExecuteDataset: func(saved any, command int32, source legacy.Text) (*auth.WAPCounterDataset, error) {
			connection, ok := saved.(*WAPBLLConnection)
			if !ok {
				return nil, attachmentStoragePending("saved provider type")
			}
			return connection.QueryWAPAttachmentList(b.ctx, command, source)
		},
	})
}

func (r *WAPBLLRuntime) BindBookViewAttachment(ctx context.Context, p auth.WAPBookViewAttachmentSteps) auth.WAPBookViewAttachmentSteps {
	if p.Construct == nil {
		p.Construct = func(instance legacy.Text) (any, error) { return r.NewAttachmentBLL(ctx, instance) }
	}
	if p.GetList == nil {
		p.GetList = func(owner any, where legacy.Text) (*auth.WAPAttachmentList, error) {
			if owner == nil {
				return nil, legacy.ErrCLRNullString
			}
			b, ok := owner.(*WAPAttachmentBLL)
			if !ok {
				return nil, attachmentStoragePending("attachment BLL type")
			}
			return b.GetListVo(where)
		}
	}
	return p
}
