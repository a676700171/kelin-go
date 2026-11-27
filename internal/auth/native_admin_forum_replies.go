package auth

import (
	"context"
	"errors"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrNativeAdminForumRepliesPending = errors.New("native admin forum replies dependency is not admitted")
var ErrNativeAdminForumRepliesInput = errors.New("invalid native admin forum replies selection")
var ErrNativeAdminForumRepliesDenied = errors.New("native admin forum replies permission denied")
var ErrNativeAdminForumRepliesSiteReview = errors.New("site contents require super administrator review")

type NativeAdminForumRepliesRequest struct {
	Global             bool
	Command, Selection string
}

// Values must come from fresh genuine WEB session/password admission and raw
// site-owner user.isCheck. They are not accepted as browser form authority.
type NativeAdminForumRepliesAdmission struct {
	Global                                bool
	SiteID, ActorID, ActorSiteID, OwnerID int64
	Role, IsCheckSite                     string
	Index                                 int
	ReplyID                               int64
	Command                               string
}

func (a NativeAdminForumRepliesAdmission) ReadAllowed() bool {
	if a.SiteID <= 0 || a.ActorID <= 0 || a.ActorSiteID <= 0 || a.OwnerID != a.SiteID {
		return false
	}
	if a.Global {
		return a.Role == "00"
	}
	return a.Role == "00" || a.Role == "01" || a.Role == "03" || a.Role == "04"
}

func (a NativeAdminForumRepliesAdmission) CommandAllowed() error {
	if !a.ReadAllowed() {
		return ErrNativeAdminForumRepliesDenied
	}
	switch a.Command {
	case "del":
		return nil
	case "check", "uncheck":
		if !a.Global {
			if a.Role != "00" && a.Role != "01" {
				return ErrNativeAdminForumRepliesDenied
			}
			if a.Role != "00" && a.IsCheckSite == "1" {
				return ErrNativeAdminForumRepliesSiteReview
			}
		}
		return nil
	default:
		return ErrNativeAdminForumRepliesInput
	}
}

type NativeAdminForumRepliesAuthorizer interface {
	AuthorizeNativeAdminForumRepliesBatch(context.Context, NativeAdminForumRepliesRequest) (NativeAdminForumRepliesAdmission, error)
	AuthorizeNativeAdminForumRepliesItem(context.Context, int, int64) (NativeAdminForumRepliesAdmission, error)
	RevalidateNativeAdminForumReplies(context.Context, NativeAdminForumRepliesAdmission) error
}

type NativeAdminForumRepliesEntry struct {
	Index                                          int
	ReplyID                                        int64
	Command, Stage                                 string
	Files                                          NativeAdminForumDeleteFilesReceipt
	DatabaseAttempted, Confirmed, Matched, Changed bool
	AttachmentRows, ReplyRows, OriginalCounterRows int64
}

type NativeAdminForumRepliesBinding struct {
	Total                               int64
	Page, PageSize, Pages, ReturnedRows int
	OrderField                          string
	OrderType                           int
}

func (b NativeAdminForumRepliesBinding) Valid() bool {
	if b.Total < 0 || b.Total > 2147483647 || b.Page < 1 || b.Page > 2147483647 || b.PageSize < 1 || b.PageSize > 2147483647 || b.Pages < 1 || b.Pages > 2147483647 || b.Page > b.Pages || b.ReturnedRows < 0 || b.ReturnedRows > b.PageSize || int64(b.ReturnedRows) > b.Total || b.OrderType != 0 && b.OrderType != 1 {
		return false
	}
	switch b.OrderField {
	case "id", "ischeck", "devid", "classid", "bookid", "nickname", "redate":
		return true
	}
	return false
}

// Apply's mandatory concrete contract for del is, in this order:
// read bbsre attachments; original DeleteFile("bbs", files+"|"); delete those
// attachments; Delete(replyID) without site; execute the original counter tail.
// All steps are ordered/autocommit, freshly authorized before each effect,
// and read back on the actual admitted command lease. A partial receipt is not
// discarded if a later step fails. There is no transaction or hidden retry.
// Global counter tail reads wap_bbsre AFTER its deletion. Scoped counter tail
// intentionally uses wap_book/wap_bookre, not the forum tables. Those two tables
// and scoped filesystem effects must have real independent write qualification.
// Apply check/uncheck changes only isCheck; scoped DML also limits devid=SiteID.
type NativeAdminForumRepliesLease interface {
	Apply(context.Context, int, int64) (NativeAdminForumRepliesEntry, error)
	Close() error
}

type NativeAdminForumRepliesWriter interface {
	OpenNativeAdminForumReplies(context.Context, NativeAdminForumRepliesRequest) (NativeAdminForumRepliesLease, error)
}

type NativeAdminForumRepliesBinder interface {
	BindNativeAdminForumReplies(context.Context) (NativeAdminForumRepliesBinding, error)
}

type NativeAdminForumRepliesResult struct {
	Version                          int
	Command                          string
	Entries                          []NativeAdminForumRepliesEntry
	FailedEntry                      *NativeAdminForumRepliesEntry
	FailedIndex                      int
	FailureStage                     string
	Attempted, Unconfirmed, Complete bool
	Refreshes                        int
	LastBinding                      *NativeAdminForumRepliesBinding
}

type NativeAdminForumReplies struct {
	writer NativeAdminForumRepliesWriter
	binder NativeAdminForumRepliesBinder
}

func NewNativeAdminForumReplies(writer NativeAdminForumRepliesWriter, binder NativeAdminForumRepliesBinder) (*NativeAdminForumReplies, error) {
	if nativeAdminForumReviewMissing(writer) || nativeAdminForumReviewMissing(binder) {
		return nil, ErrNativeAdminForumRepliesPending
	}
	return &NativeAdminForumReplies{writer: writer, binder: binder}, nil
}

func nativeAdminForumRepliesEntryValid(entry NativeAdminForumRepliesEntry, index int, id int64, command string) bool {
	if entry.Index != index || entry.ReplyID != id || entry.Command != command || entry.Files.Deleted < 0 || entry.AttachmentRows < 0 || entry.ReplyRows < 0 || entry.ReplyRows > 1 || entry.OriginalCounterRows < 0 || entry.OriginalCounterRows > 1 || entry.Changed && !entry.Matched {
		return false
	}
	if command == "del" {
		return !entry.Confirmed || entry.Files.Confirmed && entry.DatabaseAttempted
	}
	return entry.Files == (NativeAdminForumDeleteFilesReceipt{}) && entry.AttachmentRows == 0 && entry.ReplyRows == 0 && entry.OriginalCounterRows == 0 && (!entry.Confirmed || entry.DatabaseAttempted)
}

// Empty selection has no effects. Nonempty CSV keeps order and duplicates and
// parses just before each item, preserving confirmed earlier effects on a late
// bad token. The browser checkbox domain is positive Int64; SQL fragments are
// not interpreted by the native bridge. All three original methods rebind once.
func (s *NativeAdminForumReplies) Apply(ctx context.Context, request NativeAdminForumRepliesRequest) (out NativeAdminForumRepliesResult, err error) {
	out = NativeAdminForumRepliesResult{Version: 1, Command: strings.ToLower(request.Command), Entries: []NativeAdminForumRepliesEntry{}, FailedIndex: -1}
	if out.Command != "check" && out.Command != "uncheck" && out.Command != "del" {
		out.FailureStage = "input"
		return out, ErrNativeAdminForumRepliesInput
	}
	if s == nil || ctx == nil || nativeAdminForumReviewMissing(s.writer) || nativeAdminForumReviewMissing(s.binder) {
		out.FailureStage = "dependency"
		return out, ErrNativeAdminForumRepliesPending
	}
	if request.Selection == "" {
		out.Complete = true
		return out, nil
	}
	if err := ctx.Err(); err != nil {
		out.FailureStage = "open"
		return out, err
	}
	request.Command = out.Command
	var lease NativeAdminForumRepliesLease
	defer func() {
		if !nativeAdminForumReviewMissing(lease) {
			if closeErr := lease.Close(); closeErr != nil {
				if out.FailureStage == "" {
					out.FailureStage = "close"
				}
				err = errors.Join(err, closeErr)
			}
		}
		binding, bindErr := s.binder.BindNativeAdminForumReplies(ctx)
		if bindErr == nil && !binding.Valid() {
			bindErr = ErrNativeAdminForumRepliesPending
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
	lease, err = s.writer.OpenNativeAdminForumReplies(ctx, request)
	if err != nil || nativeAdminForumReviewMissing(lease) {
		out.FailureStage = "open"
		return out, errors.Join(err, ErrNativeAdminForumRepliesPending)
	}
	for index, part := range strings.Split(request.Selection, ",") {
		id, parseErr := legacy.ParseInt64(part)
		if parseErr != nil || id <= 0 {
			out.FailedIndex, out.FailureStage = index, "input"
			return out, errors.Join(ErrNativeAdminForumRepliesInput, parseErr)
		}
		entry, itemErr := lease.Apply(ctx, index, id)
		out.Attempted = out.Attempted || entry.DatabaseAttempted || entry.Files.Attempted
		if !nativeAdminForumRepliesEntryValid(entry, index, id, out.Command) {
			entry.Confirmed = false
			itemErr = errors.Join(itemErr, ErrNativeAdminForumRepliesPending)
		}
		if itemErr != nil || !entry.Confirmed {
			out.FailedIndex, out.FailureStage, out.FailedEntry = index, entry.Stage, &entry
			if out.FailureStage == "" {
				out.FailureStage = "item"
			}
			out.Unconfirmed = entry.DatabaseAttempted || entry.Files.Attempted
			return out, errors.Join(itemErr, ErrNativeAdminForumRepliesPending)
		}
		out.Entries = append(out.Entries, entry)
	}
	return out, nil
}
