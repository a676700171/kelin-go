package httpapp

import (
	"errors"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

func TestWAPLinkIndexTransferBridgeIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("lazy-current-frame-web-copy", func(t *testing.T) {
		table := os.Getenv("KELIN_TEST_NLS_TABLE")
		if table == "" {
			table = `E:\kelin-go\.tools\nls-source\SortDefault.nls`
		}
		culture, err := clrculture.LoadFile(table)
		if err != nil {
			t.Fatal(err)
		}
		s := auth.NewWAPHomepageState()
		s.SiteID, s.ClassID, s.SID = x("1000"), x("891"), x("source-sid")
		web := &auth.WAPLiveIndexWebSteps{}
		p := (LegacyFlow{ReferencePostTemplate: true, Culture: culture}).bindHomepageLinkIndexPath(auth.WAPHomepageSteps{Page: auth.WAPLiveIndexSteps{WebTemplate: web}}, s, nil)
		if p.Page.Path == nil || p.Page.WebTemplate == web || web.Path != nil || p.Page.WebTemplate.Path == nil {
			t.Fatal("binder mutated shared web steps or omitted path")
		}
		s.ClassID = x("892")
		for _, path := range []func(legacy.Text) error{p.Page.Path, p.Page.WebTemplate.Path} {
			var transfer *wapLinkIndexTransfer
			if err := path(x(" \tLINK/INDEX.ASPX\n")); !errors.As(err, &transfer) || transfer.target.String() != "/link/index.aspx?siteid=1000&classid=892" {
				t.Fatal("stale frame or source-profile SID leaked", err)
			}
			for _, value := range []string{"\u202flink/index.aspx\u202f", "\ufefflink/index.aspx", "\u200blink/index.aspx\u200b"} {
				if err := path(x(value)); err == nil {
					t.Fatal("unqualified CLR padding emitted navigation", value)
				} else if errors.As(err, &transfer) {
					t.Fatal("Go whitespace table widened this finite path", value)
				}
			}
		}
		missing := (LegacyFlow{}).bindHomepageLinkIndexPath(auth.WAPHomepageSteps{}, s, nil)
		if err := missing.Page.Path(x("link/index.aspx")); !errors.Is(err, auth.ErrWAPIndexPending) {
			t.Fatal("missing culture became navigation success", err)
		}
	})
	t.Run("actual-target-dispatch-query-cookie-session", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "http://host.test:8080/link/gourl.aspx?siteid=old&classid=old&sid=old&action=wapAdmin", strings.NewReader("siteid=2000&classid=999&sid=form&action=webAdmin00"))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		session := &ASPNETSession{id: "same-request-identity"}
		h.referenceSession, h.linkReturnSession, h.linkReturnSessionLocked = session, true, true
		w.Header().Add("Set-Cookie", "source-clear=; path=/")
		if err := (WAPHomepageRuntime{}).dispatchHomepageLinkIndexTransfer(h, newWAPLinkIndexTransfer(x("/link/index.aspx?siteid=1000&classid=891"))); err != nil || !h.ended || h.referenceSession != session || !h.linkReturnSessionLocked || c.Request.URL.RawQuery != "siteid=old&classid=old&sid=old&action=wapAdmin" || h.values.Form.Get("sid").String() != "form" {
			t.Fatal("real target dispatcher changed source context", err)
		}
		want := "http://host.test:8080/link/book_list.aspx?go=first&action=class&siteid=1000&classid=891&sid="
		if w.Code != 302 || w.Header().Get("Location") != want || !strings.Contains(w.Body.String(), strings.ReplaceAll(want, "&", "&amp;")) || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), []string{"source-clear=; path=/"}) {
			t.Fatal("reference target incorrectly inherited SID/Form action", w.Code, w.Header())
		}
		// Session pointer/owned-lock flags are reused, not a hosted lock proof.
	})
	t.Run("legacy-generated-sid-query", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "http://host.test:8080/wapindex.aspx?sid=source", nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		if err := (WAPHomepageRuntime{}).dispatchHomepageLinkIndexTransfer(h, newWAPLinkIndexTransfer(x("/link/index.aspx?siteid=1000&classid=891&sid=A&action=webAdmin"))); err != nil || w.Code != 302 || w.Header().Get("Location") != "/link/userlist.aspx?classid=891" {
			t.Fatal("generated old raw SID Query was silently re-encoded", err, w.Header())
		}
	})
	t.Run("failure-loop-transport-prefix", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/wapindex.aspx", nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		target := x("/link/index.aspx?siteid=1000&classid=891")
		stop := errors.New("target reached failure")
		if err := executeHomepageLinkIndexTransfer(h, target, func() error { return stop }); err != stop || h.ended || w.Body.Len() != 0 {
			t.Fatal("target failure swallowed", err)
		}
		if err := executeHomepageLinkIndexTransfer(h, target, func() error { t.Fatal("loop dispatched twice"); return nil }); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("loop guard missing", err)
		}
		h.committed = true
		if err := executeHomepageLinkIndexTransfer(h, x("/link/index.aspx?siteid=1000&classid=892"), func() error { t.Fatal("committed response dispatched"); return nil }); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("committed gate changed", err)
		}
		h.ended = true
		if err := executeHomepageLinkIndexTransfer(h, target, nil); !errors.Is(err, ErrWAPHomepageResponseEnded) {
			t.Fatal("ended response gate changed", err)
		}
	})
	t.Run("finite-new-domain-other-errors", func(t *testing.T) {
		for _, target := range []string{"/bbs/book_re.aspx?KL_route=1", "/link/index.aspx?KL_route=1&siteid=1000&classid=891", "https://host/link/index.aspx?siteid=1000&classid=891", "/link/index.aspx?siteid=1000&classid=891#x", "/link/index.aspx?siteid=1000", "/link/book_list.aspx?siteid=1000&classid=891"} {
			if err := newWAPLinkIndexTransfer(x(target)); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal("new transfer domain widened", target, err)
			}
		}
		stop := errors.New("non-transfer error")
		if err := (WAPHomepageRuntime{}).dispatchHomepageLinkIndexTransfer(nil, stop); err != stop {
			t.Fatal("non-Link signal swallowed", err)
		}
	})
}
