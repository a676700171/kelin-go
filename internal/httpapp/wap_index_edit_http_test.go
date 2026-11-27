package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWapIndexEditHTTPAnonymousBeforeInputAndWAP(t *testing.T) {
	runtime, mock := basePageRuntimeFixture(t)
	router := Router(runtime, PendingAuthenticator{}, runtime.LegacyFlow)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		request := httptest.NewRequest(method, "http://127.0.0.1:8080/ADMIN/WapIndexEdit.aspx?classid=bad&action=order", strings.NewReader("classid=bad&moveid=bad"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusFound || recorder.Header().Get("Location") != "http://127.0.0.1:8080/admin/sessiontimeout.aspx" || strings.Contains(recorder.Body.String(), "<form") {
			t.Fatal("Manager01 did not precede input/SQL/cache/edit rendering", method, recorder.Code, recorder.Header())
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWapIndexEditHTTPConstructorStopsBeforeSession(t *testing.T) {
	runtime, mock := basePageRuntimeFixture(t)
	stop := errors.New("BasePage provider stopped")
	runtime.WAPBLL.Resolve = func(legacy.Text) (*repository.WAPBLLConnection, error) { return nil, stop }
	runtime.Sessions = nil
	h, _ := homepageHTTPForTest(httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/Admin/WapIndexEdit.aspx", nil), WAPHomepageHTTPOptions{})
	if err := runtime.ServeWapIndexEdit(h.context); !errors.Is(err, stop) {
		t.Fatal("derived/BasePage ctor sequence did not stop at provider", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

type wapIndexEditRouteProbe struct {
	PendingLoginFlow
	seen []*http.Request
}

func (p *wapIndexEditRouteProbe) ServeWapIndexEdit(c *gin.Context) error {
	p.seen = append(p.seen, c.Request)
	c.String(http.StatusOK, "original flow probe")
	return nil
}

func TestWapIndexEditRouterPreservesRawRequest(t *testing.T) {
	probe := &wapIndexEditRouteProbe{}
	router := Router(probe, PendingAuthenticator{})
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, path := range []string{"/admin/wapindexedit.aspx", "/Admin/WapIndexEdit.aspx", "/ADMIN/WAPINDEXEDIT.ASPX"} {
			request := httptest.NewRequest(method, "http://127.0.0.1:8080"+path+"?siteid=1000&A=1&a=2", strings.NewReader("action=order&classid=0"))
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK || len(probe.seen) == 0 || probe.seen[len(probe.seen)-1] != request || request.URL.Path != path || request.URL.RawQuery != "siteid=1000&A=1&a=2" {
				t.Fatal("edit route changed method/path/collection or used generic guard", method, path)
			}
		}
	}
}
