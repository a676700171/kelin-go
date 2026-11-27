package auth

import (
	"context"

	"kelin-go/internal/legacy"
)

type WAPLinkListBuffer struct{ Values []*WAPLinkModel }

type WAPLinkListVoOptions struct {
	Query       WAPLinkListQueryOptions
	Mapper      WAPLinkListMapperSteps
	NewList     func() (*WAPLinkListBuffer, error)
	ListCreated func(*WAPLinkListBuffer)
}

func (d *WAPLinkListDAL) GetListVo(ctx context.Context, size, index int64, where, fields, order legacy.Text, total int64, direction int32, o WAPLinkListVoOptions) ([]*WAPLinkModel, error) {
	if d == nil {
		return nil, legacy.ErrCLRNullString
	}
	builder, err := linkQueryBuilder(o.Query)
	if err != nil {
		return nil, err
	}
	buffer, err := linkQueryObserved(o.Query, &WAPLinkListQueryEvent{Stage: "new-list", Index: -1}, func() (*WAPLinkListBuffer, error) {
		var buffer *WAPLinkListBuffer
		var err error
		if o.NewList == nil {
			buffer = &WAPLinkListBuffer{Values: make([]*WAPLinkModel, 0)}
		} else {
			buffer, err = o.NewList()
		}
		if err != nil {
			return nil, err
		}
		if buffer == nil || buffer.Values == nil || len(buffer.Values) != 0 {
			return nil, linkListQueryPending("new empty List buffer")
		}
		if o.ListCreated != nil {
			o.ListCreated(buffer)
		}
		return buffer, nil
	})
	if err != nil {
		return nil, err
	}
	dataset, err := d.linkListDataset(ctx, builder, size, index, where, fields, order, total, direction, o.Query)
	if err != nil {
		return nil, err
	}
	return mapWAPLinkListDataset(buffer, dataset, o.Mapper)
}
