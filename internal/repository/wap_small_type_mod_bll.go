package repository

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (b *WAPSmallTypeBLL) GetModel(id int64) (*auth.WAPSmallTypeModel, error) {
	return b.GetModelControlled(id, auth.WAPSmallTypeDALGetModelSteps{Formatting: auth.WAPBBSListFormattingZhCN()})
}

func (b *WAPSmallTypeBLL) GetModelControlled(id int64, p auth.WAPSmallTypeDALGetModelSteps) (*auth.WAPSmallTypeModel, error) {
	if b == nil || b.dal == nil {
		return nil, legacy.ErrCLRNullString
	}
	p.Connection = func() (any, error) { return b.dal.connection, nil }
	if p.ExecuteDataset == nil {
		p.ExecuteDataset = func(saved any, command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (*auth.WAPCounterDataset, error) {
			connection, ok := saved.(*WAPBLLConnection)
			if !ok {
				return nil, smallTypeListStoragePending("GetModel saved provider receiver")
			}
			return connection.QueryWAPSmallTypeGetModel(b.ctx, command, source, parameters)
		}
	}
	return auth.WAPSmallTypeGetModel(id, p)
}

func (b *WAPSmallTypeBLL) Update(model *auth.WAPSmallTypeModel) error {
	return b.UpdateControlled(model, auth.WAPSmallTypeDALUpdateSteps{})
}

func (b *WAPSmallTypeBLL) UpdateControlled(model *auth.WAPSmallTypeModel, p auth.WAPSmallTypeDALUpdateSteps) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	p.Connection = func() (any, error) { return b.dal.connection, nil }
	if p.ExecuteNonQuery == nil {
		p.ExecuteNonQuery = func(saved any, command int32, source legacy.Text, parameters []*auth.WAPSmallTypeParameter) (int64, error) {
			connection, ok := saved.(*WAPBLLConnection)
			if !ok {
				return 0, smallTypeListStoragePending("Update saved provider receiver")
			}
			return connection.ExecuteWAPSmallTypeUpdate(b.ctx, command, source, parameters)
		}
	}
	return auth.WAPSmallTypeUpdate(model, p)
}
