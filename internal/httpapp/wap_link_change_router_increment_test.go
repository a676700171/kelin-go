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

type linkChangeDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f linkChangeDispatchFlow) ServeWAPLinkChange(c *gin.Context) error { return f.serve(c) }

func TestWAPLinkChangeRouterIncrement(t *testing.T) {
	t.Run("change-route-preserves-raw-form-cookie-and-casefold", func(t *testing.T) {
		for _, method := range []string{"GET", "POST"} {
			for _, path := range []string{"/link/admin_WAPchange.aspx", "/LINK/ADMIN_WAPCHANGE.ASPX", "/%6cink/admin_WAPchange.aspx"} {
				body := "action=gomod&id=922&toclassid=%2B0008&page=3&sid=raw&r=a&bt=submit"
				r := httptest.NewRequest(method, path+"?action=go&id=7&id=8&toclassid=9", strings.NewReader(body))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.Header.Set("Cookie", "ASP.NET_SessionId=original-session")
				calls := 0
				f := linkChangeDispatchFlow{serve: func(c *gin.Context) error {
					calls++
					got, err := io.ReadAll(c.Request.Body)
					if err != nil || c.Request != r || string(got) != body || r.URL.RawQuery != "action=go&id=7&id=8&toclassid=9" || r.Header.Get("Cookie") != "ASP.NET_SessionId=original-session" {
						t.Fatal("raw Change request changed", err)
					}
					c.Status(http.StatusOK)
					c.Header("Set-Cookie", "original=1; path=/")
					_, _ = c.Writer.WriteString("original Change prefix")
					return errors.New("after prefix")
				}}
				w := httptest.NewRecorder()
				Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != 200 || w.Body.String() != "original Change prefix" || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "original=1; path=/" {
					t.Fatal(calls, w.Code, w.Body.String())
				}
			}
		}
	})
	t.Run("change-pending-unbound-never-fabricates-success", func(t *testing.T) {
		f := linkChangeDispatchFlow{serve: func(*gin.Context) error { return ErrCompatibilityPending }}
		for _, flow := range []LoginFlow{PendingLoginFlow{}, f} {
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("POST", "/link/admin_WAPchange.aspx", nil))
			if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	})
}

func TestWAPLinkChangeHTTPBindingIncrement(t *testing.T) {
	t.Run("lazy-independent-constructors-and-saved-owners", func(t *testing.T) {
		x := legacy.TextFromString
		instances := []string{}
		f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
			instances = append(instances, name.String())
			return &repository.WAPBLLConnection{}, nil
		}}}
		s := auth.NewWAPLinkChangeState(x("page-instance"))
		p := f.bindLinkChangePage(context.Background(), s, NewWAPHomepageHTTP(nil, WAPHomepageHTTPOptions{}), auth.WAPHomepageSteps{})
		if len(instances) != 0 {
			t.Fatal("Change binding eagerly constructs DAL")
		}
		link, err := p.NewLink(x("link-instance"))
		if err != nil || len(instances) != 1 || instances[0] != "link-instance" {
			t.Fatal(link, instances, err)
		}
		classes, err := p.NewClasses(x("class-instance"))
		if err != nil || len(instances) != 2 || instances[1] != "class-instance" {
			t.Fatal(classes, instances, err)
		}
		if _, err := p.GetModel(link, 922); !errors.Is(err, auth.ErrWAPLinkPending) || len(instances) != 2 {
			t.Fatal("GetModel did not retain saved Link DAL", err, instances)
		}
		if _, err := p.Classes(classes, 1000, x("link/index.aspx")); !errors.Is(err, repository.ErrWAPClassPathPending) || !p.IsPending(err) || len(instances) != 2 {
			t.Fatal("Classes did not retain saved class DAL", err, instances)
		}
		if n, err := p.Update(link, &auth.WAPLinkModel{}); n != 0 || !errors.Is(err, auth.ErrWAPLinkPending) || len(instances) != 2 {
			t.Fatal("void Update must retain saved Link DAL", n, err, instances)
		}
	})
	t.Run("null-owner-and-unproved-exception-boundaries", func(t *testing.T) {
		x := legacy.TextFromString
		f := LegacyFlow{}
		p := f.bindLinkChangePage(context.Background(), auth.NewWAPLinkChangeState(x("instance")), NewWAPHomepageHTTP(nil, WAPHomepageHTTPOptions{}), auth.WAPHomepageSteps{})
		if _, err := p.NewLink(x("instance")); !errors.Is(err, auth.ErrWAPLinkPending) || !p.IsPending(err) {
			t.Fatal(err)
		}
		if _, err := p.NewClasses(x("instance")); !errors.Is(err, repository.ErrWAPClassPathPending) || !p.IsPending(err) {
			t.Fatal(err)
		}
		if _, err := p.GetModel((*repository.WAPLinkBLL)(nil), 922); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if _, err := p.Classes(&repository.WAPLinkBLL{}, 1000, x("link/index.aspx")); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if n, err := p.Update(&repository.WAPClassBLL{}, &auth.WAPLinkModel{}); n != 0 || !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(n, err)
		}
		cause := errors.New("unwitnessed native exception")
		if v, err := p.ExceptionString(cause); v != nil || !errors.Is(err, cause) || !p.IsPending(err) {
			t.Fatal(v, err)
		}
		if !p.IsTerminal(ErrWAPHomepageResponseEnded) || p.IsTerminal(cause) || p.IsPending(cause) {
			t.Fatal("Change classification broadened an unproved error")
		}
	})
	t.Run("request-binding-preserves-form-priority-and-query", func(t *testing.T) {
		x := legacy.TextFromString
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "http://127.0.0.1:8080/link/admin_WAPchange.aspx?action=go&id=7&page=4", strings.NewReader("action=gomod&id=922&toclassid=%2B0008&page=3&sid=raw"))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		s := auth.NewWAPLinkChangeState(x("instance"))
		s.SiteID = x("1000")
		empty := ""
		settings, err := legacy.NewAppSettings(map[string]*string{"KL_In": &empty, "KL_Filter_All": &empty})
		if err != nil {
			t.Fatal(err)
		}
		f := LegacyFlow{WAPSettings: settings}
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		base := f.bindHomepageRequestValue(h, s.WAPLoadBodyState, auth.WAPHomepageSteps{})
		p := f.bindLinkChangePage(context.Background(), s, h, base)
		for name, want := range map[string]string{"action": "gomod", "id": "922", "toclassid": "+0008", "page": "3", "sid": "raw"} {
			value, err := p.RequestValue(x(name))
			if err != nil || value.String() != want {
				t.Fatal(name, value, want, err)
			}
		}
		query, err := p.Query()
		if err != nil || query.String() != "link/admin_wapchange.aspx?action=go&amp;id=7&amp;page=4&amp;action=gomod&amp;id=922&amp;toclassid=+0008&amp;page=3" {
			t.Fatal(query, err)
		}
		if n, err := p.ParseInt64(x("+0008")); n != 8 || err != nil {
			t.Fatal(n, err)
		}
	})
}
