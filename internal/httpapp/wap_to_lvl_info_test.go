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

func (f profileDispatchFlow) ServeWAPToLvlInfo(c *gin.Context) error { return f.serve(c) }

func toLvlInfoHTTPState(t *testing.T) *auth.WAPToLvlInfoState {
	t.Helper()
	s := auth.NewWAPToLvlInfoState()
	s.WAPLoadBodyState = rightHTTPState(t).WAPLoadBodyState
	s.SelfAuthorization.Active = false
	s.User, s.UserID = nil, legacy.TextFromString("0")
	return s
}

func TestWAPToLvlInfoHTTPRawMethodsCaseAndPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/toLvlInfo.aspx", "/BBS/ToLvLiNfO.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?backurl=q%2526raw&backurl=second", strings.NewReader("backurl=form%2526raw&action=add"))
			calls := 0
			f := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "backurl=q%2526raw&backurl=second" || string(body) != "backurl=form%2526raw&action=add" {
					t.Fatal("raw level info request changed", err)
				}
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("level-info-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "level-info-prefix" {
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

func TestWAPToLvlInfoHTTPSharedSessionLazyBindingsAndClosedBase(t *testing.T) {
	t.Run("shared-lazy-bindings", func(t *testing.T) {
		generated, resolves, renders := 0, 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("eager level info provider")
		}}}
		s := toLvlInfoHTTPState(t)
		h, w := bookAdminTransportHTTP()
		err := f.loadToLvlInfoHTTPWithHooks(h, s, &wapToLvlInfoHTTPHooks{
			Load: func(cur *auth.WAPToLvlInfoState, base auth.WAPHomepageSteps, p auth.WAPToLvlInfoPageSteps) error {
				bookListLifecycleLocked(t, f.Sessions, true)
				a, err := base.Input.SID.Session()
				if err != nil {
					return err
				}
				b, err := base.Completion.Tail.Session()
				if err != nil || a != b || cur != s || resolves != 0 || p.Query == nil || p.Form == nil || p.URLDecode == nil || p.URLToWAP == nil || p.SiteText == nil || p.Regular == nil || base.Body.User.UserText == nil {
					t.Fatal("level info shared frame or lazy page binding", err)
				}
				return nil
			},
			Render: func(cur *auth.WAPToLvlInfoState, p render.WAPToLvlInfoRenderSteps) (bool, error) {
				renders++
				bookListLifecycleLocked(t, f.Sessions, true)
				if cur != s || p.Top == nil || p.Down == nil || p.WEB == nil || p.End == nil || p.Clear == nil || p.VS == nil || p.Convert == nil || p.ToInt32 == nil || p.SiteText == nil || p.CheckStrCount == nil || p.Format == nil || p.URLEncode == nil || p.Regular == nil || p.SiteDefault == nil || p.Int64Text == nil {
					t.Fatal("level info renderer binding")
				}
				x := legacy.TextFromString
				if got, err := p.Regular(x(strings.Repeat("0|", 10)+" -9223372036854775808 "), 10); err != nil || got != -9223372036854775808 {
					t.Fatal("bound original level regular", got, err)
				}
				if got, err := p.Regular(nil, 10); err != nil || got != 0 {
					t.Fatal("bound helper null fallback", got, err)
				}
				if got, err := p.Int64Text(-9223372036854775808); err != nil || got.String() != "-9223372036854775808" {
					t.Fatal("bound Int64 format", got, err)
				}
				if got, err := p.SiteDefault(x(strings.Repeat("|", 27)+"1"), 27); err != nil || got.String() != "1" {
					t.Fatal("bound Version slot27", got, err)
				}
				for _, tc := range []struct {
					input   legacy.Text
					want    int32
					wantErr error
				}{{nil, 0, nil}, {x(" +0007 "), 7, nil}, {x("-2147483648"), -2147483648, nil}, {x("2147483648"), 0, legacy.ErrCLROverflow}, {x("bad"), 0, legacy.ErrCLRFormat}, {x(""), 0, legacy.ErrCLRFormat}} {
					got, err := p.ToInt32(tc.input)
					if got != tc.want || !errors.Is(err, tc.wantErr) {
						t.Fatal("bound Convert.ToInt32 behavior", tc, got, err)
					}
				}
				if got, err := p.CheckStrCount(x("0|2|"), x("|")); err != nil || got != 2 {
					t.Fatal("bound delimiter counter", got, err)
				}
				if got, err := p.CheckStrCount(x("A\u00adb"), x("Ab")); err != nil || got != 1 {
					t.Fatal("counter lost original culture-sensitive comparison", got, err)
				}
				if got, err := p.Format(x("{{{0}}}:{1}"), []any{int32(-2147483648), x("<raw&text>")}); err != nil || got.String() != "{-2147483648}:<raw&text>" {
					t.Fatal("bound String.Format", got, err)
				}
				write, err := p.Response()
				if err != nil {
					return false, err
				}
				return false, write(legacy.TextFromString("level-info-transport"))
			},
		})
		if err != nil || generated != 1 || resolves != 0 || renders != 1 || w.Body.String() != "level-info-transport" {
			t.Fatal(err, generated, resolves, renders, w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	})
	t.Run("closed-base", func(t *testing.T) {
		f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil), WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")}}
		h, w := bookAdminTransportHTTP()
		s := auth.NewWAPToLvlInfoState()
		err := f.loadToLvlInfoHTTPWithHooks(h, s, &wapToLvlInfoHTTPHooks{Render: func(*auth.WAPToLvlInfoState, render.WAPToLvlInfoRenderSteps) (bool, error) {
			t.Fatal("shared Response.End reached level info renderer")
			return false, nil
		}})
		if err != nil || !h.ended || w.Code != 200 || w.Body.String() != "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>closed</body></html>" || s.BackURL == nil || len(s.BackURL) != 0 {
			t.Fatal("shared base output or page cutoff changed", err, h.ended, w.Body.String(), s.BackURL)
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	})
	for _, invalid := range []*auth.WAPToLvlInfoState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadToLvlInfoHTTPWithHooks(nil, invalid, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("invalid page entered HTTP session", err)
		}
	}
}

func TestWAPToLvlInfoHTTPRealCollectionsDecodeAndRender(t *testing.T) {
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
			s := toLvlInfoHTTPState(t)
			s.Ver = x("1")
			s.Site = &auth.WAPUserModel{LvlRegular: x("11|12|13|14|15|0|0|0|0|0|37"), LvlNumer: x(" +0000 |02|2147483647_A<&'|B|C_L1|L2|L3"), Version: x(strings.Repeat("|", 27) + "1"), SiteMoneyName: x("coin<&'")}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "http://wap.site.test/bbs/toLvlInfo.aspx?"+tc.query, strings.NewReader(tc.form))
			c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			err := f.loadToLvlInfoHTTPWithHooks(h, s, &wapToLvlInfoHTTPHooks{
				Load: func(cur *auth.WAPToLvlInfoState, _ auth.WAPHomepageSteps, p auth.WAPToLvlInfoPageSteps) error {
					if err := auth.LoadWAPToLvlInfoPage(cur, p); err != nil {
						return err
					}
					if cur.LvlMoney != 37 {
						t.Fatal("page did not bind Regular key10", cur.LvlMoney)
					}
					cur.Site.(*auth.WAPUserModel).LvlRegular = x("21|22|23|24|25|0|0|0|0|0|99")
					return nil
				},
				Render: func(cur *auth.WAPToLvlInfoState, p render.WAPToLvlInfoRenderSteps) (bool, error) {
					bookListLifecycleLocked(t, f.Sessions, true)
					// Only surrounding chrome is controlled; transport, SiteText,
					// culture counting, integer/composite formatting and URL encoding stay bound.
					p.Top = func(_ legacy.Text, frame *auth.WAPWMLContext) (legacy.Text, error) {
						if frame != s.WML {
							t.Fatal("renderer lost shared WML frame")
						}
						return x("TOP"), nil
					}
					p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return x("DOWN"), nil }
					p.VS = func(*auth.WAPWMLContext) (legacy.Text, error) { return x("VS"), nil }
					return render.RenderWAPToLvlInfo(cur, p)
				},
			})
			if err != nil || resolves != 0 || s.BackURL.String() != tc.want || s.User != nil || s.LvlMoney != 37 || w.Code != 200 {
				t.Fatal("collection order, decoding, or guest page changed", err, resolves, s.BackURL, w.Code)
			}
			body := w.Body.String()
			for _, want := range []string{"TOP<p>", "<b>\u7ecf\u9a8c\u83b7\u53d6:</b><br/>", "1.\u5728\u7ebf\u4e00\u5206\u949f\u589e\u52a037\u4e2a\u3002<br/>", "\u53d1\u8d34\u5956\u52b1\u6570:21\u4e2a<br/>", "\u63a8\u8350\u5956\u52b1:25\u4e2a<br/>", "<b>coin<&'-\u5934\u8854-\u7b49\u7ea7</b><br/>", "1-02:A<&':L1<br/>", "3-2147483647:B:L2<br/>", "-2147483648:C:L3<br/>", "&amp;backurl=" + legacy.URLEncode(x(tc.want)) + "&amp;sid=same-sid", "http://wap.site.test/" + tc.want + "&amp;sid=same-sid", "VS</p>DOWN\r\n\r\n\r\n"} {
				if !strings.Contains(body, want) {
					t.Fatal("actual renderer/bound dependency output missing", want, body)
				}
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

func TestWAPToLvlInfoHTTPMissingCultureRemainsPending(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	s := toLvlInfoHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	var counterErr error
	err := f.loadToLvlInfoHTTPWithHooks(h, s, &wapToLvlInfoHTTPHooks{
		Load: func(*auth.WAPToLvlInfoState, auth.WAPHomepageSteps, auth.WAPToLvlInfoPageSteps) error { return nil },
		Render: func(_ *auth.WAPToLvlInfoState, p render.WAPToLvlInfoRenderSteps) (bool, error) {
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.CheckStrCount == nil {
				t.Fatal("missing deferred counter binding")
			}
			count, err := p.CheckStrCount(legacy.TextFromString("0|2"), legacy.TextFromString("|"))
			if err == nil || count != 0 {
				t.Fatal("missing culture silently used ordinal counting", count, err)
			}
			counterErr = err
			return false, err
		},
	})
	if counterErr == nil || !errors.Is(err, counterErr) {
		t.Fatal("pending culture disappeared across HTTP binding", err, counterErr)
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}
