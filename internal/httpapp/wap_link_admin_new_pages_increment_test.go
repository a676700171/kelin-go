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

type linkAdminNewPagesDispatchFlow struct {
	loginFunc
	serve func(string, *gin.Context) error
}

func (f linkAdminNewPagesDispatchFlow) ServeWAPLinkAdminDel00(c *gin.Context) error {
	return f.serve("del00", c)
}

func (f linkAdminNewPagesDispatchFlow) ServeWAPLinkClassConfigAll(c *gin.Context) error {
	return f.serve("config", c)
}

func TestWAPLinkAdminNewPagesRouterIncrement(t *testing.T) {
	t.Run("two-pages-get-post-casefold-raw-request", func(t *testing.T) {
		for path, name := range map[string]string{"/link/admin_WAPdel00.aspx": "del00", "/link/classconfigall.aspx": "config"} {
			for _, route := range []string{path, strings.ToUpper(path)} {
				for _, method := range []string{"GET", "POST"} {
					body := "action=gomod&id=%2B001&page=3&sid=raw&top0=1&top7=raw"
					r := httptest.NewRequest(method, route+"?action=godel&id=2&id=3", strings.NewReader(body))
					r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
					r.Header.Set("Cookie", "ASP.NET_SessionId=original-session")
					calls := 0
					f := linkAdminNewPagesDispatchFlow{serve: func(page string, c *gin.Context) error {
						calls++
						got, err := io.ReadAll(c.Request.Body)
						if err != nil || c.Request != r || page != name || string(got) != body || r.URL.RawQuery != "action=godel&id=2&id=3" || r.Header.Get("Cookie") != "ASP.NET_SessionId=original-session" {
							t.Fatal(page, err)
						}
						c.Status(http.StatusOK)
						_, _ = c.Writer.WriteString("original prefix")
						return errors.New("after prefix")
					}}
					w := httptest.NewRecorder()
					Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
					if calls != 1 || w.Code != 200 || w.Body.String() != "original prefix" || w.Header().Get("Location") != "" {
						t.Fatal(calls, w.Code, w.Body.String())
					}
				}
			}
		}
	})
	t.Run("two-pages-unbound-pending-never-false-success", func(t *testing.T) {
		f := linkAdminNewPagesDispatchFlow{serve: func(string, *gin.Context) error { return ErrCompatibilityPending }}
		for _, path := range []string{"/link/admin_WAPdel00.aspx", "/link/classconfigall.aspx"} {
			for _, flow := range []LoginFlow{PendingLoginFlow{}, f} {
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("POST", path, nil))
				if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
					t.Fatal(w.Code, w.Body.String())
				}
			}
		}
	})
}

func TestWAPLinkAdminNewPagesBindingIncrement(t *testing.T) {
	x := legacy.TextFromString
	del, err := auth.NewWAPLinkAdminDel00State(func(legacy.Text) (legacy.Text, error) { return x("instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	config, err := auth.NewWAPLinkClassConfigAllState(func(legacy.Text) (legacy.Text, error) { return x("instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	h := NewWAPHomepageHTTP(nil, WAPHomepageHTTPOptions{})
	pd := (LegacyFlow{}).bindLinkAdminDel00Page(context.Background(), del, h, auth.WAPHomepageSteps{})
	pc := (LegacyFlow{}).bindLinkClassConfigAllPage(context.Background(), config, h, auth.WAPHomepageSteps{})
	t.Run("saved-main-owner-is-not-reconstructed", func(t *testing.T) {
		for _, update := range []func(any, legacy.Text) (int64, error){pd.UpdateSQL, pc.UpdateSQL} {
			if _, err := update((*repository.WAPUserBLL)(nil), x("raw")); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
			if _, err := update(&repository.WAPLinkBLL{}, x("raw")); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(err)
			}
			if _, err := update(&repository.WAPUserBLL{}, x("raw")); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
		}
	})
	t.Run("unproved-native-exception-is-not-success-info", func(t *testing.T) {
		cause := errors.New("uncaptured native exception")
		for _, stringify := range []func(error) (legacy.Text, error){pd.ExceptionString, pc.ExceptionString} {
			value, err := stringify(cause)
			if value != nil || !errors.Is(err, cause) || !pd.IsPending(err) || !pc.IsPending(err) {
				t.Fatal(value, err)
			}
		}
		if !pd.IsTerminal(ErrWAPHomepageResponseEnded) || !pc.IsTerminal(ErrWAPHomepageResponseEnded) {
			t.Fatal("terminal boundary")
		}
	})
}
