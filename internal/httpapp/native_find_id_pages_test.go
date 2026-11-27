package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeFindIDReadOnlyPagesKeepsActualMemberAndShellWithoutWriteOwner(t *testing.T) {
	pages, fixture, _, session := nativePageTestSource(t)
	parts := strings.Split(fixture.envelope.site.Version, "|")
	parts[0] = "4"
	fixture.envelope.site.Version = strings.Join(parts, "|")
	pages.Settings = nativePageTestSettings(t, map[string]string{"KL_Open_Web": "1"})
	fixture.template = &auth.WAPWebTemplateModel{SiteID: 1000, ClassID: 0, HTML4View: legacy.TextFromString("<div class=\"stored-find-id-shell\">[view]</div>"), Config4View: legacy.Text{}}
	// With the real existing resolver and confirmed identity fixture, nil makes
	// either account/common write prefix a failure, not a successful fake no-op.
	pages.Prelude = nil
	r, values := nativePageRequest(t, frontend.FindIDPath, true, "")
	page, err := (NativeFindIDPages{Pages: pages}).PrepareNativeFindIDPage(context.Background(), r, values, session)
	if err != nil || page.Access != NativeMemberLoginAllowed || page.SiteID != 1000 || fixture.profileReads != 1 || fixture.templateReads != 1 || page.CustomLayout == nil {
		t.Fatal("actual read-only member/site/shell path failed", page, err)
	}
	if page.Context.SID != "" || page.Context.Navigation == nil || page.Context.Navigation.MyFileURL == "" || page.Context.Navigation.LogoutURL == "" {
		t.Fatal("member was fabricated as guest or incoming SID leaked", page)
	}
	for _, target := range []string{page.Context.Navigation.LoginURL, page.Context.Navigation.MyFileURL, page.Context.Navigation.LogoutURL, page.Context.Navigation.RegistrationURL} {
		parsed, parseErr := url.Parse(target)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		for name := range parsed.Query() {
			if strings.EqualFold(name, "sid") {
				t.Fatal("public navigation carried incoming credential SID", target)
			}
		}
	}
	if fixture.profile.UserID != 1001 || fixture.profile.Nickname != "fixture member" || fixture.profile.Password != "secret" || fixture.profile.MoneyName != "" {
		t.Fatal("read-only page mutated source account")
	}
}

func TestNativeFindIDReadOnlyPagesKeepsActualIdentityAndSiteDenials(t *testing.T) {
	for _, kind := range []string{"locked-member", "mandatory-login", "wrong-path"} {
		t.Run(kind, func(t *testing.T) {
			pages, fixture, _, session := nativePageTestSource(t)
			pages.Prelude = nil
			member := true
			path := frontend.FindIDPath
			switch kind {
			case "locked-member":
				fixture.envelope.member.LockUser = 1
			case "mandatory-login":
				member = false
				pages.Settings = nativePageTestSettings(t, map[string]string{"KL_Mast_Login_INFO": "real sign-in requirement"})
			case "wrong-path":
				path = frontend.GeneralLoginPath
			}
			r, values := nativePageRequest(t, path, member, "")
			page, err := (NativeFindIDPages{Pages: pages}).PrepareNativeFindIDPage(context.Background(), r, values, session)
			if kind == "wrong-path" {
				if err == nil {
					t.Fatal("read-only owner accepted another page")
				}
			} else if err != nil || page.Access != NativeMemberLoginDenied || page.DenialMessage == "" || fixture.profileReads != 0 {
				t.Fatal("read-only path bypassed original admission or read private profile", page, err)
			}
		})
	}
}

func TestNativeFindIDRecoveryCapabilityOnlyEnabledByConstructedNativeBatch(t *testing.T) {
	for _, ready := range []bool{false, true} {
		recovery, fixture := nativeRecoveryTestService(t)
		recovery.FindIDReady = ready
		result, err := recovery.LoadPasswordRecoveryPage(context.Background(), httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+frontend.PasswordRecoveryPath+"?siteid=999", nil))
		if err != nil || result.View.FindID == nil || len(fixture.requestArgs) != 0 || len(fixture.mails) != 0 {
			t.Fatal("recovery navigation invoked account work", result, err)
		}
		link := result.View.FindID
		if ready {
			if link.URL != frontend.FindIDPath+"?classid=0&siteid=1000" || link.PendingReason != "" {
				t.Fatal("ready native batch used submitted scope or kept unavailable link", link)
			}
		} else if link.URL != "" || link.PendingReason == "" {
			t.Fatal("unconstructed native FindID capability was advertised", link)
		}
	}
}
