package httpapp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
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

type linkIndexPageInput struct{ Name, Query, Body, Path, Method, Host string }
type linkIndexPageCase struct {
	Input           linkIndexPageInput
	Status          int
	Headers         []struct{ Name, Value string }
	Body            string `json:"body_base64"`
	Handler         string
	RequiresSession bool `json:"requires_session"`
	Events          []string
	Transport       []string
}

type linkIndexBody struct {
	io.Reader
	reads int
}

func (b *linkIndexBody) Read(p []byte) (int, error) { b.reads++; return b.Reader.Read(p) }
func (*linkIndexBody) Close() error                 { return nil }

func TestWAPLinkIndexHTTPIncrement(t *testing.T) {
	path := os.Getenv("KELIN_LINK_INDEX_PAGE_ORACLE")
	if path == "" {
		t.Skip("fresh hosted Page receipt required; owned runner rejects skipped nodes")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var receipt struct {
		Complete     bool
		Profiles     int
		Cases        []linkIndexPageCase
		ActualPage   bool `json:"actual_system_web_page"`
		WrapperOnly  bool `json:"namespace_wrapper_only"`
		ReviewedBody bool `json:"compiled_reviewed_method_body"`
		NoDatabase   bool `json:"no_database"`
		NoListener   bool `json:"no_listener"`
		OldReplay    bool `json:"old_capture_replayed"`
	}
	if err := json.Unmarshal(raw, &receipt); err != nil || !receipt.Complete || receipt.Profiles != 12 || len(receipt.Cases) != 12 || !receipt.ActualPage || !receipt.WrapperOnly || !receipt.ReviewedBody || !receipt.NoDatabase || !receipt.NoListener || receipt.OldReplay {
		t.Fatal("native Page scope differs", err)
	}
	wantNames := []string{"default", "webAdmin", "webAdmin00", "wapAdmin", "wapAdmin00", "ordinal-action", "missing-fields", "raw-signed-values", "unicode", "duplicate-action", "post-query-only", "case-relative-directory"}
	var names []string
	for _, row := range receipt.Cases {
		names = append(names, row.Input.Name)
	}
	if !reflect.DeepEqual(names, wantNames) {
		t.Fatal("native exact membership differs", names)
	}
	for _, row := range receipt.Cases {
		t.Run(row.Input.Name, func(t *testing.T) {
			if row.Status != 302 || row.Handler != "ASP.link_index_aspx" || !row.RequiresSession || !linkIndexContains(row.Events, "PreRequestHandlerExecute") || !linkIndexContains(row.Events, "EndRequest") || !linkIndexContains(row.Transport, "end-request") {
				t.Fatal("native handler/termination differs", row)
			}
			body := &linkIndexBody{Reader: strings.NewReader(row.Input.Body)}
			url := "http://" + row.Input.Host + row.Input.Path
			if row.Input.Query != "" {
				url += "?" + row.Input.Query
			}
			r := httptest.NewRequest(row.Input.Method, url, body)
			if row.Input.Method == "POST" {
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
			}
			w := httptest.NewRecorder()
			Router(WAPHomepageRuntime{}, PendingAuthenticator{}).ServeHTTP(w, r)
			if w.Code != row.Status || body.reads != 0 || r.URL.RawQuery != row.Input.Query {
				t.Fatal("Go dispatcher/source Query changed", w.Code, body.reads, r.URL)
			}
			// Zero reads qualifies this Go dispatcher seam only. System.Web Page
			// may inspect POST body before Page_Load; that lifecycle is not claimed.
			wantHeaders := make(http.Header)
			for _, header := range row.Headers {
				if strings.EqualFold(header.Name, "X-AspNet-Version") {
					continue // Framework identification is not a business header.
				}
				wantHeaders.Add(header.Name, header.Value)
			}
			gotHeaders := w.Header().Clone()
			gotHeaders.Del("X-AspNet-Version")
			if !reflect.DeepEqual(gotHeaders, wantHeaders) {
				t.Errorf("functional headers: Go=%q CLR=%q", gotHeaders, wantHeaders)
			}
			if !reflect.DeepEqual(w.Header().Values("Set-Cookie"), wantHeaders.Values("Set-Cookie")) || !reflect.DeepEqual(w.Header().Values("Location"), wantHeaders.Values("Location")) {
				t.Fatal("native redirect or Cookie changed", w.Header(), wantHeaders)
			}
			wantBody, err := base64.StdEncoding.DecodeString(row.Body)
			if err != nil || string(wantBody) != w.Body.String() {
				t.Fatalf("Object moved body differs: err=%v Go=%q CLR=%q", err, w.Body.String(), string(wantBody))
			}
			t.Logf("native Page/Go status=%d body=%d cookie_headers=%d requires_session=%t", row.Status, len(wantBody), len(wantHeaders.Values("Set-Cookie")), row.RequiresSession)
		})
	}
}

func linkIndexContains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func TestWAPLinkIndexHTTPTransferredQueryIncrement(t *testing.T) {
	for _, action := range []string{"", "webAdmin"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		body := &linkIndexBody{Reader: strings.NewReader("siteid=2000&classid=999&action=wapAdmin00")}
		c.Request = httptest.NewRequest("POST", "http://host.test:8080/link/gourl.aspx?siteid=source&classid=source&action=wapAdmin00", body)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		values, err := legacy.ParseRequestValues("siteid=1000&classid=891&sid=q&action="+action, nil, "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		h.values, h.linkIndexTargetQuery = values, true
		if err := (LegacyFlow{}).loadLinkIndexHTTP(h); err != nil || !h.ended || body.reads != 0 || c.Request.URL.Path != "/link/gourl.aspx" || c.Request.URL.RawQuery != "siteid=source&classid=source&action=wapAdmin00" {
			t.Fatal("private target Query binding changed public request", err, body.reads)
		}
		want := "http://host.test:8080/link/book_list.aspx?go=first&action=class&siteid=1000&classid=891&sid=q"
		if action == "webAdmin" {
			want = "/link/userlist.aspx?classid=891"
		}
		if w.Code != 302 || w.Header().Get("Location") != want {
			t.Fatal("private target resolved against source Query", w.Code, w.Header())
		}
	}
	// This is a private Load seam, not a production homepage Transfer test.
}

type linkIndexPendingFlow struct{ loginFunc }

func (linkIndexPendingFlow) ServeWAPLinkIndex(*gin.Context) error { return auth.ErrWAPLinkPending }

func TestWAPLinkIndexHTTPPendingIncrement(t *testing.T) {
	flow := linkIndexPendingFlow{loginFunc: func(context.Context, *http.Request, LoginKind) (Response, error) {
		t.Fatal("dispatcher entered login")
		return Response{}, nil
	}}
	for _, f := range []LoginFlow{PendingLoginFlow{}, flow} {
		for _, path := range []string{"/link/index.aspx", "/LINK/INDEX.ASPX"} {
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest("POST", path, nil))
			if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
				t.Fatal("missing capability fabricated output", w.Code, w.Body.String())
			}
		}
	}
	if err := (LegacyFlow{}).loadLinkIndexHTTP(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("missing request swallowed", err)
	}
}

func TestWAPLinkIndexHTTPRelativeDomainIncrement(t *testing.T) {
	for _, pair := range [][2]string{{"/other/index.aspx", "userlist.aspx?classid=1"}, {"/link/index.aspx", "unimplemented.aspx?classid=1"}} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", pair[0], nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		if err := linkIndexRedirect(h, legacy.TextFromString(pair[1])); err == nil || h.ended || w.Body.Len() != 0 || w.Header().Get("Location") != "" {
			t.Fatal("index adapter expanded shared relative domain", err, w.Header())
		}
	}
}
