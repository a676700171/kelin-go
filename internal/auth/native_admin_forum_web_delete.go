package auth

import (
	"context"
	"errors"
	"reflect"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrNativeAdminForumWebDelete = errors.New("original WEB forum deletion is not admitted")
var ErrNativeAdminForumWebDeleteInput = errors.New("invalid original WEB forum deletion input")

type NativeAdminForumWebDeleteRequest struct {
	Command, Selection string
	Global             bool
}

type NativeAdminForumWebDeleteAdmission struct {
	Global                                     bool
	ScopeSiteID, ActorID, ActorSiteID, OwnerID int64
	Role                                       string
	Index                                      int
	PostID                                     int64
}

func (a NativeAdminForumWebDeleteAdmission) ScopeValid() bool {
	return a.ScopeSiteID > 0 && a.ActorID > 0 && a.ActorSiteID > 0 && a.OwnerID == a.ScopeSiteID &&
		(a.Role == "00" || !a.Global && (a.Role == "01" || a.Role == "03" || a.Role == "04"))
}
func (a NativeAdminForumWebDeleteAdmission) Valid() bool {
	return a.ScopeValid() && a.Index >= 0 && a.PostID > 0
}

type NativeAdminForumWebDeleteAuthorizer interface {
	AuthorizeNativeAdminForumWebDeleteBatch(context.Context, NativeAdminForumWebDeleteRequest) (NativeAdminForumWebDeleteAdmission, error)
	AuthorizeNativeAdminForumWebDeleteItem(context.Context, int, int64) (NativeAdminForumWebDeleteAdmission, error)
	RevalidateNativeAdminForumWebDelete(context.Context, NativeAdminForumWebDeleteAdmission) error
}

type NativeAdminForumWebDeleteFiles interface {
	DeleteNativeAdminForumWebFiles(context.Context, NativeAdminForumWebDeleteAdmission, []string, NativeAdminForumWebDeleteAuthorizer) (NativeAdminForumDeleteFilesReceipt, error)
}

// Reuse the genuine deletion receipt, not the update-command matched-row DTO.
type NativeAdminForumWebDeleteEntry = NativeAdminForumDeleteEntry

type NativeAdminForumWebDeleteRefresh struct {
	Global                              bool
	Total                               int64
	Page, PageSize, Pages, ReturnedRows int
}

func (b NativeAdminForumWebDeleteRefresh) Valid() bool {
	if b.Total < 0 || b.Total > 2147483647 || b.Page < 1 || b.PageSize < 1 || b.PageSize > 2147483647 || b.ReturnedRows < 0 || b.ReturnedRows > b.PageSize || int64(b.ReturnedRows) > b.Total {
		return false
	}
	pages := int64(1)
	if b.Total > 0 {
		pages = (b.Total-1)/int64(b.PageSize) + 1
	}
	return int64(b.Pages) == pages && b.Page <= b.Pages
}

type NativeAdminForumWebDeleteBinder interface {
	BindNativeAdminForumWebDelete(context.Context) (NativeAdminForumWebDeleteRefresh, error)
}

type NativeAdminForumWebDeleteLease interface {
	Apply(context.Context, int, int64) (NativeAdminForumWebDeleteEntry, error)
	Close() error
}

type NativeAdminForumWebDeleteWriter interface {
	OpenNativeAdminForumWebDelete(context.Context, NativeAdminForumWebDeleteRequest, NativeAdminForumWebDeleteAuthorizer) (NativeAdminForumWebDeleteLease, error)
}

type NativeAdminForumWebDeleteResult struct {
	Version                          int
	Global                           bool
	Entries                          []NativeAdminForumWebDeleteEntry
	FailedEntry                      *NativeAdminForumWebDeleteEntry
	FailedIndex                      int
	FailureStage                     string
	Attempted, Unconfirmed, Complete bool
	Refreshes                        int
	LastBinding                      *NativeAdminForumWebDeleteRefresh
}

func NativeAdminForumWebDeleteMissing(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return v.IsNil()
	}
	return false
}

type NativeAdminForumWebDelete struct {
	writer     NativeAdminForumWebDeleteWriter
	binder     NativeAdminForumWebDeleteBinder
	authorizer NativeAdminForumWebDeleteAuthorizer
}

func NewNativeAdminForumWebDelete(writer NativeAdminForumWebDeleteWriter, binder NativeAdminForumWebDeleteBinder, authorizer NativeAdminForumWebDeleteAuthorizer) (*NativeAdminForumWebDelete, error) {
	if NativeAdminForumWebDeleteMissing(writer) || NativeAdminForumWebDeleteMissing(binder) || NativeAdminForumWebDeleteMissing(authorizer) {
		return nil, ErrNativeAdminForumWebDelete
	}
	return &NativeAdminForumWebDelete{writer: writer, binder: binder, authorizer: authorizer}, nil
}

// DelRecords is ordered autocommit, not a retryable atomic batch. Global empty
// selection skips bindData; scoped empty selection still binds once.
func (s *NativeAdminForumWebDelete) Apply(ctx context.Context, request NativeAdminForumWebDeleteRequest) (out NativeAdminForumWebDeleteResult, err error) {
	out = NativeAdminForumWebDeleteResult{Version: 1, Global: request.Global, Entries: []NativeAdminForumWebDeleteEntry{}, FailedIndex: -1}
	if strings.ToLower(request.Command) != "del" {
		out.FailureStage = "input"
		return out, ErrNativeAdminForumWebDeleteInput
	}
	if ctx == nil || s == nil || NativeAdminForumWebDeleteMissing(s.writer) || NativeAdminForumWebDeleteMissing(s.binder) || NativeAdminForumWebDeleteMissing(s.authorizer) {
		out.FailureStage = "dependency"
		return out, ErrNativeAdminForumWebDelete
	}
	request.Command = "del"
	if request.Global && request.Selection == "" {
		if err := ctx.Err(); err != nil {
			out.FailureStage = "context"
			return out, err
		}
		out.Complete = true
		return out, nil
	}
	var lease NativeAdminForumWebDeleteLease
	defer func() {
		if !NativeAdminForumWebDeleteMissing(lease) {
			if e := lease.Close(); e != nil {
				if out.FailureStage == "" {
					out.FailureStage = "close"
				}
				err = errors.Join(err, e)
			}
		}
		binding, e := s.binder.BindNativeAdminForumWebDelete(ctx)
		if e == nil && (!binding.Valid() || binding.Global != request.Global) {
			e = ErrNativeAdminForumWebDelete
		}
		if e != nil {
			if out.FailureStage == "" {
				out.FailureStage = "refresh"
			}
			err = errors.Join(err, e)
		} else {
			out.Refreshes = 1
			out.LastBinding = &binding
		}
		want := 0
		if request.Selection != "" {
			want = len(strings.Split(request.Selection, ","))
		}
		out.Complete = err == nil && len(out.Entries) == want
	}()
	if request.Selection == "" {
		return out, nil
	}
	lease, err = s.writer.OpenNativeAdminForumWebDelete(ctx, request, s.authorizer)
	if err != nil || NativeAdminForumWebDeleteMissing(lease) {
		out.FailureStage = "open"
		return out, errors.Join(err, ErrNativeAdminForumWebDelete)
	}
	for index, part := range strings.Split(request.Selection, ",") {
		id, e := legacy.ParseInt64(part)
		if e != nil || id <= 0 {
			out.FailedIndex, out.FailureStage = index, "input"
			return out, errors.Join(e, ErrNativeAdminForumWebDeleteInput)
		}
		entry, e := lease.Apply(ctx, index, id)
		out.Attempted = out.Attempted || entry.Files.Attempted || entry.DatabaseAttempted
		if entry.Index != index || entry.PostID != id || entry.Attachments < 0 || entry.Posts < 0 || entry.Posts > 1 || entry.Replies < 0 || entry.Confirmed && (!entry.Files.Confirmed || entry.Stage != "complete") {
			e = errors.Join(e, ErrNativeAdminForumWebDelete)
			entry.Confirmed = false
		}
		if e != nil || !entry.Confirmed {
			out.FailedEntry, out.FailedIndex, out.FailureStage = &entry, index, entry.Stage
			out.Unconfirmed = entry.Files.Attempted || entry.DatabaseAttempted
			return out, errors.Join(e, ErrNativeAdminForumWebDelete)
		}
		out.Entries = append(out.Entries, entry)
	}
	return out, nil
}
