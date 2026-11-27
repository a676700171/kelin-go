package httpapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type homepageAliasLayoutFlow struct {
	login   func(context.Context, *http.Request, LoginKind) (Response, error)
	full    func(*gin.Context) error
	preview func(context.Context, *http.Request) (Response, error)
	index   func(*gin.Context) error
}

func (f homepageAliasLayoutFlow) ServeLogin(ctx context.Context, r *http.Request, kind LoginKind) (Response, error) {
	return f.login(ctx, r, kind)
}
func (f homepageAliasLayoutFlow) ServeWAPHomepage(c *gin.Context) error { return f.full(c) }
func (f homepageAliasLayoutFlow) ServeHomepagePreview(ctx context.Context, r *http.Request) (Response, error) {
	return f.preview(ctx, r)
}
func (f homepageAliasLayoutFlow) ServeSiteIndex(c *gin.Context) error { return f.index(c) }

func homepageAliasLayoutPaths() []string {
	return []string{"/", "/index.aspx", "/Index.aspx", "/INDEX.ASPX", "/%69ndex.aspx", "/web/index.aspx", "/WEB/Index.aspx", "/WeB/INDEX.ASPX", "/%77eb/index.aspx", "/wapindex.aspx", "/WapIndex.aspx"}
}

func TestHomepageAliasLayoutFullGETPreservesRawInputAndOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range homepageAliasLayoutPaths() {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path+"?SITEID=1000&A=1&a=2&sid=%2bopaque", strings.NewReader("raw=get&raw=body"))
			request.Header.Add("X-Proof", "one")
			request.Header.Add("X-Proof", "two")
			request.Header.Set("Cookie", "ASP.NET_SessionId=abcdefghijklmnopqrstuvwx")
			uri, rawPath, rawQuery := request.RequestURI, request.URL.RawPath, request.URL.RawQuery
			calls := 0
			body := []byte{'l', 'a', 'y', 'o', 'u', 't', 0, 0xff}
			flow := homepageAliasLayoutFlow{
				full: func(c *gin.Context) error {
					calls++
					input, err := io.ReadAll(c.Request.Body)
					if err != nil || c.Request != request || c.Request.RequestURI != uri || c.Request.URL.RawPath != rawPath || c.Request.URL.RawQuery != rawQuery || string(input) != "raw=get&raw=body" || !reflect.DeepEqual(c.Request.Header.Values("X-Proof"), []string{"one", "two"}) || c.Request.Header.Get("Cookie") != "ASP.NET_SessionId=abcdefghijklmnopqrstuvwx" {
						t.Fatal("homepage alias changed the original request", err)
					}
					c.Header("Content-Type", "text/html; charset=utf-8")
					c.Header("Cache-Control", "private")
					c.Writer.Header().Add("Set-Cookie", "first=1; path=/")
					c.Writer.Header().Add("Set-Cookie", "second=2; path=/")
					c.Status(http.StatusAccepted)
					_, err = c.Writer.Write(body)
					return err
				},
				preview: func(context.Context, *http.Request) (Response, error) {
					t.Fatal("full homepage alias entered preview")
					return Response{}, nil
				},
				index: func(*gin.Context) error { t.Fatal("GET homepage alias entered SiteIndex"); return nil },
				login: func(context.Context, *http.Request, LoginKind) (Response, error) {
					t.Fatal("homepage alias entered login")
					return Response{}, nil
				},
			}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
			if calls != 1 || w.Code != http.StatusAccepted || !bytes.Equal(w.Body.Bytes(), body) || w.Header().Get("Location") != "" || w.Header().Get("X-Kelin-Preview") != "" || w.Header().Get("Cache-Control") != "private" || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), []string{"first=1; path=/", "second=2; path=/"}) {
				t.Fatal("homepage alias changed response or dispatch", calls, w.Code, w.Header(), w.Body.Bytes())
			}
		})
	}
}

func TestHomepageAliasLayoutFailureNeverFallsBackToPreview(t *testing.T) {
	for _, path := range homepageAliasLayoutPaths() {
		for _, committed := range []bool{false, true} {
			name := path + "/pending"
			if committed {
				name = path + "/committed"
			}
			t.Run(name, func(t *testing.T) {
				calls := 0
				flow := homepageAliasLayoutFlow{
					full: func(c *gin.Context) error {
						calls++
						if committed {
							c.Status(http.StatusOK)
							c.Header("Cache-Control", "private")
							c.Writer.Header().Add("Set-Cookie", "reached=1; path=/")
							_, _ = c.Writer.WriteString("reached original layout")
							c.Writer.Flush()
						}
						return errors.New("controlled later layout failure")
					},
					preview: func(context.Context, *http.Request) (Response, error) {
						t.Fatal("failed full flow was replaced by preview")
						return Response{}, nil
					},
				}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				if calls != 1 || w.Header().Get("Location") != "" || w.Header().Get("X-Kelin-Preview") != "" {
					t.Fatal("unexpected full-flow invocation or redirect", calls, w.Header())
				}
				if committed {
					if w.Code != http.StatusOK || w.Body.String() != "reached original layout" || w.Header().Get("Cache-Control") != "private" || len(w.Header().Values("Set-Cookie")) != 1 {
						t.Fatal("committed layout was replaced", w.Code, w.Header(), w.Body.String())
					}
				} else if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || len(w.Header().Values("Set-Cookie")) != 0 {
					t.Fatal("uncommitted failure invented a layout", w.Code, w.Header(), w.Body.String())
				}
			})
		}
	}
}

func TestHomepageAliasLayoutKeepsMethodBoundariesAndOriginalIndexPOST(t *testing.T) {
	flow := homepageAliasLayoutFlow{
		full: func(*gin.Context) error { t.Fatal("unsupported alias method entered full homepage"); return nil },
		preview: func(context.Context, *http.Request) (Response, error) {
			t.Fatal("unsupported alias method entered preview")
			return Response{}, nil
		},
		index: func(c *gin.Context) error {
			if c.Request.Method != http.MethodPost || c.Request.URL.RawQuery != "original=1&original=2" {
				t.Fatal("original SiteIndex POST changed")
			}
			c.Status(http.StatusNoContent)
			c.Writer.WriteHeaderNow()
			return nil
		},
	}
	for _, path := range []string{"/", "/web/index.aspx", "/WEB/Index.aspx"} {
		for _, method := range []string{http.MethodPost, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
			t.Run(method+path, func(t *testing.T) {
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
				if w.Code < 400 || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
					t.Fatal("alias opened an unsupported method", method, path, w.Code, w.Header())
				}
			})
		}
	}
	for _, path := range []string{"/index.aspx", "/Index.aspx", "/%69ndex.aspx"} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodPost, path+"?original=1&original=2", nil))
		if w.Code != http.StatusNoContent {
			t.Fatal("existing SiteIndex POST was removed", path, w.Code)
		}
	}
}

func TestHomepageAliasLayoutPreservesPreviewOnlyFallback(t *testing.T) {
	for _, path := range homepageAliasLayoutPaths() {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path+"?A=1&a=2", nil)
			calls := 0
			flow := fakeHomepagePreviewFlow{serve: func(ctx context.Context, got *http.Request) (Response, error) {
				calls++
				if got != request || ctx != request.Context() || got.URL.RawQuery != "A=1&a=2" {
					t.Fatal("preview fallback changed raw input")
				}
				return Response{Status: http.StatusAccepted, Header: http.Header{"Content-Type": {"text/plain"}, "X-Kelin-Preview": {"read-only"}}, Body: []byte("original preview")}, nil
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
			if calls != 1 || w.Code != http.StatusAccepted || w.Body.String() != "original preview" || w.Header().Get("X-Kelin-Preview") != "read-only" || w.Header().Get("Location") != "" {
				t.Fatal("preview-only fallback changed", calls, w.Code, w.Header(), w.Body.String())
			}
		})
	}
}

func TestHomepageAliasLayoutDoesNotChangeLoginOrOtherModuleURLs(t *testing.T) {
	flow := homepageAliasLayoutFlow{
		full: func(*gin.Context) error { t.Fatal("unrelated URL entered homepage"); return nil },
		preview: func(context.Context, *http.Request) (Response, error) {
			t.Fatal("unrelated URL entered preview")
			return Response{}, nil
		},
		login: func(_ context.Context, r *http.Request, kind LoginKind) (Response, error) {
			want := WAPLogin
			if strings.EqualFold(r.URL.Path, "/admin/login.aspx") {
				want = AdminLogin
			}
			if kind != want {
				t.Fatal("login kind changed", kind, want)
			}
			return Response{Status: http.StatusAccepted, Body: []byte("original login dispatch")}, nil
		},
	}
	for _, path := range []string{"/waplogin.aspx", "/WAPLOGIN.ASPX", "/admin/login.aspx", "/ADMIN/LOGIN.ASPX"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != http.StatusAccepted || w.Body.String() != "original login dispatch" {
				t.Fatal("login route changed", method, path, w.Code)
			}
		}
	}
	for _, path := range []string{"/wapreg.aspx", "/bbs/book_list.aspx", "/myfile.aspx"} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusServiceUnavailable {
			t.Fatal("unimplemented distinct module became homepage", path, w.Code)
		}
	}
	for _, path := range []string{"/index.aspx/", "/web/index.aspx/", "/web/other.aspx", "/article/index.aspx"} {
		w := httptest.NewRecorder()
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
			t.Fatal("unrelated path became an alias", path, w.Code)
		}
	}
}
