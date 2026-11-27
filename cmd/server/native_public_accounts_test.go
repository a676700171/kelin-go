package main

import (
	"database/sql"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

func TestNativeAccountPublicAccountsRejectsMissingOrUnqualifiedPool(t *testing.T) {
	for _, users := range []repository.Users{{}, {DB: &sql.DB{}, Timeout: time.Second}} {
		registrars, err := nativeAccountPublicAccounts(users, repository.NativeAdminDirectPool{}, httpapp.NativeMemberPages{}, nil,
			repository.NativeMemberLoginAccountsRepository{}, nil, nil, auth.WAPCultureSteps{}, nil, nil)
		if err == nil || registrars != nil {
			t.Fatal("unqualified public-account routes advertised")
		}
	}
}
