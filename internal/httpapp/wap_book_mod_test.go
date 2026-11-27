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

type bookModDispatchFlow struct {
	loginFunc
	serve func(*gin.Context) error
}

func (f bookModDispatchFlow) ServeWAPBookMod(c *gin.Context) error { return f.serve(c) }

func TestWAPBookModRouterRawMethodsCasingAndPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/book_view_mod.aspx", "/BBS/BOOK_VIEW_MOD.ASPX", "/%62bs/Book_View_mod.aspx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?action=GoMod&id=7", strings.NewReader("action=gomod&id=8&book_title=raw%2Btitle"))
			called := 0
			flow := bookModDispatchFlow{serve: func(c *gin.Context) error {
				called++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != r || r.URL.RawQuery != "action=GoMod&id=7" || string(body) != "action=gomod&id=8&book_title=raw%2Btitle" {
					t.Fatal("edit raw request changed", err)
				}
				c.Writer.Header().Add("Set-Cookie", "one=1; path=/")
				c.Writer.Header().Add("Set-Cookie", "two=2; path=/")
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("edit-prefix")
				return errors.New("later original edge")
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
			if called != 1 || w.Code != 200 || w.Body.String() != "edit-prefix" || len(w.Header().Values("Set-Cookie")) != 2 {
				t.Fatal(path, method, called, w.Code, w.Body.String())
			}
		}
	}
	for _, method := range []string{http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions} {
		w := httptest.NewRecorder()
		flow := bookModDispatchFlow{serve: func(*gin.Context) error { t.Fatal("unsupported method dispatched"); return nil }}
		Router(flow, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, "/BBS/BOOK_VIEW_MOD.ASPX", nil))
		if w.Code != 404 {
			t.Fatal(method, w.Code)
		}
	}
	w := httptest.NewRecorder()
	Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/bbs/book_view_mod.aspx", nil))
	if w.Code != 503 || w.Body.String() != "LEGACY_COMPATIBILITY_PENDING\n" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestWAPBookModTransportSharedFrameLockAndDefaultWrite(t *testing.T) {
	generated, resolves := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("unexpected eager edit DB")
	}}}
	h, result := bookAdminTransportHTTP()
	s, err := auth.NewWAPBookModState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	frame, events := s.WAPLoadBodyState, []string{}
	err = f.loadBookModHTTPWithHooks(h, s, &wapBookModHTTPHooks{
		Load: func(current *auth.WAPBookModState, base auth.WAPHomepageSteps, p auth.WAPBookModPageSteps) error {
			events = append(events, "load")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || current.WAPLoadBodyState != frame || p.IsLogin == nil || p.NeedPassWordToAdmin == nil || p.CheckManager == nil || p.NewBLL == nil || p.GetModel == nil || p.ClearCache == nil || p.URLtoWAP == nil || p.ArrayPart == nil || p.IsNumeric == nil || p.IsCheckManager == nil || p.End == nil || p.Now == nil || p.FormatShort == nil || resolves != 0 {
				t.Fatal("missing/eager edit bindings")
			}
			input, e := base.Input.SID.Session()
			if e != nil {
				return e
			}
			tail, e := base.Completion.Tail.Session()
			if e != nil || input != tail {
				t.Fatal("edit Session owner changed", e)
			}
			if e := p.Update(struct{}{}, current.Book); !errors.Is(e, repository.ErrWAPBBSUpdateStoragePending) || resolves != 0 || !bookModNormalFlowVerified {
				t.Fatal("default edit owner guard changed", e)
			}
			if e := p.Update(&repository.WAPBBSListBLL{}, current.Book); !errors.Is(e, legacy.ErrCLRNullString) || resolves != 0 {
				t.Fatal("default edit did not call saved BBS writer", e)
			}
			return nil
		},
		Render: func(current *auth.WAPBookModState, p render.WAPBookModRenderSteps) (bool, error) {
			events = append(events, "render")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != s || current.WAPLoadBodyState != frame || p.Response == nil || p.Top == nil || p.Down == nil || p.WEB == nil || p.Convert == nil || p.End == nil || p.Clear == nil || p.SiteText == nil || resolves != 0 {
				t.Fatal("edit chrome/frame changed")
			}
			name, e := p.SiteText(&auth.WAPUserModel{SiteMoneyName: legacy.TextFromString("original-money")}, "sitemoneyname")
			if e != nil || name.String() != "original-money" {
				t.Fatal("site money name bound to another model", name, e)
			}
			output, e := p.Response()
			if e != nil {
				return false, e
			}
			return false, output(legacy.TextFromString("transport-only"))
		},
	})
	bookListLifecycleLocked(t, f.Sessions, false)
	if err != nil || !reflect.DeepEqual(events, []string{"load", "render"}) || generated != 1 || resolves != 0 || result.Body.String() != "transport-only" || !h.ended || len(result.Header().Values("Set-Cookie")) != 1 {
		t.Fatal(err, events, generated, resolves, result.Body.String())
	}
}

func TestWAPBookModActualGuestAuthorAndManagerBranches(t *testing.T) {
	text := legacy.TextFromString
	for _, author := range []bool{true, false} {
		t.Run(map[bool]string{true: "author", false: "manager"}[author], func(t *testing.T) {
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
			h, result := bookAdminTransportHTTP()
			s, _ := auth.NewWAPBookModState(func(legacy.Text) (legacy.Text, error) { return text("saved"), nil })
			lookups := 0
			err := f.loadBookModHTTPWithHooks(h, s, &wapBookModHTTPHooks{
				Load: func(current *auth.WAPBookModState, _ auth.WAPHomepageSteps, p auth.WAPBookModPageSteps) error {
					current.UserID, current.SiteID, current.ClassID, current.SID, current.HTTPStart = text("0"), text("1000"), text("42"), text("guest-sid"), text("http://wap.site.test/")
					current.Class = &auth.WAPClassModel{Admin: text("23")}
					p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
						return text(map[string]string{"action": "", "id": "101", "lpage": "2"}[name.String()]), nil
					}
					p.NewBLL = func(instance legacy.Text) (any, error) {
						if instance.String() != "saved" {
							t.Fatal(instance)
						}
						return current, nil
					}
					p.GetModel = func(owner any, id int64) (*auth.WAPBBSModel, error) {
						lookups++
						if owner != current || id != 101 {
							t.Fatal(owner, id)
						}
						pub := "23"
						if author {
							pub = "0"
						}
						return &auth.WAPBBSModel{ID: 101, UserID: 1000, BookClassID: 42, BookPub: text(pub)}, nil
					}
					p.NeedPassWordToAdmin = func() error { t.Fatal("guest passed IsLogin"); return nil }
					return auth.LoadWAPBookModPage(current, p)
				},
				Render: func(*auth.WAPBookModState, render.WAPBookModRenderSteps) (bool, error) {
					t.Fatal("guest reached edit renderer")
					return false, nil
				},
			})
			bookListLifecycleLocked(t, f.Sessions, false)
			back := "bbs%2fbook_view_admin.aspx%3fsiteid%3d1000%26classid%3d42%26lpage%3d2%26id%3d101"
			if author {
				back = "bbs%2fbook_view_mod.aspx%3fsiteid%3d1000%26classid%3d42%26id%3d101%26lpage%3d2"
			}
			want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=" + back + "&sid=guest-sid"
			if err != nil || lookups != 1 || result.Code != 302 || result.Header().Get("Location") != want || !h.ended {
				t.Fatal(err, lookups, result.Code, result.Header())
			}
		})
	}
}

func TestWAPBookModTransportConstructorAndEnd(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if err := f.ServeWAPBookMod(c); !errors.Is(err, legacy.ErrAppSettingsPending) || generated != 0 {
		t.Fatal(err, generated)
	}
	if err := (LegacyFlow{}).loadBookModHTTPWithHooks(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := (LegacyFlow{}).loadBookModHTTPWithHooks(nil, &auth.WAPBookModState{}, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	for _, stage := range []string{"load-end", "render-end", "render-error"} {
		flow := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
		s, _ := auth.NewWAPBookModState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
		h, result := bookAdminTransportHTTP()
		marker, renders := errors.New("later edge"), 0
		err := flow.loadBookModHTTPWithHooks(h, s, &wapBookModHTTPHooks{
			Load: func(_ *auth.WAPBookModState, _ auth.WAPHomepageSteps, p auth.WAPBookModPageSteps) error {
				if stage != "load-end" {
					return nil
				}
				if err := h.Write(legacy.TextFromString("prefix")); err != nil {
					return err
				}
				return p.End()
			},
			Render: func(_ *auth.WAPBookModState, p render.WAPBookModRenderSteps) (bool, error) {
				renders++
				if err := h.Write(legacy.TextFromString("prefix")); err != nil {
					return false, err
				}
				if stage == "render-end" {
					return false, p.End()
				}
				if err := h.Flush(); err != nil {
					return false, err
				}
				return false, marker
			},
		})
		if stage == "render-error" && !errors.Is(err, marker) || stage != "render-error" && err != nil || stage == "load-end" && renders != 0 || stage != "load-end" && renders != 1 || result.Body.String() != "prefix" {
			t.Fatal(stage, err, renders, result.Body.String())
		}
		bookListLifecycleLocked(t, flow.Sessions, false)
	}
}

func TestWAPBookModBindingCustomWriteAndPendingScope(t *testing.T) {
	s, _ := auth.NewWAPBookModState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	marker, owner, calls := errors.New("saved custom edit"), new(int), 0
	p := (LegacyFlow{}).bindBookModPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookModPageSteps{
		Update: func(got any, model *auth.WAPBBSModel) error {
			calls++
			if got != owner || model != s.Book {
				t.Fatal("saved edit receiver changed")
			}
			return marker
		},
	})
	if err := p.Update(owner, s.Book); !errors.Is(err, marker) || calls != 1 {
		t.Fatal(err, calls)
	}
	for _, err := range []error{auth.ErrWAPBookModPending, repository.ErrWAPBBSUpdateStoragePending, ErrWAPHomepageResponseEnded} {
		if !p.IsPending(err) {
			t.Fatal("edit pending mapped as native exception", err)
		}
	}
	if _, err := p.ExceptionText(marker); !errors.Is(err, auth.ErrWAPBookModPending) {
		t.Fatal(err)
	}
	if err := p.End(); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil HTTP End lost its null receiver", err)
	}
	if _, err := p.ArrayPart(legacy.TextFromString("0|1"), '|', 1); !errors.Is(err, auth.ErrWAPBookModPending) {
		t.Fatal(err)
	}
	if _, err := p.IsNumeric(legacy.TextFromString("1")); !errors.Is(err, auth.ErrWAPBookModPending) {
		t.Fatal(err)
	}
}

func TestWAPBookModBindingOriginalCultureLiveManagerAndLazyTool(t *testing.T) {
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("original NLS table supplied by the full engineering gate")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text, events := legacy.TextFromString, []string{}
	cache := &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, name.String())
			return text("saved"), nil
		},
		Connection: func(instance legacy.Text) (auth.WAPToolConnection, error) {
			events = append(events, "connection")
			return nil, nil
		},
		Clock: func() (time.Time, error) {
			events = append(events, "clock")
			return time.Date(2026, 11, 2, 12, 0, 0, 0, legacy.Shanghai()), nil
		},
	}
	f := LegacyFlow{Culture: engine, WAPCache: cache}
	s, _ := auth.NewWAPBookModState(func(legacy.Text) (legacy.Text, error) { return text("saved"), nil })
	s.UserID, s.User = text("23"), &auth.WAPUserModel{ManagerLevel: text("02")}
	p := f.bindBookModPage(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookModPageSteps{})
	if len(events) != 0 || p.IndexOf == nil {
		t.Fatal("eager/static or missing culture binding", events)
	}
	if allowed, err := p.IsCheckManager(text("|00|01|03|04|"), text("0")); allowed || err != nil {
		t.Fatal(allowed, err)
	}
	if allowed, err := p.IsCheckManager(text("|00|01|03|04|"), text("23")); !allowed || err != nil {
		t.Fatal("class admin lost", allowed, err)
	}
	s.User = &auth.WAPUserModel{ManagerLevel: text("04")}
	if allowed, err := p.IsCheckManager(text("|00|01|03|04|"), text("0")); !allowed || err != nil {
		t.Fatal("live User replaced by snapshot", allowed, err)
	}
	s.UserID = text("0")
	if allowed, err := p.IsCheckManager(text("|00|01|03|04|"), text("0")); allowed || err != nil {
		t.Fatal("guest manager shortcut", allowed, err)
	}
	if got, err := p.IndexOf(text("ab\u00adc"), text("bc")); got != 1 || err != nil {
		t.Fatal("culture IndexOf became ordinal", got, err)
	}
	value := text("[url=http://site.test/]raw[/url]")
	want, wantErr := auth.AdminLayoutURLtoWAP(value)
	if got, err := p.URLtoWAP(value); !reflect.DeepEqual(got, want) || !errors.Is(err, wantErr) {
		t.Fatal(got, err, want, wantErr)
	}
	if len(events) != 0 {
		t.Fatal("non-WapTool leaves initialized cache", events)
	}
	if got, err := p.ArrayPart(text("0|1|2"), '|', 1); got.String() != "1" || err != nil {
		t.Fatal(got, err)
	}
	for _, value := range []legacy.Text{text("001"), text("+7"), text("invalid"), nil} {
		want, wantErr := legacy.CLRIsNumericZhCN(value)
		if got, err := p.IsNumeric(value); got != want || !errors.Is(err, wantErr) {
			t.Fatal(got, err, want, wantErr)
		}
	}
	wantEvents := []string{"InstanceName", "connection", "KL_License", "KL_Kill_None", "KL_OpenCache", "KL_OpenCacheTime", "KL_OrderByNew", "clock", "clock"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatal("WapTool static sequence changed", events)
	}
}
