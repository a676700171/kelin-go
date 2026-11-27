package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeMemberProfilePageIdentityFixture struct {
	record *auth.NativeMemberIdentityRecord
}

func (f nativeMemberProfilePageIdentityFixture) LoadNativeMemberIdentity(context.Context, int64, int64) (*auth.NativeMemberIdentityRecord, error) {
	return f.record, nil
}

func nativeMemberProfilePageTestIdentity(t *testing.T, user int64, tokenPayload string) *auth.NativeMemberIdentity {
	t.Helper()
	record := &auth.NativeMemberIdentityRecord{SiteID: 1000, UserID: user, Password: legacy.TextFromString("password"), ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString("digest")}
	token, err := legacy.EncodeSIDPayload(tokenPayload)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (auth.NativeMemberIdentityService{Store: nativeMemberProfilePageIdentityFixture{record}}).Verify(context.Background(), 1000, legacy.TextFromString(token))
	if err != nil || result.Member == nil {
		t.Fatal("test identity not admitted", err)
	}
	return result.Member
}

func TestNativeMemberProfileRequestShapeAllowsOriginalSubmit(t *testing.T) {
	values, err := legacy.ParseRequestValues("", []byte("action=gomod&siteid=1000&classid=0&sid=verified&csrf=token&submit=Update&sex=1&age=20&remark=hello"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if err := nativeMemberProfileRequestShape(values, http.MethodPost, "details"); err != nil {
		t.Fatal("original named submit rejected", err)
	}
}

func TestNativeMemberProfileRequestShapeRejectsDuplicatesAndQueryWrites(t *testing.T) {
	for _, test := range []struct{ query, body string }{
		{"action=gomod", "siteid=1000&classid=0&sid=s&csrf=t"},
		{"siteid=1000", "siteid=1000&classid=0&sid=s&csrf=t"},
		{"", "siteid=1000&classid=0&sid=s&csrf=t&CSRF=t"},
		{"", "siteid=1000&classid=0&sid=s&csrf=t&userid=9999"},
		{"", "siteid=1000&classid=0&sid=s&csrf=t&money=0"},
		{"", "siteid=1000&classid=0&sid=s"},
		{"needpassword=secret", "siteid=1000&classid=0&sid=s&csrf=t"},
	} {
		values, err := legacy.ParseRequestValues(test.query, []byte(test.body), "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		if err := nativeMemberProfileRequestShape(values, http.MethodPost, "details"); err == nil {
			t.Fatal("unsafe request admitted")
		}
	}
}

func TestNativeMemberProfileRequestShapeSeparatesPasswordFromDetails(t *testing.T) {
	values, err := legacy.ParseRequestValues("", []byte("siteid=1000&classid=0&sid=s&csrf=t&txtoldPW=x&txtnewPW=y&txtrePW=y"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if err := nativeMemberProfileRequestShape(values, http.MethodPost, "password"); err != nil {
		t.Fatal(err)
	}
	if err := nativeMemberProfileRequestShape(values, http.MethodPost, "details"); err == nil {
		t.Fatal("password fields accepted by details")
	}
}

func TestNativeMemberProfileLatestVersion50DefaultAndOverride(t *testing.T) {
	for _, test := range []struct {
		text     string
		expected int
	}{{"", 50}, {"0", 50}, {"not-numeric", 50}, {"8", 8}} {
		version := make([]string, 55)
		version[50] = test.text
		limit, err := nativeMemberProfileLimit(strings.Join(version, "|"), 50, "50")
		if err != nil || limit != test.expected {
			t.Fatal("Version50 transform mismatch", test.text, limit, err)
		}
	}
	version := make([]string, 55)
	version[50] = "2147483648"
	if _, err := nativeMemberProfileLimit(strings.Join(version, "|"), 50, "50"); err == nil {
		t.Fatal("int.Parse overflow silently accepted")
	}
}

func TestNativeMemberProfileLinksDoNotManufactureSIDOrCapabilities(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "secret-member-sid"}
	active := nativeMemberProfileLink(page, "details", frontend.MemberProfileDetailsPath, true)
	parsed, err := url.Parse(active.URL)
	if err != nil || active.URL == "" || parsed.Query().Has("sid") || parsed.Query().Get("classid") != "0" {
		t.Fatal("profile link manufactured or leaked SID")
	}
	pending := nativeMemberProfileLink(page, "card", "/bbs/modifycard.html", false)
	if pending.URL != "" || pending.PendingReason == "" {
		t.Fatal("unbound capability became active")
	}
}

func TestNativeMemberProfileMissingServiceCannotReturnFormOrReceipt(t *testing.T) {
	service := NativeMemberProfileService{}
	request := httptest.NewRequest(http.MethodGet, "http://example.test/bbs/modifyinfo.html?siteid=1000", nil)
	result, err := service.LoadMemberProfileDetails(context.Background(), request)
	if err == nil || result.View.Form != nil || result.View.Receipt != nil || result.View.Identity != nil {
		t.Fatal("empty service produced admitted profile")
	}
}

func TestNativeMemberProfileCSRFBindsPathMemberAndConsumption(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	store, err := NewASPNETSessionStore(time.Hour, func() time.Time { return now }, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	page := nativeMemberResolvedPage{}
	page.envelope.Identity.Member = nativeMemberProfilePageTestIdentity(t, 1001, "1000_1_1001_unused_digest")
	first, err := nativeMemberProfileCSRF(session, page, frontend.MemberProfileDetailsPath)
	if err != nil || len(first) != 64 {
		t.Fatal("CSRF not generated", err)
	}
	second, err := nativeMemberProfileCSRF(session, page, frontend.MemberProfileDetailsPath)
	if err != nil || first != second {
		t.Fatal("bound token changed without retirement", err)
	}
	otherPath, err := nativeMemberProfileCSRF(session, page, "/bbs/modifypw.html")
	if err != nil || otherPath == first {
		t.Fatal("same token crossed page family", err)
	}
	if !session.SetString("NativeMemberProfile:"+frontend.MemberProfileDetailsPath+":Token", "") {
		t.Fatal("token consumption failed")
	}
	retired, err := nativeMemberProfileCSRF(session, page, frontend.MemberProfileDetailsPath)
	if err != nil || retired == first {
		t.Fatal("consumed token resurrected", err)
	}
	page.envelope.Identity.Member = nativeMemberProfilePageTestIdentity(t, 1002, "1000_1_1002_unused_digest")
	otherMember, err := nativeMemberProfileCSRF(session, page, frontend.MemberProfileDetailsPath)
	if err != nil || otherMember == retired {
		t.Fatal("token crossed member identity", err)
	}
}

func TestNativeMemberProfileVersion54GateDoesNotExposeOwnerValues(t *testing.T) {
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "display-sid"}, ip: "192.0.2.1"}
	page.envelope.Identity.Member = nativeMemberProfilePageTestIdentity(t, 1001, "1000_1_1001_unused_digest")
	version := make([]string, 55)
	version[54] = "1"
	page.envelope.Site = &auth.SiteInfo{Version: strings.Join(version, "|")}
	service := NativeMemberProfileService{Gate: auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { return time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC), nil }}}
	r := httptest.NewRequest(http.MethodGet, "http://example.test/bbs/modifyinfo.html", nil)
	values, err := legacy.ParseRequestValues("", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	out := nativeMemberProfileResult{}
	granted, err := service.gate(r, values, page, "csrf-token", &out, "details")
	if err != nil || granted || out.details.Outcome != frontend.MemberProfilePasswordRequired || out.details.PasswordPrompt == nil || out.details.Form != nil || out.details.Identity != nil || out.details.Receipt != nil {
		t.Fatal("password gate bypassed or leaked owner", err)
	}
	if out.details.PasswordPrompt.HiddenFields[len(out.details.PasswordPrompt.HiddenFields)-1].Value != "csrf-token" {
		t.Fatal("password prompt lost actual CSRF")
	}
}
