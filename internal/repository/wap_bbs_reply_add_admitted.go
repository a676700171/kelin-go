package repository

import (
	"context"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Admission borrows the captured command and parameters immediately before the
// original executor. It must not mutate them or replay parameter preparation.
type WAPBBSReplyAddAdmission func(context.Context, *WAPBLLConnection, int32, legacy.Text, []*auth.WAPBBSReplyParameter) error

func (b *WAPBBSReplyBLL) AddAdmitted(model *auth.WAPBBSReplyModel, admit WAPBBSReplyAddAdmission) (int64, error) {
	return b.AddAdmittedControlled(model, admit, auth.WAPBBSReplyAddSteps{})
}

func (b *WAPBBSReplyBLL) AddAdmittedControlled(model *auth.WAPBBSReplyModel, admit WAPBBSReplyAddAdmission, steps auth.WAPBBSReplyAddSteps) (int64, error) {
	if admit == nil || b == nil || b.dal == nil {
		return b.AddControlled(model, steps)
	}
	ctx := b.ctx
	execute := steps.ExecuteScalar
	if execute == nil {
		execute = func(saved any, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (any, error) {
			connection, ok := saved.(*WAPBLLConnection)
			if !ok {
				return nil, fmt.Errorf("%w: saved reply command provider", auth.ErrWAPBBSReplyAddPending)
			}
			return connection.ExecuteWAPBBSReplyAdd(ctx, command, source, parameters)
		}
	}
	steps.ExecuteScalar = func(saved any, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (any, error) {
		connection, ok := saved.(*WAPBLLConnection)
		if !ok {
			return nil, fmt.Errorf("%w: saved reply command provider", auth.ErrWAPBBSReplyAddPending)
		}
		if err := admit(ctx, connection, command, source, parameters); err != nil {
			return nil, err
		}
		return execute(saved, command, source, parameters)
	}
	return b.AddControlled(model, steps)
}
