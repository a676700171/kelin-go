package auth

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type NativeAdminOperationOutcome string

const (
	NativeAdminOperationLoginRequired    NativeAdminOperationOutcome = "LOGIN_REQUIRED"
	NativeAdminOperationForbidden        NativeAdminOperationOutcome = "FORBIDDEN"
	NativeAdminOperationPasswordRequired NativeAdminOperationOutcome = "PASSWORD_REQUIRED"
	NativeAdminOperationPasswordRejected NativeAdminOperationOutcome = "PASSWORD_REJECTED"
	NativeAdminOperationGranted          NativeAdminOperationOutcome = "GRANTED"
)

type NativeAdminOperationKey struct {
	SiteID, UserID int64
	IP             string
}

// Identity must come from the authenticated account, not submitted form values.
type NativeAdminOperationIdentity struct {
	SiteID, UserID                      int64
	ManagerLevel, Password, ClassAdmins legacy.Text
	LockUser                            int64
	ScopeDenied                         bool
}

type NativeAdminOperationResult struct {
	Outcome        NativeAdminOperationOutcome
	SiteID, UserID int64
	SetCookies     []string
}

type NativeAdminOperationStore interface {
	VisitAdminOperation(context.Context, NativeAdminOperationKey) error
	ReadAdminOperationFlag(context.Context, NativeAdminOperationKey) (legacy.Text, error)
	// Append compares the old flag and confirms the actual persisted result.
	AppendAdminOperationApproval(context.Context, NativeAdminOperationKey, legacy.Text) (bool, error)
}

type NativeAdminOperationService struct {
	Store     NativeAdminOperationStore
	CheckCode legacy.Text
	IndexOf   func(legacy.Text, legacy.Text) (int, error)
}

var (
	ErrNativeAdminOperationDependencies = errors.New("native admin operation dependencies are missing")
	ErrNativeAdminOperationUnconfirmed  = errors.New("native admin operation approval was not confirmed")
)

// Authorize preserves the real fcount ADMPASS boundary. It never issues a
// Session-only approval or calls a historical page/request execution chain.
func (s NativeAdminOperationService) Authorize(ctx context.Context, identity *NativeAdminOperationIdentity, ip string, submitted legacy.Text) (NativeAdminOperationResult, error) {
	result := func(outcome NativeAdminOperationOutcome) (NativeAdminOperationResult, error) {
		return NativeAdminOperationResult{Outcome: outcome}, nil
	}
	if identity == nil || identity.SiteID <= 0 || identity.UserID <= 0 {
		return result(NativeAdminOperationLoginRequired)
	}
	if identity.LockUser == 1 || identity.ScopeDenied {
		return result(NativeAdminOperationForbidden)
	}
	if s.IndexOf == nil {
		return NativeAdminOperationResult{}, ErrNativeAdminOperationDependencies
	}
	bar := legacy.TextFromString("|")
	admins := append(slices.Clone(bar), identity.ClassAdmins...)
	admins = append(admins, bar...)
	user := legacy.TextFromString("|" + strconv.FormatInt(identity.UserID, 10) + "|")
	index, err := s.IndexOf(admins, user)
	if err != nil {
		return NativeAdminOperationResult{}, err
	}
	equal := func(a legacy.Text, b string) bool {
		return a != nil && slices.Equal(a, legacy.TextFromString(b))
	}
	if index < 0 && !equal(identity.ManagerLevel, "00") && !equal(identity.ManagerLevel, "01") {
		return result(NativeAdminOperationForbidden)
	}
	if s.Store == nil {
		return NativeAdminOperationResult{}, ErrNativeAdminOperationDependencies
	}
	key := NativeAdminOperationKey{SiteID: identity.SiteID, UserID: identity.UserID, IP: ip}
	if err := s.Store.VisitAdminOperation(ctx, key); err != nil {
		return NativeAdminOperationResult{}, err
	}
	flag, err := s.Store.ReadAdminOperationFlag(ctx, key)
	if err != nil {
		return NativeAdminOperationResult{}, err
	}
	if flag == nil {
		return NativeAdminOperationResult{}, ErrNativeAdminOperationUnconfirmed
	}
	if !equal(submitted, "") {
		matched := false
		if !equal(s.CheckCode, "") && equal(identity.ManagerLevel, "00") {
			matched = (submitted == nil) == (s.CheckCode == nil) && slices.Equal(submitted, s.CheckCode)
		} else {
			digest, err := legacy.MD5Text(submitted)
			if err != nil {
				return NativeAdminOperationResult{}, err
			}
			digest, err = legacy.CLRLowerZhCN(digest)
			if err != nil {
				return NativeAdminOperationResult{}, err
			}
			password, err := legacy.CLRLowerZhCN(identity.Password)
			if err != nil {
				return NativeAdminOperationResult{}, err
			}
			matched = slices.Equal(digest, password)
			if !matched && len(identity.Password) != 16 {
				plain, err := legacy.CLRLowerZhCN(submitted)
				if err != nil {
					return NativeAdminOperationResult{}, err
				}
				matched = slices.Equal(plain, password)
			}
		}
		if matched {
			confirmed, err := s.Store.AppendAdminOperationApproval(ctx, key, flag)
			if err != nil {
				return NativeAdminOperationResult{}, err
			}
			if !confirmed {
				return NativeAdminOperationResult{}, ErrNativeAdminOperationUnconfirmed
			}
			flag = append(slices.Clone(flag), legacy.TextFromString("ADMPASS,")...)
		}
	}
	index, err = s.IndexOf(flag, legacy.TextFromString("ADMPASS,"))
	if err != nil {
		return NativeAdminOperationResult{}, err
	}
	if index >= 0 {
		return NativeAdminOperationResult{Outcome: NativeAdminOperationGranted, SiteID: identity.SiteID, UserID: identity.UserID}, nil
	}
	if !equal(submitted, "") {
		return result(NativeAdminOperationPasswordRejected)
	}
	return result(NativeAdminOperationPasswordRequired)
}
