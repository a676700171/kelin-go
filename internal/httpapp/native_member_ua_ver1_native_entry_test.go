package httpapp

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
)

func nativeUAQualifiedMergedSIDCookie(t *testing.T, headers []string) *http.Cookie {
	t.Helper()
	response := &http.Response{Header: make(http.Header)}
	for _, header := range headers {
		response.Header.Add("Set-Cookie", header)
	}
	var found *http.Cookie
	for _, cookie := range response.Cookies() {
		if cookie.Name == "sidexample" {
			if found != nil {
				t.Fatal("display merge emitted duplicate SID cookies")
			}
			found = cookie
		}
	}
	if found == nil {
		t.Fatal("complete display preference did not emit the original merged cookie", headers)
	}
	return found
}

func TestNativeMemberUAVer1FrameKeepsMergedFieldsBeforeOriginalHTML2Upgrade(t *testing.T) {
	service, store, _ := nativeUAFlowService(t)
	request := nativeUAFlowRequest(t, NativeMemberUAViewPath, true, "&id=7&display_ver=1&display_cs=0&display_lang=0&display_myua=0&display_width=320")
	frame, release, err := service.Base.openWithDefault(context.Background(), request, NativeMemberUAViewPath, "wapindex.aspx")
	defer release()
	if err != nil {
		t.Fatal("native prelude did not reach display resolution", err)
	}
	token := nativeEnvelopeToken(t, "1000")
	if frame.page.envelope.SIDFields.Ver.String() != "1" || frame.page.display.Ver.String() != "2" || frame.page.context.SID != token+"-2-0-0-0-320" {
		t.Fatal("request preference was lost or the source ver1 upgrade was removed", frame.page.envelope.SIDFields, frame.page.display, frame.page.context)
	}
	cookie := nativeUAQualifiedMergedSIDCookie(t, frame.cookies)
	if cookie.Value != token+"-1-0-0-0-320" || len(store.events) != 0 {
		t.Fatal("display resolution rewrote the original cookie or read UA data early", cookie, store.events)
	}
}

func TestNativeMemberUAFrontendVer1RequestUsesOriginalHTML2WithoutInventedTail(t *testing.T) {
	for _, member := range []bool{true, false} {
		adapter, store := nativeUAFrontendFlowAdapter(t)
		request := nativeUAFlowRequest(t, NativeMemberUAViewPath, member, "&id=7&display_ver=1&display_cs=0&display_lang=0&display_myua=0&display_width=320")
		incomingCookie := request.Header.Get("Cookie")
		out, err := adapter.LoadMemberMobileUAViewPage(context.Background(), request)
		if err != nil || out.Status != http.StatusOK || out.View.Outcome != frontend.MemberMobileUAForm || out.View.Variant != frontend.MemberProfileViewHTML || out.View.TextTail != nil || out.View.Data == nil || out.View.Receipt != nil || !slices.Equal(store.events, []string{"model"}) {
			t.Fatal("real ver1 request bypassed original display normalization or changed read-only detail", member, err, out, store.events)
		}
		token := ""
		if member {
			token = nativeEnvelopeToken(t, "1000")
		}
		if out.View.SID != token+"-2-0-0-0-320" || request.Header.Get("Cookie") != incomingCookie {
			t.Fatal("page SID or incoming request identity was rewritten incorrectly", member, out.View.SID)
		}
		cookie := nativeUAQualifiedMergedSIDCookie(t, out.SetCookies)
		if cookie.Value != token+"-1-0-0-0-320" {
			t.Fatal("adapter changed the earlier merged SID cookie to rendered version", member, cookie)
		}
		if out.View.Timer == nil || out.View.Timer.Seconds != 30 {
			t.Fatal("original detail timer was lost", member, out.View.Timer)
		}
		timerSID := nativeUAFlowSID(t, out.View.Timer.URL)
		if !slices.Equal(timerSID, []string{token, "2", "0", "0", "7", "320"}) || strings.Contains(out.View.Timer.URL, "display_ver") {
			t.Fatal("timer used cookie version or model width instead of resolved source page", member, timerSID)
		}
	}
}
