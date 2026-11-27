package auth

import (
	"context"
	"errors"
	"reflect"
	"strings"

	"kelin-go/internal/legacy"
)

var (
	ErrNativeAdminForumReviewInput = errors.New("invalid native WEB forum review selection")
	ErrNativeAdminForumReviewPending = errors.New("native WEB forum review dependency is not admitted")
)

type NativeAdminForumReviewRequest struct { Command, Selection string }

type NativeAdminForumReviewAdmission struct {
	ScopeSiteID, ActorID, ActorSiteID, OwnerID int64
	ActorRole string
	Index int
	PostID, Desired int64
}

func (a NativeAdminForumReviewAdmission) ScopeValid() bool {
	return a.ScopeSiteID > 0 && a.ActorID > 0 && a.ActorSiteID > 0 && a.OwnerID == a.ScopeSiteID && a.ActorRole == "00" && (a.Desired == 0 || a.Desired == 1)
}

func (a NativeAdminForumReviewAdmission) Valid() bool { return a.ScopeValid() && a.Index >= 0 && a.PostID > 0 }

type NativeAdminForumReviewAuthorizer interface {
	AuthorizeNativeAdminForumReviewBatch(context.Context, NativeAdminForumReviewRequest, int64) (NativeAdminForumReviewAdmission, error)
	AuthorizeNativeAdminForumReviewItem(context.Context, int, int64, int64) (NativeAdminForumReviewAdmission, error)
	RevalidateNativeAdminForumReview(context.Context, NativeAdminForumReviewAdmission) error
}

type NativeAdminForumReviewEntry struct {
	Index int
	PostID, Desired int64
	WriteAttempted, Confirmed, Matched, Changed bool
}

type NativeAdminForumReviewResult struct {
	Version int
	Command string
	Entries []NativeAdminForumReviewEntry
	FailedEntry *NativeAdminForumReviewEntry
	FailedIndex int
	FailureStage string
	WriteAttempted, Unconfirmed, Complete bool
	Refreshes int
	LastBinding *NativeAdminForumReviewBinding
}

// Only query/pager receipt metadata crosses into the batch result/Session flash.
// The complete page DTO stays in the concrete request-local binder adapter.
type NativeAdminForumReviewBinding struct {
	Total int64
	Page, PageSize, Pages, ReturnedRows int
	OrderField string
	OrderType int
}

func (b NativeAdminForumReviewBinding) Valid() bool {
	if b.Total < 0 || b.Total > 2147483647 || b.Page < 1 || b.Page > 2147483647 || b.PageSize < 1 || b.PageSize > 2147483647 || b.Pages < 1 || b.Pages > 2147483647 || b.Page > b.Pages || b.ReturnedRows < 0 || b.ReturnedRows > b.PageSize || int64(b.ReturnedRows) > b.Total || b.OrderType != 0 && b.OrderType != 1 { return false }
	switch b.OrderField { case "id", "ischeck", "userid", "book_classid", "classname", "book_re", "book_click", "book_date": return true }
	return false
}

// One command connection is retained for the ordered, nontransactional batch.
// Apply must revalidate the genuine request-bound authority before DML and
// confirm the complete target row on that same lease. A writer is not proof.
type NativeAdminForumReviewLease interface {
	Apply(context.Context, int, int64, int64) (NativeAdminForumReviewEntry, error)
	Close() error
}

type NativeAdminForumReviewWriter interface {
	OpenNativeAdminForumReview(context.Context, NativeAdminForumReviewRequest, int64) (NativeAdminForumReviewLease, error)
}

// This is the real global WEB bindData producer, not a no-op callback and not
// the current site/class-filtered native forum list. Schema/view/pager admission
// and native Session authority must be enforced by its concrete implementation.
type NativeAdminForumReviewBinder interface { BindNativeAdminForumReview(context.Context) (NativeAdminForumReviewBinding, error) }

type NativeAdminForumReview struct {
	writer NativeAdminForumReviewWriter
	binder NativeAdminForumReviewBinder
}

func nativeAdminForumReviewMissing(value any) bool {
	if value == nil { return true }
	v := reflect.ValueOf(value)
	switch v.Kind() { case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice: return v.IsNil() }
	return false
}

func NewNativeAdminForumReview(writer NativeAdminForumReviewWriter, binder NativeAdminForumReviewBinder) (*NativeAdminForumReview, error) {
	if nativeAdminForumReviewMissing(writer) || nativeAdminForumReviewMissing(binder) { return nil, ErrNativeAdminForumReviewPending }
	return &NativeAdminForumReview{writer: writer, binder: binder}, nil
}

func nativeAdminForumReviewAction(command string) (string, int64, error) {
	command = strings.ToLower(command)
	switch command {
	case "check": return command, 0, nil
	case "uncheck": return command, 1, nil
	default: return command, 0, ErrNativeAdminForumReviewInput
	}
}

// The original uses raw SQL numeric tokens. The native parameterized bridge
// admits legitimate checkbox Int64 IDs only; it does not emulate SQL fragments.
// Parse one token immediately before its item, never normalize the whole batch.
func (s *NativeAdminForumReview) Apply(ctx context.Context, request NativeAdminForumReviewRequest) (out NativeAdminForumReviewResult, err error) {
	command, desired, err := nativeAdminForumReviewAction(request.Command)
	out = NativeAdminForumReviewResult{Version: 1, Command: command, Entries: []NativeAdminForumReviewEntry{}, FailedIndex: -1}
	if err != nil { out.FailureStage = "input"; return out, err }
	if ctx == nil || s == nil || nativeAdminForumReviewMissing(s.writer) || nativeAdminForumReviewMissing(s.binder) { out.FailureStage = "dependency"; return out, ErrNativeAdminForumReviewPending }
	if err := ctx.Err(); err != nil { out.FailureStage = "open"; return out, err }
	if request.Selection == "" { out.Complete = true; return out, nil }
	request.Command = command
	lease, err := s.writer.OpenNativeAdminForumReview(ctx, request, desired)
	if err != nil { out.FailureStage = "open"; return out, err }
	if nativeAdminForumReviewMissing(lease) { out.FailureStage = "open"; return out, ErrNativeAdminForumReviewPending }
	closed := false
	defer func() { if !closed { _ = lease.Close() } }()
	parts := strings.Split(request.Selection, ",")
	for index, part := range parts {
		id, parseErr := legacy.ParseInt64(part)
		if parseErr != nil || id <= 0 {
			out.FailedIndex, out.FailureStage = index, "input"
			err = errors.Join(ErrNativeAdminForumReviewInput, parseErr)
			break
		}
		entry, itemErr := lease.Apply(ctx, index, id, desired)
		out.WriteAttempted = out.WriteAttempted || entry.WriteAttempted
		if entry.Index != index || entry.PostID != id || entry.Desired != desired || entry.Changed && !entry.Matched || !entry.WriteAttempted && (entry.Matched || entry.Changed || entry.Confirmed) {
			itemErr = errors.Join(itemErr, ErrNativeAdminForumReviewPending)
			entry.Confirmed = false
		}
		if itemErr != nil || !entry.Confirmed {
			out.FailedIndex, out.FailureStage = index, "item"
			out.FailedEntry = &entry
			out.Unconfirmed = entry.WriteAttempted
			err = errors.Join(itemErr, ErrNativeAdminForumReviewPending)
			break
		}
		out.Entries = append(out.Entries, entry)
		if command == "uncheck" {
			binding, bindErr := s.binder.BindNativeAdminForumReview(ctx)
			if bindErr == nil && !binding.Valid() { bindErr = ErrNativeAdminForumReviewPending }
			if bindErr != nil {
				out.FailedIndex, out.FailureStage = index, "refresh"
				err = bindErr
				break
			}
			out.Refreshes++
			out.LastBinding = &binding
		}
	}
	// CheckRecords closes its command connection before its sole bindData call.
	// A cleanup failure does not erase complete per-item readback receipts.
	closed = true
	if closeErr := lease.Close(); closeErr != nil {
		if err == nil { out.FailureStage = "close" }
		err = errors.Join(err, closeErr)
		return out, err
	}
	if command == "check" {
		binding, bindErr := s.binder.BindNativeAdminForumReview(ctx)
		if bindErr == nil && !binding.Valid() { bindErr = ErrNativeAdminForumReviewPending }
		if bindErr != nil {
			if err == nil { out.FailureStage = "refresh" }
			err = errors.Join(err, bindErr)
		} else { out.Refreshes++; out.LastBinding = &binding }
	}
	out.Complete = err == nil && len(out.Entries) == len(parts)
	return out, err
}
