package httpapp

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f profileDispatchFlow) ServeWAPShareSite(c *gin.Context) error { return f.serve(c) }

func shareSiteHTTPState(t *testing.T) *auth.WAPShareSiteState {
	t.Helper()
	s, err := auth.NewWAPShareSiteState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-domain"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = rightHTTPState(t).WAPLoadBodyState
	s.UserID, s.User = legacy.TextFromString("0"), nil
	return s
}

func TestWAPShareSiteHTTPMethodsCaseAndPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/shareSite.aspx", "/BBS/ShArEsItE.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?x=%2526&x=two", strings.NewReader("x=form&action=anything"))
			calls := 0
			f := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "x=%2526&x=two" || string(body) != "x=form&action=anything" {
					t.Fatal(err)
				}
				c.Status(200)
				_, _ = c.Writer.WriteString("share-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "share-prefix" {
				t.Fatal(calls, w.Code, w.Body.String())
			}
			w = httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != 503 {
				t.Fatal(w.Code)
			}
		}
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodPut, path, nil))
		if w.Code != 404 {
			t.Fatal("invented method", w.Code)
		}
	}
}

func TestWAPShareSiteHTTPSharedSessionAndLazyBindings(t *testing.T) {
	resolves, renders, generated := 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager provider")
	}}}
	s := shareSiteHTTPState(t)
	h, w := bookAdminTransportHTTP()
	err := f.loadShareSiteHTTPWithHooks(h, s, &wapShareSiteHTTPHooks{
		Load: func(cur *auth.WAPShareSiteState, base auth.WAPHomepageSteps, p auth.WAPShareSitePageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || cur != s || resolves != 0 || p.Request == nil || p.NewBLL == nil || p.GetModelID == nil || p.Connection == nil || p.ExecuteDataset == nil || p.Dataset.Cell == nil || p.QueryURL == nil || p.URLEncode == nil {
				t.Fatal("shared lazy page", err)
			}
			return nil
		},
		Render: func(cur *auth.WAPShareSiteState, p render.WAPShareSiteRenderSteps) (bool, error) {
			renders++
			bookListLifecycleLocked(t, f.Sessions, true)
			if cur != s || p.Response == nil || p.Top == nil || p.Down == nil || p.VS == nil || p.DomainText == nil || p.SiteText == nil || p.Regular == nil || p.Int64Text == nil || p.CheckManager == nil {
				t.Fatal("incomplete render binding")
			}
			x := legacy.TextFromString
			if got, err := p.Regular(x("0|0|0|0|-9223372036854775808"), 4); err != nil || got != -9223372036854775808 {
				t.Fatal(got, err)
			}
			if got, err := p.Regular(nil, 4); err != nil || got != 0 {
				t.Fatal(got, err)
			}
			if _, err := p.DomainText((*auth.WAPAdminDomainModel)(nil)); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
			if got, err := p.CheckManager(x("|00|01|"), x("")); err != nil || got {
				t.Fatal("guest manager button", got, err)
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(x("share-transport"))
		},
	})
	if err != nil || resolves != 0 || renders != 1 || generated != 1 || w.Body.String() != "share-transport" {
		t.Fatal(err, resolves, renders, generated, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPShareSiteHTTPClosedBaseAndPendingStorage(t *testing.T) {
	f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil), WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")}}
	h, w := bookAdminTransportHTTP()
	s, err := auth.NewWAPShareSiteState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	err = f.loadShareSiteHTTPWithHooks(h, s, &wapShareSiteHTTPHooks{Render: func(*auth.WAPShareSiteState, render.WAPShareSiteRenderSteps) (bool, error) {
		t.Fatal("closed base rendered share page")
		return false, nil
	}})
	if err != nil || !h.ended || w.Code != 200 || !strings.Contains(w.Body.String(), "closed") {
		t.Fatal(err, h.ended, w.Code, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
	for _, invalid := range []*auth.WAPShareSiteState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadShareSiteHTTPWithHooks(nil, invalid, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	s = shareSiteHTTPState(t)
	p := (LegacyFlow{}).bindShareSitePage(t.Context(), s, h)
	if _, err := p.NewBLL(s.InstanceName); !errors.Is(err, repository.ErrWAPDomainStoragePending) {
		t.Fatal(err)
	}
	if _, err := p.Connection(); !errors.Is(err, auth.ErrWAPShareSitePending) {
		t.Fatal(err)
	}
	if _, err := p.ExecuteDataset(struct{}{}, 1, legacy.Text{}); !errors.Is(err, auth.ErrWAPShareSitePending) {
		t.Fatal(err)
	}
}

func TestWAPShareSiteHTTPGuestRealPageAndTemplate(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		t.Run(ver, func(t *testing.T) {
			x := legacy.TextFromString
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil)}
			s := shareSiteHTTPState(t)
			s.Ver = x(ver)
			s.Site = &auth.WAPUserModel{MoneyRegular: x("0|0|0|0|17"), LvlRegular: x("0|0|0|0|-5"), SiteMoneyName: x("coin<&")}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "http://raw.test:81/bbs/shareSite.aspx?siteid=1000&x=q%2526", strings.NewReader("x=form&action=edit"))
			c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			err := f.loadShareSiteHTTPWithHooks(h, s, &wapShareSiteHTTPHooks{
				Load: func(cur *auth.WAPShareSiteState, _ auth.WAPHomepageSteps, p auth.WAPShareSitePageSteps) error {
					owner, connection := &struct{}{}, &struct{}{}
					p.NewBLL = func(v legacy.Text) (any, error) {
						if v.String() != "saved-domain" {
							t.Fatal(v)
						}
						return owner, nil
					}
					p.GetModelID = func(got any, id int64) (any, error) {
						if got != owner || id != 1 {
							t.Fatal(got, id)
						}
						return &auth.WAPAdminDomainModel{Domain: x("wap.www.raw.test")}, nil
					}
					p.Connection = func() (any, error) { return connection, nil }
					p.ExecuteDataset = func(got any, command int32, source legacy.Text) (any, error) {
						if got != connection || command != 1 || source.String() != "select userid  from wap_friends where siteid=1000 and  friendtype=5  and  frienduserid =0" {
							t.Fatal(got, command, source)
						}
						return auth.NewWAPCountDataset([]*auth.WAPCountRow{{Cells: map[string]any{"userid": &auth.WAPCountInt64{Value: 55}}}}), nil
					}
					return auth.LoadWAPShareSitePage(cur, p)
				},
				Render: func(cur *auth.WAPShareSiteState, p render.WAPShareSiteRenderSteps) (bool, error) {
					p.Top = func(_ legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
						if w != s.WML {
							t.Fatal("frame changed")
						}
						return x("TOP"), nil
					}
					p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return x("DOWN"), nil }
					p.VS = func(*auth.WAPWMLContext) (legacy.Text, error) { return x("VS"), nil }
					return render.RenderWAPShareSite(cur, p)
				},
			})
			if err != nil || w.Code != 200 || s.User != nil || s.UserID.String() != "0" {
				t.Fatal(err, w.Code, s.UserID)
			}
			body := w.Body.String()
			for _, want := range []string{"http://raw.test:81/t.aspx?id=1000_0", "http://0.zone.raw.test", "friendtype=5", "&amp;touserid=55", "myfile.aspx?sid=same-sid", "VS", "DOWN"} {
				if !strings.Contains(body, want) {
					t.Fatal(want, body)
				}
			}
			// Original GetUrlQueryString appends decoded Form values after
			// QueryString.ToString before the outer HttpUtility.UrlEncode.
			wantBack := "bbs%2fsharesite.aspx%3fsiteid%3d1000%26amp%3bx%3dq%252526%26amp%3bx%3dform%26amp%3baction%3dedit"
			wantReferrer := "<a href=\"http://raw.test:81/bbs/userinfo.aspx?siteid=1000&amp;touserid=55&amp;backurl=" + wantBack + "&amp;sid=same-sid\">55</a>"
			if strings.Contains(body, "tjlist.aspx") || s.WhoTelMe.String() != wantReferrer {
				t.Fatal("manager button or original query/form URL changed", s.WhoTelMe.String())
			}
			money := "17\u4e2a\u5e01"
			if ver != "1" {
				money = "17\u4e2acoin<&"
			}
			if !strings.Contains(body, money) || !strings.Contains(body, "-5\u4e2a\u7ecf\u9a8c") {
				t.Fatal(body)
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}
