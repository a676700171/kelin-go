package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type linkAdminListDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f linkAdminListDispatchFlow) ServeWAPLinkAdminList(c *gin.Context) error { return f.serve(c) }

func TestWAPLinkAdminListRouterIncrement(t *testing.T) {
	t.Run("ordinary-route-raw-form-cookie-casefold", func(t *testing.T) {
		for _, method := range []string{"GET", "POST"} {
			for _, path := range []string{"/link/admin_userlistWAP.aspx", "/LINK/ADMIN_USERLISTWAP.ASPX", "/%6cink/admin_userlistWAP.aspx"} {
				body := "action=gocheckall&state=2&key=a%25_&toishidden=&page=3&sid=raw"
				r := httptest.NewRequest(method, path+"?action=class&key=q&key=r", strings.NewReader(body))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.Header.Set("Cookie", "ASP.NET_SessionId=original-session")
				calls := 0
				f := linkAdminListDispatchFlow{serve: func(c *gin.Context) error {
					calls++
					got, err := io.ReadAll(c.Request.Body)
					if err != nil || c.Request != r || string(got) != body || r.URL.RawQuery != "action=class&key=q&key=r" || r.Header.Get("Cookie") != "ASP.NET_SessionId=original-session" {
						t.Fatal("raw request changed", err)
					}
					c.Status(http.StatusOK)
					_, _ = c.Writer.WriteString("original AdminList prefix")
					return errors.New("after prefix")
				}}
				w := httptest.NewRecorder()
				Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != 200 || w.Body.String() != "original AdminList prefix" || w.Header().Get("Location") != "" {
					t.Fatal(calls, w.Code, w.Body.String())
				}
			}
		}
	})
	t.Run("pending-unbound-no-fabricated-admin", func(t *testing.T) {
		f := linkAdminListDispatchFlow{serve: func(*gin.Context) error { return ErrCompatibilityPending }}
		for _, flow := range []LoginFlow{PendingLoginFlow{}, f} {
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("POST", "/link/admin_userlistWAP.aspx", nil))
			if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
				t.Fatal(w.Code, w.Body.String())
			}
		}
	})
}

func TestWAPLinkAdminListHTTPBindingIncrement(t *testing.T) {
	t.Run("tool-total-and-saved-main-storage-boundaries", func(t *testing.T) {
		x := legacy.TextFromString
		instances := []string{}
		f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(name legacy.Text) (*repository.WAPBLLConnection, error) {
			instances = append(instances, name.String())
			return &repository.WAPBLLConnection{}, nil
		}}, WAPCache: &auth.WAPCacheRuntime{
			Config: func(name legacy.Text) (legacy.Text, error) {
				if name.String() == "InstanceName" {
					return x("tool-instance"), nil
				}
				return x(""), nil
			},
			Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
			Clock:      func() (time.Time, error) { return time.Unix(0, 0), nil },
		}}
		s := auth.NewWAPLinkAdminListState(x("page-instance"))
		h := NewWAPHomepageHTTP(nil, WAPHomepageHTTPOptions{})
		p := f.bindLinkAdminListPage(context.Background(), s, h, auth.WAPHomepageSteps{})
		if len(instances) != 0 {
			t.Fatal("binding eagerly resolved a DAL")
		}
		if err := p.SetTotal(x("bad-site"), x("bad-class"), 3); !errors.Is(err, legacy.ErrCLRFormat) || len(instances) != 1 || instances[0] != "tool-instance" {
			t.Fatalf("cached tool constructor before Parse: %v, %v", err, instances)
		}
		if err := p.SetTotal(x("1000"), x("7"), 3); !errors.Is(err, repository.ErrWAPClassTotalStoragePending) || !p.IsPending(err) || len(instances) != 2 {
			t.Fatalf("normal SetTotal activation: %v, %v", err, instances)
		}
		owner, err := f.WAPBLL.NewUserBLL(x("main-instance"))
		if err != nil {
			t.Fatal(err)
		}
		if err := p.UpdateSQL(owner, x("update wap_link set book_top=1 where userid=1000 and id=7")); !errors.Is(err, repository.ErrWAPLinkAdminListWritePending) || !p.IsPending(err) || len(instances) != 3 {
			t.Fatalf("saved normal MainBLL boundary: %v, %v", err, instances)
		}
		b, err := p.NewLink(x("list-instance"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.GetListCount(b, x("userid=1000")); !errors.Is(err, auth.ErrWAPLinkPending) || len(instances) != 4 {
			t.Fatalf("Admin Count second Resolve: %v, %v", err, instances)
		}
		if _, err := p.ListVo(b, 10, 1, x("userid=1000"), x("*"), x("id"), 1, 1); !errors.Is(err, auth.ErrWAPLinkPending) || len(instances) != 4 {
			t.Fatalf("Admin ListVo second Resolve: %v, %v", err, instances)
		}
	})
}
