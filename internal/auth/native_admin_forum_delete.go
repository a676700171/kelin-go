package auth

import (
	"context"
	"errors"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrNativeAdminForumDelete = errors.New("native WEB global forum deletion is not admitted")
var ErrNativeAdminForumDeleteInput = errors.New("invalid native WEB global forum deletion selection")

type NativeAdminForumDeleteRequest struct{ Command, Selection string }
type NativeAdminForumDeleteBinding = NativeAdminForumReviewBinding
type NativeAdminForumDeleteAdmission struct {
	ScopeSiteID, ActorID, ActorSiteID, OwnerID int64
	ActorRole                                  string
	Index                                      int
	PostID                                     int64
}

func (a NativeAdminForumDeleteAdmission) ScopeValid() bool {
	return a.ScopeSiteID > 0 && a.ActorID > 0 && a.ActorSiteID > 0 && a.OwnerID == a.ScopeSiteID && a.ActorRole == "00"
}
func (a NativeAdminForumDeleteAdmission) Valid() bool {
	return a.ScopeValid() && a.Index >= 0 && a.PostID > 0
}

type NativeAdminForumDeleteAuthorizer interface {
	AuthorizeNativeAdminForumDeleteBatch(context.Context, NativeAdminForumDeleteRequest) (NativeAdminForumDeleteAdmission, error)
	AuthorizeNativeAdminForumDeleteItem(context.Context, int, int64) (NativeAdminForumDeleteAdmission, error)
	RevalidateNativeAdminForumDelete(context.Context, NativeAdminForumDeleteAdmission) error
}
type NativeAdminForumDeleteFilesReceipt struct {
	Attempted, Confirmed, StoppedByExtension bool
	Deleted                                  int
}
type NativeAdminForumDeleteFiles interface {
	DeleteNativeAdminForumFiles(context.Context, NativeAdminForumDeleteAdmission, []string, NativeAdminForumDeleteAuthorizer) (NativeAdminForumDeleteFilesReceipt, error)
}
type NativeAdminForumDeleteEntry struct {
	Index                                     int
	PostID                                    int64
	Stage                                     string
	Files                                     NativeAdminForumDeleteFilesReceipt
	DatabaseAttempted, Confirmed, MatchedPost bool
	Attachments, Posts, Replies               int64
}
type NativeAdminForumDeleteResult struct {
	Version                          int
	Command                          string
	Entries                          []NativeAdminForumDeleteEntry
	FailedEntry                      *NativeAdminForumDeleteEntry
	FailedIndex                      int
	FailureStage                     string
	Attempted, Unconfirmed, Complete bool
	Refreshes                        int
	LastBinding                      *NativeAdminForumReviewBinding
}
type NativeAdminForumDeleteLease interface {
	Apply(context.Context, int, int64) (NativeAdminForumDeleteEntry, error)
	Close() error
}
type NativeAdminForumDeleteWriter interface {
	OpenNativeAdminForumDelete(context.Context, NativeAdminForumDeleteRequest) (NativeAdminForumDeleteLease, error)
}
type NativeAdminForumDeleteBinder interface {
	BindNativeAdminForumDelete(context.Context) (NativeAdminForumReviewBinding, error)
}
type NativeAdminForumDelete struct {
	writer NativeAdminForumDeleteWriter
	binder NativeAdminForumDeleteBinder
}

func NewNativeAdminForumDelete(writer NativeAdminForumDeleteWriter, binder NativeAdminForumDeleteBinder) (*NativeAdminForumDelete, error) {
	if nativeAdminForumReviewMissing(writer) || nativeAdminForumReviewMissing(binder) {
		return nil, ErrNativeAdminForumDelete
	}
	return &NativeAdminForumDelete{writer: writer, binder: binder}, nil
}

// Latest WEB DelRecords keeps CSV order/duplicates, stops at the first failure,
// and calls bindData once even after a caught error. Native lease cleanup also
// runs on failure; the original SqlConnection.Close only runs on success.
// It does not run the mobile delete/reward/message/cache-clear business path.
func (s *NativeAdminForumDelete) Apply(ctx context.Context, request NativeAdminForumDeleteRequest) (out NativeAdminForumDeleteResult, err error) {
	out = NativeAdminForumDeleteResult{Version: 1, Command: strings.ToLower(request.Command), Entries: []NativeAdminForumDeleteEntry{}, FailedIndex: -1}
	if out.Command != "del" {
		out.FailureStage = "input"
		return out, ErrNativeAdminForumDeleteInput
	}
	if ctx == nil || s == nil || nativeAdminForumReviewMissing(s.writer) || nativeAdminForumReviewMissing(s.binder) {
		out.FailureStage = "dependency"
		return out, ErrNativeAdminForumDelete
	}
	if request.Selection == "" {
		out.Complete = true
		return out, nil
	}
	request.Command = "del"
	var lease NativeAdminForumDeleteLease
	defer func() {
		if !nativeAdminForumReviewMissing(lease) {
			if closeErr := lease.Close(); closeErr != nil {
				if out.FailureStage == "" {
					out.FailureStage = "close"
				}
				err = errors.Join(err, closeErr)
			}
		}
		binding, bindErr := s.binder.BindNativeAdminForumDelete(ctx)
		if bindErr == nil && !binding.Valid() {
			bindErr = ErrNativeAdminForumDelete
		}
		if bindErr != nil {
			if out.FailureStage == "" {
				out.FailureStage = "refresh"
			}
			err = errors.Join(err, bindErr)
		} else {
			out.Refreshes = 1
			out.LastBinding = &binding
		}
		out.Complete = err == nil && len(out.Entries) == len(strings.Split(request.Selection, ","))
	}()
	lease, err = s.writer.OpenNativeAdminForumDelete(ctx, request)
	if err != nil || nativeAdminForumReviewMissing(lease) {
		out.FailureStage = "open"
		return out, errors.Join(err, ErrNativeAdminForumDelete)
	}
	for index, part := range strings.Split(request.Selection, ",") {
		id, parseErr := legacy.ParseInt64(part)
		if parseErr != nil || id <= 0 {
			out.FailedIndex, out.FailureStage = index, "input"
			return out, errors.Join(ErrNativeAdminForumDeleteInput, parseErr)
		}
		entry, itemErr := lease.Apply(ctx, index, id)
		out.Attempted = out.Attempted || entry.Files.Attempted || entry.DatabaseAttempted
		if entry.Index != index || entry.PostID != id || entry.Attachments < 0 || entry.Posts < 0 || entry.Posts > 1 || entry.Replies < 0 || entry.Confirmed && !entry.Files.Confirmed {
			itemErr = errors.Join(itemErr, ErrNativeAdminForumDelete)
			entry.Confirmed = false
		}
		if itemErr != nil || !entry.Confirmed {
			out.FailedIndex, out.FailureStage, out.FailedEntry = index, entry.Stage, &entry
			out.Unconfirmed = entry.Files.Attempted || entry.DatabaseAttempted
			return out, errors.Join(itemErr, ErrNativeAdminForumDelete)
		}
		out.Entries = append(out.Entries, entry)
	}
	return out, nil
}
