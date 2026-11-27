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
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f profileDispatchFlow) ServeWAPMessageListAdd(c *gin.Context) error { return f.serve(c) }
func (f profileDispatchFlow) ServeWAPMessageListDel(c *gin.Context) error { return f.serve(c) }

func TestWAPPrivateMessageComposeRouterRawGetPostAndCase(t *testing.T) {
	old := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(old)
	for _, page := range []string{"/bbs/messagelist_add.aspx", "/bbs/messagelist_del.aspx"} {
		for _, path := range []string{page, strings.ToUpper(page)} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				r := httptest.NewRequest(method, path+"?id=7&backurl=%252f", strings.NewReader("action=gomod&content=raw"))
				calls := 0
				flow := profileDispatchFlow{serve: func(c *gin.Context) error {
					calls++
					body, _ := io.ReadAll(c.Request.Body)
					if c.Request != r || r.URL.Path != path || r.URL.RawQuery != "id=7&backurl=%252f" || string(body) != "action=gomod&content=raw" {
						t.Fatal("raw method/query/body changed")
					}
					c.Status(http.StatusOK)
					_, _ = c.Writer.WriteString("compose-prefix")
					return errors.New("error after prefix")
				}}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != 200 || w.Body.String() != "compose-prefix" {
					t.Fatal(calls, w.Code, w.Body.String())
				}
			}
		}
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
			w := httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, page, nil))
			want := 503
			if method == http.MethodPut {
				want = 404
			}
			if w.Code != want {
				t.Fatal(page, method, w.Code)
			}
		}
	}
}

func TestWAPPrivateMessageComposeTransportFrameSessionBindingsNoEagerDB(t *testing.T) {
	for _, del := range []bool{false, true} {
		generated, resolves, rendered := 0, 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("eager DB")
		}}}
		h, w := bookAdminTransportHTTP()
		check := func(frame *auth.WAPLoadBodyState, base auth.WAPHomepageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || frame == nil || resolves != 0 {
				t.Fatal("session/frame/DB", a, b, frame, resolves, err)
			}
			return nil
		}
		write := func(p render.WAPPrivateMessageRenderSteps) (bool, error) {
			rendered++
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.Response == nil || p.Top == nil || p.Down == nil || p.GetLang == nil || p.Convert == nil || p.WEB == nil {
				t.Fatal("render bindings")
			}
			writer, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, writer(legacy.TextFromString("compose-transport"))
		}
		var err error
		if del {
			s, _ := auth.NewWAPMessageListDelState(f.WAPSettings.GetAppString)
			err = f.loadMessageListDelHTTPWithHooks(h, s, &wapMessageListDelHTTPHooks{Load: func(cur *auth.WAPMessageListDelState, base auth.WAPHomepageSteps, p auth.WAPMessageListDelPageSteps) error {
				if cur != s || p.RequestValue == nil || p.QueryGet == nil || p.FormGet == nil || p.URLDecode == nil || p.URLtoWAP == nil || p.IsNumeric == nil || p.IsLogin == nil || p.UpdateSQL == nil {
					t.Fatal("del bindings")
				}
				return check(cur.WAPLoadBodyState, base)
			}, Render: func(cur *auth.WAPMessageListDelState, p render.WAPMessageListDelRenderSteps) (bool, error) {
				if cur != s {
					t.Fatal("different render state")
				}
				return write(p)
			}})
		} else {
			s, _ := auth.NewWAPMessageListAddState(f.WAPSettings.GetAppString)
			err = f.loadMessageListAddHTTPWithHooks(h, s, &wapMessageListAddHTTPHooks{Load: func(cur *auth.WAPMessageListAddState, base auth.WAPHomepageSteps, p auth.WAPMessageListAddPageSteps) error {
				if cur != s || p.RequestValue == nil || p.QueryGet == nil || p.FormGet == nil || p.URLDecode == nil || p.URLtoWAP == nil || p.ToHtm == nil || p.UserText == nil || p.ClassText == nil || p.GetArrayString == nil || p.IsLogin == nil || p.NeedPasswordToAdmin == nil || p.IsUserManager == nil || p.IsClassAdmin == nil || p.GetAllAdmin == nil || p.GetMyAllFriend == nil || p.IsNumeric == nil || p.NewMessageBLL == nil || p.GetModel == nil || p.IsCheckIPTime == nil || p.CheckSendMSGCount == nil || p.IsLockUser == nil || p.IsExistUser == nil || p.IsExistNotFriends == nil || p.Now == nil || p.Add == nil || p.AddALL == nil || p.Visit == nil || p.ExceptionText == nil || p.ErrorToString == nil {
					t.Fatal("add bindings")
				}
				if !p.IsPending(repository.ErrWAPPrivateMessageStoragePending) || !p.IsPending(auth.ErrWAPReplyGuardPending) {
					t.Fatal("pending converted to success")
				}
				return check(cur.WAPLoadBodyState, base)
			}, Render: func(cur *auth.WAPMessageListAddState, p render.WAPMessageListAddRenderSteps) (bool, error) {
				if cur != s {
					t.Fatal("different render state")
				}
				return write(p)
			}})
		}
		if err != nil || generated != 1 || resolves != 0 || rendered != 1 || w.Code != 200 || w.Body.String() != "compose-transport" {
			t.Fatal(del, err, generated, resolves, rendered, w.Code, w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPPrivateMessageComposeFailedLoadReleasesSessionAndSkipsRender(t *testing.T) {
	generated := 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ })}
	h, w := bookAdminTransportHTTP()
	s, _ := auth.NewWAPMessageListDelState(f.WAPSettings.GetAppString)
	failure := errors.New("load failed after prefix")
	err := f.loadMessageListDelHTTPWithHooks(h, s, &wapMessageListDelHTTPHooks{
		Load: func(*auth.WAPMessageListDelState, auth.WAPHomepageSteps, auth.WAPMessageListDelPageSteps) error {
			_, _ = h.context.Writer.WriteString("retained-prefix")
			return failure
		},
		Render: func(*auth.WAPMessageListDelState, render.WAPMessageListDelRenderSteps) (bool, error) {
			t.Fatal("render after failed load")
			return false, nil
		},
	})
	if !errors.Is(err, failure) || generated != 1 || w.Body.String() != "retained-prefix" {
		t.Fatal(err, generated, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPPrivateMessageComposeHelperExactStaticOwnerSQLAndCells(t *testing.T) {
	owner := &struct{ Label string }{"static"}
	p := wapPrivateMessageHelperSteps{Ensure: func() error { return nil }, Connection: func() (any, error) { return owner, nil }}
	queries := []string{}
	p.Query = func(saved any, q legacy.Text) (*auth.WAPCountDataset, error) {
		if saved != owner {
			t.Fatal("static owner replaced", saved)
		}
		queries = append(queries, q.String())
		switch {
		case strings.HasPrefix(q.String(), "SELECT top 1"):
			return auth.NewWAPCountDataset([]*auth.WAPCountRow{nil}), nil
		case strings.HasPrefix(q.String(), "select top 1"):
			return auth.NewWAPCountDataset(nil), nil
		case strings.HasPrefix(q.String(), "select frienduserid"):
			return auth.NewWAPCountDataset([]*auth.WAPCountRow{{Cells: map[string]any{"frienduserid": &auth.WAPCountInt64{Value: 202}}}, {Cells: map[string]any{"frienduserid": &auth.WAPCountInt64{Value: 202}}}}), nil
		case strings.HasPrefix(q.String(), "select adminusername"):
			return auth.NewWAPCountDataset([]*auth.WAPCountRow{{Cells: map[string]any{"adminusername": &auth.WAPCountString{Value: legacy.TextFromString("|101|202|")}}}, {Cells: map[string]any{"adminusername": &auth.WAPCountDBNull{}}}}), nil
		default:
			return auth.NewWAPCountDataset([]*auth.WAPCountRow{{Cells: map[string]any{"n": &auth.WAPCounterInt32{Value: 3}}}}), nil
		}
	}
	site, user, to := legacy.TextFromString("+1000"), legacy.TextFromString("101"), legacy.TextFromString("+202")
	if ok, err := privateMessageExistUser(site, to, p); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if ok, err := privateMessageExistNotFriends(site, user, to, p); err != nil || ok {
		t.Fatal(ok, err)
	}
	if text, err := privateMessageGetMyAllFriend(site, user, p); err != nil || text.String() != "202.202." {
		t.Fatal(text, err)
	}
	if text, err := privateMessageGetAllAdmin(site, p); err != nil || text.String() != ".101.202..." {
		t.Fatal(text, err)
	}
	if count, err := privateMessageCheckSendMSGCount(site, user, p); err != nil || count != 3 {
		t.Fatal(count, err)
	}
	want := []string{
		"SELECT top 1 userid from [user] where siteid=1000 and userid=202",
		"select top 1 id from wap_friends where friendtype=1 and siteid=+1000 and userid=+202 and frienduserid=101",
		"select frienduserid from wap_friends where siteid=1000 and userid=101 and friendtype=0",
		"select adminusername from [class] where adminusername<>'' and adminusername is not null and userid=1000",
		"select count(id) as n from wap_message where (DATEDIFF(dd, addtime, GETDATE()) < 1) and siteid=1000 and userid=101 and isnew=1",
	}
	if !reflect.DeepEqual(queries, want) {
		t.Fatal(queries)
	}
}

func TestWAPPrivateMessageComposeHelperInitNumericAndSavedConnectionBeforeParse(t *testing.T) {
	var events []string
	first := &struct{ Label string }{"saved"}
	current := any(first)
	p := wapPrivateMessageHelperSteps{
		Ensure: func() error { events = append(events, "ensure"); return nil },
		IsNumeric: func(v legacy.Text) (bool, error) {
			events = append(events, "numeric")
			return legacy.CLRIsNumericZhCN(v)
		},
		Connection: func() (any, error) { events = append(events, "connection"); return current, nil },
		ParseInt64: func(v legacy.Text) (int64, error) {
			events = append(events, "parse:"+v.String())
			current = &struct{}{}
			return legacy.ParseCLRInt64ZhCN(v)
		},
		Query: func(owner any, q legacy.Text) (*auth.WAPCountDataset, error) {
			events = append(events, "query")
			if owner != first {
				t.Fatal("connection refreshed after Parse", owner)
			}
			return nil, nil
		},
	}
	if ok, err := privateMessageExistUser(legacy.TextFromString("1000"), legacy.TextFromString("bad"), p); err != nil || ok || !reflect.DeepEqual(events, []string{"ensure", "numeric"}) {
		t.Fatal(ok, err, events)
	}
	events = nil
	if ok, err := privateMessageExistUser(legacy.TextFromString("1000"), legacy.TextFromString("202"), p); err != nil || ok || !reflect.DeepEqual(events, []string{"ensure", "numeric", "connection", "parse:1000", "parse:202", "query"}) {
		t.Fatal(ok, err, events)
	}
}

func TestWAPPrivateMessageComposeUncapturedErrorBindingsAndWriteGate(t *testing.T) {
	f := LegacyFlow{}
	h, _ := bookAdminTransportHTTP()
	s, _ := auth.NewWAPMessageListAddState(bookReplySettings(t).GetAppString)
	p := f.bindMessageListAddPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPMessageListAddPageSteps{})
	failure := errors.New("uncaptured native exception")
	if _, err := p.ExceptionText(failure); !errors.Is(err, failure) || !errors.Is(err, auth.ErrWAPMessageListAddPending) {
		t.Fatal(err)
	}
	if !privateMessageComposeNormalFlowVerified {
		if _, err := p.Add(struct{}{}, auth.NewWAPMessageRecord()); !errors.Is(err, repository.ErrWAPPrivateMessageStoragePending) {
			t.Fatal(err)
		}
		if _, err := p.AddALL(struct{}{}, auth.NewWAPMessageRecord()); !errors.Is(err, repository.ErrWAPPrivateMessageStoragePending) {
			t.Fatal(err)
		}
		d, _ := auth.NewWAPMessageListDelState(bookReplySettings(t).GetAppString)
		deleteSteps := f.bindMessageListDelPage(context.Background(), d, h, auth.WAPHomepageSteps{}, auth.WAPMessageListDelPageSteps{})
		if err := deleteSteps.UpdateSQL(struct{}{}, legacy.Text{}); !errors.Is(err, repository.ErrWAPPrivateMessageStoragePending) {
			t.Fatal(err)
		}
	}
}
