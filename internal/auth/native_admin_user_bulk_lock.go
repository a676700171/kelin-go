package auth

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var (
	ErrNativeAdminUserBulkLockInput = errors.New("invalid native admin user bulk lock input")
	ErrNativeAdminUserBulkLockDenied = errors.New("native admin user bulk lock authority changed")
	ErrNativeAdminUserBulkLockConflict = errors.New("native admin user bulk lock CAS conflict")
	ErrNativeAdminUserBulkLockUnconfirmed = errors.New("native admin user bulk lock write/readback unconfirmed; do not retry")
	ErrNativeAdminUserBulkLockDependency = errors.New("native admin user bulk lock dependency unavailable")
)

type NativeAdminUserBulkLockAdmission struct {
	ScopeSiteID, ActorID, ActorSiteID, OwnerID int64
	ActorRole string
	Index int
	UserID, Lock int64
}

func (a NativeAdminUserBulkLockAdmission) Valid() bool {
	return a.ScopeSiteID > 0 && a.ActorID > 0 && a.ActorSiteID > 0 &&
		a.OwnerID == a.ScopeSiteID && a.Index >= 0 && (a.Lock == 0 || a.Lock == 1) &&
		(a.ActorRole == "00" || a.ActorRole == "01") &&
		(a.ActorRole == "00" || a.ActorSiteID == a.ScopeSiteID)
}

type NativeAdminUserBulkLockAuthorizer interface {
	AuthorizeNativeAdminUserBulkLock(context.Context, int, int64, int64) (NativeAdminUserBulkLockAdmission, error)
	RevalidateNativeAdminUserBulkLock(context.Context, NativeAdminUserBulkLockAdmission) error
	FreezeNativeAdminUserBulkLockBatch(context.Context, NativeAdminUserBulkLockAdmission) error
}

type NativeAdminUserBulkLockItem struct {
	Index int `json:"index"`
	UserID int64 `json:"user_id"`
	SiteID int64 `json:"site_id"`
	Lock int64 `json:"lock"`
	BeforeLock string `json:"before_lock"`
	BeforeLockValid bool `json:"before_lock_valid"`
	Outcome string `json:"outcome"`
	Matched bool `json:"matched"`
	Changed bool `json:"changed"`
	WriteAttempted bool `json:"write_attempted"`
}

const (
	NativeAdminUserBulkLockConfirmed = "confirmed"
	NativeAdminUserBulkLockNotMatched = "not_matched"
	NativeAdminUserBulkLockCASConflict = "conflict"
	NativeAdminUserBulkLockUnknown = "unconfirmed"
)

type NativeAdminUserBulkLockWriter interface {
	ApplyNativeAdminUserBulkLockItem(context.Context, NativeAdminUserBulkLockAdmission) (NativeAdminUserBulkLockItem, error)
}

type NativeAdminUserBulkLockRequest struct {
	Command, Selection string
}

type NativeAdminUserBulkLockResult struct {
	Version int `json:"version"`
	Command string `json:"command"`
	Entries []NativeAdminUserBulkLockItem `json:"entries"`
	FailedIndex int `json:"failed_index"`
	FailedItem *NativeAdminUserBulkLockItem `json:"failed_item,omitempty"`
	Complete bool `json:"complete"`
	WriteAttempted bool `json:"write_attempted"`
	Unconfirmed bool `json:"unconfirmed"`
}

type NativeAdminUserBulkLocks struct {
	authorizer NativeAdminUserBulkLockAuthorizer
	writer NativeAdminUserBulkLockWriter
}

func nativeAdminUserBulkLockMissing(value any) bool {
	if value == nil { return true }
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

func NewNativeAdminUserBulkLocks(authorizer NativeAdminUserBulkLockAuthorizer, writer NativeAdminUserBulkLockWriter) (*NativeAdminUserBulkLocks, error) {
	if nativeAdminUserBulkLockMissing(authorizer) || nativeAdminUserBulkLockMissing(writer) {
		return nil, ErrNativeAdminUserBulkLockDependency
	}
	return &NativeAdminUserBulkLocks{authorizer: authorizer, writer: writer}, nil
}

// Validate one item only immediately before its authorization/write. Original
// UserManage retains the confirmed prefix when a later CSV member is invalid.
func (s *NativeAdminUserBulkLocks) Apply(ctx context.Context, request NativeAdminUserBulkLockRequest) (NativeAdminUserBulkLockResult, error) {
	result := NativeAdminUserBulkLockResult{Version: 1, Command: strings.ToLower(request.Command), Entries: []NativeAdminUserBulkLockItem{}, FailedIndex: -1}
	if s == nil || nativeAdminUserBulkLockMissing(s.authorizer) || nativeAdminUserBulkLockMissing(s.writer) {
		return result, ErrNativeAdminUserBulkLockDependency
	}
	if ctx == nil || !utf8.ValidString(request.Selection) || !utf8.ValidString(request.Command) {
		return result, ErrNativeAdminUserBulkLockInput
	}
	lock := int64(1)
	if result.Command == "unlock" { lock = 0 } else if result.Command != "lock" { return result, ErrNativeAdminUserBulkLockInput }
	if request.Selection == "" { result.Complete = true; return result, nil }
	for index, raw := range strings.Split(request.Selection, ",") {
		fail := func(err error) (NativeAdminUserBulkLockResult, error) { result.FailedIndex = index; return result, err }
		if err := ctx.Err(); err != nil { return fail(err) }
		userID, err := legacy.ParseInt64(raw)
		if err != nil { return fail(errors.Join(ErrNativeAdminUserBulkLockInput, err)) }
		admission, err := s.authorizer.AuthorizeNativeAdminUserBulkLock(ctx, index, userID, lock)
		if err != nil { return fail(err) }
		if !admission.Valid() || admission.Index != index || admission.UserID != userID || admission.Lock != lock {
			return fail(ErrNativeAdminUserBulkLockDenied)
		}
		item, writeErr := s.writer.ApplyNativeAdminUserBulkLockItem(ctx, admission)
		result.WriteAttempted = result.WriteAttempted || item.WriteAttempted
		identityOK := item.Index == index && item.UserID == userID && item.Lock == lock
		confirmed := item.Outcome == NativeAdminUserBulkLockConfirmed && item.Matched && item.SiteID > 0 &&
			(admission.ActorRole == "00" || item.SiteID == admission.ScopeSiteID) &&
			(item.WriteAttempted && item.Changed || !item.WriteAttempted && !item.Changed)
		notMatched := item.Outcome == NativeAdminUserBulkLockNotMatched && !item.Matched && !item.Changed && !item.WriteAttempted && item.SiteID == 0
		if writeErr == nil && identityOK && (confirmed || notMatched) {
			result.Entries = append(result.Entries, item)
			continue
		}
		result.FailedItem = &item
		knownConflict := identityOK && item.Outcome == NativeAdminUserBulkLockCASConflict && !item.Changed
		result.Unconfirmed = item.Outcome == NativeAdminUserBulkLockUnknown || item.WriteAttempted && !knownConflict
		if result.Unconfirmed { return fail(errors.Join(ErrNativeAdminUserBulkLockUnconfirmed, writeErr)) }
		if knownConflict { return fail(errors.Join(ErrNativeAdminUserBulkLockConflict, writeErr)) }
		if writeErr == nil { writeErr = ErrNativeAdminUserBulkLockDependency }
		return fail(writeErr)
	}
	result.Complete = true
	return result, nil
}
