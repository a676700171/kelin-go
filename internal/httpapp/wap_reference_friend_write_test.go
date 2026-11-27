package httpapp

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type referenceFriendWriteDispatch struct {
	PendingLoginFlow
	enabled bool
	calls   map[string]int
}

func (f referenceFriendWriteDispatch) ReferenceFriendWriteEnabled() bool { return f.enabled }
func (f referenceFriendWriteDispatch) ServeWAPReferenceFriendDelete(c *gin.Context) error {
	f.calls["delete"]++
	c.String(200, "friend-delete:"+c.Request.URL.RawQuery)
	return nil
}
func (f referenceFriendWriteDispatch) ServeWAPReferenceFriendModify(c *gin.Context) error {
	f.calls["modify"]++
	c.String(200, "friend-modify:"+c.Request.URL.RawQuery)
	return nil
}

func friendWriteTestHTTP(method, path, query, form string) (*WAPHomepageHTTP, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, "http://wap.site.test"+path+"?"+query, strings.NewReader(form))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), w
}

func TestWAPReferenceFriendWriteRouterOptInMethodsAndCasing(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for kind, paths := range map[string][]string{
			"delete": {"/bbs/friendlist_del.aspx", "/BBS/FriendList_DEL.aspx", "/%62bs/FriendList_del.aspx"},
			"modify": {"/bbs/friendlist_mod.aspx", "/BBS/FriendList_Mod.aspx", "/%62bs/FriendList_Mod.aspx"},
		} {
			for _, path := range paths {
				for _, method := range []string{"GET", "POST", "PUT", "HEAD"} {
					calls := map[string]int{}
					w := httptest.NewRecorder()
					Router(referenceFriendWriteDispatch{enabled: enabled, calls: calls}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path+"?id=0011&friendtype=2", nil))
					if enabled && (method == "GET" || method == "POST") {
						if w.Code != 200 || calls[kind] != 1 || len(calls) != 1 || w.Body.String() != "friend-"+kind+":id=0011&friendtype=2" {
							t.Fatal(enabled, path, method, w.Code, calls, w.Body.String())
						}
					} else if w.Code != 404 || len(calls) != 0 {
						t.Fatal(enabled, path, method, w.Code, calls)
					}
				}
			}
		}
		f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{ReferencePostTemplate: enabled}}
		if f.ReferenceFriendWriteEnabled() != enabled {
			t.Fatal("write opt-in differs from selected template")
		}
	}
}

func TestWAPReferenceFriendWriteTransportSessionLockAndExitPaths(t *testing.T) {
	for _, kind := range []string{"delete", "modify"} {
		for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
			t.Run(kind+"/"+stop, func(t *testing.T) {
				generated, resolves := 0, 0
				f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
					resolves++
					return nil, errors.New("eager DB")
				}}}
				h, w := friendWriteTestHTTP("POST", "/bbs/friendlist_del.aspx", "id=query-id&page=query-page&friendtype=1&backurl=query-return", "id=form-id&page=form-page&friendtype=2&backurl=form-return")
				x := legacy.TextFromString
				deleteState := auth.NewWAPReferenceFriendDeleteState(x("saved"))
				modifyState := auth.NewWAPReferenceFriendModifyState(x("saved"))
				var log []string
				sentinel := errors.New("friend write failure")
				onLoad := func(base auth.WAPHomepageSteps, p auth.WAPReferenceFriendWriteSteps) error {
					log = append(log, "load")
					bookListLifecycleLocked(t, f.Sessions, true)
					if resolves != 0 || p.IsPost == nil || p.ValidToken == nil || p.ResetToken == nil || p.Request.IsLogin == nil || base.Body.User.LookupUser == nil {
						t.Fatal("eager/missing bindings")
					}
					a, err := base.Input.SID.Session()
					if err != nil {
						return err
					}
					b, err := base.Completion.Tail.Session()
					if err != nil || a != b {
						t.Fatal("different session interfaces", err)
					}
					if post, err := p.IsPost(); err != nil || !post {
						t.Fatal("POST adapter", post, err)
					}
					for name, want := range map[string]string{"id": "form-id", "page": "form-page", "friendtype": "2", "backurl": "form-return"} {
						got, err := p.Request.RawRequestValue(x(name))
						if err != nil || got.String() != want {
							t.Fatal(name, got, err)
						}
					}
					if stop == "load-error" {
						return sentinel
					}
					if stop == "load-end" {
						return h.End()
					}
					return nil
				}
				onRender := func(p render.WAPBookLockRenderSteps) (bool, error) {
					log = append(log, "render")
					bookListLifecycleLocked(t, f.Sessions, true)
					if resolves != 0 || p.Response == nil || p.WEB == nil {
						t.Fatal("eager/missing render bindings")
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
					return false, write(x("same-frame-" + kind))
				}
				var err error
				if kind == "delete" {
					err = f.loadReferenceFriendDeleteHTTP(h, deleteState, &wapReferenceFriendDeleteHTTPHooks{
						Load: func(s *auth.WAPReferenceFriendDeleteState, base auth.WAPHomepageSteps, p auth.WAPReferenceFriendDeletePageSteps) error {
							if s != deleteState || p.Delete == nil {
								t.Fatal("delete frame/binding")
							}
							return onLoad(base, p.WAPReferenceFriendWriteSteps)
						},
						Render: func(s *auth.WAPReferenceFriendDeleteState, p render.WAPReferenceFriendDeleteRenderSteps) (bool, error) {
							if s != deleteState || p.HTMLText == nil || p.URLEncode == nil || p.GetVS == nil || p.GetDeleteActionToken == nil {
								t.Fatal("delete render frame/binding")
							}
							return onRender(p.WAPBookLockRenderSteps)
						},
					})
				} else {
					err = f.loadReferenceFriendModifyHTTP(h, modifyState, &wapReferenceFriendModifyHTTPHooks{
						Load: func(s *auth.WAPReferenceFriendModifyState, base auth.WAPHomepageSteps, p auth.WAPReferenceFriendModifyPageSteps) error {
							if s != modifyState || p.GetModel == nil || p.GetModelByFriend == nil || p.Update == nil {
								t.Fatal("modify frame/binding")
							}
							return onLoad(base, p.WAPReferenceFriendWriteSteps)
						},
						Render: func(s *auth.WAPReferenceFriendModifyState, p render.WAPReferenceFriendModifyRenderSteps) (bool, error) {
							if s != modifyState || p.HTMLText == nil || p.URLEncode == nil || p.GetVS == nil || p.GetModifyActionToken == nil {
								t.Fatal("modify render frame/binding")
							}
							return onRender(p.WAPBookLockRenderSteps)
						},
					})
				}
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
				if resolves != 0 || generated != 1 || len(w.Header().Values("Set-Cookie")) != 1 || !slices.Equal(log, want) {
					t.Fatal(resolves, generated, w.Header(), log)
				}
				if stop == "none" && w.Body.String() != "same-frame-"+kind {
					t.Fatal(w.Body.String())
				}
			})
		}
	}
}

func TestWAPReferenceFriendWriteActualGuestPageLoad(t *testing.T) {
	for _, kind := range []string{"delete", "modify"} {
		for _, form := range []string{"", "backurl=myfile.aspx%3fsiteid%3d1000%26source%3dform", "backurl="} {
			t.Run(kind+"/"+form, func(t *testing.T) {
				f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil)}
				method := "GET"
				if form != "" {
					method = "POST"
				}
				h, w := friendWriteTestHTTP(method, "/bbs/friendlist_del.aspx", "action=del&id=11&friendtype=2&backurl=myfile.aspx%3fsiteid%3d1000%26source%3dquery", form)
				x := legacy.TextFromString
				seed := func(s *auth.WAPLoadBodyState) {
					s.SiteID, s.ClassID, s.UserID, s.HTTPStart, s.SID = x("1000"), x("0"), x("0"), x("http://127.0.0.1:8080/"), x("no-link-sid")
				}
				var err error
				if kind == "delete" {
					s := auth.NewWAPReferenceFriendDeleteState(x("saved"))
					err = f.loadReferenceFriendDeleteHTTP(h, s, &wapReferenceFriendDeleteHTTPHooks{
						Load: func(_ *auth.WAPReferenceFriendDeleteState, _ auth.WAPHomepageSteps, p auth.WAPReferenceFriendDeletePageSteps) error {
							seed(s.WAPLoadBodyState)
							p.Delete = func(int64, int64, int64, bool) error { t.Fatal("guest reached DELETE"); return nil }
							return auth.LoadWAPReferenceFriendDeletePage(s, p)
						},
						Render: func(*auth.WAPReferenceFriendDeleteState, render.WAPReferenceFriendDeleteRenderSteps) (bool, error) {
							t.Fatal("guest reached renderer")
							return false, nil
						},
					})
				} else {
					s := auth.NewWAPReferenceFriendModifyState(x("saved"))
					err = f.loadReferenceFriendModifyHTTP(h, s, &wapReferenceFriendModifyHTTPHooks{
						Load: func(_ *auth.WAPReferenceFriendModifyState, _ auth.WAPHomepageSteps, p auth.WAPReferenceFriendModifyPageSteps) error {
							seed(s.WAPLoadBodyState)
							p.Request.NewFriends = func(legacy.Text) (any, error) { t.Fatal("guest reached BLL"); return nil, nil }
							return auth.LoadWAPReferenceFriendModifyPage(s, p)
						},
						Render: func(*auth.WAPReferenceFriendModifyState, render.WAPReferenceFriendModifyRenderSteps) (bool, error) {
							t.Fatal("guest reached renderer")
							return false, nil
						},
					})
				}
				origin := "query"
				if strings.Contains(form, "source%3dform") {
					origin = "form"
				}
				want := "http://127.0.0.1:8080/waplogin.aspx?siteid=1000&classid=0&backurl=myfile.aspx%3fsiteid%3d1000%26source%3d" + origin
				if err != nil || !h.ended || w.Code != 302 || w.Header().Get("Location") != want {
					t.Fatal(err, h.ended, w.Code, w.Header())
				}
				bookListLifecycleLocked(t, f.Sessions, false)
			})
		}
	}
}

func TestWAPReferenceFriendWriteClosedBaseDoesNotReachDerivedPages(t *testing.T) {
	for _, kind := range []string{"delete", "modify"} {
		f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil), WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")}}
		h, w := friendWriteTestHTTP("GET", "/bbs/friendlist_del.aspx", "siteid=1000", "")
		x := legacy.TextFromString
		var err error
		if kind == "delete" {
			err = f.loadReferenceFriendDeleteHTTP(h, auth.NewWAPReferenceFriendDeleteState(x("saved")), nil)
		} else {
			err = f.loadReferenceFriendModifyHTTP(h, auth.NewWAPReferenceFriendModifyState(x("saved")), nil)
		}
		if err != nil || !h.ended || w.Body.String() != "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>closed</body></html>" {
			t.Fatal(kind, err, w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPReferenceFriendWriteConstructorAndNullFrames(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	for _, serve := range []func(*gin.Context) error{f.ServeWAPReferenceFriendDelete, f.ServeWAPReferenceFriendModify} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		if err := serve(c); !errors.Is(err, auth.ErrWAPReferenceFriendListPending) || generated != 0 || w.Body.Len() != 0 {
			t.Fatal("configuration did not precede request/session", err)
		}
	}
	for _, s := range []*auth.WAPReferenceFriendDeleteState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadReferenceFriendDeleteHTTP(nil, s, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	for _, s := range []*auth.WAPReferenceFriendModifyState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadReferenceFriendModifyHTTP(nil, s, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}

func friendWriteTestTokenRequest(token, queryToken string) *WAPHomepageHTTP {
	h, _ := friendWriteTestHTTP("POST", "/bbs/friendlist_del.aspx", url.Values{"actiontoken": {queryToken}}.Encode(), url.Values{"actiontoken": {token}}.Encode())
	return h
}

func friendWriteTestInvalidToken(token legacy.Text) string {
	bad := slices.Clone(token)
	if bad[0] == '0' {
		bad[0] = '1'
	} else {
		bad[0] = '0'
	}
	return bad.String()
}

func TestWAPReferenceFriendWriteTokensRealSessionObjectsAndReset(t *testing.T) {
	for _, kind := range []string{"delete", "modify"} {
		t.Run(kind, func(t *testing.T) {
			x := legacy.TextFromString
			store := bookListLifecycleSession(t, nil)
			session, _, err := store.Open(nil)
			if err != nil {
				t.Fatal(err)
			}
			unlock := session.LockRequest()
			defer unlock()
			f := LegacyFlow{Sessions: store}
			h, _ := friendWriteTestHTTP("GET", "/bbs/friendlist_del.aspx", "", "")
			d := auth.NewWAPReferenceFriendDeleteState(x("saved"))
			m := auth.NewWAPReferenceFriendModifyState(x("saved"))
			for _, s := range []*auth.WAPLoadBodyState{d.WAPLoadBodyState, m.WAPLoadBodyState} {
				s.SiteID, s.ClassID, s.UserID = x("1000"), x("9"), x("42")
			}
			d.ID, d.FriendType, m.ID = x("11"), x("2"), x("11")
			namespace := x("bbs_friend_delete")
			object := auth.WAPReferenceFriendDeleteObject(d, x("godel"))
			getter := func() (legacy.Text, error) {
				return f.bindReferenceFriendDeleteRender(context.Background(), d, h, auth.WAPHomepageSteps{}, session).GetDeleteActionToken(x("godel"))
			}
			if kind == "modify" {
				namespace, object = x("bbs_friend_modify"), auth.WAPReferenceFriendModifyObject(m)
				getter = func() (legacy.Text, error) {
					return f.bindReferenceFriendModifyRender(context.Background(), m, h, auth.WAPHomepageSteps{}, session).GetModifyActionToken()
				}
			}
			token, err := getter()
			if err != nil || len(token) != 32 {
				t.Fatal(token, err)
			}
			id := session.ID()
			reopened, emit, err := store.Open(&id)
			if err != nil || emit {
				t.Fatal("same cookie/session not reused", err, emit)
			}
			stored, found := reopened.GetText(auth.WAPReferenceActionTokenKey(namespace, object).String())
			if !found || !slices.Equal(stored, token) {
				t.Fatal("renderer token not saved in reopened request session")
			}
			methods := bindReferenceFriendWriteMethods(friendWriteTestTokenRequest(token.String(), "wrong-query"), reopened, auth.WAPReferenceFriendListPageSteps{})
			if valid, err := methods.ValidToken(namespace, object); err != nil || !valid {
				t.Fatal("POST/form token rejected", valid, err)
			}
			objects := []legacy.Text{x("11:2:1001:9"), x("12:2:1000:9")}
			if kind == "delete" {
				objects = []legacy.Text{x("godelall:11:2:1000:9"), x("godel:12:2:1000:9"), x("godel:11:1:1000:9"), x("godel:11:2:1001:9"), x("godel:11:2:1000:8")}
			} else {
				objects = []legacy.Text{x("12:1000:42:9"), x("11:1001:42:9"), x("11:1000:43:9"), x("11:1000:42:8")}
			}
			for _, other := range objects {
				if valid, err := methods.ValidToken(namespace, other); err != nil || valid {
					t.Fatal("wrong object admitted", other, valid, err)
				}
			}
			if valid, err := methods.ValidToken(x("bbs_friend_add"), object); err != nil || valid {
				t.Fatal("wrong namespace admitted", valid, err)
			}
			otherID := "bbbbbbbbbbbbbbbbbbbbbbbb"
			otherSession, _, err := store.Open(&otherID)
			if err != nil {
				t.Fatal(err)
			}
			other := bindReferenceFriendWriteMethods(friendWriteTestTokenRequest(token.String(), ""), otherSession, auth.WAPReferenceFriendListPageSteps{})
			if valid, err := other.ValidToken(namespace, object); err != nil || valid {
				t.Fatal("another session admitted token", valid, err)
			}
			if err := methods.ResetToken(namespace, object); err != nil {
				t.Fatal(err)
			}
			if valid, err := methods.ValidToken(namespace, object); err != nil || valid {
				t.Fatal("replayed token admitted", valid, err)
			}
			fresh, err := getter()
			if err != nil || len(fresh) != 32 || slices.Equal(token, fresh) {
				t.Fatal("reset did not rotate token", fresh, err)
			}
			freshMethods := bindReferenceFriendWriteMethods(friendWriteTestTokenRequest(fresh.String(), ""), reopened, auth.WAPReferenceFriendListPageSteps{})
			if valid, err := freshMethods.ValidToken(namespace, object); err != nil || !valid {
				t.Fatal("new token rejected", valid, err)
			}
		})
	}
}

func TestWAPReferenceFriendWritePostAndTokenFormPriority(t *testing.T) {
	x := legacy.TextFromString
	store := bookListLifecycleSession(t, nil)
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.LockRequest()()
	namespace, object := x("bbs_friend_delete"), x("godel:11:2:1000:9")
	token, err := auth.GetWAPReferenceActionToken(namespace, object, wapReferenceActionTokenSteps(session))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, form, query string
		valid             bool
	}{
		{"form wins", url.Values{"actiontoken": {token.String()}}.Encode(), "wrong", true},
		{"empty falls back", "actiontoken=", token.String(), true},
		{"missing falls back", "", token.String(), true},
		{"nonempty wrong wins", "actiontoken=wrong", token.String(), false},
		{"spaces win", "actiontoken=+", token.String(), false},
		{"duplicate", url.Values{"actiontoken": {token.String(), token.String()}}.Encode(), "", false},
		{"changed token", url.Values{"actiontoken": {friendWriteTestInvalidToken(token)}}.Encode(), "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := friendWriteTestHTTP("POST", "/bbs/friendlist_del.aspx", url.Values{"actiontoken": {tc.query}}.Encode(), tc.form)
			methods := bindReferenceFriendWriteMethods(h, session, auth.WAPReferenceFriendListPageSteps{})
			if valid, err := methods.ValidToken(namespace, object); err != nil || valid != tc.valid {
				t.Fatal(valid, err, tc.valid)
			}
		})
	}
	for _, method := range []string{"GET", "POST", "post", "PUT", "HEAD"} {
		h, _ := friendWriteTestHTTP(method, "/bbs/friendlist_del.aspx", "", "")
		methods := bindReferenceFriendWriteMethods(h, session, auth.WAPReferenceFriendListPageSteps{})
		if post, err := methods.IsPost(); err != nil || post != strings.EqualFold(method, "POST") {
			t.Fatal(method, post, err)
		}
	}
}
