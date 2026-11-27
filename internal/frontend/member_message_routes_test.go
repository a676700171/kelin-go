package frontend

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type MemberMessageTestService struct {
	Load   func(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error)
	Submit func(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error)
}

func (s *MemberMessageTestService) LoadMemberMessagePage(ctx context.Context, r *http.Request, kind MemberMessageKind) (MemberMessageResult, error) {
	return s.Load(ctx, r, kind)
}
func (s *MemberMessageTestService) SubmitMemberMessagePage(ctx context.Context, r *http.Request, kind MemberMessageKind) (MemberMessageResult, error) {
	return s.Submit(ctx, r, kind)
}

func MemberMessageTestEngine(t *testing.T, service MemberMessagePageService) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	f, err := NewMemberMessageFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func MemberMessageTestDenied(kind MemberMessageKind) MemberMessageResult {
	return MemberMessageResult{Status: 403, View: MemberMessageView{PageContext: PageContext{SiteID: "1000", ClassID: "12", Lang: "0"}, Kind: kind, Outcome: MemberMessageDenied,
		Message: "Actual service admission denied", ReturnLinks: MemberMessageTestReturns()}, SetCookies: []string{"member-message-test=fixture; Path=/; HttpOnly"}}
}

func TestMemberMessageAllFourRoutesPreserveFullRequestContextAndBody(t *testing.T) {
	for _, page := range []struct {
		path string
		kind MemberMessageKind
	}{{MemberMessageListPath, MemberMessageListKind}, {MemberMessageComposePath, MemberMessageComposeKind}, {MemberMessageDetailPath, MemberMessageDetailKind}, {MemberMessageDeletePath, MemberMessageDeleteKind}} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			t.Run(string(page.kind)+"-"+method, func(t *testing.T) {
				key := struct{}{}
				payload := "action=gomod&siteid=1000&classid=12&content=original+body&toid=7&touseridlist=123.456"
				request := httptest.NewRequest(method, page.path+"?siteid=1000&classid=12&types=2&issystem=0&id=7&key=actual&page=3&backurl=%2Fmyfile.html%3Fsiteid%3D1000", strings.NewReader(payload))
				request = request.WithContext(context.WithValue(request.Context(), key, "original context"))
				calls := 0
				delegate := func(ctx context.Context, actual *http.Request, kind MemberMessageKind) (MemberMessageResult, error) {
					calls++
					if actual != request || ctx.Value(key) != "original context" || kind != page.kind || actual.Form != nil || actual.PostForm != nil {
						t.Fatal("frontend replaced or parsed full request")
					}
					body, err := io.ReadAll(actual.Body)
					if err != nil || string(body) != payload {
						t.Fatal("request body was changed before delegation")
					}
					return MemberMessageTestDenied(kind), nil
				}
				unexpected := func(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error) {
					t.Fatal("wrong method delegate")
					return MemberMessageResult{}, nil
				}
				s := &MemberMessageTestService{Load: delegate, Submit: unexpected}
				if method == http.MethodPost {
					s.Load, s.Submit = unexpected, delegate
				}
				r := MemberMessageTestEngine(t, s)
				w := httptest.NewRecorder()
				r.ServeHTTP(w, request)
				if w.Code != 403 || calls != 1 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "same-origin" || len(w.Header().Values("Set-Cookie")) != 1 {
					t.Fatalf("native delegation failed: status=%d calls=%d", w.Code, calls)
				}
			})
		}
	}
}

func TestMemberMessageNilServiceNoAliasesAndAtomicConflict(t *testing.T) {
	if _, err := NewMemberMessageFrontend(nil); err == nil {
		t.Fatal("nil service installed")
	}
	var missing *MemberMessageTestService
	if _, err := NewMemberMessageFrontend(missing); err == nil {
		t.Fatal("typed nil service installed")
	}
	s := &MemberMessageTestService{Load: func(_ context.Context, _ *http.Request, kind MemberMessageKind) (MemberMessageResult, error) {
		return MemberMessageTestDenied(kind), nil
	}}
	s.Submit = s.Load
	r := MemberMessageTestEngine(t, s)
	for _, path := range []string{"/bbs/messagelist.aspx", "/bbs/messagelist_add.aspx", "/bbs/messagelist_view.aspx", "/bbs/messagelist_del.aspx"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Fatal("ASPX alias was installed")
		}
	}
	before := len(r.Routes())
	f, _ := NewMemberMessageFrontend(s)
	if f.RegisterNativeRoutes(r) == nil || len(r.Routes()) != before {
		t.Fatal("conflicting registrar partially changed engine")
	}
}

func TestMemberMessageErrorsWrongKindAndInvalidStatusFailClosed(t *testing.T) {
	for _, mode := range []string{"error", "kind", "status", "cookie"} {
		s := &MemberMessageTestService{Load: func(_ context.Context, _ *http.Request, kind MemberMessageKind) (MemberMessageResult, error) {
			if mode == "error" {
				return MemberMessageResult{}, errors.New("synthetic storage failure")
			}
			result := MemberMessageTestDenied(kind)
			if mode == "kind" {
				result.View.Kind = MemberMessageComposeKind
			}
			if mode == "status" {
				result.Status = 200
			}
			if mode == "cookie" {
				result.SetCookies = []string{"bad\r\nheader=unsafe"}
			}
			return result, nil
		}}
		s.Submit = s.Load
		w := httptest.NewRecorder()
		MemberMessageTestEngine(t, s).ServeHTTP(w, httptest.NewRequest("GET", MemberMessageListPath+"?siteid=1000", nil))
		if w.Code != 503 || len(w.Header().Values("Set-Cookie")) != 0 {
			t.Fatalf("bad result did not fail atomically: %s", mode)
		}
	}
}

func TestMemberMessageRedirectMustBeNativeAndZeroView(t *testing.T) {
	for _, mode := range []string{"native", "aspx", "dirty"} {
		s := &MemberMessageTestService{Load: func(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error) {
			result := MemberMessageResult{Status: 303, RedirectURL: MemberMessageListPath + "?siteid=1000&page=2"}
			if mode == "aspx" {
				result.RedirectURL = "/bbs/messagelist.aspx?siteid=1000"
			}
			if mode == "dirty" {
				result.View = MemberMessageTestCompose()
			}
			return result, nil
		}}
		s.Submit = s.Load
		w := httptest.NewRecorder()
		MemberMessageTestEngine(t, s).ServeHTTP(w, httptest.NewRequest("POST", MemberMessageComposePath, nil))
		if mode == "native" {
			if w.Code != 303 || w.Header().Get("Location") == "" {
				t.Fatal("native zero-view redirect failed")
			}
		} else if w.Code != 503 {
			t.Fatal("dirty/non-native redirect passed")
		}
	}
}

func TestMemberMessageOriginalPNGAssetsAndScopedCompactCSS(t *testing.T) {
	s := &MemberMessageTestService{Load: func(_ context.Context, _ *http.Request, kind MemberMessageKind) (MemberMessageResult, error) {
		return MemberMessageTestDenied(kind), nil
	}}
	s.Submit = s.Load
	r := MemberMessageTestEngine(t, s)
	for _, name := range []string{"di.png", "iconfont-back.png", "iconfont-huifu.png", "iconfont-search.png", "iconfont-shuaxin.png", "xttz.png"} {
		original, err := MemberMessageAssets.ReadFile("assets/member-messages/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if len(original) < 24 || string(original[:8]) != "\x89PNG\r\n\x1a\n" {
			t.Fatal("original image missing")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", MemberMessageAssetPath+name, nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || sha256.Sum256(w.Body.Bytes()) != sha256.Sum256(original) {
			t.Fatal("image route changed original bytes")
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", MemberMessageStylesheetPath, nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "text/css") {
		t.Fatal("message stylesheet route missing")
	}
	css := w.Body.String()
	for _, part := range []string{".kl-member-messages", "max-width:720px", "height:32px", "#30ca71", "#46c271", "iconfont-huifu.png"} {
		if !strings.Contains(css, part) {
			t.Fatalf("original compact style missing %s", part)
		}
	}
	if strings.Contains(css, "body{") || strings.Contains(css, ".aspx") {
		t.Fatal("message style resets global shell or contains ASPX")
	}
}
