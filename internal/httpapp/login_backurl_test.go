package httpapp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPreviewBackURLMatchesOriginalRequestRender(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "auth", "testdata", "csharp_login_backurl.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct{ Query, Body, Charset, Ver, HTML string }
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	router := Router(LoginPreviewFlow{}, PendingAuthenticator{})
	count := 0
	for i, c := range fixture.Cases {
		if c.Charset != "utf-8" || c.Body != "" {
			continue // The HTTP preview remains UTF-8 GET only, with no body.
		}
		count++
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			path := "http://wap.example.test/waplogin.aspx?siteid=1000&sid=-" + c.Ver + "-0-0-0-240&" + c.Query
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			if w.Code != 200 || w.Body.String() != c.HTML {
				t.Fatalf("backurl request/render differs from original: status=%d", w.Code)
			}
			if len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("read-only preview emitted identity/redirect or became cacheable")
			}
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				blocked := httptest.NewRecorder()
				router.ServeHTTP(blocked, httptest.NewRequest(method, path+"&action=login", nil))
				if blocked.Code != 503 || len(blocked.Header().Values("Set-Cookie")) != 0 {
					t.Fatal("backurl bypassed login gate")
				}
			}
		})
	}
	if count == 0 {
		t.Fatal("no HTTP backurl profiles checked")
	}
	t.Logf("checked %d original GET/render cases and %d blocked submissions", count, count*2)
}
