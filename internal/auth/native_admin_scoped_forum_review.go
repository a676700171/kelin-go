package auth

import (
	"context"
	"errors"
	"strings"

	"kelin-go/internal/legacy"
)

// Scoped authorization is distinct from the existing global WEB role00 ABI.
// Original admin_userlistWAP.gocheck uses the second allow01/empty-class gate.
type NativeAdminScopedForumReviewAdmission struct {
	SiteID, ActorID, OwnerID int64
	Role                     string
	Index                    int
	PostID, Desired          int64
}

func (a NativeAdminScopedForumReviewAdmission) ScopeValid() bool {
	return a.SiteID > 0 && a.ActorID > 0 && a.OwnerID == a.SiteID && a.Role == "01" && (a.Desired == 0 || a.Desired == 1)
}

func (a NativeAdminScopedForumReviewAdmission) Valid() bool {
	return a.ScopeValid() && a.Index >= 0 && a.PostID > 0
}

type NativeAdminScopedForumReviewAuthorizer interface {
	AuthorizeNativeAdminScopedForumReviewBatch(context.Context, NativeAdminForumReviewRequest, int64) (NativeAdminScopedForumReviewAdmission, error)
	AuthorizeNativeAdminScopedForumReviewItem(context.Context, int, int64, int64) (NativeAdminScopedForumReviewAdmission, error)
	RevalidateNativeAdminScopedForumReview(context.Context, NativeAdminScopedForumReviewAdmission) error
}

type NativeAdminScopedForumReviewWriter interface {
	OpenNativeAdminScopedForumReview(context.Context, NativeAdminForumReviewRequest, int64) (NativeAdminForumReviewLease, error)
}

type NativeAdminScopedForumReview struct {
	writer NativeAdminScopedForumReviewWriter
}

func NewNativeAdminScopedForumReview(writer NativeAdminScopedForumReviewWriter) (*NativeAdminScopedForumReview, error) {
	if nativeAdminForumReviewMissing(writer) {
		return nil, ErrNativeAdminForumReviewPending
	}
	return &NativeAdminScopedForumReview{writer: writer}, nil
}

// The selected-checkbox bridge executes the original single-post site-bound
// gocheck branch once per selected row. It never invokes the role00 WEB writer,
// global binder, or gocheckall's different whole-site statement.
func (s *NativeAdminScopedForumReview) Apply(ctx context.Context, request NativeAdminForumReviewRequest) (out NativeAdminForumReviewResult, err error) {
	command, desired, err := nativeAdminForumReviewAction(request.Command)
	out = NativeAdminForumReviewResult{Version: 1, Command: command, Entries: []NativeAdminForumReviewEntry{}, FailedIndex: -1}
	if err != nil {
		out.FailureStage = "input"
		return out, err
	}
	if s == nil || ctx == nil || nativeAdminForumReviewMissing(s.writer) {
		out.FailureStage = "dependency"
		return out, ErrNativeAdminForumReviewPending
	}
	if err := ctx.Err(); err != nil {
		out.FailureStage = "open"
		return out, err
	}
	if request.Selection == "" {
		out.Complete = true
		return out, nil
	}
	request.Command = command
	lease, err := s.writer.OpenNativeAdminScopedForumReview(ctx, request, desired)
	if err != nil {
		out.FailureStage = "open"
		return out, err
	}
	if nativeAdminForumReviewMissing(lease) {
		out.FailureStage = "open"
		return out, ErrNativeAdminForumReviewPending
	}
	return applyNativeAdminScopedForumReviewLease(ctx, lease, request, out, desired)
}

func applyNativeAdminScopedForumReviewLease(ctx context.Context, lease NativeAdminForumReviewLease, request NativeAdminForumReviewRequest, out NativeAdminForumReviewResult, desired int64) (NativeAdminForumReviewResult, error) {
	var err error
	closed := false
	defer func() {
		if !closed {
			_ = lease.Close()
		}
	}()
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
			out.FailedIndex, out.FailureStage, out.FailedEntry = index, "item", &entry
			out.Unconfirmed = entry.WriteAttempted
			err = errors.Join(itemErr, ErrNativeAdminForumReviewPending)
			break
		}
		out.Entries = append(out.Entries, entry)
	}
	closed = true
	if closeErr := lease.Close(); closeErr != nil {
		if err == nil {
			out.FailureStage = "close"
		}
		err = errors.Join(err, closeErr)
	}
	out.Complete = err == nil && len(out.Entries) == len(parts)
	return out, err
}
