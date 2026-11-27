package httpapp

import (
	"context"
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

func (f profileDispatchFlow) ServeWAPToGroupInfo(c *gin.Context) error { return f.serve(c) }

func toGroupInfoHTTPState(t *testing.T) *auth.WAPToGroupInfoState {
	t.Helper()
	s, err := auth.NewWAPToGroupInfoState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-info"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = rightHTTPState(t).WAPLoadBodyState
	s.SelfAuthorization.Active = false
	return s
}

func TestWAPToGroupInfoHTTPRawMethodsCaseAndPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/toGroupInfo.aspx", "/BBS/ToGrOuPiNfO.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?backurl=q%2526raw&backurl=second", strings.NewReader("backurl=form%2526raw&action=add"))
			calls := 0
			f := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, _ := io.ReadAll(c.Request.Body)
				if c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "backurl=q%2526raw&backurl=second" || string(body) != "backurl=form%2526raw&action=add" {
					t.Fatal("raw group info request changed")
				}
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("info-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "info-prefix" {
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
			t.Fatal(w.Code)
		}
	}
}

func TestWAPToGroupInfoHTTPSharedSessionAndLazyBindings(t *testing.T) {
	generated, resolves, renders := 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager group info provider")
	}}}
	s := toGroupInfoHTTPState(t)
	h, w := bookAdminTransportHTTP()
	err := f.loadToGroupInfoHTTPWithHooks(h, s, &wapToGroupInfoHTTPHooks{
		Load: func(cur *auth.WAPToGroupInfoState, base auth.WAPHomepageSteps, p auth.WAPToGroupInfoPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || cur != s || resolves != 0 || p.Query == nil || p.Form == nil || p.URLDecode == nil || p.URLToWAP == nil || p.NewSmallTypeBLL == nil || p.GetSmallTypes == nil || p.ExceptionText == nil || p.ErrorToString == nil || p.IsPending == nil {
				t.Fatal("group info shared/lazy binding", err)
			}
			return nil
		},
		Render: func(cur *auth.WAPToGroupInfoState, p render.WAPToGroupInfoRenderSteps) (bool, error) {
			renders++
			bookListLifecycleLocked(t, f.Sessions, true)
			if cur != s || p.Top == nil || p.Down == nil || p.WEB == nil || p.End == nil || p.ShowImg == nil || p.Int64Text == nil || p.MyID == nil || p.Manager == nil || p.UserDate == nil || p.IDEndTime == nil || p.URLEncode == nil {
				t.Fatal("group info renderer binding")
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("group-info-transport"))
		},
	})
	if err != nil || generated != 1 || resolves != 0 || renders != 1 || w.Body.String() != "group-info-transport" {
		t.Fatal(err, generated, resolves, renders, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPToGroupInfoHTTPGuestListAndPendingStayDistinct(t *testing.T) {
	for _, pending := range []bool{false, true} {
		resolves, renders, lists := 0, 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return &repository.WAPBLLConnection{}, nil
		}}}
		s := toGroupInfoHTTPState(t)
		s.User, s.UserID = nil, legacy.TextFromString("0")
		h, w := bookAdminTransportHTTP()
		err := f.loadToGroupInfoHTTPWithHooks(h, s, &wapToGroupInfoHTTPHooks{
			Load: func(cur *auth.WAPToGroupInfoState, _ auth.WAPHomepageSteps, p auth.WAPToGroupInfoPageSteps) error {
				p.Query = func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil }
				p.Form = func(legacy.Text) (legacy.Text, error) { return nil, nil }
				if !pending {
					p.NewSmallTypeBLL = func(legacy.Text) (any, error) { return "saved-info", nil }
					p.GetSmallTypes = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPSmallTypeList, error) {
						lists++
						if owner != "saved-info" || size != 100 || page != 1 || total != 100 || direction != 0 || !strings.HasSuffix(where.String(), " and systype='card'") || fields.String() != "*" || order.String() != "id" {
							t.Fatal("original saved first100 card list changed")
						}
						return nil, nil
					}
				}
				return auth.LoadWAPToGroupInfoPage(cur, p)
			},
			Render: func(*auth.WAPToGroupInfoState, render.WAPToGroupInfoRenderSteps) (bool, error) {
				renders++
				return false, h.Write(legacy.TextFromString("controlled-guest-info"))
			},
		})
		if pending {
			if !errors.Is(err, auth.ErrWAPSmallTypeListPending) || resolves != 1 || renders != 0 || w.Body.Len() != 0 || s.ERROR.String() != "" {
				t.Fatal("pending storage fabricated an empty page", err, resolves, renders, w.Body.String())
			}
		} else if err != nil || resolves != 0 || lists != 1 || renders != 1 || w.Body.String() != "controlled-guest-info" {
			t.Fatal("derived manager/login gate preempted list", err, resolves, lists, renders)
		}
	}
}

func TestWAPToGroupInfoHTTPConstructorAndReceiverBoundaries(t *testing.T) {
	f := WAPHomepageRuntime{}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/bbs/toGroupInfo.aspx", nil)
	if err := f.ServeWAPToGroupInfo(c); !errors.Is(err, auth.ErrWAPToGroupInfoPending) || w.Body.Len() != 0 {
		t.Fatal(err, w.Body.String())
	}
	if err := f.loadToGroupInfoHTTPWithHooks(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	p := f.bindToGroupInfoPage(context.Background(), nil, nil, auth.WAPToGroupInfoPageSteps{})
	for _, owner := range []any{nil, "wrong receiver", (*repository.WAPSmallTypeBLL)(nil)} {
		_, err := p.GetSmallTypes(owner, 100, 1, nil, nil, nil, 100, 0)
		if err == nil {
			t.Fatal("invalid saved receiver accepted", owner)
		}
	}
}
