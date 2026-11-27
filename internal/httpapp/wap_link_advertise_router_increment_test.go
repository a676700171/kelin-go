package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type linkAdvertiseDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f linkAdvertiseDispatchFlow) ServeWAPLinkAdvertise(c *gin.Context) error { return f.serve(c) }

func TestWAPLinkAdvertiseRouterIncrement(t *testing.T) {
	t.Run("advertise-route-preserves-raw-form-cookie-and-casefold", func(t *testing.T) {
		for _, method := range []string{"GET", "POST"} {
			for _, path := range []string{"/link/admin_WAPadvertise.aspx", "/LINK/ADMIN_WAPADVERTISE.ASPX", "/%6cink/admin_WAPadvertise.aspx"} {
				body := "action=gomod&id=922&toclassid=%2B0008&page=3&sid=raw&r=a&bt=submit"
				r := httptest.NewRequest(method, path+"?action=go&id=7&id=8&toclassid=9", strings.NewReader(body))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.Header.Set("Cookie", "ASP.NET_SessionId=original-session")
				calls := 0
				f := linkAdvertiseDispatchFlow{serve: func(c *gin.Context) error {
					calls++
					got, err := io.ReadAll(c.Request.Body)
					if err != nil || c.Request != r || string(got) != body || r.URL.RawQuery != "action=go&id=7&id=8&toclassid=9" || r.Header.Get("Cookie") != "ASP.NET_SessionId=original-session" {
						t.Fatal("raw Advertise request advertised", err)
					}
					c.Status(http.StatusOK)
					c.Header("Set-Cookie", "original=1; path=/")
					_, _ = c.Writer.WriteString("original Advertise prefix")
					return errors.New("after prefix")
				}}
				w := httptest.NewRecorder()
				Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != 200 || w.Body.String() != "original Advertise prefix" || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "original=1; path=/" {
					t.Fatal(calls, w.Code, w.Body.String())
				}
			}
		}
	})
	t.Run("advertise-pending-unbound-never-fabricates-success", func(t *testing.T) {
		f := linkAdvertiseDispatchFlow{serve: func(*gin.Context) error { return ErrCompatibilityPending }}
		for _, flow := range []LoginFlow{PendingLoginFlow{}, f} {
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("POST", "/link/admin_WAPadvertise.aspx", nil))
			if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	})
}

func TestWAPLinkAdvertiseHTTPBindingIncrement(t *testing.T) {
	t.Run("lazy-two-argument-ad-lookup-and-saved-owner", func(t *testing.T) {
		x := legacy.TextFromString
		instances := []string{}
		f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
			instances = append(instances, instance.String())
			return &repository.WAPBLLConnection{}, nil
		}}}
		s := auth.NewWAPLinkAdvertiseState(x("page-instance"))
		p := f.bindLinkAdvertisePage(context.Background(), s, NewWAPHomepageHTTP(nil, WAPHomepageHTTPOptions{}), auth.WAPHomepageSteps{})
		if len(instances) != 0 {
			t.Fatal("eager BLL construction")
		}
		owner, err := p.NewAd(x("ad-instance"))
		if err != nil || len(instances) != 1 || instances[0] != "ad-instance" {
			t.Fatal(owner, err, instances)
		}
		if _, err := p.GetModel(owner, 1000, x("link")); !errors.Is(err, repository.ErrWAPAdShowStoragePending) || !p.IsPending(err) || len(instances) != 1 {
			t.Fatal(err, instances)
		}
		if _, err := p.Add(owner, &auth.WAPAdShowModel{}); !errors.Is(err, repository.ErrWAPAdShowStoragePending) || len(instances) != 1 {
			t.Fatal(err, instances)
		}
		if n, err := p.Update(owner, &auth.WAPAdShowModel{}); n != 0 || !errors.Is(err, repository.ErrWAPAdShowStoragePending) || len(instances) != 1 {
			t.Fatal(n, err, instances)
		}
	})
	t.Run("null-owner-and-unproved-exception-boundaries", func(t *testing.T) {
		x := legacy.TextFromString
		p := (LegacyFlow{}).bindLinkAdvertisePage(context.Background(), auth.NewWAPLinkAdvertiseState(x("instance")), NewWAPHomepageHTTP(nil, WAPHomepageHTTPOptions{}), auth.WAPHomepageSteps{})
		if _, err := p.NewAd(x("instance")); !errors.Is(err, repository.ErrWAPAdShowStoragePending) || !p.IsPending(err) {
			t.Fatal(err)
		}
		if _, err := p.GetModel((*repository.WAPAdShowBLL)(nil), 1000, x("link")); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if _, err := p.Add(&repository.WAPLinkBLL{}, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if n, err := p.Update((*repository.WAPAdShowBLL)(nil), nil); n != 0 || !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(n, err)
		}
		cause := errors.New("uncaptured native exception")
		if text, err := p.ExceptionString(cause); text != nil || !errors.Is(err, cause) || !p.IsPending(err) {
			t.Fatal(text, err)
		}
		if !p.IsPending(auth.ErrWAPAdShowWritePending) || !p.IsPending(auth.ErrWAPAdShowDatasetPending) || !p.IsTerminal(ErrWAPHomepageResponseEnded) || p.IsPending(cause) {
			t.Fatal("classification boundary")
		}
	})
	t.Run("form-priority-and-original-back-query", func(t *testing.T) {
		x := legacy.TextFromString
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "http://127.0.0.1:8080/link/admin_WAPadvertise.aspx?action=go&page=4&secondShowTop=query", strings.NewReader("action=gomod&page=3&secondShowTop=post&sid=raw"))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		empty := ""
		settings, err := legacy.NewAppSettings(map[string]*string{"KL_In": &empty, "KL_Filter_All": &empty})
		if err != nil {
			t.Fatal(err)
		}
		f := LegacyFlow{WAPSettings: settings}
		s := auth.NewWAPLinkAdvertiseState(x("instance"))
		s.SiteID = x("1000")
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		base := f.bindHomepageRequestValue(h, s.WAPLoadBodyState, auth.WAPHomepageSteps{})
		p := f.bindLinkAdvertisePage(context.Background(), s, h, base)
		for name, want := range map[string]string{"action": "gomod", "page": "3", "secondShowTop": "post", "sid": "raw"} {
			value, err := p.RequestValue(x(name))
			if err != nil || value.String() != want {
				t.Fatal(name, value, err)
			}
		}
		query, err := p.Query()
		if err != nil || query.String() != "link/admin_wapadvertise.aspx?action=go&amp;page=4&amp;secondShowTop=query&amp;action=gomod&amp;page=3&amp;secondShowTop=post" {
			t.Fatal(query, err)
		}
	})
}
