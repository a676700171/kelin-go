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

type bookModAddChangeDispatch struct {
	loginFunc
	serve func(string, *gin.Context) error
}

func (f bookModAddChangeDispatch) ServeWAPBookModAdd(c *gin.Context) error {
	return f.serve("modadd", c)
}
func (f bookModAddChangeDispatch) ServeWAPBookChange(c *gin.Context) error {
	return f.serve("change", c)
}

func TestWAPBookModAddChangeRouterRawMethodsCasingAndPrefix(t *testing.T) {
	for _, page := range []string{"modadd", "change"} {
		for _, path := range []string{"/bbs/book_view_" + page + ".aspx", "/BBS/Book_View_" + page + ".ASPX", "/%62bs/book_view_" + page + ".aspx"} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				r := httptest.NewRequest(method, path+"?action=GoMod&id=7", strings.NewReader("action=gomod&id=8&sid=raw%2Bsid"))
				called := 0
				flow := bookModAddChangeDispatch{serve: func(kind string, c *gin.Context) error {
					called++
					body, err := io.ReadAll(c.Request.Body)
					if kind != page || err != nil || c.Request != r || r.URL.RawQuery != "action=GoMod&id=7" || string(body) != "action=gomod&id=8&sid=raw%2Bsid" {
						t.Fatal("raw request or page dispatch changed", kind, err)
					}
					c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
					c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
					c.Status(http.StatusOK)
					_, _ = c.Writer.WriteString("page-prefix")
					return errors.New("later original edge")
				}}
				w := httptest.NewRecorder()
				Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
				if called != 1 || w.Code != 200 || w.Body.String() != "page-prefix" || len(w.Header().Values("Set-Cookie")) != 2 {
					t.Fatal(path, method, called, w.Code, w.Body.String())
				}
			}
		}
		for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
			w := httptest.NewRecorder()
			flow := bookModAddChangeDispatch{serve: func(string, *gin.Context) error { t.Fatal("unsupported method"); return nil }}
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/BBS/Book_View_"+page+".ASPX", nil))
			if w.Code != 404 {
				t.Fatal(method, w.Code)
			}
		}
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_view_"+page+".aspx", nil))
		if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestWAPBookModAddChangeSharedTransportFrameSessionAndPending(t *testing.T) {
	for _, page := range []string{"modadd", "change"} {
		generated, resolves := 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("unexpected eager DB")
		}}}
		h, output := bookAdminTransportHTTP()
		events := []string{}
		config := func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil }
		checkBase := func(base auth.WAPHomepageSteps, p auth.WAPBookEndPageSteps) {
			events = append(events, "load")
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.RequestValue == nil || p.NewBLL == nil || p.GetModel == nil || p.CheckManager == nil || p.IsLogin == nil || p.NeedPassWordToAdmin == nil || p.Now == nil || p.FormatShort == nil || p.IsPending == nil || resolves != 0 {
				t.Fatal("missing or eager binding")
			}
			a, e := base.Input.SID.Session()
			b, e2 := base.Completion.Tail.Session()
			if e != nil || e2 != nil || a != b {
				t.Fatal("Session owner changed", e, e2)
			}
		}
		write := func(p render.WAPBookLockRenderSteps) (bool, error) {
			events = append(events, "render")
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.Response == nil || p.Top == nil || p.Down == nil || p.WEB == nil || p.Convert == nil || p.End == nil || p.Clear == nil {
				t.Fatal("missing shared chrome")
			}
			response, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, response(legacy.TextFromString("transport-only"))
		}
		var err error
		if page == "modadd" {
			s, _ := auth.NewWAPBookModAddState(config)
			frame := s.WAPLoadBodyState
			err = f.loadBookModAddHTTPWithHooks(h, s, &wapBookModAddHTTPHooks{
				Load: func(current *auth.WAPBookModAddState, base auth.WAPHomepageSteps, p auth.WAPBookModAddPageSteps) error {
					checkBase(base, p.WAPBookEndPageSteps)
					if current != s || current.WAPLoadBodyState != frame || p.ArrayPart == nil || p.IsNumeric == nil || p.IsCheckManager == nil || p.IsUserManager == nil || (p.IndexOf == nil) != (f.Culture == nil) || p.End == nil {
						t.Fatal("missing continued-post leaves")
					}
					if e := p.Update(struct{}{}, s.Book); !errors.Is(e, repository.ErrWAPBBSUpdateStoragePending) || resolves != 0 || !bookModAddNormalFlowVerified {
						t.Fatal("continued-post default owner guard changed", e)
					}
					if e := p.Update(&repository.WAPBBSListBLL{}, s.Book); !errors.Is(e, legacy.ErrCLRNullString) || resolves != 0 {
						t.Fatal("continued-post default did not call saved BBS writer", e)
					}
					return nil
				},
				Render: func(current *auth.WAPBookModAddState, p render.WAPBookModAddRenderSteps) (bool, error) {
					if current != s || current.WAPLoadBodyState != frame {
						t.Fatal("continued-post frame changed")
					}
					return write(p.WAPBookLockRenderSteps)
				},
			})
		} else {
			s, _ := auth.NewWAPBookChangeState(config)
			frame := s.WAPLoadBodyState
			err = f.loadBookChangeHTTPWithHooks(h, s, &wapBookChangeHTTPHooks{
				Load: func(current *auth.WAPBookChangeState, base auth.WAPHomepageSteps, p auth.WAPBookChangePageSteps) error {
					checkBase(base, p.WAPBookEndPageSteps)
					if current != s || current.WAPLoadBodyState != frame || p.NewClassBLL == nil || p.GetFromPathList == nil || p.ClearTemp == nil {
						t.Fatal("missing transfer leaves")
					}
					if e := p.UpdateSQL(struct{}{}, legacy.TextFromString("raw")); !errors.Is(e, auth.ErrWAPBookChangePending) || resolves != 0 || bookChangeNormalFlowVerified {
						t.Fatal("unaccepted transfer write activated", e)
					}
					return nil
				},
				Render: func(current *auth.WAPBookChangeState, p render.WAPBookChangeRenderSteps) (bool, error) {
					if current != s || current.WAPLoadBodyState != frame {
						t.Fatal("transfer frame changed")
					}
					return write(p.WAPBookLockRenderSteps)
				},
			})
		}
		bookListLifecycleLocked(t, f.Sessions, false)
		if err != nil || !reflect.DeepEqual(events, []string{"load", "render"}) || generated != 1 || resolves != 0 || output.Body.String() != "transport-only" || len(output.Header().Values("Set-Cookie")) != 1 || !h.ended {
			t.Fatal(page, err, events, generated, resolves, output.Body.String())
		}
	}
}

func TestWAPBookModAddChangeActualGuestAdmissionBeforeReads(t *testing.T) {
	txt := legacy.TextFromString
	for _, page := range []string{"modadd", "change"} {
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
		h, w := bookAdminTransportHTTP()
		prepare := func(s *auth.WAPLoadBodyState, p *auth.WAPBookEndPageSteps) {
			s.UserID, s.SiteID, s.ClassID, s.SID, s.HTTPStart = txt("0"), txt("1000"), txt("0"), txt("guest-sid"), txt("http://wap.site.test/")
			s.Class = &auth.WAPClassModel{Admin: txt("23"), SmallImg: txt("")}
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				return txt(map[string]string{"id": "101", "lpage": "2"}[name.String()]), nil
			}
			p.NewBLL = func(legacy.Text) (any, error) { t.Fatal("guest read BBS before admission"); return nil, nil }
		}
		var err error
		if page == "modadd" {
			s, _ := auth.NewWAPBookModAddState(func(legacy.Text) (legacy.Text, error) { return txt("saved"), nil })
			err = f.loadBookModAddHTTPWithHooks(h, s, &wapBookModAddHTTPHooks{Load: func(s *auth.WAPBookModAddState, _ auth.WAPHomepageSteps, p auth.WAPBookModAddPageSteps) error {
				prepare(s.WAPLoadBodyState, &p.WAPBookEndPageSteps)
				p.ArrayPart = func(legacy.Text, uint16, int) (legacy.Text, error) { return txt(""), nil }
				return auth.LoadWAPBookModAddPage(s, p)
			}})
		} else {
			s, _ := auth.NewWAPBookChangeState(func(legacy.Text) (legacy.Text, error) { return txt("saved"), nil })
			err = f.loadBookChangeHTTPWithHooks(h, s, &wapBookChangeHTTPHooks{Load: func(s *auth.WAPBookChangeState, _ auth.WAPHomepageSteps, p auth.WAPBookChangePageSteps) error {
				prepare(s.WAPLoadBodyState, &p.WAPBookEndPageSteps)
				p.NewClassBLL = func(legacy.Text) (any, error) {
					t.Fatal("guest queried class before manager admission")
					return nil, nil
				}
				return auth.LoadWAPBookChangePage(s, p)
			}})
		}
		back := "book_view_mod"
		if page == "change" {
			back = "book_view_admin"
		}
		if err != nil || w.Code != 302 || !strings.Contains(w.Header().Get("Location"), "bbs%2f"+back+".aspx") || !h.ended {
			t.Fatal(page, err, w.Code, w.Header())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPBookModAddChangeCustomBindingsAndConstructor(t *testing.T) {
	text := legacy.TextFromString
	marker, calls := errors.New("custom original command"), 0
	owner := new(int)
	s, _ := auth.NewWAPBookModAddState(func(legacy.Text) (legacy.Text, error) { return text("saved"), nil })
	p := (LegacyFlow{}).bindBookModAddPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookModAddPageSteps{Update: func(receiver any, model *auth.WAPBBSModel) error {
		calls++
		if receiver != owner || model != s.Book {
			t.Fatal("saved custom continued-post owner changed")
		}
		return marker
	}})
	if !errors.Is(p.Update(owner, s.Book), marker) || calls != 1 || !p.IsPending(repository.ErrWAPBBSUpdateStoragePending) || !p.IsPending(auth.ErrWAPIsUserManagerPending) || p.IsPending(repository.ErrWAPBookChangeWritePending) {
		t.Fatal("continued-post pending scope/custom binding changed")
	}
	c, _ := auth.NewWAPBookChangeState(func(legacy.Text) (legacy.Text, error) { return text("saved"), nil })
	q := (LegacyFlow{}).bindBookChangePage(context.Background(), c, nil, auth.WAPHomepageSteps{}, auth.WAPBookChangePageSteps{WAPBookEndPageSteps: auth.WAPBookEndPageSteps{UpdateSQL: func(receiver any, source legacy.Text) error {
		calls++
		if receiver != owner || source.String() != "raw" {
			t.Fatal("saved transfer command changed")
		}
		return marker
	}}})
	if !errors.Is(q.UpdateSQL(owner, text("raw")), marker) || calls != 2 || !q.IsPending(repository.ErrWAPBookChangeWritePending) || q.IsPending(repository.ErrWAPBBSUpdateStoragePending) {
		t.Fatal("transfer pending scope/custom binding changed")
	}
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	f := WAPHomepageRuntime{}
	if err := f.ServeWAPBookModAdd(ctx); !errors.Is(err, legacy.ErrAppSettingsPending) {
		t.Fatal(err)
	}
	if err := f.ServeWAPBookChange(ctx); !errors.Is(err, legacy.ErrAppSettingsPending) {
		t.Fatal(err)
	}
}

func TestWAPBookModAddChangeOriginalCultureAndLazyToolBindings(t *testing.T) {
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("original NLS data is supplied by the engineering gate")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	txt, events := legacy.TextFromString, []string{}
	cache := &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, name.String())
			return txt("saved"), nil
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) {
			events = append(events, "connection")
			return nil, nil
		},
		Clock: func() (time.Time, error) {
			events = append(events, "clock")
			return time.Date(2026, 11, 2, 12, 0, 0, 0, legacy.Shanghai()), nil
		},
	}
	f := LegacyFlow{Culture: engine, WAPCache: cache}
	s, _ := auth.NewWAPBookModAddState(func(legacy.Text) (legacy.Text, error) { return txt("saved"), nil })
	s.UserID, s.User = txt("23"), &auth.WAPUserModel{ManagerLevel: txt("02")}
	p := f.bindBookModAddPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookModAddPageSteps{})
	if len(events) != 0 || p.IndexOf == nil {
		t.Fatal("eager tool or missing culture", events)
	}
	if allowed, err := p.IsCheckManager(txt("|00|01|03|04|"), txt("23")); !allowed || err != nil {
		t.Fatal("original class manager lost", allowed, err)
	}
	s.User = &auth.WAPUserModel{ManagerLevel: txt("04")}
	if allowed, err := p.IsCheckManager(txt("|00|01|03|04|"), txt("0")); !allowed || err != nil {
		t.Fatal("live manager model lost", allowed, err)
	}
	if allowed, err := p.IsUserManager(txt("0"), txt("00"), txt("")); !allowed || err != nil {
		t.Fatal("different original bool manager leaf replaced", allowed, err)
	}
	if index, err := p.IndexOf(txt("ab\u00adc"), txt("bc")); index != 1 || err != nil {
		t.Fatal("culture became ordinal", index, err)
	}
	if len(events) != 0 {
		t.Fatal("bool/culture leaves initialized tool", events)
	}
	if value, err := p.ArrayPart(txt("0|1|2"), '|', 1); value.String() != "1" || err != nil {
		t.Fatal(value, err)
	}
	if numeric, err := p.IsNumeric(txt("+7")); !numeric || err != nil {
		t.Fatal(numeric, err)
	}
	if len(events) != 9 {
		t.Fatal("tool lazy initialization changed", events)
	}
}
