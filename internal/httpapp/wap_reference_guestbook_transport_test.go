package httpapp

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func guestbookTransportState() *auth.WAPReferenceGuestbookState {
	x := legacy.TextFromString
	s := auth.NewWAPReferenceGuestbookState(x("saved"), x("12"), x("20"))
	s.SiteID, s.ClassID, s.UserID, s.ToUserID = x("1000"), x("9"), x("0"), x("11")
	s.Class = &auth.WAPClassModel{Position: x("right"), Name: x("class-name")}
	return s
}

func TestWAPReferenceGuestbookTransportCookiesSessionLockAndExitPaths(t *testing.T) {
	for _, cookie := range []string{"missing", "invalid", "existing"} {
		for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
			t.Run(cookie+"/"+stop, func(t *testing.T) {
				x := legacy.TextFromString
				generated, resolves := 0, 0
				f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
					resolves++
					return nil, errors.New("eager guestbook DB")
				}}}
				h, w := friendWriteTestHTTP("POST", "/bbs/userGuessBook.aspx", "action=class&touserid=12&page=2", "action=add&touserid=11&page=3")
				wantCookies := 1
				if cookie == "invalid" {
					h.context.Request.Header.Set("Cookie", ASPNETSessionCookieName+"=invalid")
				}
				if cookie == "existing" {
					session, _, err := f.Sessions.Open(nil)
					if err != nil {
						t.Fatal(err)
					}
					if !session.SetText("guestbook-marker", x("existing-session")) {
						t.Fatal("marker not saved")
					}
					h.context.Request.Header.Set("Cookie", ASPNETSessionCookieName+"=ABCDEFGHIJKLMNOPQRSTUVWX")
					wantCookies = 0
				}
				s := guestbookTransportState()
				var calls []string
				sentinel := errors.New("guestbook transport failure")
				err := f.loadReferenceGuestbookHTTP(h, s, &wapReferenceGuestbookHTTPHooks{
					Load: func(current *auth.WAPReferenceGuestbookState, base auth.WAPHomepageSteps, p auth.WAPReferenceGuestbookPageSteps) error {
						calls = append(calls, "load")
						bookListLifecycleLocked(t, f.Sessions, true)
						if current != s || resolves != 0 || p.IsPost == nil || p.FormValue == nil || p.RequestValue == nil || p.List == nil || p.Add == nil || p.SiteNumber == nil || p.PageLinkTOP == nil || p.PageLink == nil || base.Body.User.LookupUser == nil {
							t.Fatal("missing/eager guestbook transport bindings")
						}
						a, err := base.Input.SID.Session()
						if err != nil {
							return err
						}
						b, err := base.Completion.Tail.Session()
						if err != nil || a != b {
							t.Fatal("different Session edges", err)
						}
						if h.referenceSession == nil || h.referenceSession.ID() != "abcdefghijklmnopqrstuvwx" {
							t.Fatal("wrong actual request session")
						}
						if cookie == "existing" {
							marker, found := h.referenceSession.GetText("guestbook-marker")
							if !found || marker.String() != "existing-session" {
								t.Fatal("cookie reopened a different session")
							}
						}
						if post, err := p.IsPost(); err != nil || !post {
							t.Fatal(post, err)
						}
						if action, err := p.FormValue(x("action")); err != nil || action.String() != "add" {
							t.Fatal("raw Form action", action, err)
						}
						for name, want := range map[string]string{"touserid": "11", "page": "3"} {
							value, err := p.RequestValue(x(name))
							if err != nil || value.String() != want {
								t.Fatal("live Form-first request", name, value, err)
							}
						}
						if stop == "load-error" {
							return sentinel
						}
						if stop == "load-end" {
							return h.End()
						}
						return nil
					},
					Render: func(current *auth.WAPReferenceGuestbookState, p render.WAPReferenceGuestbookRenderSteps) (bool, error) {
						calls = append(calls, "render")
						bookListLifecycleLocked(t, f.Sessions, true)
						if current != s || resolves != 0 || p.Response == nil || p.WEB == nil || p.Convert == nil || p.ModelText == nil || p.ModelNumber == nil || p.IsUserManager == nil || p.GetGuestbookActionToken == nil || p.GetVS == nil {
							t.Fatal("missing/eager renderer bindings")
						}
						position, err := p.ModelText(s.Class, "position")
						if err != nil || position.String() != "right" {
							t.Fatal("WML position adapter", position, err)
						}
						name, err := p.ModelText(s.Class, "classname")
						if err != nil || name.String() != "class-name" {
							t.Fatal("class fallback adapter", name, err)
						}
						if stop == "render-error" {
							return false, sentinel
						}
						if stop == "render-end" {
							return true, h.End()
						}
						write, err := p.Response()
						if err != nil {
							return false, err
						}
						return false, write(x("guestbook-same-frame"))
					},
				})
				bookListLifecycleLocked(t, f.Sessions, false)
				want := []string{"load", "render"}
				if strings.HasPrefix(stop, "load-") {
					want = want[:1]
				}
				if strings.HasSuffix(stop, "error") {
					if err != sentinel {
						t.Fatal(err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(calls, want) || generated != 1 || resolves != 0 || len(w.Header().Values("Set-Cookie")) != wantCookies {
					t.Fatal(calls, generated, resolves, w.Header())
				}
				if wantCookies == 1 {
					expected, err := ASPNETSessionCookieHeader("abcdefghijklmnopqrstuvwx")
					if err != nil || w.Header().Get("Set-Cookie") != expected {
						t.Fatal("cookie attributes changed", err, w.Header())
					}
				}
				if stop == "none" && (w.Body.String() != "guestbook-same-frame" || !h.ended) {
					t.Fatal("completion not performed exactly once", w.Body.String(), h.ended)
				}
			})
		}
	}
}

func TestWAPReferenceGuestbookTransportActualFormActionDispatch(t *testing.T) {
	for _, tc := range []struct{ name, method, query, form, action string }{
		{"GET query add", "GET", "action=add", "", "class"},
		{"GET body ignored", "GET", "action=add", "action=add", "class"},
		{"POST query only", "POST", "action=add", "", "class"},
		{"POST empty Form", "POST", "action=add", "action=", "class"},
		{"POST Form wins", "POST", "action=class", "action=add", "add"},
		{"POST value case retained", "POST", "action=add", "action=Add", "class"},
		{"POST spaces retained", "POST", "action=add", "action=+add+", "class"},
		{"POST duplicate retained", "POST", "action=add", "action=add&action=add", "class"},
		{"POST other Form wins", "POST", "action=add", "action=class", "class"},
		{"POST collection key case", "POST", "action=class", "AcTiOn=add", "add"},
		{"POST decoded value", "POST", "action=class", "action=%61dd", "add"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := legacy.TextFromString
			resolves, lists, adds, loads, renders := 0, 0, 0, 0, 0
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("unexpected guestbook DB")
			}}}
			s := guestbookTransportState()
			h, _ := friendWriteTestHTTP(tc.method, "/bbs/userGuessBook.aspx", tc.query+"&touserid=12&lpage=0015&ot=1&page=2&face=bad", tc.form)
			err := f.loadReferenceGuestbookHTTP(h, s, &wapReferenceGuestbookHTTPHooks{
				Load: func(current *auth.WAPReferenceGuestbookState, _ auth.WAPHomepageSteps, p auth.WAPReferenceGuestbookPageSteps) error {
					loads++
					if current != s || p.Add == nil || resolves != 0 {
						t.Fatal("missing/eager Add closure")
					}
					// Run the actual derived dispatcher with only list/write effects controlled.
					p.Add = func(got *auth.WAPReferenceGuestbookState) error {
						adds++
						if got != s {
							t.Fatal("different add frame")
						}
						return nil
					}
					p.SiteNumber = func(any, string) (int64, error) { return 20, nil }
					p.List = func(site, target, size, page int64, order int32) ([]*auth.WAPReferenceGuestbookItem, error) {
						lists++
						if site != 1000 || target != 12 || size != 20 || page != 2 || order != 0 {
							t.Fatal("wrong controlled list projection", site, target, size, page, order)
						}
						return nil, nil
					}
					p.PageLinkTOP = func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
						return x("TOP"), nil
					}
					p.PageLink = func(auth.WAPLayoutPaginationInput) (legacy.Text, error) { return x("BOTTOM"), nil }
					return auth.LoadWAPReferenceGuestbookPage(s, p)
				},
				Render: func(current *auth.WAPReferenceGuestbookState, _ render.WAPReferenceGuestbookRenderSteps) (bool, error) {
					renders++
					if current != s {
						t.Fatal("different render frame")
					}
					return true, h.End()
				},
			})
			if err != nil || resolves != 0 || loads != 1 || renders != 1 || s.Action.String() != tc.action || s.ToUserID.String() != "12" || s.LPage.String() != "15" || s.OT.String() != "1" || s.Face.String() != "face" {
				t.Fatal(err, resolves, loads, renders, s.Action, s.ToUserID, s.LPage, s.OT, s.Face)
			}
			if tc.action == "add" {
				if adds != 1 || lists != 0 {
					t.Fatal(adds, lists)
				}
			} else if adds != 0 || lists != 1 {
				t.Fatal(adds, lists)
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

func TestWAPReferenceGuestbookTransportClassPositionAccessorIsNarrow(t *testing.T) {
	x := legacy.TextFromString
	f := LegacyFlow{}
	s := guestbookTransportState()
	h, _ := friendWriteTestHTTP("GET", "/bbs/userGuessBook.aspx", "", "")
	p := f.bindReferenceGuestbookRender(context.Background(), s, h, auth.WAPHomepageSteps{}, nil)
	for _, value := range []legacy.Text{x("right"), x("<raw-position>"), {}, nil} {
		s.Class.Position = value
		got, err := p.ModelText(s.Class, "position")
		if err != nil || (got == nil) != (value == nil) || !slices.Equal(got, value) {
			t.Fatal("position escaped/defaulted", got, value, err)
		}
	}
	if _, err := p.ModelText((*auth.WAPClassModel)(nil), "position"); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("typed null class", err)
	}
	if _, err := p.ModelText(s.Class, "unknown-property"); err == nil {
		t.Fatal("unknown class field was fabricated")
	}
	user := &auth.WAPUserModel{Nickname: x("raw nickname")}
	if got, err := p.ModelText(user, "nickname"); err != nil || got.String() != "raw nickname" {
		t.Fatal("nonclass accessor changed", got, err)
	}
}

func TestWAPReferenceGuestbookTransportConstructorNullFramesAndClosedBase(t *testing.T) {
	generated := 0
	runtime := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if err := runtime.ServeWAPReferenceGuestbook(c); !errors.Is(err, auth.ErrWAPReferenceGuestbookPending) || generated != 0 || w.Body.Len() != 0 {
		t.Fatal("configuration must precede missing request", err, generated)
	}
	for _, s := range []*auth.WAPReferenceGuestbookState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadReferenceGuestbookHTTP(nil, s, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null frame", err)
		}
	}
	x := legacy.TextFromString
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPStatics: &WAPPageStatics{CloseTip: x("closed")}, WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("closed base reached database")
		return nil, nil
	}}}}
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/bbs/userGuessBook.aspx?siteid=invalid", nil)
	if err := f.ServeWAPReferenceGuestbook(c); err != nil || w.Body.String() != "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>closed</body></html>" || len(w.Header().Values("Set-Cookie")) != 1 {
		t.Fatal("closed base reached derived load/render", err, w.Body.String(), w.Header())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPReferenceGuestbookTransportDisabledOutsideReferenceProfile(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{ReferencePostTemplate: false, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	for _, path := range []string{"/bbs/userguessbook.aspx", "/BBS/UserGuessBook.aspx", "/%62bs/userGuessBook.aspx"} {
		for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path+"?action=add&touserid=11", nil))
			if w.Code != 404 || generated != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("disabled profile exposed route", path, method, w.Code, generated, w.Header())
			}
		}
	}
}
