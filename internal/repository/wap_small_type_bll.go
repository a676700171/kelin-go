package repository

import (
	"context"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapSmallTypeDAL struct {
	instance   legacy.Text
	connection *WAPBLLConnection
}

type WAPSmallTypeBLL struct {
	dal *wapSmallTypeDAL
	ctx context.Context
}

func smallTypeListStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPSmallTypeListPending, stage)
}

func (r *WAPBLLRuntime) LastSmallTypeInstance() legacy.Text {
	if r != nil {
		if value := r.smallTypeLast.Load(); value != nil {
			return *value
		}
	}
	return legacy.Text{}
}

func (r *WAPBLLRuntime) NewSmallTypeBLL(ctx context.Context, instance legacy.Text) (*WAPSmallTypeBLL, error) {
	if r == nil {
		return nil, smallTypeListStoragePending("smallType BLL runtime")
	}
	r.smallTypeLast.Store(&instance)
	if r.Resolve == nil {
		return nil, smallTypeListStoragePending("smallType connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPSmallTypeBLL{dal: &wapSmallTypeDAL{instance: instance, connection: connection}, ctx: ctx}, nil
}

func (b *WAPSmallTypeBLL) GetListVo(size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPSmallTypeList, error) {
	return b.GetListVoControlled(size, index, where, fields, order, total, direction, auth.WAPSmallTypeDALListSteps{Formatting: auth.WAPBBSListFormattingZhCN()})
}

func (b *WAPSmallTypeBLL) Add(model *auth.WAPSmallTypeModel) (int32, error) {
	return b.AddControlled(model, auth.WAPSmallTypeDALAddSteps{})
}

func (b *WAPSmallTypeBLL) AddControlled(model *auth.WAPSmallTypeModel, p auth.WAPSmallTypeDALAddSteps) (int32, error) {
	if b == nil || b.dal == nil {
		return 0, legacy.ErrCLRNullString
	}
	p.Connection = func() (any, error) { return b.dal.connection, nil }
	if p.ExecuteScalar == nil {
		p.ExecuteScalar = func(saved any, command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (any, error) {
			connection, ok := saved.(*WAPBLLConnection)
			if !ok {
				return nil, smallTypeListStoragePending("Add saved provider receiver")
			}
			return connection.ExecuteWAPSmallTypeAdd(b.ctx, command, source, parameters)
		}
	}
	return auth.WAPSmallTypeAdd(model, p)
}

// Connection cannot be substituted after DAL construction; the default command
// uses the same saved provider and the dedicated list adapter.
func (b *WAPSmallTypeBLL) GetListVoControlled(size, index int64, where, fields, order legacy.Text, total int64, direction int32, steps auth.WAPSmallTypeDALListSteps) (*auth.WAPSmallTypeList, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	steps.Connection = func() (any, error) { return b.dal.connection, nil }
	if steps.ExecuteDataset == nil {
		steps.ExecuteDataset = func(saved any, command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (*auth.WAPCounterDataset, error) {
			connection, ok := saved.(*WAPBLLConnection)
			if !ok {
				return nil, smallTypeListStoragePending("saved smallType provider receiver")
			}
			return connection.QueryWAPSmallTypeList(b.ctx, command, source, parameters)
		}
	}
	return auth.WAPSmallTypeGetListVo(size, index, where, fields, order, total, direction, steps)
}
