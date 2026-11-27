package httpapp

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type guestbookEditRouteDispatch struct {
	PendingLoginFlow
	enabled bool
	serve   func(string, *gin.Context) error
}

func (f guestbookEditRouteDispatch) ReferenceGuestbookEnabled() bool { return f.enabled }
func (f guestbookEditRouteDispatch) ServeWAPReferenceGuestbookReply(c *gin.Context) error {
	return f.serve("reply", c)
}
func (f guestbookEditRouteDispatch) ServeWAPReferenceGuestbookDelete(c *gin.Context) error {
	return f.serve("delete", c)
}
func (f guestbookEditRouteDispatch) ServeWAPReferenceGuestbookFace(c *gin.Context) error {
	return f.serve("face", c)
}

type guestbookEditPartialRouteDispatch struct{ PendingLoginFlow }

func (guestbookEditPartialRouteDispatch) ReferenceGuestbookEnabled() bool { return true }
func (guestbookEditPartialRouteDispatch) ServeWAPReferenceGuestbookReply(*gin.Context) error {
	return errors.New("partial interface must never dispatch")
}

var _ WAPReferenceGuestbookEditFlow = guestbookEditRouteDispatch{}
var _ WAPReferenceGuestbookEditFlow = WAPHomepageRuntime{}

var guestbookEditRoutePaths = []struct{ kind, path string }{
	{"reply", "/bbs/userguessbook_re.aspx"},
	{"delete", "/bbs/userguessbook_del.aspx"},
	{"face", "/bbs/userguessbook_pic.aspx"},
}

func TestWAPReferenceGuestbookEditRouterOptInExactPathsAndMethods(t *testing.T) {
	for _, route := range guestbookEditRoutePaths {
		paths := []struct {
			path  string
			valid bool
		}{
			{route.path, true},
			{strings.ToUpper(route.path), true},
			{strings.Replace(route.path, "/bbs/", "/%62bs/", 1), true},
			{strings.Replace(route.path, "_", "%5f", 1), true},
			{strings.Replace(route.path, ".aspx", "%2easpx", 1), true},
			{strings.Replace(route.path, "guessbook", "guestbook", 1), false},
			{route.path + "/extra", false},
			{route.path + "/", false},
			{route.path + ".extra", false},
			{strings.Replace(route.path, "_", "", 1), false},
			{strings.Replace(route.path, "_", "%255f", 1), false},
			{"/bbs/userguessbook.aspx", false},
		}
		for _, enabled := range []bool{false, true} {
			var dispatch func(string, *gin.Context) error
			router := Router(guestbookEditRouteDispatch{enabled: enabled, serve: func(kind string, c *gin.Context) error { return dispatch(kind, c) }}, PendingAuthenticator{})
			for _, path := range paths {
				for _, method := range []string{"GET", "POST", "HEAD", "PUT", "DELETE", "PATCH", "OPTIONS", "TRACE", "CONNECT", "get", "post"} {
					t.Run(route.kind+"/"+method+"/"+path.path+"/"+map[bool]string{true: "enabled", false: "disabled"}[enabled], func(t *testing.T) {
						calls := []string{}
						dispatch = func(kind string, c *gin.Context) error {
							calls = append(calls, kind)
							if kind != route.kind || c.Request.Method != method || c.Request.RequestURI != path.path+"?action=go&reid=9" || c.Request.URL.RawQuery != "action=go&reid=9" {
								t.Fatal("route changed method, identity or selected surface", kind, c.Request)
							}
							c.String(http.StatusOK, "dynamic-"+kind)
							return nil
						}
						w := httptest.NewRecorder()
						request := httptest.NewRequest(method, path.path+"?action=go&reid=9", nil)
						router.ServeHTTP(w, request)
						valid := enabled && path.valid && (method == "GET" || method == "POST")
						if valid {
							if w.Code != http.StatusOK || !slices.Equal(calls, []string{route.kind}) || w.Body.String() != "dynamic-"+route.kind {
								t.Fatal("exact route did not dispatch once", w.Code, calls, w.Body.String())
							}
						} else if w.Code != http.StatusNotFound || len(calls) != 0 {
							t.Fatal("unregistered alias, profile or method dispatched", w.Code, calls, path.path, method)
						}
						if len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" {
							t.Fatal("router invented a cookie or redirect", w.Header())
						}
					})
				}
			}
		}
	}
}

func TestWAPReferenceGuestbookEditRouterPreservesRawRequestAndForm(t *testing.T) {
	const query = "action=go&reid=009&touserid=001&sid=raw%2bSID&x=1&x=2&empty=&plus=1+2"
	const body = "action=gomod&reid=0009&content=%3Craw%26%3E%0D%0A&siteid=1000&sid=posted%2bSID&x=3&x=4&empty=&encoded=%252F"
	const cookie = "ASP.NET_SessionId=ABCDEFGHIJKLMNOPQRSTUVWX; sid=from-cookie"
	for _, route := range guestbookEditRoutePaths {
		for _, method := range []string{"GET", "POST"} {
			for _, rawPath := range []string{route.path, strings.ToUpper(route.path), strings.Replace(route.path, "/bbs/", "/%62bs/", 1)} {
				t.Run(route.kind+"/"+method+"/"+rawPath, func(t *testing.T) {
					request := httptest.NewRequest(method, rawPath+"?"+query, strings.NewReader(body))
					request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
					request.Header.Set("Cookie", cookie)
					request.Header.Set("X-Original-Request", "raw")
					originalRawPath := request.URL.RawPath
					decodedPath, err := url.PathUnescape(rawPath)
					if err != nil {
						t.Fatal(err)
					}
					called := 0
					f := guestbookEditRouteDispatch{enabled: true, serve: func(kind string, c *gin.Context) error {
						called++
						if kind != route.kind || c.Request != request || c.Request.RequestURI != rawPath+"?"+query || c.Request.URL.RawQuery != query || c.Request.URL.RawPath != originalRawPath || c.Request.URL.Path != decodedPath || c.Request.Method != method || c.Request.ContentLength != int64(len(body)) || c.Request.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || c.Request.Header.Get("Cookie") != cookie || c.Request.Header.Get("X-Original-Request") != "raw" {
							t.Fatal("router rewrote original request fields")
						}
						raw, err := io.ReadAll(c.Request.Body)
						if err != nil || string(raw) != body {
							t.Fatal("router consumed or rewrote body", err, string(raw))
						}
						// Restore only inside this test consumer to inspect parsed Form as well.
						c.Request.Body = io.NopCloser(strings.NewReader(string(raw)))
						if err := c.Request.ParseForm(); err != nil {
							return err
						}
						if !slices.Equal(c.Request.URL.Query()["x"], []string{"1", "2"}) || c.Request.URL.Query().Get("sid") != "raw+SID" || c.Request.URL.Query().Get("plus") != "1 2" {
							t.Fatal("query duplicates or original escaping changed")
						}
						if method == "POST" {
							if c.Request.PostForm.Get("action") != "gomod" || c.Request.PostForm.Get("reid") != "0009" || c.Request.PostForm.Get("content") != "<raw&>\r\n" || c.Request.PostForm.Get("sid") != "posted+SID" || c.Request.PostForm.Get("encoded") != "%2F" || !slices.Equal(c.Request.PostForm["x"], []string{"3", "4"}) || c.Request.Form.Get("action") != "gomod" {
								t.Fatal("POST Form changed or query overrode raw action", c.Request.PostForm)
							}
						} else if len(c.Request.PostForm) != 0 || c.Request.Form.Get("action") != "go" {
							t.Fatal("GET became a posted action", c.Request.Form, c.Request.PostForm)
						}
						c.String(http.StatusCreated, "unchanged-"+kind)
						return nil
					}}
					w := httptest.NewRecorder()
					Router(f, PendingAuthenticator{}).ServeHTTP(w, request)
					if w.Code != http.StatusCreated || called != 1 || w.Body.String() != "unchanged-"+route.kind || len(w.Header().Values("Set-Cookie")) != 0 {
						t.Fatal("raw request route failed", w.Code, called, w.Body.String())
					}
				})
			}
		}
	}
}

func TestWAPReferenceGuestbookEditRouterRequiresCompleteInterface(t *testing.T) {
	for _, flow := range []struct {
		name  string
		login LoginFlow
	}{
		{"absent", PendingLoginFlow{}},
		{"main-only", guestbookRouteDispatch{enabled: true, serve: func(*gin.Context) error { t.Fatal("main handler received a subroute"); return nil }}},
		{"partial-edit", guestbookEditPartialRouteDispatch{}},
	} {
		if _, ok := flow.login.(WAPReferenceGuestbookEditFlow); ok {
			t.Fatal("fixture unexpectedly implements complete edit interface", flow.name)
		}
		for _, route := range guestbookEditRoutePaths {
			for _, method := range []string{"GET", "POST"} {
				w := httptest.NewRecorder()
				Router(flow.login, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, route.path+"?action=go", nil))
				if w.Code != http.StatusNotFound || len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" {
					t.Fatal("missing interface gained a route or session", flow.name, route.kind, method, w.Code, w.Header())
				}
			}
		}
	}
}

func TestWAPReferenceGuestbookEditRouterWrittenAndUnwrittenErrorBoundaries(t *testing.T) {
	for _, route := range guestbookEditRoutePaths {
		for _, method := range []string{"GET", "POST"} {
			for _, failure := range []bool{false, true} {
				for _, write := range []string{"none", "status-only", "body", "headers", "redirect"} {
					t.Run(route.kind+"/"+method+"/"+write+"/"+map[bool]string{true: "error", false: "success"}[failure], func(t *testing.T) {
						calls := 0
						f := guestbookEditRouteDispatch{enabled: true, serve: func(kind string, c *gin.Context) error {
							calls++
							if kind != route.kind {
								t.Fatal("wrong handler", kind)
							}
							switch write {
							case "status-only":
								c.Status(http.StatusAccepted)
							case "body":
								c.String(http.StatusAccepted, "original-prefix")
							case "headers":
								c.Status(http.StatusNoContent)
								c.Writer.WriteHeaderNow()
							case "redirect":
								c.Redirect(http.StatusFound, "/original-destination")
								c.Writer.WriteHeaderNow()
							}
							if failure {
								return errors.New("edit reached dependency")
							}
							return nil
						}}
						w := httptest.NewRecorder()
						Router(f, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, route.path, nil))
						if calls != 1 {
							t.Fatal("handler repeated", calls)
						}
						switch write {
						case "none", "status-only":
							if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Cache-Control") != "no-store" {
								t.Fatal("unwritten handler response changed", w.Code, w.Body.String(), w.Header())
							}
						case "body":
							if w.Code != http.StatusAccepted || w.Body.String() != "original-prefix" {
								t.Fatal("written prefix replaced", w.Code, w.Body.String())
							}
						case "headers":
							if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
								t.Fatal("committed empty response overwritten", w.Code, w.Body.String())
							}
						case "redirect":
							if w.Code != http.StatusFound || w.Header().Get("Location") != "/original-destination" || strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") {
								t.Fatal("written redirect overwritten", w.Code, w.Header(), w.Body.String())
							}
						}
					})
				}
			}
		}
	}
}

func TestWAPReferenceGuestbookEditRouterUsesRuntimeProfileAndEarlyStop(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, route := range guestbookEditRoutePaths {
			for _, method := range []string{"GET", "POST"} {
				t.Run(route.kind+"/"+method+"/"+map[bool]string{true: "enabled", false: "disabled"}[enabled], func(t *testing.T) {
					resolves := 0
					f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{
						ReferencePostTemplate: enabled, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil),
						WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")},
						WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
							resolves++
							return nil, errors.New("route must stop before BLL")
						}},
					}}
					if f.ReferenceGuestbookEnabled() != enabled {
						t.Fatal("runtime profile changed")
					}
					w := httptest.NewRecorder()
					request := httptest.NewRequest(method, route.path+"?siteid=invalid&action=go&reid=9", strings.NewReader("action=gomod&content=unchanged"))
					request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
					Router(f, PendingAuthenticator{}).ServeHTTP(w, request)
					if resolves != 0 {
						t.Fatal("closed or disabled profile eagerly opened BLL", resolves)
					}
					if enabled {
						if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "closed") || len(w.Header().Values("Set-Cookie")) != 1 {
							t.Fatal("real runtime early stop changed", w.Code, w.Header(), w.Body.String())
						}
					} else if w.Code != http.StatusNotFound || len(w.Header().Values("Set-Cookie")) != 0 {
						t.Fatal("disabled runtime opened a session", w.Code, w.Header())
					}
				})
			}
		}
	}
}
