package httpapp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewGETMatchesOriginalRenderVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "render", "testdata", "csharp_login_render.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Ver, Lang, Info, SID, HTML string
			PD                         bool
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	router := Router(LoginPreviewFlow{}, PendingAuthenticator{})
	count := 0
	for _, c := range fixture.Cases {
		if c.Info != "" || c.PD || len(c.Lang) != 1 || c.Lang > "2" {
			continue
		}
		count++
		t.Run(c.Ver+"/"+c.Lang, func(t *testing.T) {
			// Filtering '<&' once must produce exactly the oracle's '&lt;&amp;'.
			path := "http://wap.example.test/WapLogin.aspx?siteid=1000&sid=" + url.QueryEscape(c.SID) + "&logname=member%3C%26&logpass=demo&backurl=wapindex.aspx%3Fsiteid%3D1000"
			r := httptest.NewRequest(http.MethodGet, path, nil)
			r.Header.Set("Cookie", "sid1000=untrusted; ASP.NET_SessionId=untrusted")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != 200 || w.Body.String() != c.HTML {
				t.Fatalf("GET differs from original render: status=%d", w.Code)
			}
			wantType := "text/html; charset=utf-8"
			if c.Ver == "1" {
				wantType = "text/vnd.wap.wml; charset=utf-8"
			}
			if w.Header().Get("Content-Type") != wantType || len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" {
				t.Fatal("preview header changed or identity emitted")
			}
		})
	}
	if count != 12 {
		t.Fatalf("checked %d HTTP render profiles, want 12", count)
	}
}

func TestPreviewRejectsSubmissionsUntilRealFlowIsWired(t *testing.T) {
	router := Router(LoginPreviewFlow{}, PendingAuthenticator{})
	for _, path := range []string{"/waplogin.aspx", "/WapLogin.aspx", "/WAPLOGIN.ASPX", "/%77aplogin.aspx"} {
		for _, query := range []string{"", "action=login", "ACTION=login", "%61ction=%u006cogin", "action=&action=login", "action=LOGIN"} {
			for _, method := range []string{"POST", "GET"} {
				if method == "GET" && query == "" {
					continue
				}
				t.Run(fmt.Sprintf("%s%s?%s", method, path, query), func(t *testing.T) {
					w := httptest.NewRecorder()
					router.ServeHTTP(w, httptest.NewRequest(method, path+"?"+query, nil))
					if w.Code != 503 || len(w.Header().Values("Set-Cookie")) != 0 {
						t.Fatal("login not blocked")
					}
				})
			}
		}
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/waplogin.aspx", strings.NewReader("action=login")))
	if w.Code != 503 {
		t.Fatal("GET body bypassed gate")
	}
}

func TestPreviewDoesNotFabricateUnsupportedContext(t *testing.T) {
	router := Router(LoginPreviewFlow{}, PendingAuthenticator{})
	for _, query := range []string{
		"", "siteid=1000", "sid=-2-0-0-0-240", "siteid=x&sid=-2-0-0-0-240",
		"siteid=1000&sid=identity-2-0-0-0-240", "siteid=1000&sid=-2-0-0-0-240&classid=1",
		"siteid=1000&sid=-2-0-0-0-240&action=login",
		"siteid=1000&sid=-2-1-0-0-240", "siteid=1000&sid=-2-0-0-0-240-extra", "siteid=1000&sid=-5-0-0-0-240",
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/waplogin.aspx?"+query, nil))
		if w.Code != 503 || len(w.Header().Values("Set-Cookie")) != 0 {
			t.Fatalf("unsupported context rendered: %s", query)
		}
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/admin/index.aspx", nil))
	if w.Code != 503 {
		t.Fatal("protected admin flow was opened")
	}
}

func TestPreviewRendersOriginalAdminLoginGETOnly(t *testing.T) {
	router := Router(LoginPreviewFlow{}, PendingAuthenticator{})
	for _, path := range []string{"/admin/login.aspx", "/Admin/Login.aspx", "/ADMIN/LOGIN.ASPX?ignored=1"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `<form name="Login" action="Login.aspx" method="post">`) ||
			!strings.Contains(w.Body.String(), `<img src="CreatImage.aspx" />`) || !strings.Contains(w.Body.String(), `返回总站首页`) {
			t.Fatalf("admin GET profile differs: %s status=%d", path, w.Code)
		}
		if w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("Cache-Control") != "no-cache" || len(w.Header().Values("Set-Cookie")) != 0 {
			t.Fatal("admin preview headers or identity changed")
		}
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/Admin/Login.aspx", strings.NewReader("ActionStatus=login&UserName=wap&Password=secret")))
	if w.Code != http.StatusServiceUnavailable || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("admin submission was activated without full session flow")
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/Admin/Login.aspx", nil))
	if w.Code != http.StatusNotFound || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("unsupported admin method did not preserve router 404")
	}
}

func TestPreviewNeverTakesINFOFromRequest(t *testing.T) {
	router := Router(LoginPreviewFlow{}, PendingAuthenticator{})
	for _, info := range []string{"OK", "PASSERR", "USERLOCK", "MAXLOGIN"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/waplogin.aspx?siteid=1000&sid=-2-0-0-0-240&INFO="+info, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), `<form name="f"`) || strings.Contains(w.Body.String(), `class="tip"`) || strings.Contains(w.Body.String(), `http-equiv="refresh"`) {
			t.Fatal("request-controlled login result rendered")
		}
	}
}
