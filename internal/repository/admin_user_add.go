package repository

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var (
	ErrAdminMemberUsernameExists = errors.New("admin member username already exists")
	ErrAdminMemberNicknameExists = errors.New("admin member nickname already exists")
)

type AdminMemberRegistrationResult struct {
	UserID int64
	User   *AdminManagedUser
}

// Reuse the existing ordinary-member writer, MD5 and independent welcome /
// referral statements. This is the normal typed path, not CLR SQL replay.
func (r Users) RegisterAdminMember(ctx context.Context, in RegistrationInput, sourceSite *auth.SiteInfo) (AdminMemberRegistrationResult, error) {
	result := AdminMemberRegistrationResult{}
	if r.DB == nil || sourceSite == nil || in.SiteID <= 0 || in.InviteMode || in.RegCode != "" {
		return result, ErrAdminUserManagementPending
	}
	if in.Sex != "0" && in.Sex != "1" {
		return result, ErrAdminUserManagementPending
	}
	// The existing proven SQL integer-literal conversion includes blank => 0.
	// Normalize only its admitted subset; never concatenate caller SQL tokens.
	if in.InitialMoneyLiteral != nil {
		money, err := registrationIntegerLiteral(*in.InitialMoneyLiteral, 64)
		if err != nil {
			return result, err
		}
		in.InitialMoney, in.InitialMoneyLiteral = money, nil
	}
	if in.ReferrerLiteral != nil {
		numeric, err := legacy.CLRIsNumericZhCN(legacy.TextFromString(*in.ReferrerLiteral))
		if err != nil {
			return result, err
		}
		in.ReferrerID = nil
		if numeric {
			id, err := legacy.ParseInt64(*in.ReferrerLiteral)
			if err != nil {
				return result, ErrAdminUserManagementPending
			}
			in.ReferrerID = &id
		}
		in.ReferrerLiteral = nil
	}
	exists, err := r.RegistrationNameExists(ctx, in.Username)
	if err != nil {
		return result, err
	}
	if exists {
		return result, ErrAdminMemberUsernameExists
	}
	exists, err = r.RegistrationNicknameExists(ctx, in.SiteID, in.Nickname)
	if err != nil {
		return result, err
	}
	if exists {
		return result, ErrAdminMemberNicknameExists
	}
	id, writeErr := r.RegisterManual(ctx, in, sourceSite)
	result.UserID = id
	if id <= 0 {
		return result, writeErr
	}
	user, readErr := r.AdminManagedUser(ctx, id)
	if readErr != nil {
		return result, errors.Join(writeErr, fmt.Errorf("created member readback: %w", readErr))
	}
	if user == nil || user.UserID != id || user.SiteID != in.SiteID || user.Values["username"] != in.Username || user.Values["managerlvl"] != "02" {
		return result, errors.Join(writeErr, ErrAdminUserManagementPending)
	}
	result.User = user
	return result, writeErr
}
