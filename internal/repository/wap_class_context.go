package repository

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPClassArgumentNull = errors.New("original Int64.Parse class argument was null")

// WAPClassInfo is the original WapTool.getClassInfo parse/lookup boundary. It
// does not substitute a root on a missing row or apply any manager permissions.
func (r Users) WAPClassInfo(ctx context.Context, site, column legacy.Text) (*auth.WAPClassModel, error) {
	if site == nil {
		return nil, ErrWAPClassArgumentNull
	}
	siteID, err := legacy.ParseInt64(site.String())
	if err != nil {
		return nil, err
	}
	if column == nil {
		return nil, ErrWAPClassArgumentNull
	}
	classID, err := legacy.ParseInt64(column.String())
	if err != nil {
		return nil, err
	}
	model, err := r.GetClassInfo(ctx, siteID, classID)
	if err != nil {
		return nil, err
	}
	return auth.WAPClassModelFromInfo(model), nil
}
