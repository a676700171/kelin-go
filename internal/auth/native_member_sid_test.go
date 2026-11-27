package auth

import (
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeMemberSIDLatestMerger(t *testing.T) {
	for _, tc := range []struct {
		request, cookie, sid, write string
		emit                        bool
	}{
		{"", "", "", "", false},
		{"", "old-5-0-1-0-320", "old-5-0-1-0-320", "", false},
		{"-4-0-2-0-800", "old-5-0-1-0-320", "old-4-0-2-0-800", "old-4-0-2-0-800", true},
		{"new", "old-5-0-1-0-320", "new-5-0-1-0-320", "new-5-0-1-0-320", true},
		{"new-4-0-2-0-800", "old-5-0-1-0-320", "new-4-0-2-0-800", "new-4-0-2-0-800", true},
		{"new,tail", "old-5-0-1-0-320", "new", "new,tail-5-0-1-0-320", true},
		{"", "old,tail-5-0-1-0-320", "old", "", false},
		{"-4", "", "-4", "-4", true},
	} {
		t.Run(tc.request+"/"+tc.cookie, func(t *testing.T) {
			request, cookie := legacy.TextFromString(tc.request), legacy.TextFromString(tc.cookie)
			got, err := MergeNativeMemberSID(request, cookie)
			if err != nil || got.SID == nil || got.SID.String() != tc.sid || got.WriteCookie != tc.emit || got.CookieValue.String() != tc.write {
				t.Fatalf("merge: %#v %v", got, err)
			}
			if len(request) > 0 {
				request[0] = 'X'
			}
			if len(cookie) > 0 {
				cookie[0] = 'X'
			}
			if got.SID.String() != tc.sid || got.CookieValue.String() != tc.write {
				t.Fatal("input alias")
			}
			if len(got.CookieValue) > 0 {
				got.CookieValue[0] = 'X'
				if got.SID.String() != tc.sid {
					t.Fatal("cookie/SID alias")
				}
			}
		})
	}
	if _, err := MergeNativeMemberSID(nil, nil); err == nil {
		t.Fatal("nil request accepted")
	}
}

func TestNativeMemberSIDBarePartialAndNoSessionOrTJ(t *testing.T) {
	token := nativeIdentityTestToken(t, "1000_8_01001_unused_DIGEST")
	for _, suffix := range []string{"", "-4", "-4-0-1-9-800-referral"} {
		t.Run(suffix, func(t *testing.T) {
			s := SIDReadState{SIDTemp: append(append(legacy.Text{}, token...), legacy.TextFromString(suffix)...),
				SiteID: legacy.TextFromString("0"), SID1: legacy.Text{}, UserID: legacy.TextFromString("0"), SessionID: legacy.Text{}, TJ: legacy.Text{}}
			if err := ReadNativeMemberSIDFields(&s); err != nil {
				t.Fatal(err)
			}
			if s.SID1.String() != token.String() || s.SiteID.String() != "1000" || s.UserID.String() != "01001" || s.SessionID.String() != "DIGEST" || len(s.TJ) != 0 || s.SID1Session != nil {
				t.Fatalf("latest parsing: %#v", s)
			}
		})
	}
	s := SIDReadState{SIDTemp: legacy.TextFromString("-5-0-0-0-320"), SID1: legacy.Text{}, UserID: legacy.TextFromString("0")}
	if err := ReadNativeMemberSIDFields(&s); err != nil || len(s.SID1) != 0 || s.UserID.String() != "0" || s.SID1Session != nil {
		t.Fatal("suffix only acquired an identity")
	}
	s = SIDReadState{SIDTemp: nativeIdentityTestToken(t, "bad_8_1001"), SiteID: legacy.TextFromString("0"), SessionID: legacy.Text{}}
	if err := ReadNativeMemberSIDFields(&s); err != nil || s.SiteID.String() != "0" || s.FID.String() != "8" || s.UserID.String() != "1001" || len(s.SessionID) != 0 {
		t.Fatal("partial decoded assignments lost")
	}
	if err := ReadNativeMemberSIDFields(nil); err == nil {
		t.Fatal("nil state accepted")
	}
}
