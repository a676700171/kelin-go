package httpapp

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// NOTRUN. Requires parent page-nonce-next and the sealed guestbook fixtures.
// These source-only callbacks do not qualify real HTTP, SQL or registrars.
func TestNativeMemberGuestbookConsumesOneResolvedNonceNotQuery(t *testing.T) {
	for _, value := range []int{5000, 54321, 99998} {
		t.Run(strconv.Itoa(value), func(t *testing.T) {
			service, store, fixture := nativeGuestbookTestService(t)
			calls := 0
			service.Base.Pages.Nonce = func() (int, error) { calls++; return value, nil }
			request := nativeGuestbookTestRequest(t, true, "01001", "", false)
			request.URL.RawQuery += "&r=1&go=99999"
			result, err := service.LoadNativeMemberGuestbook(context.Background(), request)
			if err != nil || result.View.SourceNonce != strconv.Itoa(value) || result.View.SourceNoncePending || calls != 1 || fixture.profileReads != 1 || !slices.Equal(store.events, []string{"guest-count", "guest-list"}) || result.View.Pager == nil || result.View.Pager.SourceNonce != result.View.SourceNonce {
				t.Fatal("resolved nonce was lost/regenerated or query-selected", err, result.View, calls)
			}
			for _, link := range result.View.OrderActions {
				parsed, e := url.Parse(link.URL)
				if e != nil || parsed.Query().Get("go") != strconv.Itoa(value) || parsed.Query().Get("touserid") != "01001" || parsed.Query().Has("r") || parsed.Query().Has("getTotal") {
					t.Fatal("source order control changed nonce/raw target/query shape", e, link)
				}
			}
			if result.View.FacePicker.URL != "" || result.View.FacePicker.PendingReason == "" {
				t.Fatal("unbound auxiliary face route became active")
			}
		})
	}
}
func TestNativeMemberGuestbookTextNonceBindsOriginalInputAndToggle(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "0"}
	frame := nativeProfileViewFrame{page: nativeMemberResolvedPage{context: page, sourceNonce: "54321"}}
	service := NativeMemberGuestbookService{Routes: map[string]bool{NativeMemberGuestbookPath: true}}
	for _, order := range []string{"0", "1"} {
		view := NativeMemberGuestbookView{Version: "1", TargetUserIDText: "01001", CurrentPage: 3, Order: order, Form: nativeMemberGuestbookPageForm(page, "01001", "face")}
		if err := nativeMemberGuestbookConsumeNonce(&view, frame.page.sourceNonce); err != nil {
			t.Fatal(err)
		}
		service.nativeMemberGuestbookNonceControls(frame, &view)
		if view.SourceNoncePending || view.ContentInputName != "con54321tent" || view.ContentPostFieldName != "content" || view.PagerInputName != "page" || len(view.OrderActions) != 1 || len(view.Form.HiddenFields) != 6 {
			t.Fatal("WML nonce/control shape differs", view)
		}
		link, err := url.Parse(view.OrderActions[0].URL)
		want := "1"
		if order == "1" {
			want = "0"
		}
		if err != nil || link.Query().Get("ot") != want || link.Query().Get("page") != "3" || link.Query().Get("go") != "54321" {
			t.Fatal("text toggle did not use the single page nonce", err, link)
		}
		for _, field := range view.Form.HiddenFields {
			if field.Name == "r" || field.Name == "go" || field.Name == "csrf" || field.Name == "token" || field.Name == "backurl" {
				t.Fatal("display nonce turned into an invented form/security field", field)
			}
		}
	}
}
func TestNativeMemberGuestbookMissingNonceStaysAbsentButListExecutes(t *testing.T) {
	service, store, _ := nativeGuestbookTestService(t)
	request := nativeGuestbookTestRequest(t, true, "01001", "", false)
	request.URL.RawQuery += "&r=54321&go=54321"
	result, err := service.LoadNativeMemberGuestbook(context.Background(), request)
	if err != nil || result.View.SourceNonce != "" || !result.View.SourceNoncePending || !result.View.ListReached || result.View.Pager == nil || result.View.Pager.SourceNonce != "" || !slices.Equal(store.events, []string{"guest-count", "guest-list"}) {
		t.Fatal("missing provider became query nonce/zero or prevented List", err, result.View)
	}
	for _, link := range result.View.OrderActions {
		if link.URL != "" || link.PendingReason == "" {
			t.Fatal("nonce-dependent control fabricated a fallback URL", link)
		}
	}
	text := NativeMemberGuestbookView{Version: "1"}
	if err := nativeMemberGuestbookConsumeNonce(&text, ""); err != nil || text.ContentInputName != "" || text.SourceNonce != "" {
		t.Fatal("missing text nonce fabricated con0tent", err, text)
	}
}
func TestNativeMemberGuestbookNonceRejectsUnsafeOrNoncanonicalFrameValue(t *testing.T) {
	for _, value := range []string{"4999", "99999", "05000", "+5000", " 5000 ", "54321&x=1", "0"} {
		view := NativeMemberGuestbookView{Version: "1", SourceNonce: "stale", Pager: &auth.NativeMemberGuestbookPager{SourceNonce: "stale"}}
		err := nativeMemberGuestbookConsumeNonce(&view, value)
		if !errors.Is(err, auth.ErrNativeMemberGuestbook) || view.SourceNonce != "" || !view.SourceNoncePending || view.ContentInputName != "" || view.Pager.SourceNonce != "" {
			t.Fatal("unsafe nonce reached renderer/query controls", value, err, view)
		}
	}
}
func TestNativeMemberGuestbookPagerCarriesNonceWithoutChangingSourceFields(t *testing.T) {
	t0 := legacy.TextFromString
	source := "/bbs/userGuessBook.aspx?action=class&amp;siteid=1000&amp;classid=0&amp;touserid=01001&amp;ot=0&amp;getTotal=10"
	pager, err := auth.NativeMemberGuestbookPageLinks(t0("2"), t0("0"), 10, 5, 1, t0(source), t0("1"), func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil })
	if err != nil {
		t.Fatal(err)
	}
	fields := slices.Clone(pager.GETFields)
	view := NativeMemberGuestbookView{Version: "2", Pager: &pager}
	if err := nativeMemberGuestbookConsumeNonce(&view, "54321"); err != nil {
		t.Fatal(err)
	}
	if view.ContentInputName != "content" || view.PagerInputName != "page" || pager.SourceNonce != "54321" || pager.SourceLink != source || !slices.Equal(fields, pager.GETFields) || strings.Contains(pager.SourceLink, "go=") {
		t.Fatal("display context widened the latest seven-argument pager URL/fields", view)
	}
}
func TestNativeMemberGuestbookNonceProviderFailureStopsBeforePrivateFlow(t *testing.T) {
	service, store, fixture := nativeGuestbookTestService(t)
	cause := errors.New("private nonce provider failed")
	service.Base.Pages.Nonce = func() (int, error) { return 54321, cause }
	_, err := service.LoadNativeMemberGuestbook(context.Background(), nativeGuestbookTestRequest(t, true, "01001", "hello", true))
	var pageFailure *NativeMemberPageSourceError
	var operation *NativeMemberGuestbookOperationError
	if !errors.As(err, &pageFailure) || pageFailure.Stage != "page nonce" || !errors.Is(err, cause) || !errors.As(err, &operation) || operation.Progress.SessionContentWritten || len(store.events) != 0 || fixture.profileReads != 0 {
		t.Fatal("nonce failure reached Session/write/suffix or lost cause", err, store.events)
	}
}
