package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkVoteSelectedLoaderRetainsLockedSessionAndForm(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			instance := "saved"
			settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance})
			if err != nil {
				t.Fatal(err)
			}
			store, err := NewDefaultASPNETSessionStore()
			if err != nil {
				t.Fatal(err)
			}
			session, _, err := store.Open(nil)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			body := ""
			if method == http.MethodPost {
				body = "vote=yes&id=74&unchanged=one&unchanged=two"
			}
			request := httptest.NewRequest(method, "/link/vote.html?id=1000-8-73", strings.NewReader(body))
			request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
			if method == http.MethodPost {
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
			c.Request = request
			flow := WAPHomepageRuntime{LegacyFlow: LegacyFlow{WAPSettings: settings, Sessions: store, WAPLinkPaths: auth.WAPLinkPagePaths{View: "/link/book_view.html"}}}
			stop := errors.New("selected loader reached")
			calls := 0
			err = flow.serveWAPLinkVote(c, func(h *WAPHomepageHTTP, s *auth.WAPLinkViewState) error {
				calls++
				if h.referenceSession == nil || h.referenceSession.entry != session.entry || h.referenceSession.ID() != session.ID() || !h.linkReturnSessionLocked || h.context.Request != request || s.InstanceName.String() != "saved" || s.LinkPaths.View != "/link/book_view.html" {
					t.Fatal("transfer discarded session/request/frame", h.referenceSession, s)
				}
				values, err := h.Values()
				if err != nil {
					t.Fatal(err)
				}
				if values.Query.Get("action").String() != "smalltype" || values.Query.Get("siteid").String() != "1000" || values.Query.Get("classid").String() != "8" || values.Query.Get("id").String() != "73" || values.Query.Get("vote") != nil {
					t.Fatal("transfer invented vote or changed generated target", values)
				}
				if method == http.MethodPost {
					if values.Form.Get("vote").String() != "yes" || values.Form.Get("id").String() != "74" || values.Form.Get("unchanged").String() != "one,two" {
						t.Fatal(values)
					}
				} else if values.Form.Get("vote") != nil {
					t.Fatal("GET invented vote=yes")
				}
				if request.URL.Path != "/link/vote.html" || request.URL.RawQuery != "id=1000-8-73" || len(h.referenceTransfers) != 1 {
					t.Fatal(request.URL, h.referenceTransfers)
				}
				return stop
			})
			if !errors.Is(err, stop) || calls != 1 || w.Body.Len() != 0 || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") != "" {
				t.Fatal("selected loader/transfer fabricated a response", err, calls, w.Header(), w.Body.String())
			}
			unlock := session.LockRequest()
			unlock()
		})
	}
}

func TestWAPLinkVoteLatestRequiresConfiguredRuntimeAndLoader(t *testing.T) {
	var runtime *WAPLinkViewLatestRuntime
	if err := runtime.ServeWAPLinkVoteLatest(nil); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal(err)
	}
	if err := (&WAPLinkViewLatestRuntime{}).ServeWAPLinkVoteLatest(nil); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal(err)
	}
	if err := (WAPHomepageRuntime{}).serveWAPLinkVote(nil, nil); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal(err)
	}
}
