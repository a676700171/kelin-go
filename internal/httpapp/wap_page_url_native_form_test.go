package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

func TestWAPPageURLNativeChineseSubmit(t *testing.T) {
	resource := os.Getenv("KELIN_TEST_NLS_TABLE")
	if resource == "" {
		t.Skip("original NLS resource required")
	}
	engine, err := clrculture.LoadFile(resource)
	if err != nil {
		t.Fatal("configured NLS resource unavailable", err)
	}
	for _, tc := range []struct{ name, form, want string }{
		{"native-submit", "g=%E7%99%BB+%E5%BD%95&siteid=1000&sid=-3-0-0-0-240", "waplogin.aspx?g=\u767b \u5f55&amp;siteid=1000"},
		{"short-field", "x=%E4%B8%AD%E6%96%87&siteid=1000", "waplogin.aspx?x=\u4e2d\u6587&amp;siteid=1000"},
		{"sid-in-value", "x=sid%3D&siteid=1000", "waplogin.aspx?x=sid=&amp;siteid=1000"},
		{"case-retained", "SID=%E4%B8%AD%E6%96%87&siteid=1000", "waplogin.aspx?SID=\u4e2d\u6587&amp;siteid=1000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "http://wap.site.test/waplogin.aspx", strings.NewReader(tc.form))
			c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			s := auth.NewWAPHomepageState()
			(LegacyFlow{Culture: engine}).bindHomepageRequest(auth.WAPHomepageSteps{}, s, h, nil)
			if h.encoding != "" || h.committed || h.ended {
				t.Fatal("binding eagerly parsed or wrote the request")
			}
			got, err := h.PageURL(legacy.TextFromString("1000"))
			if err != nil || got.String() != tc.want {
				t.Fatalf("native form PageURL differs: got=%q err=%v want=%q", got.String(), err, tc.want)
			}
		})
	}
	t.Run("unverified-key-still-pending", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "http://wap.site.test/waplogin.aspx", strings.NewReader("%E4%B8%AD=x"))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		(LegacyFlow{Culture: engine}).bindHomepageRequest(auth.WAPHomepageSteps{}, auth.NewWAPHomepageState(), h, nil)
		if _, err := h.PageURL(legacy.TextFromString("1000")); !errors.Is(err, legacy.ErrWAPPageURLSearchPending) {
			t.Fatal("unverified collection key comparison admitted", err)
		}
	})
}
