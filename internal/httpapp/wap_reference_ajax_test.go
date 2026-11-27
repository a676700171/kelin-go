package httpapp

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type referenceAjaxUnreadBody struct{ t *testing.T }

func (b referenceAjaxUnreadBody) Read([]byte) (int, error) {
	b.t.Fatal("AJAX QueryString consumed request body")
	return 0, errors.New("read")
}
func (referenceAjaxUnreadBody) Close() error { return nil }

func TestWAPReferenceAjaxHTTPQueryOnlyRealFace(t *testing.T) {
	x := legacy.TextFromString
	for _, method := range []string{"GET", "POST", "PUT"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, "http://localhost/bbs/ajax.aspx?type=face&siteid=1000&classid=873", nil)
		c.Request.Body = referenceAjaxUnreadBody{t}
		c.Request.ContentLength = 20
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		calls := 0
		p := auth.WAPReferenceAjaxSteps{NewClass: func(legacy.Text) (any, error) { return new(int), nil }, ClassModel: func(any, int64, int64) (*auth.WAPClassModel, error) {
			calls++
			return &auth.WAPClassModel{BBSFace: x(" ")}, nil
		}}
		if err := (LegacyFlow{}).loadReferenceAjaxHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), &auth.WAPReferenceAjaxState{}, p); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || calls != 1 || !strings.Contains(w.Body.String(), "SmohanFaceBox") || !strings.Contains(w.Body.String(), "<li>\u65e0\u56fe</li>") || len(w.Header().Values("Set-Cookie")) != 0 {
			t.Fatal(w.Code, w.Body.String(), calls)
		}
	}
}

func TestWAPReferenceAjaxQueryPreservesCollectionsAndUnknownEmptyResponse(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "http://localhost/bbs/ajax.aspx?type=good&type=bad&id=1&ID=2", strings.NewReader("type=face&id=3"))
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	query := referenceAjaxQuery(h)
	if got, err := query(legacy.TextFromString("type")); err != nil || got.String() != "good,bad" {
		t.Fatal(got, err)
	}
	if got, err := query(legacy.TextFromString("id")); err != nil || got.String() != "1,2" {
		t.Fatal(got, err)
	}
	if err := (LegacyFlow{}).loadReferenceAjaxHTTP(h, &auth.WAPReferenceAjaxState{}, auth.WAPReferenceAjaxSteps{}); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || w.Body.Len() != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}

type referenceAjaxDispatchFlow struct {
	PendingLoginFlow
	enabled bool
	calls   *int
}

func (f referenceAjaxDispatchFlow) ReferenceAjaxEnabled() bool { return f.enabled }
func (f referenceAjaxDispatchFlow) ServeWAPReferenceAjax(c *gin.Context) error {
	*f.calls++
	c.String(200, "ajax")
	return nil
}

func TestWAPReferenceAjaxRouterOptInAndCasing(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, path := range []string{"/bbs/ajax.aspx", "/BBS/AJAX.ASPX"} {
			calls := 0
			flow := referenceAjaxDispatchFlow{enabled: enabled, calls: &calls}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if enabled {
				if w.Code != 200 || calls != 1 || w.Body.String() != "ajax" {
					t.Fatal(w.Code, calls, w.Body.String())
				}
			} else if w.Code != 404 || calls != 0 {
				t.Fatal(w.Code, calls)
			}
		}
	}
}

func TestWAPReferenceAjaxConstructorFailsBeforeRequest(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if err := (WAPHomepageRuntime{LegacyFlow: LegacyFlow{ReferencePostTemplate: true}}).ServeWAPReferenceAjax(c); !errors.Is(err, legacy.ErrAppSettingsPending) {
		t.Fatal(err)
	}
	if err := (WAPHomepageRuntime{}).ServeWAPReferenceAjax(c); !errors.Is(err, auth.ErrWAPReferenceAjaxPending) {
		t.Fatal(err)
	}
}
