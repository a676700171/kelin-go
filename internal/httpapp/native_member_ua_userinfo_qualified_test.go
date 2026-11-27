package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeMemberUACompleteDisplayPreferencesKeepActualDetailPrincipalAndTimer(t *testing.T) {
	service, store, _ := nativeUAFlowService(t)
	request := nativeUAFlowRequest(t, NativeMemberUAViewPath, true,
		"&id=7&display_ver=2&display_cs=0&display_lang=0&display_myua=0&display_width=320")
	result, err := service.LoadNativeMemberUAView(context.Background(), request)
	if err != nil || result.Page.Navigation == nil || result.Page.Navigation.State != frontend.NativeAccountMember ||
		result.Outcome != "READY_SOURCE" || result.TimerSeconds != 30 || !slices.Equal(store.events, []string{"model"}) || len(result.Receipts) != 0 || store.model.WidthPX != 240 {
		t.Fatal("complete public preferences changed actual member/source flow", err, store.events)
	}
	sid := nativeUAFlowSID(t, result.TimerURL)
	if len(sid) != 6 || sid[0] != nativeEnvelopeToken(t, "1000") || sid[1] != "2" || sid[4] != "7" || sid[5] != "320" {
		t.Fatal("detail timer did not keep cookie principal and actual page width", sid)
	}
}

func TestNativeMemberUAPartialDisplayPreferencesStillFailBeforeModel(t *testing.T) {
	for _, query := range []string{"&id=7&display_width=320", "&id=7&display_ver=1"} {
		service, store, _ := nativeUAFlowService(t)
		result, err := service.LoadNativeMemberUAView(context.Background(), nativeUAFlowRequest(t, NativeMemberUAViewPath, true, query))
		var operation *NativeMemberUAOperationError
		if !errors.As(err, &operation) || !errors.Is(err, ErrNativePublicDisplayMode) || operation.Stage != "request" ||
			len(store.events) != 0 || result.Model != nil || result.RedirectURL != "" || len(operation.Receipts) != 0 {
			t.Fatal("fixture repair weakened the real partial-preference guard", query, err, store.events)
		}
	}
}

func TestNativeMemberUserInfoSourceHomeAndEmptyRewardCapabilityStayDistinct(t *testing.T) {
	for _, item := range []struct {
		name                 string
		completed            int64
		supported, presenter bool
		outcome              frontend.MemberUserInfoOutcome
		status               int
	}{
		{"ordinary-pending", 2, false, true, frontend.MemberUserInfoPending, http.StatusServiceUnavailable},
		{"unsupported-empty-reward", 3, false, false, frontend.MemberUserInfoPending, http.StatusServiceUnavailable},
		{"actual-supported-empty-reward", 3, true, false, frontend.MemberUserInfoRewardNotice, http.StatusOK},
	} {
		service, store, fixture, presenter := nativeUserInfoFlowService(t)
		store.completed = item.completed
		service.RewardEmptyBackURLSupported = item.supported
		// This is the source site fixture value, not a fabricated receipt.
		fixture.envelope.site.SiteMoneyName = "fixture site coin"
		request, _ := nativePageRequest(t, frontend.MemberUserInfoPath, true, "&touserid=1001")
		request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24)})
		result, err := service.LoadMemberUserInfoPage(context.Background(), request)
		if err != nil || result.View.Outcome != item.outcome || result.Status != item.status || presenter.called != item.presenter ||
			fixture.profileReads != 2 || result.View.Data != nil || result.View.Admission != nil {
			t.Fatal("actual source flow/capability was replaced", item.name, err, store.events)
		}
		home, err := url.Parse(result.View.Home.URL)
		if err != nil || home.Path != frontend.HomepagePath || len(home.Query()) != 1 || home.Query().Get("siteid") != "1000" || home.Query().Has("classid") || home.Query().Has("sid") {
			t.Fatal("UserInfo home differs from latest original site-only anchor", item.name, result.View.Home, err)
		}
		if item.completed == 3 {
			if !slices.Equal(store.events[len(store.events)-3:], []string{"completed", "reward", "bank"}) || slices.Contains(store.events, "background") || presenter.called {
				t.Fatal("reward continued after actual terminating bank stage", item.name, store.events)
			}
		}
		if item.supported {
			receipt := result.View.RewardNotice
			if receipt == nil || !receipt.Completed || !receipt.ReadBackVerified || !receipt.SourceReturnEmpty || result.View.ErrorReturn != (frontend.BookListLink{}) ||
				result.View.Navigation == nil || result.View.Navigation.State != frontend.NativeAccountMember {
				t.Fatal("supported empty-return source lost actual receipt/member witness")
			}
		} else if result.View.RewardNotice != nil {
			t.Fatal("unsupported/ordinary pending source manufactured reward notice", item.name)
		}
	}
}
