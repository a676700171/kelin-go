package httpapp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPPageStaticsHomepageBindingSharesOwnerWithoutCopyingDefaults(t *testing.T) {
	text := legacy.TextFromString
	owner := &WAPPageStatics{PageTop: text("owner-top"), OpenRedirect: text("1")}
	for _, name := range []string{"first", "second"} {
		t.Run(name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "http://fixture/wapindex.aspx", nil)
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			s := auth.NewWAPHomepageState()
			s.GlobalTop, s.OpenRedirect = text("explicit-top"), text("0")
			s.PageStatics = &WAPPageStatics{PageTop: text("old-owner")}
			(LegacyFlow{WAPStatics: owner}).bindHomepageRequest(auth.WAPHomepageSteps{}, s, h, nil)
			if s.PageStatics != owner || s.GlobalTop.String() != "explicit-top" || s.OpenRedirect.String() != "0" {
				t.Fatal("request binding copied static values into detached fields or retained a request-local owner")
			}
			owner.PageTop = text(name + "-top")
			if s.PageStatics.PageTop.String() != name+"-top" {
				t.Fatal("bound request did not observe process static mutation")
			}
			if h.committed || h.ended || h.encoding != "" || s.SelfAuthorization.Active {
				t.Fatal("binding executed HTTP output or deployment authorization")
			}
		})
	}
	if owner.PageTop.String() != "second-top" {
		t.Fatal("owner did not survive independent request frames")
	}
}

func TestWAPPageStaticsHomepageBindingWithoutOwnerRetainsExplicitFrame(t *testing.T) {
	text := legacy.TextFromString
	for _, prebound := range []bool{false, true} {
		t.Run(map[bool]string{false: "detached", true: "prebound"}[prebound], func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodGet, "http://fixture/wapindex.aspx", nil)
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			s := auth.NewWAPHomepageState()
			s.GlobalTop = text("explicit-top")
			if prebound {
				s.PageStatics = &WAPPageStatics{PageTop: text("explicit-owner")}
			}
			before := s.PageStatics
			(LegacyFlow{}).bindHomepageRequest(auth.WAPHomepageSteps{}, s, h, nil)
			if s.PageStatics != before || s.GlobalTop.String() != "explicit-top" {
				t.Fatal("missing process owner erased caller state or supplied fabricated static defaults")
			}
		})
	}
}
