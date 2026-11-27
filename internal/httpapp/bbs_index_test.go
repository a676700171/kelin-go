package httpapp

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bbsIndexUnreadBody struct{ reads int }

func (b *bbsIndexUnreadBody) Read([]byte) (int, error) {
	b.reads++
	return 0, errors.New("unexpected form read")
}
func (*bbsIndexUnreadBody) Close() error { return nil }

func TestBBSIndexHTTPQueryOnlyNoPageWAPOrSession(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, tc := range []struct{ action, path string }{
			{"webAdmin", "userlist.aspx?classid="},
			{"webAdmin00", "admin_userlist.aspx?classid="},
			{"wapAdmin", "admin_userlistWAP.aspx?siteid="},
			{"wapAdmin00", "admin_userlistWAP00.aspx?siteid="},
			{"WAPADMIN", "book_list.aspx?action=class&siteid="},
		} {
			t.Run(method+"/"+tc.action, func(t *testing.T) {
				settings, err := legacy.NewAppSettings(map[string]*string{})
				if err != nil {
					t.Fatal(err)
				}
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				body := &bbsIndexUnreadBody{}
				c.Request = httptest.NewRequest(method, "https://host.test:8443/bbs/index.aspx?SITEID=raw%26x%3D1&siteid=second&classid=%2Babc&sid=a%2526b&action="+tc.action, body)
				c.Request.Header.Set("Content-Type", "application/octet-stream")
				c.Request.Header.Set("X-Forwarded-Host", "ignored.test")
				c.Request.Header.Set("X-Forwarded-Proto", "https")
				f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{WAPSettings: settings}}
				err = f.ServeBBSIndex(c)
				want := "http://host.test:8443/bbs/" + tc.path + "raw&x=1,second&classid=+abc&sid=a%26b"
				if tc.action == "webAdmin" || tc.action == "webAdmin00" {
					want = "/bbs/" + tc.path + "+abc"
				}
				if err != nil || body.reads != 0 || w.Code != 302 || w.Header().Get("Location") != want || len(w.Header().Values("Set-Cookie")) != 0 {
					t.Fatal(err, body.reads, w.Code, w.Header())
				}
				if !strings.Contains(w.Body.String(), strings.ReplaceAll(want, "&", "&amp;")) {
					t.Fatal(w.Body.String())
				}
			})
		}
	}
}

func TestBBSIndexHTTPIndependentBindingsAndRelativeTargets(t *testing.T) {
	x := legacy.TextFromString
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "https://host.test/bbs/index.aspx?siteid=%D6%D0&classid=1&sid=q&action=wapAdmin", strings.NewReader("siteid=form"))
	c.Request.Header.Set("Content-Type", "text/plain; charset=gb2312")
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestValue: func(legacy.RequestValues, legacy.Text) (legacy.Text, error) {
		t.Fatal("extra original filter")
		return nil, nil
	}})
	s := &auth.BBSIndexState{HiddenQuery: x("unused")}
	err := (LegacyFlow{}).loadBBSIndexHTTP(h, s, &bbsIndexHTTPHooks{Load: func(current *auth.BBSIndexState, p auth.BBSIndexSteps) error {
		if current != s || p.QueryGet == nil || p.ServerVariable == nil || p.Redirect == nil {
			t.Fatal("binding identity")
		}
		value, err := p.QueryGet(x("siteid"))
		if err != nil || !reflect.DeepEqual(value, x("\u4e2d")) {
			t.Fatal(value, err)
		}
		body, err := io.ReadAll(c.Request.Body)
		if err != nil || string(body) != "siteid=form" {
			t.Fatal("query consumed form", err, string(body))
		}
		return nil
	}})
	if err != nil || h.ended || w.Body.Len() != 0 {
		t.Fatal(err, h.ended, w.Body.String())
	}
	for _, action := range []string{"webAdmin", "webAdmin00"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/bbs/index.aspx?classid=1&action="+action, nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		err := (LegacyFlow{}).loadBBSIndexHTTP(h, &auth.BBSIndexState{}, nil)
		want := "/bbs/userlist.aspx?classid=1"
		if action == "webAdmin00" {
			want = "/bbs/admin_userlist.aspx?classid=1"
		}
		if err != nil || !h.ended || w.Code != 302 || w.Header().Get("Location") != want {
			t.Fatal(action, err, h.ended, w.Header())
		}
	}
	if err := (LegacyFlow{}).loadBBSIndexHTTP(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := (WAPHomepageRuntime{}).ServeBBSIndex(c); !errors.Is(err, legacy.ErrAppSettingsPending) {
		t.Fatal("missing original ctor config", err)
	}
}

func TestBBSIndexHTTPOriginalNonRootRedirect(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_bbs_index_redirect.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "64C293F505573ADA7D0FC4003CE7D745C29BC392D37A979D69DD4FD909E8CC2E" {
		t.Fatal("original framework fixture changed", err)
	}
	var receipt struct {
		Complete           bool
		Profiles           int
		NoOriginalPage     bool `json:"no_original_page"`
		NoLegacyAssemblies bool `json:"no_legacy_assemblies"`
		NoDatabase         bool `json:"no_database"`
		NoNetwork          bool `json:"no_network"`
		OldReplay          bool `json:"old_capture_replayed"`
		Cases              []struct {
			Input       struct{ Name, Target, Path string }
			RequestPath string `json:"request_path"`
			Operations  []string
			Exception   string
			Finally     bool `json:"finally_reached"`
			Status      int
			Headers     []struct{ Name, Value string }
			Body        string `json:"body_base64"`
		}
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if !receipt.Complete || receipt.Profiles != 12 || len(receipt.Cases) != 12 || !receipt.NoOriginalPage || !receipt.NoLegacyAssemblies || !receipt.NoDatabase || !receipt.NoNetwork || receipt.OldReplay {
		t.Fatal("framework capture scope differs")
	}
	for _, c := range receipt.Cases {
		t.Run(c.Input.Name, func(t *testing.T) {
			if c.RequestPath != c.Input.Path || c.Status != 302 || c.Exception != "System.Threading.ThreadAbortException" || !c.Finally || !reflect.DeepEqual(c.Operations, []string{"redirect"}) {
				t.Fatal("native End path differs")
			}
			w := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(w)
			ctx.Request = httptest.NewRequest(http.MethodGet, "http://host.test:8080"+c.Input.Path, nil)
			h := NewWAPHomepageHTTP(ctx, WAPHomepageHTTPOptions{})
			err := bbsIndexRedirect(h, legacy.TextFromString(c.Input.Target))
			if !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || w.Code != c.Status {
				t.Fatal("Go redirect termination", err, h.ended, w.Code)
			}
			for _, header := range c.Headers {
				if header.Name == "X-AspNet-Version" {
					continue
				}
				if got := w.Header().Get(header.Name); got != header.Value {
					t.Errorf("%s: Go=%q CLR=%q", header.Name, got, header.Value)
				}
			}
			body, err := base64.StdEncoding.DecodeString(c.Body)
			if err != nil || string(body) != w.Body.String() {
				t.Fatal("redirect body differs", err, w.Body.String(), string(body))
			}
		})
	}
	for _, tc := range []struct{ path, target string }{{"/bbs/index.aspx", "other.aspx"}, {"/bbs/other.aspx", "userlist.aspx?classid=1"}, {"/nested/bbs/index.aspx", "admin_userlist.aspx?classid=1"}} {
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		ctx.Request = httptest.NewRequest(http.MethodGet, tc.path, nil)
		h := NewWAPHomepageHTTP(ctx, WAPHomepageHTTPOptions{})
		err := bbsIndexRedirect(h, legacy.TextFromString(tc.target))
		if !errors.Is(err, ErrWAPHomepageHTTPPending) || h.ended || w.Header().Get("Location") != "" {
			t.Fatal("unobserved relative domain was widened", tc, err)
		}
	}
}
