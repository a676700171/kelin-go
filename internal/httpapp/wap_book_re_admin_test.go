package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type bookReHTTPDispatch struct {
	loginFunc
	serve func(string, *gin.Context) error
}

func (f bookReHTTPDispatch) ServeWAPBookReDel(c *gin.Context) error { return f.serve("del", c) }
func (f bookReHTTPDispatch) ServeWAPBookReMod(c *gin.Context) error { return f.serve("mod", c) }
func (f bookReHTTPDispatch) ServeWAPBookReTop(c *gin.Context) error { return f.serve("top", c) }

func bookReHTTP(t *testing.T, kind string) (*WAPHomepageHTTP, *httptest.ResponseRecorder) {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "http://wap.site.test/bbs/Book_re_"+kind+".aspx?siteid=1000&id=7&reid=71&page=2&lpage=3&ot=0", strings.NewReader("id=8&content=raw%5BSId%5D"))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), w
}

func bookReHTTPConfig(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil }

func TestWAPBookReIndependentHTTPRouterRawMethodsCasingAndPrefix(t *testing.T) {
	for _, kind := range []string{"del", "mod", "top"} {
		for _, path := range []string{"/bbs/book_re_" + kind + ".aspx", "/BBS/Book_Re_" + kind + ".ASPX", "/%62bs/book_re_" + kind + ".aspx"} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				r := httptest.NewRequest(method, path+"?action=GoMod&id=7&reid=71", strings.NewReader("action=gomod&id=8&sid=raw%2Bsid"))
				calls := 0
				flow := bookReHTTPDispatch{serve: func(page string, c *gin.Context) error {
					calls++
					body, err := io.ReadAll(c.Request.Body)
					if page != kind || c.Request != r || r.URL.RawQuery != "action=GoMod&id=7&reid=71" || err != nil || string(body) != "action=gomod&id=8&sid=raw%2Bsid" {
						t.Fatal("raw request changed", page, err)
					}
					c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
					c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
					c.Status(http.StatusOK)
					_, _ = c.Writer.WriteString("reply-prefix")
					return errors.New("late edge")
				}}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
				if calls != 1 || w.Code != http.StatusOK || w.Body.String() != "reply-prefix" || len(w.Header().Values("Set-Cookie")) != 2 {
					t.Fatal(path, method, calls, w.Code, w.Body.String())
				}
			}
		}
		for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
			w := httptest.NewRecorder()
			Router(bookReHTTPDispatch{serve: func(string, *gin.Context) error { t.Fatal("unsupported method dispatched"); return nil }}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/BBS/Book_Re_"+kind+".ASPX", nil))
			if w.Code != http.StatusNotFound {
				t.Fatal(method, w.Code)
			}
		}
		for _, flow := range []LoginFlow{PendingLoginFlow{}, bookReHTTPDispatch{serve: func(string, *gin.Context) error { return errors.New("unimplemented before prefix") }}} {
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_re_"+kind+".aspx", nil))
			if w.Code != http.StatusServiceUnavailable || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
				t.Fatal(kind, w.Code, w.Body.String())
			}
		}
	}
}

func TestWAPBookReIndependentHTTPFrameSessionLockAndLazyWrites(t *testing.T) {
	for _, kind := range []string{"del", "mod", "top"} {
		generated, resolves := 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("unexpected eager DB")
		}}}
		h, w := bookReHTTP(t, kind)
		var events []string
		check := func(frame *auth.WAPLoadBodyState, base auth.WAPHomepageSteps, p auth.WAPBookRePageSteps, pending error) {
			events = append(events, "load")
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.RequestValue == nil || p.NewBLL == nil || p.NewReplyBLL == nil || p.GetReplyModel == nil || p.IsCheckManagerAction == nil || p.QueryURL == nil || p.IsLogin == nil || p.ClearCache == nil || p.NeedPassWordToAdmin == nil || p.IsPending == nil || resolves != 0 {
				t.Fatal("missing/eager binding")
			}
			left, err := base.Input.SID.Session()
			right, err2 := base.Completion.Tail.Session()
			if err != nil || err2 != nil || left != right {
				t.Fatal("same Session changed", err, err2)
			}
			frame.Nickname = legacy.TextFromString("same live frame")
			if err := p.UpdateSQL(struct{}{}, legacy.TextFromString("raw")); !errors.Is(err, pending) || resolves != 0 {
				t.Fatal("independent command activated before acceptance", err)
			}
		}
		write := func(frame *auth.WAPLoadBodyState, p render.WAPBookLockRenderSteps) (bool, error) {
			events = append(events, "render")
			bookListLifecycleLocked(t, f.Sessions, true)
			if frame.Nickname.String() != "same live frame" || p.Response == nil || p.Top == nil || p.Down == nil || p.WEB == nil || p.Convert == nil || p.End == nil || p.Clear == nil {
				t.Fatal("frame/chrome changed")
			}
			response, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, response(legacy.TextFromString("transport-only"))
		}
		var err error
		switch kind {
		case "del":
			s, _ := auth.NewWAPBookReDelState(bookReHTTPConfig)
			frame := s.WAPLoadBodyState
			err = f.loadBookReDelHTTPWithHooks(h, s, &wapBookReDelHTTPHooks{Load: func(current *auth.WAPBookReDelState, base auth.WAPHomepageSteps, p auth.WAPBookReDelPageSteps) error {
				if current != s || current.WAPLoadBodyState != frame || p.IsCheckManager == nil || p.ManagerAllowed == nil || p.NewAttachmentBLL == nil || p.GetAttachmentList == nil || p.DeleteFile == nil || p.DeleteReply == nil {
					t.Fatal("Del leaves/frame missing")
				}
				check(frame, base, p.WAPBookRePageSteps, auth.ErrWAPBookReDelPending)
				if err := p.DeleteFile(legacy.TextFromString("bbs"), legacy.TextFromString("a.jpg|"), legacy.TextFromString("back")); !errors.Is(err, auth.ErrWAPBookReDelPending) {
					t.Fatal(err)
				}
				if err := p.DeleteReply(struct{}{}, 1000, 71); !errors.Is(err, auth.ErrWAPBookReDelPending) || bookReDelNormalFlowVerified {
					t.Fatal("Delete activated", err)
				}
				return nil
			}, Render: func(current *auth.WAPBookReDelState, p render.WAPBookReDelRenderSteps) (bool, error) {
				if current != s || current.WAPLoadBodyState != frame {
					t.Fatal("Del render frame")
				}
				return write(frame, p.WAPBookLockRenderSteps)
			}})
		case "mod":
			s, _ := auth.NewWAPBookReModState(bookReHTTPConfig)
			frame := s.WAPLoadBodyState
			err = f.loadBookReModHTTPWithHooks(h, s, &wapBookReModHTTPHooks{Load: func(current *auth.WAPBookReModState, base auth.WAPHomepageSteps, p auth.WAPBookReModPageSteps) error {
				if current != s || current.WAPLoadBodyState != frame || p.Update == nil || p.ApplicationSet == nil {
					t.Fatal("Mod frame/leaves")
				}
				check(frame, base, p.WAPBookRePageSteps, auth.ErrWAPBookReModPending)
				if err := p.Update(struct{}{}, s.Reply); !errors.Is(err, auth.ErrWAPBookReModPending) || bookReModNormalFlowVerified {
					t.Fatal("Mod Update activated", err)
				}
				return nil
			}, Render: func(current *auth.WAPBookReModState, p render.WAPBookReModRenderSteps) (bool, error) {
				if current != s || current.WAPLoadBodyState != frame {
					t.Fatal("Mod render frame")
				}
				return write(frame, p.WAPBookLockRenderSteps)
			}})
		case "top":
			s, _ := auth.NewWAPBookReTopState(bookReHTTPConfig)
			frame := s.WAPLoadBodyState
			err = f.loadBookReTopHTTPWithHooks(h, s, &wapBookReTopHTTPHooks{Load: func(current *auth.WAPBookReTopState, base auth.WAPHomepageSteps, p auth.WAPBookReTopPageSteps) error {
				if current != s || current.WAPLoadBodyState != frame || bookReTopNormalFlowVerified {
					t.Fatal("Top frame/false gate")
				}
				check(frame, base, p.WAPBookRePageSteps, auth.ErrWAPBookReTopPending)
				return nil
			}, Render: func(current *auth.WAPBookReTopState, p render.WAPBookReTopRenderSteps) (bool, error) {
				if current != s || current.WAPLoadBodyState != frame {
					t.Fatal("Top render frame")
				}
				return write(frame, p)
			}})
		}
		bookListLifecycleLocked(t, f.Sessions, false)
		if err != nil || resolves != 0 || generated != 1 || !reflect.DeepEqual(events, []string{"load", "render"}) || w.Body.String() != "transport-only" || len(w.Header().Values("Set-Cookie")) != 1 || !h.ended {
			t.Fatal(kind, err, events, resolves, generated, w.Body.String())
		}
	}
}

func TestWAPBookReIndependentHTTPActualGuestRedirectBeforeLookup(t *testing.T) {
	x := legacy.TextFromString
	for _, kind := range []string{"del", "mod", "top"} {
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
		h, w := bookReHTTP(t, kind)
		prepare := func(frame *auth.WAPLoadBodyState, p *auth.WAPBookRePageSteps) {
			frame.SiteID, frame.ClassID, frame.UserID, frame.SID, frame.HTTPStart = x("1000"), x("0"), x("0"), x("guest-sid"), x("http://wap.site.test/")
			frame.Class = &auth.WAPClassModel{Admin: x("23")}
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				return x(map[string]string{"id": "101", "reid": "71", "lpage": "2", "page": "3", "ot": "0"}[name.String()]), nil
			}
			p.NewBLL = func(legacy.Text) (any, error) { t.Fatal("guest topic lookup before login"); return nil, nil }
			p.NewReplyBLL = func(legacy.Text) (any, error) { t.Fatal("guest reply lookup before login"); return nil, nil }
		}
		var err error
		switch kind {
		case "del":
			s, _ := auth.NewWAPBookReDelState(bookReHTTPConfig)
			err = f.loadBookReDelHTTPWithHooks(h, s, &wapBookReDelHTTPHooks{Load: func(s *auth.WAPBookReDelState, _ auth.WAPHomepageSteps, p auth.WAPBookReDelPageSteps) error {
				prepare(s.WAPLoadBodyState, &p.WAPBookRePageSteps)
				return auth.LoadWAPBookReDelPage(s, p)
			}})
		case "mod":
			s, _ := auth.NewWAPBookReModState(bookReHTTPConfig)
			err = f.loadBookReModHTTPWithHooks(h, s, &wapBookReModHTTPHooks{Load: func(s *auth.WAPBookReModState, _ auth.WAPHomepageSteps, p auth.WAPBookReModPageSteps) error {
				prepare(s.WAPLoadBodyState, &p.WAPBookRePageSteps)
				return auth.LoadWAPBookReModPage(s, p)
			}})
		case "top":
			s, _ := auth.NewWAPBookReTopState(bookReHTTPConfig)
			err = f.loadBookReTopHTTPWithHooks(h, s, &wapBookReTopHTTPHooks{Load: func(s *auth.WAPBookReTopState, _ auth.WAPHomepageSteps, p auth.WAPBookReTopPageSteps) error {
				prepare(s.WAPLoadBodyState, &p.WAPBookRePageSteps)
				return auth.LoadWAPBookReTopPage(s, p)
			}})
		}
		location := w.Header().Get("Location")
		if err != nil || w.Code != http.StatusFound || !strings.HasPrefix(location, "http://wap.site.test/waplogin.aspx?siteid=1000&classid=0&backurl=bbs%2f") || !strings.Contains(location, "&sid=guest-sid") || !h.ended {
			t.Fatal(kind, err, w.Code, location)
		}
		if kind == "del" {
			if !strings.Contains(strings.ToLower(location), "book_re_del.aspx") {
				t.Fatal(location)
			}
		} else if !strings.Contains(location, "book_re.aspx%3faction%3dclass") {
			t.Fatal(location)
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPBookReIndependentHTTPConstructorAndPrefixErrors(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	runtime := WAPHomepageRuntime{}
	for _, serve := range []func(*gin.Context) error{runtime.ServeWAPBookReDel, runtime.ServeWAPBookReMod, runtime.ServeWAPBookReTop} {
		if err := serve(c); !errors.Is(err, legacy.ErrAppSettingsPending) || w.Body.Len() != 0 {
			t.Fatal("constructor must precede HTTP/Session", err)
		}
	}
	marker := errors.New("late renderer")
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	h, out := bookReHTTP(t, "mod")
	s, _ := auth.NewWAPBookReModState(bookReHTTPConfig)
	err := f.loadBookReModHTTPWithHooks(h, s, &wapBookReModHTTPHooks{Load: func(*auth.WAPBookReModState, auth.WAPHomepageSteps, auth.WAPBookReModPageSteps) error { return nil }, Render: func(_ *auth.WAPBookReModState, p render.WAPBookReModRenderSteps) (bool, error) {
		response, e := p.Response()
		if e != nil {
			return false, e
		}
		if e = response(legacy.TextFromString("prefix-only")); e != nil {
			return false, e
		}
		if e = h.Flush(); e != nil {
			return false, e
		}
		return false, marker
	}})
	if !errors.Is(err, marker) || out.Body.String() != "prefix-only" {
		t.Fatal(err, out.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPBookReIndependentHTTPProductionApplicationOwnership(t *testing.T) {
	x := legacy.TextFromString
	for _, supplied := range []bool{false, true} {
		t.Run(map[bool]string{false: "initialize", true: "preserve"}[supplied], func(t *testing.T) {
			resolves := 0
			flow := LegacyFlow{WAPSettings: bookReplySettings(t), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("unexpected Application DB")
			}}}
			if supplied {
				flow.WAPApplication = &auth.WAPApplicationState{}
				if err := flow.WAPApplication.Set(x("unrelated"), "preserved"); err != nil {
					t.Fatal(err)
				}
			}
			runtime, err := NewLegacySiteRuntime(flow)
			if err != nil || runtime.WAPApplication == nil || resolves != 0 {
				t.Fatal("production Application initialization", err, resolves)
			}
			owner := runtime.WAPApplication
			if supplied && owner != flow.WAPApplication {
				t.Fatal("supplied Application was replaced")
			}
			second, err := NewLegacySiteRuntime(runtime.LegacyFlow)
			if err != nil || second.WAPApplication != owner {
				t.Fatal("existing runtime owner was replaced", err)
			}
			copies := []LegacyFlow{runtime.LegacyFlow, second.LegacyFlow, runtime.WAPHomepageRuntime.LegacyFlow}
			for i, copy := range copies {
				if copy.WAPApplication != owner {
					t.Fatal("flow copy lost owner", i)
				}
				s, err := auth.NewWAPBookReModState(bookReHTTPConfig)
				if err != nil {
					t.Fatal(err)
				}
				h, _ := bookReHTTP(t, "mod")
				page := copy.bindBookReModPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPBookReModPageSteps{})
				var value any = i
				if i == len(copies)-1 {
					value = nil
				}
				if err := page.ApplicationSet(x("bbsRe1000-7"), value); err != nil {
					t.Fatal("production page owner", i, err)
				}
				for _, reader := range copies {
					got, found, err := reader.WAPApplication.Get(x("BBSRE1000-7"))
					if err != nil || !found || got != value {
						t.Fatal("page copies do not share named map", i, got, found, err)
					}
				}
			}
			if supplied {
				got, found, err := owner.Get(x("unrelated"))
				if err != nil || !found || got != "preserved" {
					t.Fatal("unrelated existing Application entry changed", got, found, err)
				}
			}
			if resolves != 0 {
				t.Fatal("Application initialization or page copies resolved DB", resolves)
			}
		})
	}
}

func bookReNLSHTTP(t *testing.T) *clrculture.Engine {
	t.Helper()
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("original private NLS resource supplied by engineering gate")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return engine
}

func bookReCacheHTTP(t *testing.T, engine *clrculture.Engine, events *[]string) *auth.WAPCacheRuntime {
	t.Helper()
	x := legacy.TextFromString
	return &auth.WAPCacheRuntime{Config: func(n legacy.Text) (legacy.Text, error) {
		*events = append(*events, n.String())
		return x("saved"), nil
	}, Connection: func(legacy.Text) (auth.WAPToolConnection, error) {
		*events = append(*events, "connection")
		return nil, nil
	}, Clock: func() (time.Time, error) {
		*events = append(*events, "clock")
		return time.Date(2026, 11, 2, 8, 0, 0, 0, legacy.Shanghai()), nil
	}, IndexOf: auth.NewWAPCultureSteps(engine).IndexOf}
}

func TestWAPBookReManagerHTTPOriginalCultureDistinctBoolAndAction(t *testing.T) {
	engine := bookReNLSHTTP(t)
	x := legacy.TextFromString
	var tool, events []string
	cache := bookReCacheHTTP(t, engine, &tool)
	f := LegacyFlow{Culture: engine, WAPCache: cache}
	s, _ := auth.NewWAPBookReDelState(bookReHTTPConfig)
	s.UserID, s.Lang = x("23"), x("0")
	s.User = &auth.WAPUserModel{ManagerLevel: x("02")}
	h, _ := bookReHTTP(t, "del")
	custom := auth.WAPBookReDelPageSteps{WAPBookRePageSteps: auth.WAPBookRePageSteps{WAPBookEndPageSteps: auth.WAPBookEndPageSteps{IsLogin: func(user, back legacy.Text) error { events = append(events, "login"); return nil }, UserText: func(model any, n string) (legacy.Text, error) {
		events = append(events, "user-level")
		return model.(*auth.WAPUserModel).ManagerLevel, nil
	}, ShowTip: func(message, back legacy.Text) error {
		events = append(events, "tip")
		if !strings.Contains(message.String(), "\u60a8\u6ca1\u6709\u6743\u9650") {
			t.Fatal(message)
		}
		return nil
	}, NeedPassWordToAdmin: func() error { events = append(events, "password"); return nil }}}}
	p := f.bindBookReDelPage(context.Background(), s, h, auth.WAPHomepageSteps{}, custom)
	if len(tool) != 0 {
		t.Fatal("manager binding eagerly initialized WapTool", tool)
	}
	if err := p.IsCheckManagerAction(x("|00|01|03|04|"), x("2\u00ad3"), x("back")); err != nil || !reflect.DeepEqual(events, []string{"login", "user-level", "password"}) {
		t.Fatal("culture ignores soft hyphen; action still reads level", err, events)
	}
	if allow, err := p.IsCheckManager(x("|00|01|03|04|"), x("2\u00ad3")); !allow || err != nil || len(events) != 3 {
		t.Fatal("boolean short-circuit isn't action/password", allow, err, events)
	}
	s.User = &auth.WAPUserModel{ManagerLevel: x("04")}
	if allow, err := p.ManagerAllowed(x("04"), x("")); !allow || err != nil {
		t.Fatal("actual URL /bbs supports manager04", allow, err)
	}
	if allow, err := p.ManagerAllowed(x("02"), x("")); allow || err != nil {
		t.Fatal("unknown bool allow isn't list-membership", allow, err)
	}
	s.UserID = x("43")
	s.User = &auth.WAPUserModel{ManagerLevel: x("02")}
	events = nil
	if err := p.IsCheckManagerAction(x("|00|01|03|04|"), x("23"), x("back")); err != nil || !reflect.DeepEqual(events, []string{"login", "user-level", "tip", "password"}) {
		t.Fatal("denial tip returns then password", err, events)
	}
	if len(tool) != 0 {
		t.Fatal("pure manager leaves called WapTool", tool)
	}
	missing := (LegacyFlow{}).bindBookReDelPage(context.Background(), s, h, auth.WAPHomepageSteps{}, custom)
	if err := missing.IsCheckManagerAction(x("|00|01|"), x(""), x("back")); !errors.Is(err, auth.ErrWAPRequestValuePending) || !missing.IsPending(err) {
		t.Fatal("missing real culture is pending", err)
	}
}

func TestWAPBookReModHTTPBBSReCacheAndIndependentApplication(t *testing.T) {
	engine := bookReNLSHTTP(t)
	x := legacy.TextFromString
	var events []string
	cache := bookReCacheHTTP(t, engine, &events)
	app := &auth.WAPApplicationState{}
	f := LegacyFlow{Culture: engine, WAPCache: cache, WAPApplication: app}
	s, _ := auth.NewWAPBookReModState(bookReHTTPConfig)
	p := f.bindBookReModPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookReModPageSteps{})
	if len(events) != 0 {
		t.Fatal("eager cache binding", events)
	}
	if err := cache.Ensure(); err != nil {
		t.Fatal(err)
	}
	key, other := x("bbsRe10007"), x("other")
	for _, dict := range []*auth.WAPDictionary[any]{cache.BBS.Load(), cache.BBSRe.Load()} {
		if err := dict.Add(key, "live-cache"); err != nil {
			t.Fatal(err)
		}
		if err := dict.Add(other, "unrelated"); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.Set(x("BBSRE10007"), "old-application"); err != nil {
		t.Fatal(err)
	}
	if err := p.ApplicationSet(key, nil); err != nil {
		t.Fatal(err)
	}
	if value, found, err := app.Get(key); value != nil || !found || err != nil {
		t.Fatal("Application.Set(nil) retains named entry", value, found, err)
	}
	if value, found, err := cache.BBSRe.Load().TryGet(key); value != "live-cache" || !found || err != nil {
		t.Fatal("Application.Set must not evict dictionary", value, found, err)
	}
	if err := p.ClearCache(key); err != nil {
		t.Fatal(err)
	}
	if _, found, err := cache.BBSRe.Load().TryGet(key); found || err != nil {
		t.Fatal("BBSRe target not evicted", found, err)
	}
	if value, found, err := cache.BBS.Load().TryGet(key); value != "live-cache" || !found || err != nil {
		t.Fatal("reply cache became BBS cache", value, found, err)
	}
	if value, found, err := app.Get(key); value != nil || !found || err != nil {
		t.Fatal("cache eviction mutated Application", value, found, err)
	}
	if value, found, err := cache.BBSRe.Load().TryGet(other); value != "unrelated" || !found || err != nil {
		t.Fatal(value, found, err)
	}
	if len(events) != 9 {
		t.Fatal("single lazy WapTool initialize", events)
	}
}

func TestWAPBookReIndependentHTTPOverridesAndPendingScope(t *testing.T) {
	x := legacy.TextFromString
	ctx := context.Background()
	owner := new(int)
	marker := errors.New("custom leaf")
	calls := 0
	common := auth.WAPBookRePageSteps{WAPBookEndPageSteps: auth.WAPBookEndPageSteps{UpdateSQL: func(o any, q legacy.Text) error {
		calls++
		if o != owner || q.String() != "raw" {
			t.Fatal(o, q)
		}
		return marker
	}, IsPending: func(err error) bool { return errors.Is(err, marker) }, ExceptionText: func(error) (legacy.Text, error) { return x("custom-exception"), nil }, ClearCache: func(q legacy.Text) error {
		calls++
		if q.String() != "key" {
			t.Fatal(q)
		}
		return marker
	}}, NewReplyBLL: func(legacy.Text) (any, error) { return owner, marker }, GetReplyModel: func(o any, id int64) (*auth.WAPBBSReplyModel, error) {
		if o != owner || id != 71 {
			t.Fatal(o, id)
		}
		return nil, marker
	}, IsCheckManagerAction: func(legacy.Text, legacy.Text, legacy.Text) error { return marker }, QueryURL: func() (legacy.Text, error) { return x("custom-url"), marker }}
	d, _ := auth.NewWAPBookReDelState(bookReHTTPConfig)
	p := (LegacyFlow{}).bindBookReDelPage(ctx, d, nil, auth.WAPHomepageSteps{}, auth.WAPBookReDelPageSteps{WAPBookRePageSteps: common, DeleteReply: func(o any, site, id int64) error {
		if o != owner || site != 1000 || id != 71 {
			t.Fatal(o, site, id)
		}
		return marker
	}, DeleteFile: func(legacy.Text, legacy.Text, legacy.Text) error { return marker }, ManagerAllowed: func(legacy.Text, legacy.Text) (bool, error) { return true, marker }, IsCheckManager: func(legacy.Text, legacy.Text) (bool, error) { return true, marker }})
	m, _ := auth.NewWAPBookReModState(bookReHTTPConfig)
	q := (LegacyFlow{}).bindBookReModPage(ctx, m, nil, auth.WAPHomepageSteps{}, auth.WAPBookReModPageSteps{WAPBookRePageSteps: common, Update: func(o any, model *auth.WAPBBSReplyModel) error {
		if o != owner || model != m.Reply {
			t.Fatal(o, model)
		}
		return marker
	}, ApplicationSet: func(k legacy.Text, v any) error {
		if k.String() != "app" || v != nil {
			t.Fatal(k, v)
		}
		return marker
	}, ReplySet: func(*auth.WAPBBSReplyModel, string, any) error { return marker }})
	u, _ := auth.NewWAPBookReTopState(bookReHTTPConfig)
	r := (LegacyFlow{}).bindBookReTopPage(ctx, u, nil, auth.WAPHomepageSteps{}, auth.WAPBookReTopPageSteps{WAPBookRePageSteps: common})
	for _, bound := range []auth.WAPBookRePageSteps{p.WAPBookRePageSteps, q.WAPBookRePageSteps, r.WAPBookRePageSteps} {
		if bound.UpdateSQL(owner, x("raw")) != marker || bound.ClearCache(x("key")) != marker || !bound.IsPending(marker) || bound.IsPending(errors.New("native")) {
			t.Fatal("common override changed")
		}
		if o, e := bound.NewReplyBLL(x("a")); o != owner || e != marker {
			t.Fatal(o, e)
		}
		if _, e := bound.GetReplyModel(owner, 71); e != marker {
			t.Fatal(e)
		}
		if bound.IsCheckManagerAction(nil, nil, nil) != marker {
			t.Fatal("manager override")
		}
		if v, e := bound.QueryURL(); v.String() != "custom-url" || e != marker {
			t.Fatal(v, e)
		}
		if v, e := bound.ExceptionText(marker); v.String() != "custom-exception" || e != nil {
			t.Fatal(v, e)
		}
	}
	if calls != 6 || p.DeleteReply(owner, 1000, 71) != marker || p.DeleteFile(nil, nil, nil) != marker || q.Update(owner, m.Reply) != marker || q.ApplicationSet(x("app"), nil) != marker || q.ReplySet(nil, "content", nil) != marker {
		t.Fatal("action-specific override changed", calls)
	}
	for _, pending := range []error{auth.ErrWAPRequestValuePending, auth.ErrWAPIndexPending, auth.ErrWAPApplicationPending, repository.ErrWAPBBSReplyModelPending, repository.ErrWAPBBSReplyUpdatePending, repository.ErrWAPAttachmentStoragePending, ErrWAPHomepageResponseEnded} {
		if !p.IsPending(pending) || !q.IsPending(pending) || !r.IsPending(pending) {
			t.Fatal("missing true pending classification", pending)
		}
	}
}

func TestWAPBookReTopHTTPCachePendingDoesNotSerialize(t *testing.T) {
	x := legacy.TextFromString
	var events []string
	cache := bookReCacheHTTP(t, nil, &events)
	if err := cache.Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := cache.BBSRe.Load().Add(x("bbsRe10007"), "live"); err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{WAPCache: cache}
	s, _ := auth.NewWAPBookReTopState(bookReHTTPConfig)
	s.SiteID, s.ClassID = x("1000"), x("0")
	s.Class = &auth.WAPClassModel{Admin: x("")}
	writes, caught := 0, 0
	p := f.bindBookReTopPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookReTopPageSteps{WAPBookRePageSteps: auth.WAPBookRePageSteps{WAPBookEndPageSteps: auth.WAPBookEndPageSteps{RequestValue: func(n legacy.Text) (legacy.Text, error) {
		return x(map[string]string{"action": "gomod", "id": "7", "reid": "71", "tops": "1"}[n.String()]), nil
	}, UpdateSQL: func(any, legacy.Text) error { writes++; return nil }, ExceptionText: func(error) (legacy.Text, error) { caught++; return x("incorrect-serialization"), nil }}, IsCheckManagerAction: func(legacy.Text, legacy.Text, legacy.Text) error { return nil }}})
	s.BLL = new(int)
	if err := auth.LoadWAPBookReTopPage(s, p); !errors.Is(err, auth.ErrWAPIndexPending) || writes != 1 || caught != 0 || s.INFO.String() != "OK" || s.ERROR.String() != "" {
		t.Fatal("cache culture absence after committed update remains pending, not ExceptionText", err, writes, caught, s.INFO, s.ERROR)
	}
}
