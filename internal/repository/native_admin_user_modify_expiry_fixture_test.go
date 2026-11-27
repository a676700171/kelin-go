package repository

import (
	"database/sql"
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeAdminUserModifySnapshotRejectsBadExpiryAndAcceptsCanonicalZero(t *testing.T) {
	columns := nativeDefaultsSchemaColumns(nativeDirectAccountUserDDL(t, true))
	repo := &NativeAdminUserModifyRepository{columns: columns}
	identityIndex := nativeMemberProfileColumn(columns, "SessionTimeout")
	endIndex := nativeMemberProfileColumn(columns, "endTime")
	if identityIndex < 0 || endIndex < 0 {
		t.Fatal("actual modify snapshot expiry columns are missing")
	}
	cells := nativeBulkRepositoryCells(columns, 1000, 1007, "02", sql.NullString{String: "0", Valid: true})
	cells[identityIndex] = sql.NullString{String: "0", Valid: true}
	raw := slices.Clone(cells)
	user, err := (NativeAdminUserModifySnapshot{owner: repo, user: cells}).User()
	if err != nil || user.AccessExpiry == nil || user.AccessExpiry.Identity != cells[identityIndex] || user.AccessExpiry.RawEndTime != cells[endIndex] || !slices.Equal(raw, cells) {
		t.Fatal("canonical zero expiry failed or raw CAS/readback cells changed", user, err)
	}
	if err := user.AccessExpiry.Validate(); err != nil {
		t.Fatal("actual successful snapshot did not retain valid expiry evidence", err)
	}
	for _, invalid := range []string{"", "00", "placeholder"} {
		bad := slices.Clone(cells)
		bad[identityIndex] = sql.NullString{String: invalid, Valid: true}
		if _, err := (NativeAdminUserModifySnapshot{owner: repo, user: bad}).User(); !errors.Is(err, ErrNativeAdminUserAccessExpiryDependency) {
			t.Fatal("noncanonical SessionTimeout bypassed real expiry validation", invalid, err)
		}
	}
	bad := slices.Clone(cells)
	bad[endIndex] = sql.NullString{String: "not-a-date", Valid: true}
	if _, err := (NativeAdminUserModifySnapshot{owner: repo, user: bad}).User(); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("invalid endTime bypassed the actual expiry date parser", err)
	}
}
