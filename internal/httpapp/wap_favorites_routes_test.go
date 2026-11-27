package httpapp

import (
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

type favoritesRouterBase struct {
	loginFunc
	serve func(string, *gin.Context) error
}

type favoritesRouterFlow struct{ favoritesRouterBase }

func (f favoritesRouterFlow) ServeWAPMyFavorites(c *gin.Context) error {
	return f.serve("home", c)
}
func (f favoritesRouterFlow) ServeWAPFavoritesList(c *gin.Context) error {
	return f.serve("list", c)
}
func (f favoritesRouterFlow) ServeWAPFavoritesAdd(c *gin.Context) error {
	return f.serve("add", c)
}
func (f favoritesRouterFlow) ServeWAPFavoritesChange(c *gin.Context) error {
	return f.serve("change", c)
}
func (f favoritesRouterFlow) ServeWAPFavoritesDelete(c *gin.Context) error {
	return f.serve("delete", c)
}
func (f favoritesRouterFlow) ServeWAPFavoritesAdmin(c *gin.Context) error {
	return f.serve("admin", c)
}
func (f favoritesRouterFlow) ServeWAPFavoritesAdminMod(c *gin.Context) error {
	return f.serve("admin-mod", c)
}
func (f favoritesRouterFlow) ServeWAPFavoritesSubjectDelete(c *gin.Context) error {
	return f.serve("subject-delete", c)
}

// Each single-page flow intentionally lacks the other seven interfaces.
type favoritesRouterHomeOnly struct{ favoritesRouterBase }
type favoritesRouterListOnly struct{ favoritesRouterBase }
type favoritesRouterAddOnly struct{ favoritesRouterBase }
type favoritesRouterChangeOnly struct{ favoritesRouterBase }
type favoritesRouterDeleteOnly struct{ favoritesRouterBase }
type favoritesRouterAdminOnly struct{ favoritesRouterBase }
type favoritesRouterAdminModOnly struct{ favoritesRouterBase }
type favoritesRouterSubjectDeleteOnly struct{ favoritesRouterBase }

func (f favoritesRouterHomeOnly) ServeWAPMyFavorites(c *gin.Context) error {
	return f.serve("home", c)
}
func (f favoritesRouterListOnly) ServeWAPFavoritesList(c *gin.Context) error {
	return f.serve("list", c)
}
func (f favoritesRouterAddOnly) ServeWAPFavoritesAdd(c *gin.Context) error {
	return f.serve("add", c)
}
func (f favoritesRouterChangeOnly) ServeWAPFavoritesChange(c *gin.Context) error {
	return f.serve("change", c)
}
func (f favoritesRouterDeleteOnly) ServeWAPFavoritesDelete(c *gin.Context) error {
	return f.serve("delete", c)
}
func (f favoritesRouterAdminOnly) ServeWAPFavoritesAdmin(c *gin.Context) error {
	return f.serve("admin", c)
}
func (f favoritesRouterAdminModOnly) ServeWAPFavoritesAdminMod(c *gin.Context) error {
	return f.serve("admin-mod", c)
}
func (f favoritesRouterSubjectDeleteOnly) ServeWAPFavoritesSubjectDelete(c *gin.Context) error {
	return f.serve("subject-delete", c)
}

var favoritesRouterPages = []struct {
	path   string
	name   string
	single func(favoritesRouterBase) LoginFlow
}{
	{"/bbs/myFav.aspx", "home", func(f favoritesRouterBase) LoginFlow { return favoritesRouterHomeOnly{f} }},
	{"/bbs/FavList.aspx", "list", func(f favoritesRouterBase) LoginFlow { return favoritesRouterListOnly{f} }},
	{"/bbs/FavList_add.aspx", "add", func(f favoritesRouterBase) LoginFlow { return favoritesRouterAddOnly{f} }},
	{"/bbs/FavList_change.aspx", "change", func(f favoritesRouterBase) LoginFlow { return favoritesRouterChangeOnly{f} }},
	{"/bbs/favList_del.aspx", "delete", func(f favoritesRouterBase) LoginFlow { return favoritesRouterDeleteOnly{f} }},
	{"/bbs/myFav_admin.aspx", "admin", func(f favoritesRouterBase) LoginFlow { return favoritesRouterAdminOnly{f} }},
	{"/bbs/myFav_admin_mod.aspx", "admin-mod", func(f favoritesRouterBase) LoginFlow { return favoritesRouterAdminModOnly{f} }},
	{"/bbs/myFav_admin_del.aspx", "subject-delete", func(f favoritesRouterBase) LoginFlow { return favoritesRouterSubjectDeleteOnly{f} }},
}

func favoritesRouterTestMode(t *testing.T) {
	t.Helper()
	previous := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(previous) })
}

func favoritesRouterNoLogin(t *testing.T) loginFunc {
	t.Helper()
	return func(context.Context, *http.Request, LoginKind) (Response, error) {
		t.Fatal("favorites route entered a separate login dispatch")
		return Response{}, ErrCompatibilityPending
	}
}

func TestWAPFavoritesRouterExplicitGETPOSTRegistrations(t *testing.T) {
	favoritesRouterTestMode(t)
	routes := Router(PendingLoginFlow{}, PendingAuthenticator{}).Routes()
	for _, page := range favoritesRouterPages {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			t.Run(method+page.path, func(t *testing.T) {
				count := 0
				for _, route := range routes {
					if route.Method == method && route.Path == page.path {
						count++
					}
				}
				if count != 1 {
					t.Fatalf("explicit route count = %d, want 1", count)
				}
			})
		}
	}
}

func TestWAPFavoritesRouterRawMethodsCasingAndDispatch(t *testing.T) {
	favoritesRouterTestMode(t)
	for _, page := range favoritesRouterPages {
		paths := []string{page.path, strings.ToLower(page.path), strings.ToUpper(page.path), "/bBs/" + strings.TrimPrefix(page.path, "/bbs/"), "/%62bs/" + strings.TrimPrefix(page.path, "/bbs/")}
		for _, path := range paths {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				t.Run(page.name+"/"+method+path, func(t *testing.T) {
					const query = "id=17&ID=18&sid=raw%2btoken&backurl=a%26b&favtypeid=&favtypeid=3"
					const body = "action=go&sid=body+token&title=%E4%B8%AD&title=&backurl=x%2526y"
					request := httptest.NewRequest(method, path+"?"+query, strings.NewReader(body))
					request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
					request.Header.Add("X-Original", "one")
					request.Header.Add("X-Original", "two")
					request.Header.Set("Cookie", "ASP.NET_SessionId=raw; GUID=original")
					originalURL, originalURI := *request.URL, request.RequestURI
					originalHeader, originalBody := request.Header.Clone(), request.Body
					originalLength := request.ContentLength
					calls := 0
					flow := favoritesRouterFlow{favoritesRouterBase{
						loginFunc: favoritesRouterNoLogin(t),
						serve: func(name string, c *gin.Context) error {
							calls++
							if name != page.name || c.Request != request || c.Request.Method != method || *c.Request.URL != originalURL || c.Request.RequestURI != originalURI || c.Request.Body != originalBody || c.Request.ContentLength != originalLength || !reflect.DeepEqual(c.Request.Header, originalHeader) || c.Request.Form != nil || c.Request.PostForm != nil {
								t.Fatal("wrong page dispatch or raw request altered", name, calls)
							}
							got, err := io.ReadAll(c.Request.Body)
							if err != nil || string(got) != body {
								t.Fatal("route consumed or changed request body", err, string(got))
							}
							c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
							c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
							c.String(http.StatusPartialContent, "%s", "favorites-"+name)
							return errors.New("after original output")
						},
					}}
					w := httptest.NewRecorder()
					Router(flow, PendingAuthenticator{}).ServeHTTP(w, request)
					if calls != 1 || w.Code != http.StatusPartialContent || w.Body.String() != "favorites-"+page.name || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), []string{"one=1; path=/", "two=2; path=/"}) || w.Header().Get("Location") != "" {
						t.Fatal("route changed committed response or dispatched twice", calls, w.Code, w.Header(), w.Body.String())
					}
				})
			}
		}
	}
}

func TestWAPFavoritesRouterMissingInterfacesAndUnsupportedMethods(t *testing.T) {
	favoritesRouterTestMode(t)
	base := favoritesRouterBase{loginFunc: favoritesRouterNoLogin(t), serve: func(string, *gin.Context) error {
		t.Fatal("unsupported favorites method dispatched")
		return nil
	}}
	for _, page := range favoritesRouterPages {
		for _, path := range []string{page.path, strings.ToUpper(page.path)} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				t.Run("missing/"+method+path, func(t *testing.T) {
					for _, missing := range []LoginFlow{nil, PendingLoginFlow{}, base} {
						w := httptest.NewRecorder()
						Router(missing, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
						if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" || w.Header().Get("Location") != "" {
							t.Fatal("missing interface fabricated favorites success", w.Code, w.Header(), w.Body.String())
						}
					}
				})
			}
			for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions} {
				t.Run("unsupported/"+method+path, func(t *testing.T) {
					w := httptest.NewRecorder()
					Router(favoritesRouterFlow{base}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
					if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
						t.Fatal("unsupported method became a favorites alias", w.Code, w.Header())
					}
				})
			}
		}
	}
}

func TestWAPFavoritesRouterEachInterfaceIsIndependent(t *testing.T) {
	favoritesRouterTestMode(t)
	for _, page := range favoritesRouterPages {
		t.Run(page.name, func(t *testing.T) {
			calls := 0
			flow := page.single(favoritesRouterBase{loginFunc: favoritesRouterNoLogin(t), serve: func(name string, c *gin.Context) error {
				calls++
				if name != page.name {
					t.Fatal("single-page flow selected another favorites page", name)
				}
				c.String(http.StatusOK, "%s", name)
				return nil
			}})
			router := Router(flow, PendingAuthenticator{})
			for _, other := range favoritesRouterPages {
				for _, path := range []string{other.path, strings.ToUpper(other.path)} {
					for _, method := range []string{http.MethodGet, http.MethodPost} {
						before := calls
						w := httptest.NewRecorder()
						router.ServeHTTP(w, httptest.NewRequest(method, path, nil))
						if other.name == page.name {
							if calls != before+1 || w.Code != http.StatusOK || w.Body.String() != page.name {
								t.Fatal("independent interface required other pages", method, path, calls, w.Code, w.Body.String())
							}
						} else if calls != before || w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
							t.Fatal("missing independent interface became another page", method, path, calls, w.Code, w.Body.String())
						}
						if w.Header().Get("Location") != "" {
							t.Fatal("favorites router introduced a redirect", w.Header())
						}
					}
				}
			}
		})
	}
}

func TestWAPFavoritesRouterErrorAndResponseEndedBoundaries(t *testing.T) {
	favoritesRouterTestMode(t)
	cases := []struct {
		name     string
		serve    func(*gin.Context) error
		status   int
		body     string
		location string
		cookies  []string
	}{
		{"empty-success", func(*gin.Context) error { return nil }, http.StatusOK, "", "", nil},
		{"unwritten-error", func(*gin.Context) error { return errors.New("before output") }, http.StatusServiceUnavailable, "LEGACY_COMPATIBILITY_PENDING\n", "", nil},
		{"unwritten-end", func(*gin.Context) error { return ErrWAPHomepageResponseEnded }, http.StatusServiceUnavailable, "LEGACY_COMPATIBILITY_PENDING\n", "", nil},
		{"committed-empty", func(c *gin.Context) error {
			c.Status(http.StatusAccepted)
			c.Writer.WriteHeaderNow()
			return errors.New("after headers")
		}, http.StatusAccepted, "", "", nil},
		{"committed-end", func(c *gin.Context) error {
			c.Writer.Header().Add("Set-Cookie", "first=1; path=/")
			c.Writer.Header().Add("Set-Cookie", "second=2; path=/")
			c.Header("Location", "/bbs/myFav.aspx?sid=raw%2Bsid&backurl=x%26y")
			c.String(http.StatusFound, "original-redirect")
			c.Abort()
			return ErrWAPHomepageResponseEnded
		}, http.StatusFound, "original-redirect", "/bbs/myFav.aspx?sid=raw%2Bsid&backurl=x%26y", []string{"first=1; path=/", "second=2; path=/"}},
		{"committed-prefix", func(c *gin.Context) error {
			c.String(http.StatusPartialContent, "original-prefix")
			return errors.New("after prefix")
		}, http.StatusPartialContent, "original-prefix", "", nil},
	}
	for _, page := range favoritesRouterPages {
		for _, path := range []string{page.path, strings.ToUpper(page.path)} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				for _, tc := range cases {
					t.Run(page.name+"/"+method+path+"/"+tc.name, func(t *testing.T) {
						calls := 0
						var current *gin.Context
						flow := favoritesRouterFlow{favoritesRouterBase{loginFunc: favoritesRouterNoLogin(t), serve: func(name string, c *gin.Context) error {
							calls++
							current = c
							if name != page.name {
								t.Fatal("error boundary dispatched to another page", name)
							}
							return tc.serve(c)
						}}}
						w := httptest.NewRecorder()
						Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
						if calls != 1 || current == nil || !current.IsAborted() || w.Code != tc.status || w.Body.String() != tc.body || w.Header().Get("Location") != tc.location || !reflect.DeepEqual(w.Header().Values("Set-Cookie"), tc.cookies) {
							t.Fatal("favorites error/end boundary changed", calls, w.Code, w.Header(), w.Body.String())
						}
					})
				}
			}
		}
	}
}
