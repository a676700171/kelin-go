package repository

import (
	"context"
	"errors"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type NativeGroupViewPermissionRepository struct {
	Runtime  *WAPBLLRuntime
	Instance legacy.Text
}

// Keep the real BLL receivers from construction through Count/GetListVo. The
// existing DAL adapters own exact-token filtering and parameterized reads.
func (r NativeGroupViewPermissionRepository) GroupViewPageSteps(ctx context.Context, instance legacy.Text) (auth.WAPToGroupViewPageSteps, error) {
	if ctx == nil || r.Runtime == nil || r.Instance == nil || !slices.Equal(instance, r.Instance) {
		return auth.WAPToGroupViewPageSteps{}, auth.ErrWAPToGroupViewPending
	}
	return auth.WAPToGroupViewPageSteps{
		NewSmallTypeBLL: func(value legacy.Text) (any, error) {
			if !slices.Equal(value, r.Instance) {
				return nil, auth.ErrWAPToGroupViewPending
			}
			return r.Runtime.NewSmallTypeBLL(ctx, value)
		},
		NewClassBLL: func(value legacy.Text) (any, error) {
			if !slices.Equal(value, r.Instance) {
				return nil, auth.ErrWAPToGroupViewPending
			}
			return r.Runtime.NewClassBLL(ctx, value)
		},
		GetSmallTypes: func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPSmallTypeList, error) {
			bll, ok := owner.(*WAPSmallTypeBLL)
			if !ok || bll == nil {
				return nil, auth.ErrWAPToGroupViewPending
			}
			return bll.GetListVo(size, page, where, fields, order, total, direction)
		},
		GetListCount: func(owner any, where legacy.Text) (int32, error) {
			bll, ok := owner.(*WAPClassBLL)
			if !ok || bll == nil {
				return 0, auth.ErrWAPToGroupViewClassPending
			}
			return bll.ToGroupViewGetListCount(where)
		},
		GetListVo: func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPClassList, error) {
			bll, ok := owner.(*WAPClassBLL)
			if !ok || bll == nil {
				return nil, auth.ErrWAPToGroupViewClassPending
			}
			return bll.ToGroupViewGetListVo(size, page, where, fields, order, total, direction)
		},
		IsPending: func(err error) bool {
			return errors.Is(err, auth.ErrWAPToGroupViewPending) || errors.Is(err, auth.ErrWAPToGroupViewClassPending) || errors.Is(err, ErrWAPClassPathPending)
		},
	}, nil
}
