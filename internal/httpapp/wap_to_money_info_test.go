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

func (f profileDispatchFlow) ServeWAPToMoneyInfo(c *gin.Context) error { return f.serve(c) }

func toMoneyInfoHTTPState(t *testing.T) *auth.WAPToMoneyInfoState {
	t.Helper()
	s := auth.NewWAPToMoneyInfoState()
	s.WAPLoadBodyState = rightHTTPState(t).WAPLoadBodyState
	s.SelfAuthorization.Active = false
	s.User, s.UserID = nil, legacy.TextFromString("0")
	return s
}

func TestWAPToMoneyInfoHTTPRawMethodsCaseAndPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/toMoneyInfo.aspx", "/BBS/ToMoNeYiNfO.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?backurl=q%2526raw&backurl=second", strings.NewReader("backurl=form%2526raw&action=add"))
			calls := 0
			f := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "backurl=q%2526raw&backurl=second" || string(body) != "backurl=form%2526raw&action=add" {
					t.Fatal("raw money info request changed", err)
				}
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("money-info-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "money-info-prefix" {
				t.Fatal(calls, w.Code, w.Body.String())
			}
			w = httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != 503 {
				t.Fatal("unbound route status", w.Code)
			}
		}
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodPut, path, nil))
		if w.Code != 404 {
			t.Fatal("invented page method", w.Code)
		}
	}
}

func TestWAPToMoneyInfoHTTPSharedSessionLazyBindingsAndClosedBase(t *testing.T) {
	t.Run("shared-lazy-bindings", func(t *testing.T) {
		generated, resolves, renders := 0, 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("eager money info provider")
		}}}
		s := toMoneyInfoHTTPState(t)
		h, w := bookAdminTransportHTTP()
		err := f.loadToMoneyInfoHTTPWithHooks(h, s, &wapToMoneyInfoHTTPHooks{
			Load: func(cur *auth.WAPToMoneyInfoState, base auth.WAPHomepageSteps, p auth.WAPToMoneyInfoPageSteps) error {
				bookListLifecycleLocked(t, f.Sessions, true)
				a, err := base.Input.SID.Session()
				if err != nil {
					return err
				}
				b, err := base.Completion.Tail.Session()
				if err != nil || a != b || cur != s || resolves != 0 || p.Query == nil || p.Form == nil || p.URLDecode == nil || p.URLToWAP == nil || base.Body.User.UserText == nil {
					t.Fatal("money info shared frame or lazy page binding", err)
				}
				return nil
			},
			Render: func(cur *auth.WAPToMoneyInfoState, p render.WAPToMoneyInfoRenderSteps) (bool, error) {
				renders++
				bookListLifecycleLocked(t, f.Sessions, true)
				if cur != s || p.Top == nil || p.Down == nil || p.WEB == nil || p.End == nil || p.Clear == nil || p.VS == nil || p.Convert == nil || p.Int64Text == nil || p.SiteText == nil || p.Regular == nil || p.URLEncode == nil {
					t.Fatal("money info renderer binding")
				}
				for _, tc := range []struct {
					input legacy.Text
					key   int32
					want  int64
				}{{legacy.TextFromString(" +0007 |-2|bad|9223372036854775808|-9223372036854775808"), 0, 7}, {legacy.TextFromString("7|-2"), 1, -2}, {legacy.TextFromString("7|bad"), 1, 0}, {legacy.TextFromString("9223372036854775808"), 0, 0}, {legacy.TextFromString("-9223372036854775808"), 0, -9223372036854775808}, {nil, 0, 0}, {legacy.TextFromString("7"), -1, 0}, {legacy.TextFromString("7"), 2, 0}} {
					got, err := p.Regular(tc.input, tc.key)
					if err != nil || got != tc.want {
						t.Fatal("bound getLvLRegular behavior", tc, got, err)
					}
				}
				write, err := p.Response()
				if err != nil {
					return false, err
				}
				return false, write(legacy.TextFromString("money-info-transport"))
			},
		})
		if err != nil || generated != 1 || resolves != 0 || renders != 1 || w.Body.String() != "money-info-transport" {
			t.Fatal(err, generated, resolves, renders, w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	})
	t.Run("closed-base", func(t *testing.T) {
		f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil), WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")}}
		h, w := bookAdminTransportHTTP()
		s := auth.NewWAPToMoneyInfoState()
		err := f.loadToMoneyInfoHTTPWithHooks(h, s, &wapToMoneyInfoHTTPHooks{Render: func(*auth.WAPToMoneyInfoState, render.WAPToMoneyInfoRenderSteps) (bool, error) {
			t.Fatal("shared Response.End reached money info renderer")
			return false, nil
		}})
		if err != nil || !h.ended || w.Code != 200 || w.Body.String() != "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>closed</body></html>" || s.BackURL == nil || len(s.BackURL) != 0 {
			t.Fatal("shared base output or page cutoff changed", err, h.ended, w.Body.String(), s.BackURL)
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	})
	for _, invalid := range []*auth.WAPToMoneyInfoState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadToMoneyInfoHTTPWithHooks(nil, invalid, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("invalid page entered HTTP session", err)
		}
	}
}

func TestWAPToMoneyInfoHTTPRealCollectionsDecodeAndRender(t *testing.T) {
	for _, tc := range []struct {
		name, query, form, want string
	}{
		{"query-priority-and-repeat", "backurl=q%2526a%252Bb%2Bc&BACKURL=second%2526z", "backurl=ignored&action=add", "q&amp;a+b c,second&amp;z"},
		{"form-repeat", "", "BACKURL=one%2526a&backurl=two%252Bb&action=add", "one&amp;a,two+b"},
		{"empty-query-fallback", "backurl=", "backurl=form%2526value", "form&amp;value"},
		{"repeated-empty-query", "backurl=&BACKURL=", "backurl=ignored", ","},
		{"space-query", "backurl=%20", "backurl=ignored", " "},
		{"missing-default", "", "", "myfile.aspx?siteid=1000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := legacy.TextFromString
			resolves := 0
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("read-only rules page acquired derived BLL")
			}}}
			s := toMoneyInfoHTTPState(t)
			s.Ver = x("1")
			s.Site = &auth.WAPUserModel{SiteMoneyName: x("<raw-coin>"), MoneyRegular: x(" +0007 |-2|bad|9223372036854775808|-9223372036854775808")}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "http://wap.site.test/bbs/toMoneyInfo.aspx?"+tc.query, strings.NewReader(tc.form))
			c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			err := f.loadToMoneyInfoHTTPWithHooks(h, s, &wapToMoneyInfoHTTPHooks{
				Load: func(cur *auth.WAPToMoneyInfoState, _ auth.WAPHomepageSteps, p auth.WAPToMoneyInfoPageSteps) error {
					return auth.LoadWAPToMoneyInfoPage(cur, p)
				},
				Render: func(cur *auth.WAPToMoneyInfoState, p render.WAPToMoneyInfoRenderSteps) (bool, error) {
					bookListLifecycleLocked(t, f.Sessions, true)
					// Only surrounding chrome is controlled; transport, SiteText,
					// Regular, number formatting and URL encoding stay bound.
					p.Top = func(_ legacy.Text, frame *auth.WAPWMLContext) (legacy.Text, error) {
						if frame != s.WML {
							t.Fatal("renderer lost shared WML frame")
						}
						return x("TOP"), nil
					}
					p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return x("DOWN"), nil }
					p.VS = func(*auth.WAPWMLContext) (legacy.Text, error) { return x("VS"), nil }
					return render.RenderWAPToMoneyInfo(cur, p)
				},
			})
			if err != nil || resolves != 0 || s.BackURL.String() != tc.want || s.User != nil || w.Code != 200 {
				t.Fatal("collection order, decoding, or guest page changed", err, resolves, s.BackURL, w.Code)
			}
			body := w.Body.String()
			for _, want := range []string{"TOP<p>", "<b><raw-coin>\u83b7\u53d6\u6216\u6d88\u8d39:</b>", "\u53d1\u8d34\u5956\u52b1\u6570:7\u4e2a", "\u56de\u8d34\u5956\u52b1\u6570:-2\u4e2a", "\u52a0\u7cbe\u5956\u52b1\u6570:0\u4e2a", "\u7f6e\u9876\u5956\u52b1\u6570:0\u4e2a", "\u63a8\u8350\u5956\u52b1:-9223372036854775808\u4e2a", "&amp;backurl=" + legacy.URLEncode(x(tc.want)) + "&amp;sid=same-sid", "http://wap.site.test/" + tc.want + "&amp;sid=same-sid", "VS</p>DOWN\r\n\r\n\r\n"} {
				if !strings.Contains(body, want) {
					t.Fatal("actual renderer/bound dependency output missing", want, body)
				}
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}
