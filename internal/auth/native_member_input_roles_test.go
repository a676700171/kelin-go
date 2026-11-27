package auth

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func nativeRoleMatching() NativeMemberInputRoleMatching {
	return NativeMemberInputRoleMatching{
		IndexOf: func(haystack, needle legacy.Text) (int, error) {
			return strings.Index(haystack.String(), needle.String()), nil
		},
		StartsWith: func(value, prefix legacy.Text) (bool, error) {
			return strings.HasPrefix(value.String(), prefix.String()), nil
		},
	}
}

func nativeRoleInput(level, path string) NativeMemberInputRoleInput {
	return NativeMemberInputRoleInput{UserID: nativeDisplayText("12"), URLPath: nativeDisplayText(path),
		Member: &NativeMemberInputRoleMember{ManagerLevel: nativeDisplayText(level)},
		Class: &NativeMemberInputRoleClass{AdminUsername: legacy.Text{}},
	}
}

func TestNativeMemberInputRolesSeparate01And04(t *testing.T) {
	for _, tc := range []struct {
		level, path string
		four, one   bool
	}{
		{"00", "/myfile.html", true, true}, {"01", "/myfile.html", true, true},
		{"03", "/myfile.html", true, false}, {"04", "/bbs/index.html", true, false},
		{"04", "/BBS/view.html", true, false}, {"04", "/myfile.html", false, false},
		{"04", "/bbs", false, false}, {"04", "https://example.test/bbs/index.html", false, false},
		{"02", "/bbs/index.html", false, false}, {"05", "/bbs/index.html", false, false},
		{" 01", "/bbs/index.html", false, false},
	} {
		t.Run(tc.level+tc.path, func(t *testing.T) {
			got, err := ResolveNativeMemberInputRoles(nativeRoleInput(tc.level, tc.path), nativeRoleMatching())
			if err != nil || got.Manager04 != tc.four || got.Manager01 != tc.one {
				t.Fatalf("roles=%#v err=%v want=%v/%v", got, err, tc.four, tc.one)
			}
		})
	}
}

func TestNativeMemberInputRolesClassAdminDoesNotGrant01(t *testing.T) {
	input := nativeRoleInput("02", "/myfile.html")
	for _, tc := range []struct {
		admins string
		four   bool
	}{
		{"12", true}, {"7|12|17", true}, {"112", false}, {"012", false}, {" 12 ", false}, {"", false},
	} {
		input.Class.AdminUsername = nativeDisplayText(tc.admins)
		got, err := ResolveNativeMemberInputRoles(input, nativeRoleMatching())
		if err != nil || got.Manager04 != tc.four || got.Manager01 {
			t.Fatalf("admins=%q roles=%#v err=%v", tc.admins, got, err)
		}
	}
}

func TestNativeMemberInputRoleGuestAndClassAdminPrecedeMember(t *testing.T) {
	input := NativeMemberInputRoleInput{UserID: nativeDisplayText("0")}
	if got, err := CheckNativeMemberInputRole(nativeDisplayText("04"), nativeDisplayText("0"), input, NativeMemberInputRoleMatching{}); err != nil || got {
		t.Fatalf("guest should not read dependencies: %v %v", got, err)
	}
	input.UserID = nativeDisplayText("12")
	if got, err := CheckNativeMemberInputRole(nativeDisplayText("04"), nativeDisplayText("12"), input, nativeRoleMatching()); err != nil || !got {
		t.Fatalf("class-admin should precede nil member/path: %v %v", got, err)
	}
	if _, err := CheckNativeMemberInputRole(nativeDisplayText("04"), legacy.Text{}, input, nativeRoleMatching()); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatalf("reached missing member err=%v", err)
	}
	if got, err := CheckNativeMemberInputRole(nativeDisplayText("unknown"), legacy.Text{}, input, nativeRoleMatching()); err != nil || got {
		t.Fatalf("unknown level should not read member: %v %v", got, err)
	}
	input.UserID = nativeDisplayText("00")
	if got, err := CheckNativeMemberInputRole(nativeDisplayText("04"), nativeDisplayText("00"), input, nativeRoleMatching()); err != nil || !got {
		t.Fatalf("guest check is text 0 only: %v %v", got, err)
	}
}

func TestNativeMemberInputRolesCaught04AndUncaught01(t *testing.T) {
	input := nativeRoleInput("01", "/myfile.html")
	input.Class = nil
	got, err := ResolveNativeMemberInputRoles(input, nativeRoleMatching())
	if err != nil || got.Manager04 || !got.Manager01 {
		t.Fatalf("nil class should only lose04: %#v %v", got, err)
	}
	input.Class = &NativeMemberInputRoleClass{AdminUsername: nativeDisplayText("bad")}
	want := errors.New("04 class matcher failed")
	matching := nativeRoleMatching()
	plain := matching.IndexOf
	matching.IndexOf = func(value, needle legacy.Text) (int, error) {
		if value.String() == "|bad|" {
			return 0, want
		}
		return plain(value, needle)
	}
	got, err = ResolveNativeMemberInputRoles(input, matching)
	if err != nil || got.Manager04 || !got.Manager01 {
		t.Fatalf("04 exception should be caught: %#v %v", got, err)
	}
	matching.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, want }
	if _, err := ResolveNativeMemberInputRoles(input, matching); !errors.Is(err, want) {
		t.Fatalf("01 exception must propagate: %v", err)
	}
}

func TestNativeMemberInputRoles04PathFailureDoesNotReadPathFor01(t *testing.T) {
	input := nativeRoleInput("04", "/bbs/index.html")
	input.URLPath = nil
	got, err := ResolveNativeMemberInputRoles(input, nativeRoleMatching())
	if err != nil || got.Manager04 || got.Manager01 {
		t.Fatalf("04 null path should be caught: %#v %v", got, err)
	}
	input = nativeRoleInput("01", "")
	input.URLPath = nil
	matching := nativeRoleMatching()
	matching.StartsWith = nil
	got, err = ResolveNativeMemberInputRoles(input, matching)
	if err != nil || !got.Manager04 || !got.Manager01 {
		t.Fatalf("01 needs no path matcher: %#v %v", got, err)
	}
	input = nativeRoleInput("04", "/bbs/index.html")
	if _, err := CheckNativeMemberInputRole(nativeDisplayText("04"), legacy.Text{}, input, matching); !errors.Is(err, ErrNativeMemberInputRoleDependencies) {
		t.Fatalf("reached path matcher err=%v", err)
	}
}

func TestNativeMemberInputRoleHierarchyAndUnknown(t *testing.T) {
	for _, tc := range []struct {
		allow, level string
		want         bool
	}{
		{"00", "00", true}, {"00", "01", false}, {"01", "00", true},
		{"01", "03", false}, {"03", "03", true}, {"03", "04", false}, {"unknown", "00", false},
	} {
		got, err := CheckNativeMemberInputRole(nativeDisplayText(tc.allow), legacy.Text{}, nativeRoleInput(tc.level, "/bbs/"), nativeRoleMatching())
		if err != nil || got != tc.want {
			t.Fatalf("allow=%q level=%q got=%v err=%v", tc.allow, tc.level, got, err)
		}
	}
}
