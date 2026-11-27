package auth

import (
	"context"
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberIdentityDependencies = errors.New("native member identity dependencies unavailable")

// This is a real scoped account lookup, not an identity supplied by a form.
type NativeMemberIdentityRecord struct {
	SiteID, UserID, LockUser           int64
	Password, ManagerLevel, SIDTimeOut legacy.Text
}

type NativeMemberIdentityStore interface {
	LoadNativeMemberIdentity(context.Context, int64, int64) (*NativeMemberIdentityRecord, error)
}

// Only the SID verifier can construct a confirmed identity. Copies prevent a
// later mutation of repository buffers from changing an admitted request.
type NativeMemberIdentity struct {
	record     NativeMemberIdentityRecord
	userIDText legacy.Text
	token      legacy.Text
}

func (i *NativeMemberIdentity) SID1() legacy.Text {
	if i == nil {
		return nil
	}
	return slices.Clone(i.token)
}

func (i *NativeMemberIdentity) Record() NativeMemberIdentityRecord {
	if i == nil {
		return NativeMemberIdentityRecord{}
	}
	return cloneNativeMemberIdentityRecord(i.record)
}

func (i *NativeMemberIdentity) PasswordIdentity() *NativeMemberPasswordIdentity {
	if i == nil {
		return nil
	}
	return &NativeMemberPasswordIdentity{UserID: i.record.UserID, UserIDText: slices.Clone(i.userIDText),
		Password: slices.Clone(i.record.Password), ManagerLevel: slices.Clone(i.record.ManagerLevel)}
}

func cloneNativeMemberIdentityRecord(r NativeMemberIdentityRecord) NativeMemberIdentityRecord {
	r.Password, r.ManagerLevel, r.SIDTimeOut = slices.Clone(r.Password), slices.Clone(r.ManagerLevel), slices.Clone(r.SIDTimeOut)
	return r
}

type NativeMemberIdentityOutcome string

const (
	NativeMemberIdentityAnonymous NativeMemberIdentityOutcome = "ANONYMOUS"
	NativeMemberIdentityInvalid   NativeMemberIdentityOutcome = "INVALID_SID"
	NativeMemberIdentityMissing   NativeMemberIdentityOutcome = "MISSING_MEMBER"
	NativeMemberIdentityLocked    NativeMemberIdentityOutcome = "LOCKED_MEMBER"
	NativeMemberIdentityExpired   NativeMemberIdentityOutcome = "EXPIRED_SID"
	NativeMemberIdentityConfirmed NativeMemberIdentityOutcome = "CONFIRMED"
)

type NativeMemberIdentityResult struct {
	Outcome NativeMemberIdentityOutcome
	Member  *NativeMemberIdentity
}

type NativeMemberIdentityService struct{ Store NativeMemberIdentityStore }

// token is the native request/Cookie merger's SID1, with no display suffix.
// resolvedSiteID is the selected site AFTER deployment/site overrides. The
// embedded site ID does not override an explicitly selected or forced site.
// No Session["sid1"] fallback is read or accepted by this latest verifier.
func (s NativeMemberIdentityService) Verify(ctx context.Context, resolvedSiteID int64, token legacy.Text) (NativeMemberIdentityResult, error) {
	if resolvedSiteID <= 0 || token == nil {
		return NativeMemberIdentityResult{}, ErrNativeMemberIdentityDependencies
	}
	if len(token) == 0 {
		return NativeMemberIdentityResult{Outcome: NativeMemberIdentityAnonymous}, nil
	}
	decoded, err := legacy.DecodeSIDText(token)
	if err != nil {
		return NativeMemberIdentityResult{Outcome: NativeMemberIdentityInvalid}, nil
	}
	parts := splitUnits(decoded, '_')
	if len(parts) < 3 {
		return NativeMemberIdentityResult{Outcome: NativeMemberIdentityInvalid}, nil
	}
	userText := parts[2]
	numeric, err := legacy.CLRIsNumericZhCN(userText)
	if err != nil {
		return NativeMemberIdentityResult{}, err
	}
	if !numeric {
		return NativeMemberIdentityResult{Outcome: NativeMemberIdentityInvalid}, nil
	}
	userID, err := legacy.ParseCLRInt64ZhCN(userText)
	if err != nil || userID < 0 {
		return NativeMemberIdentityResult{Outcome: NativeMemberIdentityInvalid}, nil
	}
	if userID == 0 {
		return NativeMemberIdentityResult{Outcome: NativeMemberIdentityAnonymous}, nil
	}
	if s.Store == nil {
		return NativeMemberIdentityResult{}, ErrNativeMemberIdentityDependencies
	}
	record, err := s.Store.LoadNativeMemberIdentity(ctx, resolvedSiteID, userID)
	if err != nil {
		return NativeMemberIdentityResult{}, err
	}
	if record == nil {
		return NativeMemberIdentityResult{Outcome: NativeMemberIdentityMissing}, nil
	}
	if record.SiteID != resolvedSiteID || record.UserID != userID {
		return NativeMemberIdentityResult{}, ErrNativeMemberIdentityDependencies
	}
	if record.LockUser == 1 {
		return NativeMemberIdentityResult{Outcome: NativeMemberIdentityLocked}, nil
	}
	// A partially decoded userid still needs the real account check, but a
	// missing/empty sessionid can never authenticate that account.
	if len(parts) < 5 || len(record.SIDTimeOut) == 0 {
		return NativeMemberIdentityResult{Outcome: NativeMemberIdentityExpired}, nil
	}
	expected, err := legacy.CLRLowerZhCN(record.SIDTimeOut)
	if err != nil {
		return NativeMemberIdentityResult{}, err
	}
	actual, err := legacy.CLRLowerZhCN(parts[4])
	if err != nil {
		return NativeMemberIdentityResult{}, err
	}
	if !slices.Equal(expected, actual) {
		return NativeMemberIdentityResult{Outcome: NativeMemberIdentityExpired}, nil
	}
	if record.Password == nil || record.ManagerLevel == nil {
		return NativeMemberIdentityResult{}, ErrNativeMemberIdentityDependencies
	}
	return NativeMemberIdentityResult{Outcome: NativeMemberIdentityConfirmed, Member: &NativeMemberIdentity{
		record: cloneNativeMemberIdentityRecord(*record), userIDText: slices.Clone(userText), token: slices.Clone(token),
	}}, nil
}
