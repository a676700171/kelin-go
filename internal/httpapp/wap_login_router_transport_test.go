package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// Real session/transport ownership surrounds controlled Load/render failures.
// This does not invoke credential checks, database commands or live login.
func TestWAPLoginRouterPreservesCommittedFailureResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range []string{"/waplogin.aspx", "/WAPLOGIN.ASPX", "/%77aplogin.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			for _, phase := range []string{"load-error", "load-buffer-error", "load-flush-error", "load-empty-flush-error", "render-flush-error", "load-end", "load-redirect-error"} {
				t.Run(method+path+"/"+phase, func(t *testing.T) {
					f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
					marker := errors.New("controlled login failure")
					prefix := legacy.TextFromString("original\x00login-prefix")
					var reachedHeader http.Header
					var reachedBody []byte
					var reachedStatus, calls, renders int
					committed := false
					response := httptest.NewRecorder()
					flow := loginHTTPRouterFlow{
						loginFunc: func(context.Context, *http.Request, LoginKind) (Response, error) {
							t.Fatal("WAP failure fell back to credential flow")
							return Response{}, marker
						},
						wap: func(c *gin.Context) error {
							calls++
							h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
							err := f.loadLoginHTTP(h, loginTransportState(t), &wapLoginHTTPHooks{
								Load: func(*auth.WAPLoginState, auth.WAPHomepageSteps, auth.WAPLoginPageSteps) error {
									bookListLifecycleLocked(t, f.Sessions, true)
									switch phase {
									case "render-flush-error":
										return nil
									case "load-error":
										return marker
									case "load-empty-flush-error":
										if err := h.Flush(); err != nil {
											return err
										}
										return marker
									case "load-redirect-error":
										if err := h.Redirect(legacy.TextFromString("/original-return.aspx")); !errors.Is(err, ErrWAPHomepageResponseEnded) {
											return err
										}
										return marker
									}
									if err := h.Write(prefix); err != nil {
										return err
									}
									if phase == "load-end" {
										return h.End()
									}
									if phase == "load-flush-error" {
										if err := h.Flush(); err != nil {
											return err
										}
									}
									return marker
								},
								Render: func(*auth.WAPLoginState, render.WAPLoginRenderSteps) (bool, error) {
									renders++
									bookListLifecycleLocked(t, f.Sessions, true)
									if err := h.Write(prefix); err != nil {
										return false, err
									}
									if err := h.Flush(); err != nil {
										return false, err
									}
									return false, marker
								},
							})
							if phase == "load-end" && err != nil || phase != "load-end" && !errors.Is(err, marker) {
								t.Fatal("transport changed the underlying failure", err)
							}
							bookListLifecycleLocked(t, f.Sessions, false)
							committed = c.Writer.Written()
							reachedHeader, reachedStatus = c.Writer.Header().Clone(), c.Writer.Status()
							reachedBody = append([]byte(nil), response.Body.Bytes()...)
							return err
						},
					}
					Router(flow, PendingAuthenticator{}).ServeHTTP(response, httptest.NewRequest(method, path+"?siteid=1000", strings.NewReader("")))
					wantRenders := 0
					if phase == "render-flush-error" {
						wantRenders = 1
					}
					if calls != 1 || renders != wantRenders {
						t.Fatal("login failure continued to another handler", calls, renders)
					}
					if !committed {
						if response.Code != http.StatusServiceUnavailable || response.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
							t.Fatal("uncommitted failure leaked buffered content or became success", response.Code, response.Body.String(), response.Header())
						}
						return
					}
					if response.Code != reachedStatus || !bytes.Equal(response.Body.Bytes(), reachedBody) || !reflect.DeepEqual(response.Header(), reachedHeader) {
						t.Fatal("router rewrote an already-committed login failure", response.Code, reachedStatus, response.Body.String(), reachedBody, response.Header(), reachedHeader)
					}
				})
			}
		}
	}
}
