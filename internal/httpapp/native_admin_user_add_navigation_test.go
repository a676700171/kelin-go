package httpapp

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

type nativeAdminUserAddListTargetFixture struct {
	ready bool
	calls []int64
}

func (f *nativeAdminUserAddListTargetFixture) NativeAdminUserAddURL(site int64) (string, bool) {
	f.calls = append(f.calls, site)
	if !f.ready {
		return "", false
	}
	return "/admin/add-user.html?" + url.Values{"siteid": {strconv.FormatInt(site, 10)}, "classid": {"0"}}.Encode(), true
}

func TestNativeAdminUserAddFinalOriginalListButtonRequiresRegisteredTarget(t *testing.T) {
	for _, ready := range []bool{false, true} {
		controller, router, _, _, session := nativeAdminReadsTestFixture(t, "01")
		target := &nativeAdminUserAddListTargetFixture{ready: ready}
		controller.dependencies.UserAdd = target
		response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
		if response.Code != http.StatusOK {
			t.Fatalf("list GET=%d: %s", response.Code, response.Body.String())
		}
		body := response.Body.String()
		start := strings.Index(body, `id="Button9"`)
		if start < 0 {
			t.Fatal("original add button omitted")
		}
		end := strings.Index(body[start:], ">")
		if end < 0 {
			t.Fatal("original add button malformed")
		}
		button := body[start : start+end]
		if strings.Contains(button, " disabled") == ready || strings.Contains(button, "data-user-navigation=") != ready {
			t.Fatal("unregistered add target activated or actual target remained disabled")
		}
		if ready && !strings.Contains(button, `data-user-navigation="/admin/add-user.html?classid=0&amp;siteid=7"`) {
			t.Fatal("original popup changed its exact admitted target")
		}
		if len(target.calls) != 1 || target.calls[0] != 7 {
			t.Fatal("list guessed add site from request")
		}
	}
}
