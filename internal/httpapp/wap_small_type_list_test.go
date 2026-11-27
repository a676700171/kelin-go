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

func (f profileDispatchFlow) ServeWAPSmallTypeList(c *gin.Context) error { return f.serve(c) }

func smallTypeHTTPState(t *testing.T) *auth.WAPSmallTypeListState {
	t.Helper()
	s, err := auth.NewWAPSmallTypeListState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-classification"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = rightHTTPState(t).WAPLoadBodyState
	s.SelfAuthorization.Active = false
	return s
}

func TestWAPSmallTypeListHTTPRawMethodsCaseAndPrefix(t *testing.T) {
	old := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(old)
	for _, path := range []string{"/bbs/smalltypelist.aspx", "/BBS/SmAlLtYpElIsT.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?backurl=a%2Bb&action=class", strings.NewReader("subjectname=raw%2B&ordernum=-3&action=goadd"))
			calls := 0
			f := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, _ := io.ReadAll(c.Request.Body)
				if c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "backurl=a%2Bb&action=class" || string(body) != "subjectname=raw%2B&ordernum=-3&action=goadd" {
					t.Fatal("raw classification transport changed")
				}
				c.Status(200)
				_, _ = c.Writer.WriteString("classification-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "classification-prefix" {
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

func TestWAPSmallTypeListHTTPSharedSessionLockedLazyRender(t *testing.T) {
	generated, resolves, renders := 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager DB")
	}}}
	s := smallTypeHTTPState(t)
	h, w := bookAdminTransportHTTP()
	err := f.loadSmallTypeListHTTPWithHooks(h, s, &wapSmallTypeListHTTPHooks{
		Load: func(cur *auth.WAPSmallTypeListState, base auth.WAPHomepageSteps, p auth.WAPSmallTypeListPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || cur != s || resolves != 0 || p.NewBLL == nil || p.Add == nil || p.GetList == nil || p.QueryGet == nil || p.FormGet == nil || p.URLDecode == nil || p.URLtoWAP == nil || p.IsCheckUserManager == nil {
				t.Fatal("shared classification bindings", err)
			}
			return nil
		}, Render: func(cur *auth.WAPSmallTypeListState, p render.WAPSmallTypeListRenderSteps) (bool, error) {
			renders++
			bookListLifecycleLocked(t, f.Sessions, true)
			if cur != s || p.Top == nil || p.Down == nil || p.ShowImg == nil || p.URLEncode == nil {
				t.Fatal("classification renderer")
			}
			img, err := p.ShowImg(legacy.TextFromString("HTTP://X/ICON.PNG"))
			if err != nil || img.String() != `<img src="http://x/icon.png" alt="load..."/>` {
				t.Fatal(img, err)
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("classification-transport"))
		},
	})
	if err != nil || generated != 1 || resolves != 0 || renders != 1 || w.Body.String() != "classification-transport" {
		t.Fatal(err, generated, resolves, renders, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPSmallTypeListHTTPActionBackURLBeforeGuestManager(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil)}
	s := smallTypeHTTPState(t)
	s.UserID = legacy.TextFromString("0")
	h, w := bookAdminTransportHTTP()
	var reads []string
	err := f.loadSmallTypeListHTTPWithHooks(h, s, &wapSmallTypeListHTTPHooks{Load: func(cur *auth.WAPSmallTypeListState, _ auth.WAPHomepageSteps, p auth.WAPSmallTypeListPageSteps) error {
		p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
			reads = append(reads, k.String())
			if k.String() != "action" {
				t.Fatal("guest Add field read")
			}
			return legacy.TextFromString("goadd"), nil
		}
		p.QueryGet = func(k legacy.Text) (legacy.Text, error) {
			reads = append(reads, "query:"+k.String())
			return legacy.Text{}, nil
		}
		p.FormGet = func(k legacy.Text) (legacy.Text, error) {
			reads = append(reads, "form:"+k.String())
			return legacy.Text{}, nil
		}
		p.NewBLL = func(legacy.Text) (any, error) { t.Fatal("guest classification provider"); return nil, nil }
		return auth.LoadWAPSmallTypeListPage(cur, p)
	}, Render: func(*auth.WAPSmallTypeListState, render.WAPSmallTypeListRenderSteps) (bool, error) {
		t.Fatal("guest classification form")
		return false, nil
	}})
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=admin%2fbasesitemodifywml.aspx%3fsiteid%3d1000&sid=same-sid"
	if err != nil || w.Code != 302 || w.Header().Get("Location") != want || strings.Join(reads, ",") != "action,query:backurl,form:backurl" || s.Action.String() != "goadd" {
		t.Fatal(err, w.Code, w.Header(), reads)
	}
}

func TestWAPSmallTypeListHTTPNoDerivedFeatureGateAndPendingCannotAddOK(t *testing.T) {
	f := LegacyFlow{Culture: bookReNLSHTTP(t)}
	s := smallTypeHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	p := f.bindSmallTypeListPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPSmallTypeListPageSteps{
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			switch k.String() {
			case "action":
				return legacy.TextFromString("goadd"), nil
			case "subjectname":
				return legacy.TextFromString(" raw "), nil
			default:
				return legacy.TextFromString("-7"), nil
			}
		},
		IsCheckUserManager: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return nil },
		QueryGet:           func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("a.aspx?x=1"), nil },
		NewBLL:             func(legacy.Text) (any, error) { return &struct{}{}, nil },
	})
	if err := auth.LoadWAPSmallTypeListPage(s, p); !errors.Is(err, auth.ErrWAPSmallTypeListPending) || s.INFO.String() == "ADDOK" || s.SubjectName.String() != " raw " {
		t.Fatal(err, s.INFO, s.SubjectName)
	}
	s.Action = legacy.TextFromString("class")
	p.RequestValue = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("class"), nil }
	calls := 0
	p.GetList = func(_ any, size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPSmallTypeList, error) {
		calls++
		if size != 100 || index != 1 || total != 100 || direction != 0 || fields.String() != "*" || order.String() != "id" || where.String() != " siteid = 1000 and systype='card'" {
			t.Fatal("original list call")
		}
		return nil, nil
	}
	if err := auth.LoadWAPSmallTypeListPage(s, p); err != nil || calls != 1 || s.List != nil {
		t.Fatal(err, calls)
	}
}

func TestWAPSmallTypeAddHTTPAcceptedRolloutUsesSavedBLL(t *testing.T) {
	if !smallTypeAddNormalFlowVerified {
		t.Fatal("accepted normal classification save is disabled")
	}
	resolves := 0
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return &repository.WAPBLLConnection{}, nil
	}}}
	s := smallTypeHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	p := f.bindSmallTypeListPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPSmallTypeListPageSteps{})
	owner, err := p.NewBLL(s.InstanceName)
	if err != nil {
		t.Fatal(err)
	}
	// The enabled binding reaches the saved DAL's model boundary, not a fake OK.
	if _, err := p.Add(owner, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("accepted binding did not reach model-before-Open", err)
	}
	if _, err := p.Add(owner, &auth.WAPSmallTypeModel{}); !errors.Is(err, auth.ErrWAPSmallTypeListPending) || resolves != 1 || s.INFO.String() == "ADDOK" {
		t.Fatal("saved owner or missing-provider pending changed", err, resolves, s.INFO)
	}
}
