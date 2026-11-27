package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

type uploadEntryRouteProbe struct {
	loginFunc
	calls int
}

func (p *uploadEntryRouteProbe) ServeWAPAlbumUpload(c *gin.Context) error {
	p.calls++
	c.Status(204)
	c.Writer.WriteHeaderNow()
	return nil
}

func TestWAPAlbumUploadOriginalEntry(t *testing.T) {
	t.Run("configured-state", func(t *testing.T) {
		var calls []string
		s, err := newWAPAlbumUploadConfiguredState(func(key legacy.Text) (legacy.Text, error) {
			calls = append(calls, key.String())
			return legacy.TextFromString(key.String() + "-value"), nil
		})
		if err != nil || !reflect.DeepEqual(calls, []string{"InstanceName", "KL_NotDownAndUpload"}) || s.InstanceName.String() != "InstanceName-value" || s.NotDownAndUpload.String() != "KL_NotDownAndUpload-value" {
			t.Fatal(calls, s, err)
		}
	})
	t.Run("config-error-prefix", func(t *testing.T) {
		failure := errors.New("lookup failed")
		calls := 0
		s, err := newWAPAlbumUploadConfiguredState(func(legacy.Text) (legacy.Text, error) { calls++; return nil, failure })
		if s != nil || err != failure || calls != 1 {
			t.Fatal(s, err, calls)
		}
	})
	t.Run("exact-route", func(t *testing.T) {
		p := &uploadEntryRouteProbe{}
		r := Router(p, PendingAuthenticator{})
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(method, "/album/admin_WAPadd.aspx", nil))
			if w.Code != 204 {
				t.Fatal(method, w.Code)
			}
		}
		if p.calls != 2 {
			t.Fatal(p.calls)
		}
	})
	t.Run("original-case-fallback", func(t *testing.T) {
		p := &uploadEntryRouteProbe{}
		r := Router(p, PendingAuthenticator{})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/ALBUM/ADMIN_wapADD.ASPX", nil))
		if w.Code != 204 || p.calls != 1 {
			t.Fatal(w.Code, p.calls)
		}
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/album/upload.aspx", nil))
		if w.Code != 404 || p.calls != 1 {
			t.Fatal("invented alias registered", w.Code, p.calls)
		}
	})
}
