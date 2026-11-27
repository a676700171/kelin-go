package auth

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var (
	ErrNativeAdminUserDeleteInput       = errors.New("invalid native admin ordinary user delete input")
	ErrNativeAdminUserDeleteDenied      = errors.New("native admin ordinary user delete authority changed")
	ErrNativeAdminUserDeleteConflict    = errors.New("native admin ordinary user delete conflict")
	ErrNativeAdminUserDeleteUnconfirmed = errors.New("native admin ordinary user delete has partial or unconfirmed effects; do not retry")
	ErrNativeAdminUserDeleteDependency  = errors.New("native admin ordinary user delete dependency unavailable")
)

const NativeAdminUserDeleteCommand = "UserDelAllPeople"

type NativeAdminUserDeleteAdmission struct {
	ScopeSiteID, ActorID, ActorSiteID, OwnerID int64
	ActorRole                                  string
	Index                                      int
	UserID                                     int64
	RawUserID                                  string
}

func (a NativeAdminUserDeleteAdmission) Valid() bool {
	parsed, err := legacy.ParseInt64(a.RawUserID)
	return err == nil && parsed == a.UserID && utf8.ValidString(a.RawUserID) &&
		a.ScopeSiteID > 0 && a.ActorID > 0 && a.ActorSiteID > 0 && a.OwnerID == a.ScopeSiteID &&
		a.ActorRole == "00" && a.Index >= 0
}

type NativeAdminUserDeleteAuthorizer interface {
	AuthorizeNativeAdminUserDelete(context.Context, int, string, int64) (NativeAdminUserDeleteAdmission, error)
	RevalidateNativeAdminUserDelete(context.Context, NativeAdminUserDeleteAdmission) error
	FreezeNativeAdminUserDeleteBatch(context.Context, NativeAdminUserDeleteAdmission) error
}

type NativeAdminUserDeleteStep struct {
	Table          string `json:"table"`
	WriteAttempted bool   `json:"write_attempted"`
	Confirmed      bool   `json:"confirmed"`
	RowsAffected   int64  `json:"rows_affected"`
}

const (
	NativeAdminUserDeleteConfirmed = "deleted"
	NativeAdminUserDeleteMissing   = "not_found"
	NativeAdminUserDeleteSkipped   = "not_ordinary_or_protected"
	NativeAdminUserDeleteUnknown   = "partial_or_unconfirmed"
)

type NativeAdminUserDeleteItem struct {
	Index          int                         `json:"index"`
	UserID         int64                       `json:"user_id"`
	SiteID         int64                       `json:"site_id"`
	Outcome        string                      `json:"outcome"`
	Steps          []NativeAdminUserDeleteStep `json:"steps"`
	FailedStep     int                         `json:"failed_step"`
	WriteAttempted bool                        `json:"write_attempted"`
	Deleted        bool                        `json:"deleted"`
}

type NativeAdminUserDeleteWriter interface {
	ApplyNativeAdminUserDeleteItem(context.Context, NativeAdminUserDeleteAdmission) (NativeAdminUserDeleteItem, error)
}

type NativeAdminUserDeleteRequest struct{ Command, Selection string }

type NativeAdminUserDeleteResult struct {
	Version        int                         `json:"version"`
	Entries        []NativeAdminUserDeleteItem `json:"entries"`
	FailedIndex    int                         `json:"failed_index"`
	FailedItem     *NativeAdminUserDeleteItem  `json:"failed_item,omitempty"`
	Complete       bool                        `json:"complete"`
	WriteAttempted bool                        `json:"write_attempted"`
	Unconfirmed    bool                        `json:"unconfirmed"`
}

type NativeAdminUserDeletes struct {
	authorizer NativeAdminUserDeleteAuthorizer
	writer     NativeAdminUserDeleteWriter
}

func NewNativeAdminUserDeletes(authorizer NativeAdminUserDeleteAuthorizer, writer NativeAdminUserDeleteWriter) (*NativeAdminUserDeletes, error) {
	if nativeAdminUserBulkLockMissing(authorizer) || nativeAdminUserBulkLockMissing(writer) {
		return nil, ErrNativeAdminUserDeleteDependency
	}
	return &NativeAdminUserDeletes{authorizer: authorizer, writer: writer}, nil
}

// Parse in original selection order, not as one prevalidated batch: a malformed
// later ID must retain earlier confirmed autocommit effects.
func (s *NativeAdminUserDeletes) Apply(ctx context.Context, request NativeAdminUserDeleteRequest) (NativeAdminUserDeleteResult, error) {
	result := NativeAdminUserDeleteResult{Version: 1, Entries: []NativeAdminUserDeleteItem{}, FailedIndex: -1}
	if s == nil || nativeAdminUserBulkLockMissing(s.authorizer) || nativeAdminUserBulkLockMissing(s.writer) {
		return result, ErrNativeAdminUserDeleteDependency
	}
	if ctx == nil || request.Command != NativeAdminUserDeleteCommand || !utf8.ValidString(request.Selection) {
		return result, ErrNativeAdminUserDeleteInput
	}
	if request.Selection == "" {
		result.Complete = true
		return result, nil
	}
	for index, raw := range strings.Split(request.Selection, ",") {
		fail := func(cause error) (NativeAdminUserDeleteResult, error) {
			result.FailedIndex = index
			return result, cause
		}
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		userID, err := legacy.ParseInt64(raw)
		if err != nil {
			return fail(errors.Join(ErrNativeAdminUserDeleteInput, err))
		}
		admission, err := s.authorizer.AuthorizeNativeAdminUserDelete(ctx, index, raw, userID)
		if err != nil {
			return fail(err)
		}
		if !admission.Valid() || admission.Index != index || admission.UserID != userID || admission.RawUserID != raw {
			return fail(ErrNativeAdminUserDeleteDenied)
		}
		item, writeErr := s.writer.ApplyNativeAdminUserDeleteItem(ctx, admission)
		result.WriteAttempted = result.WriteAttempted || item.WriteAttempted
		identityOK := item.Index == index && item.UserID == userID
		confirmed := identityOK && userID > 0 && userID != 1000 && item.Outcome == NativeAdminUserDeleteConfirmed && item.Deleted && item.WriteAttempted && item.SiteID > 0 && len(item.Steps) == 12 && item.FailedStep == -1
		if confirmed {
			tables := []string{"wap_oauth", "user", "favdetail", "favsubject", "wap_album", "wap_albumsubject", "wap_bbs", "wap_card", "wap_friends", "wap_mailaddress", "wap_mailsubject", "wap_message"}
			for i, step := range item.Steps {
				confirmed = confirmed && step.Table == tables[i] && step.WriteAttempted && step.Confirmed && step.RowsAffected >= 0
			}
			confirmed = confirmed && item.Steps[1].Table == "user" && item.Steps[1].RowsAffected == 1
		}
		noop := identityOK && !item.Deleted && !item.WriteAttempted && len(item.Steps) == 0 && item.FailedStep == -1 &&
			(item.Outcome == NativeAdminUserDeleteMissing && item.SiteID == 0 || item.Outcome == NativeAdminUserDeleteSkipped && item.SiteID > 0)
		if writeErr == nil && (confirmed || noop) {
			result.Entries = append(result.Entries, item)
			continue
		}
		result.FailedItem = &item
		result.Unconfirmed = item.WriteAttempted || item.Outcome == NativeAdminUserDeleteUnknown
		if result.Unconfirmed {
			return fail(errors.Join(ErrNativeAdminUserDeleteUnconfirmed, writeErr))
		}
		if writeErr == nil {
			writeErr = ErrNativeAdminUserDeleteDependency
		}
		return fail(writeErr)
	}
	result.Complete = true
	return result, nil
}
