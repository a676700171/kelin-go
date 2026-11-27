package httpapp

import (
	"context"
	"unicode/utf8"

	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeMemberLoginPublicAccountStorage interface {
	FindMemberLoginPublicAccount(context.Context, int64) (*repository.NativeMemberPublicAccount, error)
}

type NativeMemberLoginPublicAccountsAdapter struct {
	Storage NativeMemberLoginPublicAccountStorage
}

var _ NativeMemberLoginPublicAccounts = NativeMemberLoginPublicAccountsAdapter{}
var _ NativeMemberLoginPublicAccountStorage = repository.NativeMemberPublicAccountRepository{}

func (a NativeMemberLoginPublicAccountsAdapter) FindMemberLoginPublicAccount(ctx context.Context, siteID int64) (*NativeMemberLoginPublicAccount, error) {
	if nativeMemberLoginMissing(a.Storage) || siteID <= 0 {
		return nil, ErrNativeMemberLoginDependencies
	}
	account, err := a.Storage.FindMemberLoginPublicAccount(ctx, siteID)
	if err != nil || account == nil {
		return nil, err
	}
	if account.SiteID != siteID || !utf8.ValidString(account.ID) || !utf8.ValidString(account.Name) {
		return nil, ErrNativeMemberLoginUnconfirmed
	}
	return &NativeMemberLoginPublicAccount{ID: account.ID, Name: account.Name}, nil
}

// Repository APIs use primitive keys to keep storage independent of HTTP.
type NativeMemberLoginFlagStorage interface {
	ReadMemberLoginFlag(context.Context, int64, int64, string) (legacy.Text, error)
	CompareAndWriteMemberLoginFlag(context.Context, int64, int64, string, legacy.Text, legacy.Text) (bool, error)
}

type NativeMemberLoginAttemptsAdapter struct {
	Storage NativeMemberLoginFlagStorage
}

var (
	_ NativeMemberLoginAccounts    = repository.NativeMemberLoginAccountsRepository{}
	_ NativeMemberLoginSIDStore    = repository.NativeMemberLoginAccountsRepository{}
	_ NativeMemberLoginFlagStorage = repository.NativeMemberLoginFlagsRepository{}
	_ NativeMemberLoginAttempts    = NativeMemberLoginAttemptsAdapter{}
)

func (a NativeMemberLoginAttemptsAdapter) ReadMemberLoginFlag(ctx context.Context, key NativeMemberLoginKey) (legacy.Text, error) {
	if nativeMemberLoginMissing(a.Storage) {
		return nil, ErrNativeMemberLoginDependencies
	}
	return a.Storage.ReadMemberLoginFlag(ctx, key.SiteID, key.UserID, key.IP)
}

func (a NativeMemberLoginAttemptsAdapter) CompareAndWriteMemberLoginFlag(ctx context.Context, key NativeMemberLoginKey, old, next legacy.Text) (bool, error) {
	if nativeMemberLoginMissing(a.Storage) {
		return false, ErrNativeMemberLoginDependencies
	}
	return a.Storage.CompareAndWriteMemberLoginFlag(ctx, key.SiteID, key.UserID, key.IP, old, next)
}
