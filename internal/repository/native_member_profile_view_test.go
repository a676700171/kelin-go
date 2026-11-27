package repository

import (
	"context"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// NOTRUN here: source-only regressions for the parent validation run.
func TestNativeMemberProfileViewUADDLCompleteWitness(t *testing.T) {
	for _, column := range []string{"id", "nameCN", "nameEN", "Mode", "Series", "OSystem", "widthpx", "heightpx", "version", "ischeck", "ismodify", "userid", "siteid", "rand", "addtime", "hangbiaoshi", "ShowIndex", "Remark"} {
		if !strings.Contains(nativeMemberProfileViewUADDL, "\n  `"+column+"` ") {
			t.Fatal("missing full UA DDL column", column)
		}
	}
	allocator := strings.Replace(nativeMemberProfileViewUADDL, "AUTO_INCREMENT=2168", "AUTO_INCREMENT=9000", 1)
	if !nativeMemberCapturedTableDDLMatches("wap2_mobile_ua", allocator) {
		t.Fatal("allocator-only drift rejected")
	}
	for _, changed := range []string{strings.Replace(nativeMemberProfileViewUADDL, "varchar(50)", "varchar(51)", 1), strings.Replace(nativeMemberProfileViewUADDL, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1), strings.Replace(nativeMemberProfileViewUADDL, "PRIMARY KEY (`id`)", "PRIMARY KEY (`id`), KEY `unproven` (`siteid`)", 1)} {
		if nativeMemberCapturedTableDDLMatches("wap2_mobile_ua", changed) {
			t.Fatal("DDL drift admitted")
		}
	}
}

func TestNativeMemberProfileViewNoPoolNoRead(t *testing.T) {
	if _, err := NewNativeMemberProfileViewRepository(NativeAdminDirectPool{}, NativeMemberProfileViewSchema{UADDL: nativeMemberProfileViewUADDL}); err == nil {
		t.Fatal("missing actual read pool accepted")
	}
	repo := NativeMemberProfileViewRepository{}
	if value, err := repo.Mobile(context.Background(), legacy.TextFromString("1"), legacy.TextFromString("2")); err == nil || value != nil {
		t.Fatal("no pool returned a synthetic UA", value, err)
	}
}

func TestNativeMemberProfileViewMobileGateIsLazy(t *testing.T) {
	repo := NativeMemberProfileViewRepository{}
	for _, value := range []string{"", "-0", "-1", "1e2", "1.0"} {
		got, err := repo.Mobile(context.Background(), legacy.TextFromString(value), legacy.TextFromString("2"))
		if err != nil || got == nil || len(got) != 0 {
			t.Fatal("source nonnumeric UA touched unavailable pool", value, got, err)
		}
	}
}
