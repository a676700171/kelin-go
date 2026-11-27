package repository

import (
	"context"
	"reflect"

	"kelin-go/internal/legacy"
)

// One admitted daily-statistic domain; zero belongs exclusively to the retained
// member entrypoint. This is a repository scope, not proof of link ownership.
type NativeLinkCountScope struct{ SiteID, LinkID int64 }

type nativeLinkCountOperation struct {
	scope NativeLinkCountScope
	owner NativeMemberCountOperation
}

// Reuse the actual guarded count repository, including duplicate cleanup,
// complete-row CAS, identity checks and full readbacks. The wrapper seals the
// positive LinkID domain through daily, totals and detail operations rather
// than rewriting one SQL literal or providing a fixed-success implementation.
func OpenNativeLinkCount(ctx context.Context, store NativeMemberCountStore, binding NativeMemberCountBinding, scope NativeLinkCountScope) (NativeMemberCountOperation, error) {
	if ctx == nil || store == nil || scope.SiteID <= 0 || scope.LinkID <= 0 {
		return nil, ErrNativeMemberCountUnavailable
	}
	v := reflect.ValueOf(store)
	if (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) && v.IsNil() {
		return nil, ErrNativeMemberCountUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	owner, err := store.OpenNativeMemberCount(ctx, binding)
	if err != nil {
		return nil, err
	}
	if owner == nil {
		return nil, ErrNativeMemberCountUnavailable
	}
	v = reflect.ValueOf(owner)
	if (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) && v.IsNil() {
		return nil, ErrNativeMemberCountUnavailable
	}
	return &nativeLinkCountOperation{scope: scope, owner: owner}, nil
}

func (o *nativeLinkCountOperation) ReadDaily(site, types int64) (*NativeMemberCountDailyRecord, NativeMemberCountReceipt, error) {
	if o == nil || o.owner == nil || site != o.scope.SiteID || types != o.scope.LinkID {
		return nil, NativeMemberCountReceipt{Stage: "link daily scope"}, ErrNativeMemberCountUnavailable
	}
	return o.owner.ReadDaily(site, types)
}

func (o *nativeLinkCountOperation) SaveDaily(before *NativeMemberCountDailyRecord, row NativeMemberCountDaily) (int64, NativeMemberCountReceipt, error) {
	if o == nil || o.owner == nil || row.SiteID != o.scope.SiteID || row.Types != o.scope.LinkID ||
		before != nil && (before.Model.SiteID != o.scope.SiteID || before.Model.Types != o.scope.LinkID) {
		return 0, NativeMemberCountReceipt{Stage: "link daily save scope"}, ErrNativeMemberCountUnavailable
	}
	return o.owner.SaveDaily(before, row)
}

func (o *nativeLinkCountOperation) AddSiteTotals(owner legacy.Text, pages int64, first bool) (NativeMemberCountReceipt, error) {
	if o == nil || o.owner == nil || owner.String() != "wap" {
		return NativeMemberCountReceipt{Stage: "link site totals scope"}, ErrNativeMemberCountUnavailable
	}
	return o.owner.AddSiteTotals(owner, pages, first)
}

func (o *nativeLinkCountOperation) InsertDetail(row NativeMemberCountDetail) (NativeMemberCountReceipt, error) {
	if o == nil || o.owner == nil || row.SiteID != o.scope.SiteID || row.Types != o.scope.LinkID || row.UserID != 0 {
		return NativeMemberCountReceipt{Stage: "link detail scope"}, ErrNativeMemberCountUnavailable
	}
	// Preserve ordinary suppressed INSERT errors and explicit RepairRequired.
	// Never reinterpret a link detail failure as a successful schema repair.
	return o.owner.InsertDetail(row)
}

func (o *nativeLinkCountOperation) Close() error {
	if o == nil || o.owner == nil {
		return nil
	}
	return o.owner.Close()
}
