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

func (f profileDispatchFlow) ServeWAPSmallTypeDel(c *gin.Context) error { return f.serve(c) }

func smallTypeDelHTTPState(t *testing.T) *auth.WAPSmallTypeDelState {
	t.Helper()
	s, err := auth.NewWAPSmallTypeDelState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-del"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = rightHTTPState(t).WAPLoadBodyState
	s.SelfAuthorization.Active = false
	return s
}

func TestWAPSmallTypeDelHTTPRawMethodsCaseAndPrefix(t *testing.T) {
	old := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(old)
	for _, path := range []string{"/bbs/smalltypelist_del.aspx", "/BBS/SmAlLtYpElIsT_DeL.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?id=103&action=del", strings.NewReader("id=9&action=godelall&page=posted"))
			calls := 0
			f := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, _ := io.ReadAll(c.Request.Body)
				if c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "id=103&action=del" || string(body) != "id=9&action=godelall&page=posted" {
					t.Fatal("raw Del request changed")
				}
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("del-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "del-prefix" {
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

func TestWAPSmallTypeDelHTTPSharedSessionLockedLazyBindings(t *testing.T) {
	generated, resolves, renders := 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager Del provider")
	}}}
	s := smallTypeDelHTTPState(t)
	h, w := bookAdminTransportHTTP()
	err := f.loadSmallTypeDelHTTPWithHooks(h, s, &wapSmallTypeDelHTTPHooks{
		Load: func(cur *auth.WAPSmallTypeDelState, base auth.WAPHomepageSteps, p auth.WAPSmallTypeDelPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || cur != s || resolves != 0 || p.QueryGet == nil || p.UpdateSQL == nil || p.IsCheckUserManager == nil || p.Int64Text == nil {
				t.Fatal("shared Del binding", err)
			}
			return nil
		}, Render: func(cur *auth.WAPSmallTypeDelState, p render.WAPSmallTypeDelRenderSteps) (bool, error) {
			renders++
			bookListLifecycleLocked(t, f.Sessions, true)
			if cur != s || p.Top == nil || p.Down == nil || p.URLEncode == nil || p.WEB == nil || p.End == nil {
				t.Fatal("Del renderer binding")
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("del-transport"))
		},
	})
	if err != nil || generated != 1 || resolves != 0 || renders != 1 || w.Body.String() != "del-transport" {
		t.Fatal(err, generated, resolves, renders, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPSmallTypeDelHTTPQueryOnlyFieldsBeforeGuestManager(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil)}
	s := smallTypeDelHTTPState(t)
	s.UserID = legacy.TextFromString("0")
	h, w := bookAdminTransportHTTP()
	var reads []string
	err := f.loadSmallTypeDelHTTPWithHooks(h, s, &wapSmallTypeDelHTTPHooks{Load: func(cur *auth.WAPSmallTypeDelState, _ auth.WAPHomepageSteps, p auth.WAPSmallTypeDelPageSteps) error {
		p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
			reads = append(reads, k.String())
			if k.String() != "action" {
				t.Fatal("Del query-only field read through combined collection")
			}
			return legacy.TextFromString("godel"), nil
		}
		p.QueryGet = func(k legacy.Text) (legacy.Text, error) {
			reads = append(reads, "query:"+k.String())
			if k.String() == "id" {
				return legacy.TextFromString("bad-id"), nil
			}
			return legacy.Text{}, nil
		}
		p.FormGet = func(k legacy.Text) (legacy.Text, error) {
			reads = append(reads, "form:"+k.String())
			if k.String() != "backurl" {
				t.Fatal("Del query-only field read from Form")
			}
			return legacy.Text{}, nil
		}
		p.UpdateSQL = func(any, legacy.Text) error { t.Fatal("guest Delete command"); return nil }
		return auth.LoadWAPSmallTypeDelPage(cur, p)
	}, Render: func(*auth.WAPSmallTypeDelState, render.WAPSmallTypeDelRenderSteps) (bool, error) {
		t.Fatal("guest Del confirmation")
		return false, nil
	}})
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=admin%2fbasesitemodifywml.aspx%3fsiteid%3d1000&sid=same-sid"
	if err != nil || w.Code != 302 || w.Header().Get("Location") != want || s.ID.String() != "0" || strings.Join(reads, ",") != "action,query:backurl,query:id,query:page,query:favtypeid,query:backurl,form:backurl" {
		t.Fatal(err, w.Code, w.Header(), reads, s.ID)
	}
}

func TestWAPSmallTypeDelHTTPPendingCannotReportDeletion(t *testing.T) {
	s := smallTypeDelHTTPState(t)
	s.ID = legacy.TextFromString("2147483648")
	s.BLL = &repository.WAPUserBLL{}
	h, _ := bookAdminTransportHTTP()
	p := (LegacyFlow{}).bindSmallTypeDelPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPSmallTypeDelPageSteps{})
	if smallTypeDeleteNormalFlowVerified {
		t.Fatal("Delete cannot roll out without applicable owned acceptance/developer privilege")
	}
	if err := auth.DeleteWAPSmallTypeList(s, p); !errors.Is(err, auth.ErrWAPSmallTypeListPending) || s.INFO.String() == "OK" {
		t.Fatal("pending Delete fabricated success", err, s.INFO)
	}
}

func TestWAPSmallTypeDelHTTPGoDelAllIsOnlyInfoWithNoCommand(t *testing.T) {
	s := smallTypeDelHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	p := (LegacyFlow{}).bindSmallTypeDelPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPSmallTypeDelPageSteps{})
	p.UpdateSQL = func(any, legacy.Text) error { t.Fatal("invented bulk Delete"); return nil }
	p.ParseInt64 = func(legacy.Text) (int64, error) { t.Fatal("godelall parsed Delete arguments"); return 0, nil }
	if err := auth.DeleteAllWAPSmallTypeList(s, p); err != nil || s.INFO.String() != "OK" {
		t.Fatal(err, s.INFO)
	}
}
