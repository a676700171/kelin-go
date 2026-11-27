package httpapp

import (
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
)

type linkReturnDispatchFlow struct {
	PendingLoginFlow
	serve func(*gin.Context) error
}

func (f linkReturnDispatchFlow) ServeWAPLinkReturn(c *gin.Context) error { return f.serve(c) }

func TestWAPLinkReturnEndpointIncrementRouter(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		for _, path := range []string{"/link/gourl.aspx", "/LINK/GOURL.ASPX", "/%6cink/gourl.aspx"} {
			r := httptest.NewRequest(method, path+"?id=-1000_7&id=raw", strings.NewReader("id=form&siteid=2000"))
			calls := 0
			f := linkReturnDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != r || r.URL.RawQuery != "id=-1000_7&id=raw" || string(body) != "id=form&siteid=2000" {
					t.Fatal("router changed source request", err)
				}
				c.Writer.Header().Add("Set-Cookie", "sidfixture=; path=/")
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("target homepage prefix")
				return errors.New("later target error")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != http.StatusOK || w.Body.String() != "target homepage prefix" || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "sidfixture=; path=/" {
				t.Fatal("Return route lost prefix/cookie or redirected", calls, w.Code, w.Body.String())
			}
		}
	}
}

func TestWAPLinkReturnEndpointIncrementPending(t *testing.T) {
	for _, flow := range []LoginFlow{PendingLoginFlow{}, linkReturnDispatchFlow{serve: func(*gin.Context) error { return auth.ErrWAPLinkPending }}} {
		for _, method := range []string{"GET", "POST"} {
			for _, path := range []string{"/link/gourl.aspx", "/LINK/GOURL.ASPX"} {
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
				if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
					t.Fatal("unfinished Return fabricated parity", w.Code, w.Body.String())
				}
			}
		}
	}
}

func TestWAPLinkReturnEndpointIncrementNegativeFDomain(t *testing.T) {
	for _, raw := range []string{"/wapindex.aspx?siteid=-1", "/wapindex.aspx?siteid=-001000&classid=-2", "/wapindex.aspx?siteid=-9223372036854775808"} {
		u, err := linkReturnTransferURL(legacy.TextFromString(raw))
		if err != nil || u.String() != raw {
			t.Fatal("F negative site rejected or normalized", raw, u, err)
		}
	}
	if _, err := linkReturnTransferURL(legacy.TextFromString("/wapindex.aspx?siteid=-9223372036854775809")); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal("negative domain expansion admitted overflow", err)
	}
}

func TestWAPLinkReturnEndpointIncrementSessionLockAndReuse(t *testing.T) {
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{Sessions: store}
	h := linkReturnBindingHTTP("POST", "id=1000_7")
	body := &linkReturnBindingBody{err: io.EOF}
	h.context.Request.Body, h.context.Request.ContentLength = body, 1
	stop := errors.New("source transfer signal")
	acquired := make(chan struct{})
	var session *ASPNETSession
	err = f.withLinkReturnSession(h, func() error {
		session = h.referenceSession
		if session == nil || !h.linkReturnSession || !h.linkReturnSessionLocked || body.reads != 0 || h.encoding != "" {
			t.Fatal("source Session assembly consumed Form or omitted identity")
		}
		attempting := make(chan struct{})
		go func() {
			close(attempting)
			unlock := session.LockRequest()
			unlock()
			close(acquired)
		}()
		<-attempting
		select {
		case <-acquired:
			t.Fatal("source counter region was not Session-serialized")
		case <-time.After(50 * time.Millisecond):
		}
		return stop
	})
	if err != stop {
		t.Fatal("source result changed", err)
	}
	select {
	case <-acquired:
	case <-time.After(time.Second):
		t.Fatal("source failed to release Session before target")
	}
	// Even non-reference homepage mode must reuse this newly minted source
	// Session without relying on a Set-Cookie being in the incoming request.
	target, emit, err := f.openReferenceLayoutSession(h, nil, false)
	if err != nil || target != session || emit || body.reads != 0 || len(h.context.Writer.Header().Values("Set-Cookie")) != 1 {
		t.Fatal("target created a second Session/cookie or consumed Form", target, emit, err)
	}
	unlock := target.LockRequest()
	unlock()
	called := false
	if err := (LegacyFlow{}).withLinkReturnSession(linkReturnBindingHTTP("GET", "id=1000_7"), func() error { called = true; return nil }); err == nil || called {
		t.Fatal("missing Session store entered source writes", err)
	}
}

func TestWAPLinkReturnEndpointIncrementSessionOwnerAcrossTarget(t *testing.T) {
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{Sessions: store}
	h := linkReturnBindingHTTP("GET", "id=1000_7")
	done := make(chan error, 1)
	go func() {
		done <- f.withLinkReturnSession(h, func() error {
			if !h.linkReturnSessionLocked {
				return errors.New("source ownership missing")
			}
			// This reaches the actual homepage loader's new ownership branch,
			// then stops at missing bootstrap configuration, not native writes.
			return f.loadHomepageHTTP(h, auth.NewWAPHomepageState())
		})
	}()
	select {
	case err := <-done:
		if err == nil || h.linkReturnSessionLocked || h.referenceSession == nil || len(h.context.Writer.Header().Values("Set-Cookie")) != 1 {
			t.Fatal("target lost request ownership or source cleanup", err)
		}
	case <-time.After(time.Second):
		t.Fatal("transferred homepage reacquired the source Session lock")
	}
}

func TestWAPLinkReturnEndpointIncrementNestedTargetOwnership(t *testing.T) {
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{Sessions: store}
	for _, name := range []string{"view", "reply"} {
		h := linkReturnBindingHTTP("GET", "id=1000_7")
		stop := errors.New("nested target Page_Load boundary")
		calls := 0
		done := make(chan error, 1)
		go func() {
			done <- f.withLinkReturnSession(h, func() error {
				if name == "view" {
					s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
					return f.loadBookViewHTTPWithHooks(h, s, &wapBookViewHTTPHooks{Load: func(*auth.WAPBookViewState, auth.WAPHomepageSteps, auth.WAPBookViewPageSteps) error {
						calls++
						return stop
					}})
				}
				s := &auth.WAPBookReplyState{WAPLoadBodyState: auth.NewWAPHomepageState()}
				return f.loadBookReplyHTTPWithHooks(h, s, &wapBookReplyHTTPHooks{Load: func(*auth.WAPBookReplyState, auth.WAPHomepageSteps, auth.WAPBookReplyPageSteps) error {
					calls++
					return stop
				}})
			})
		}()
		select {
		case err := <-done:
			if !errors.Is(err, stop) || calls != 1 || h.linkReturnSessionLocked || h.referenceSession == nil || len(h.context.Writer.Header().Values("Set-Cookie")) != 1 {
				t.Fatal("nested target lost whole-request ownership", name, calls, err)
			}
		case <-time.After(time.Second):
			t.Fatal("nested reference target reentered source Session lock", name)
		}
	}
}
