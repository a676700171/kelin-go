package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func bookAddTransportState(t *testing.T) *auth.WAPBookAddState {
	t.Helper()
	s, err := auth.NewWAPBookAddState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("kelin"), nil })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func bookAddTransportHTTP(method, query, body string) (*WAPHomepageHTTP, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, "http://wap.site.test/bbs/Book_View_Add.aspx?siteid=1000&classid=42&"+query, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), w
}

func bookAddTransportModels(s *auth.WAPBookAddState, guests bool) {
	x := legacy.TextFromString
	s.SiteID, s.ClassID, s.UserID, s.Lang = x("1000"), x("42"), x("0"), x("0")
	s.HTTPStart, s.SID = x("http://wap.site.test/"), x("-4-0-0-0-320")
	flags := make([]string, 32)
	for i := range flags {
		flags[i] = "0"
	}
	flags[27] = ""
	if guests {
		flags[11] = "1"
	}
	s.Class = &auth.WAPClassModel{TypePath: x("BBS/INDEX.ASPX"), SmallImg: x(strings.Join(flags, "|")), BBSFace: x("_"), BBSType: x("_"), Admin: x("")}
	site := auth.NewWAPUserModel()
	site.Version, site.CharFilter = x(strings.Repeat("0|", 31)+"0"), x("")
	s.Site, s.User = site, auth.NewWAPUserModel()
}

func TestWAPBookAddTransportConstructorAndInvalidFramePrecedeSession(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if err := f.ServeWAPBookAdd(c); !errors.Is(err, legacy.ErrAppSettingsPending) {
		t.Fatal("add constructor configuration did not precede missing Request", err)
	}
	if generated != 0 || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("failed constructor acquired or published Session")
	}
	for _, state := range []*auth.WAPBookAddState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadBookAddHTTP(nil, state); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("invalid frame entered Request/Session", err)
		}
	}
	h, response := bookAddTransportHTTP(http.MethodGet, "", "")
	err := (LegacyFlow{}).loadBookAddHTTPWithHooks(h, bookAddTransportState(t), &wapBookAddHTTPHooks{
		Load: func(*auth.WAPBookAddState, auth.WAPHomepageSteps, auth.WAPBookAddPageSteps) error {
			t.Fatal("missing Session entered Load")
			return nil
		},
	})
	if !errors.Is(err, ErrSessionStoreDependencies) || h.committed || h.ended || response.Body.Len() != 0 || len(response.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("missing Session was bypassed", err)
	}
}

// Controlled Load/render boundaries retain real binders, Session acquisition,
// request lock and transport. No whole-page database acceptance is claimed.
func TestWAPBookAddTransportLazyBindingsSameFrameAndSession(t *testing.T) {
	generated, resolves, cacheCalls, clocks, ticks := 0, 0, 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }),
		WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("unexpected BLL resolve")
		}},
		Now: func() time.Time { clocks++; return time.Unix(1000, 0) }, TickCount: func() (int32, error) { ticks++; return 0, nil },
	}
	f.WAPCache = &auth.WAPCacheRuntime{
		Config:     func(name legacy.Text) (legacy.Text, error) { cacheCalls++; return f.WAPSettings.GetAppString(name) },
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { cacheCalls++; return nil, nil },
		Clock:      func() (time.Time, error) { cacheCalls++; return time.Unix(1000, 0), nil },
	}
	var owner *aspnetSessionEntry
	for _, existing := range []bool{false, true} {
		s := bookAddTransportState(t)
		frame, wml, html, bbs := s.WAPLoadBodyState, s.WML, s.HTML, s.BBS
		h, w := bookAddTransportHTTP(http.MethodPost, "action=query&page=9", "action=class&page=2")
		if existing {
			h.context.Request.Header.Set("Cookie", ASPNETSessionCookieName+"=abcdefghijklmnopqrstuvwx")
		}
		var stages []string
		err := f.loadBookAddHTTPWithHooks(h, s, &wapBookAddHTTPHooks{
			Load: func(current *auth.WAPBookAddState, base auth.WAPHomepageSteps, page auth.WAPBookAddPageSteps) error {
				stages = append(stages, "load")
				bookListLifecycleLocked(t, f.Sessions, true)
				if current != s || current.WAPLoadBodyState != frame || current.WML != wml || current.HTML != html || current.BBS != bbs || current.InstanceName.String() != "kelin" || page.Submit == nil || page.IsLogin == nil || page.RequestValue == nil || page.ArrayPart == nil || page.IsNumeric == nil || page.CheckManager == nil || page.IsCheckManager == nil || page.IsUserManager == nil || page.Visit == nil || page.ShowTip == nil || page.RegistrationMinutes == nil || page.MyID == nil || page.CardIDNames == nil || page.User.UserText == nil || page.User.UserNumber == nil {
					t.Fatal("add transport lost constructor/shared frame or live callbacks")
				}
				if resolves != 0 || cacheCalls != 0 || clocks != 0 || ticks != 0 || current.Site != nil || h.committed || h.ended {
					t.Fatal("binders eagerly executed dependencies or output")
				}
				input, err := base.Input.SID.Session()
				if err != nil || input == nil {
					t.Fatal("input Session missing", err)
				}
				tail, err := base.Completion.Tail.Session()
				if err != nil || input != tail {
					t.Fatal("input and tail Session owners differ", err)
				}
				f.Sessions.mu.Lock()
				entry := f.Sessions.entries["abcdefghijklmnopqrstuvwx"]
				f.Sessions.mu.Unlock()
				if !existing {
					owner = entry
					if err := input.Set(legacy.TextFromString("add-transport"), legacy.TextFromString("same-session")); err != nil {
						t.Fatal(err)
					}
				} else {
					marker, err := tail.Get(legacy.TextFromString("add-transport"))
					if err != nil || marker == nil || entry != owner {
						t.Fatal("existing Session cookie replaced the saved owner/value", err)
					}
					value, err := marker.ToString()
					if err != nil || value.String() != "same-session" {
						t.Fatal("saved Session value changed", err, value)
					}
				}
				bookAddTransportModels(current, true)
				value, err := page.RequestValue(legacy.TextFromString("action"))
				if err != nil || value.String() != "class" {
					t.Fatal("real add request lost Form-before-Query", value, err)
				}
				return nil
			},
			Render: func(current *auth.WAPBookAddState, page render.WAPBookAddRenderSteps) (bool, error) {
				stages = append(stages, "render")
				bookListLifecycleLocked(t, f.Sessions, true)
				if current != s || current.WAPLoadBodyState != frame || current.WML != wml || current.HTML != html || current.BBS != bbs || page.Response == nil || page.Write == nil || page.Clear == nil || page.End == nil || page.Top == nil || page.Down == nil || page.Convert == nil || page.GetLang == nil || page.GetVS == nil || page.WEB == nil || page.URLEncode == nil || page.SiteText == nil || page.SiteNumber == nil || page.UserNumber == nil || page.SiteMoneyName == nil {
					t.Fatal("render lost original receiver or a live callback")
				}
				write, err := page.Response()
				if err != nil || write == nil {
					t.Fatal("render Response missing", err)
				}
				if err := write(legacy.TextFromString("add-transport")); err != nil {
					return false, err
				}
				if h.committed || w.Body.Len() != 0 || resolves != 0 || cacheCalls != 0 || clocks != 0 || ticks != 0 {
					t.Fatal("render published early or reached an unrelated business edge")
				}
				return false, nil
			},
		})
		if err != nil || !reflect.DeepEqual(stages, []string{"load", "render"}) || w.Body.String() != "add-transport" || w.Code != http.StatusOK || !h.ended || !h.committed || generated != 1 {
			t.Fatal("add transport order/completion differs", err, stages, w.Code, w.Body.String(), generated)
		}
		cookies := w.Header().Values("Set-Cookie")
		if existing && len(cookies) != 0 || !existing && len(cookies) != 1 {
			t.Fatal("new/existing Session emission differs", existing, cookies)
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPBookAddTransportGuestPageLoadEndsBeforeSubmit(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	s := bookAddTransportState(t)
	h, w := bookAddTransportHTTP(http.MethodPost, "action=class&page=9", "action=gomod&page=2&book_title=plain&book_content=plain")
	renders, submits := 0, 0
	err := f.loadBookAddHTTPWithHooks(h, s, &wapBookAddHTTPHooks{
		Load: func(current *auth.WAPBookAddState, _ auth.WAPHomepageSteps, page auth.WAPBookAddPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			bookAddTransportModels(current, false)
			page.ArrayPart = func(v legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
				return auth.BasePageArrayPart(v, delimiter, index), nil
			}
			page.Submit = func(*auth.WAPBookAddState) error { submits++; return nil }
			return auth.LoadWAPBookAddPage(current, page)
		},
		Render: func(*auth.WAPBookAddState, render.WAPBookAddRenderSteps) (bool, error) { renders++; return false, nil },
	})
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=bbs%2fbook_view_add.aspx%3fsiteid%3d1000%26classid%3d42%26page%3d2&sid=-4-0-0-0-320"
	if err != nil || submits != 0 || renders != 0 || !h.ended || w.Code != http.StatusFound || w.Header().Get("Location") != want || s.Action.String() != "gomod" || s.Page.String() != "2" || s.BookTitle.String() != "" || s.BookContent.String() != "" {
		t.Fatal("real guest login failed to stop submit at original Page_Load boundary", err, submits, renders, w.Code, w.Header(), s.Action, s.Page)
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPBookAddTransportGETPageLoadDoesNotWrite(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	s := bookAddTransportState(t)
	h, w := bookAddTransportHTTP(http.MethodGet, "action=class&page=3", "")
	err := f.loadBookAddHTTPWithHooks(h, s, &wapBookAddHTTPHooks{
		Load: func(current *auth.WAPBookAddState, _ auth.WAPHomepageSteps, page auth.WAPBookAddPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			bookAddTransportModels(current, true)
			page.ArrayPart = func(v legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
				return auth.BasePageArrayPart(v, delimiter, index), nil
			}
			page.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { return legacy.TextFromString("0"), nil }
			page.IsNumeric = func(legacy.Text) (bool, error) { return true, nil }
			page.Submit = func(*auth.WAPBookAddState) error { t.Fatal("GET display submitted a post"); return nil }
			page.Visit = func(legacy.Text) error { t.Fatal("GET display performed a business write"); return nil }
			return auth.LoadWAPBookAddPage(current, page)
		},
		Render: func(current *auth.WAPBookAddState, p render.WAPBookAddRenderSteps) (bool, error) {
			if current != s || current.Action.String() != "class" || current.Page.String() != "3" || current.INFO.String() != "" || current.BookTitle.String() != "" || current.BookContent.String() != "" {
				t.Fatal("GET Page_Load changed display fields or manufactured submit success")
			}
			return false, p.Write(legacy.TextFromString("form-display"))
		},
	})
	if err != nil || w.Code != http.StatusOK || w.Body.String() != "form-display" {
		t.Fatal("GET Page_Load did not finish through original display branch", err, w.Code, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPBookAddTransportRendererEndAndErrorReleaseSession(t *testing.T) {
	for _, mode := range []string{"end-nil", "end-sentinel", "end-error", "error", "unended-sentinel"} {
		t.Run(mode, func(t *testing.T) {
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
			h, w := bookAddTransportHTTP(http.MethodGet, "action=class", "")
			failure := errors.New("controlled renderer failure")
			err := f.loadBookAddHTTPWithHooks(h, bookAddTransportState(t), &wapBookAddHTTPHooks{
				Load: func(*auth.WAPBookAddState, auth.WAPHomepageSteps, auth.WAPBookAddPageSteps) error { return nil },
				Render: func(*auth.WAPBookAddState, render.WAPBookAddRenderSteps) (bool, error) {
					bookListLifecycleLocked(t, f.Sessions, true)
					if err := h.Write(legacy.TextFromString("partial")); err != nil {
						return false, err
					}
					if mode == "error" {
						return false, failure
					}
					if mode == "unended-sentinel" {
						return false, ErrWAPHomepageResponseEnded
					}
					end := h.End()
					if mode == "end-nil" {
						return true, nil
					}
					if mode == "end-error" {
						return true, failure
					}
					return true, end
				},
			})
			switch mode {
			case "end-nil", "end-sentinel":
				if err != nil || !h.ended || !h.committed || w.Body.String() != "partial" {
					t.Fatal("real terminal render was not preserved", err, w.Body.String())
				}
			case "end-error":
				if !errors.Is(err, failure) || !h.ended || w.Body.String() != "partial" {
					t.Fatal("ended non-sentinel failure was incorrectly swallowed", err)
				}
			default:
				want := failure
				if mode == "unended-sentinel" {
					want = ErrWAPHomepageResponseEnded
				}
				if !errors.Is(err, want) || h.ended || h.committed || w.Body.Len() != 0 || h.buffer.String() != "partial" {
					t.Fatal("failed renderer fabricated End/completion or lost its partial buffer", err)
				}
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

func TestWAPBookAddTransportPageAndRenderPreserveOverrides(t *testing.T) {
	var page auth.WAPBookAddPageSteps
	var renderSteps render.WAPBookAddRenderSteps
	var submit auth.WAPBookAddSubmitSteps
	for _, input := range []any{&page, &renderSteps, &submit} {
		v := reflect.ValueOf(input).Elem()
		calls := make([]int, v.NumField())
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).Kind() != reflect.Func {
				continue
			}
			i, kind := i, v.Field(i).Type()
			v.Field(i).Set(reflect.MakeFunc(kind, func([]reflect.Value) []reflect.Value {
				calls[i]++
				out := make([]reflect.Value, kind.NumOut())
				for j := range out {
					out[j] = reflect.Zero(kind.Out(j))
				}
				return out
			}))
		}
		var bound reflect.Value
		if input == &page {
			bound = reflect.ValueOf((LegacyFlow{}).bindBookAddPage(context.Background(), nil, nil, auth.WAPHomepageSteps{}, page))
		} else if input == &renderSteps {
			bound = reflect.ValueOf((LegacyFlow{}).bindBookAddRender(context.Background(), nil, nil, auth.WAPHomepageSteps{}, renderSteps))
		} else {
			bound = reflect.ValueOf((LegacyFlow{}).bindBookAddSubmit(context.Background(), nil, nil, auth.WAPHomepageSteps{}, nil, submit))
		}
		for i := 0; i < bound.NumField(); i++ {
			field := bound.Field(i)
			if field.Kind() != reflect.Func {
				continue
			}
			if calls[i] != 0 {
				t.Fatal("binding eagerly evaluated an override", bound.Type().Field(i).Name)
			}
			args := make([]reflect.Value, field.Type().NumIn())
			for j := range args {
				args[j] = reflect.Zero(field.Type().In(j))
			}
			field.Call(args)
			if calls[i] != 1 {
				t.Fatal("binding replaced an explicit callback", bound.Type().Field(i).Name)
			}
		}
	}
}

// Input and guard endpoints use an explicit ordinary ASCII fixture. The
// original submit algorithm, real Session bridge and production pending Add
// remain intact; no INSERT/reward or positive storage acceptance is simulated.
func TestWAPBookAddTransportSubmitPendingAddRetainsRealSessionContent(t *testing.T) {
	x := legacy.TextFromString
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	s := bookAddTransportState(t)
	bookAddTransportModels(s, true)
	s.UserID, s.CheckBBSCount, s.NeedPasswordFlag = x("17"), x("0"), x("0")
	user := s.User.(*auth.WAPUserModel)
	user.UserID, user.Nickname, user.Money = 17, x("member"), 100
	flags := make([]string, 32)
	for i := range flags {
		flags[i] = "0"
	}
	flags[21], flags[24], flags[25] = "", "2", "2"
	s.Class.SmallImg = x(strings.Join(flags, "|"))
	h, _ := bookAddTransportHTTP(http.MethodPost, "", "")
	session, _, err := f.Sessions.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	unlock := session.LockRequest()
	defer unlock()
	bookListLifecycleLocked(t, f.Sessions, true)
	base := BindWAPHomepageSession(auth.WAPHomepageSteps{}, session)
	base.Body.User = auth.WAPUserModelAccessors()
	clockCalls := 0
	base.Body.Clock = func() (time.Time, error) {
		clockCalls++
		return time.Date(2026, 11, 2, 12, 0, 0, 0, legacy.Shanghai()), nil
	}
	values := map[string]legacy.Text{"book_title": x("plain"), "book_content": x("ordinary-content"), "needpw": x(""), "face": x(""), "stype": x(""), "viewtype": x("0"), "viewmoney": x("0"), "reshow": x("0"), "sendmoney": x("0")}
	owner := &struct{ label string }{"controlled-saved-bbs-owner"}
	var model *auth.WAPBBSModel
	newBLL, locks, writes := 0, 0, 0
	p := f.bindBookAddSubmit(context.Background(), s, h, base, session, auth.WAPBookAddSubmitSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) { return values[key.String()], nil },
		ArrayPart: func(value legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			return auth.BasePageArrayPart(value, delimiter, index), nil
		},
		IsNumeric: legacy.CLRIsNumericZhCN,
		IndexOf:   func(value, query legacy.Text) (int, error) { return strings.Index(value.String(), query.String()), nil },
		LockUser:  func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { locks++; return -1, nil },
		NewBBSBLL: func(instance legacy.Text) (any, error) {
			newBLL++
			if instance.String() != "kelin" {
				t.Fatal("saved submit constructor instance changed", instance)
			}
			return owner, nil
		},
		NewModel:  func() (*auth.WAPBBSModel, error) { model = auth.NewWAPBBSModel(); return model, nil },
		UpdateSQL: func(any, legacy.Text) (int64, error) { writes++; return 0, errors.New("unexpected reward write") },
		Visit:     func(legacy.Text) error { writes++; return errors.New("unexpected visit write") },
		ClearBBS:  func(legacy.Text) error { writes++; return errors.New("unexpected cache clear") },
		ClearTemp: func(legacy.Text) error { writes++; return errors.New("unexpected cache clear") },
	})
	if clockCalls != 0 || newBLL != 0 || locks != 0 || writes != 0 || h.committed || h.ended {
		t.Fatal("submit binding eagerly evaluated a business callback")
	}
	gotSession, err := p.Session()
	if err != nil || gotSession != session {
		t.Fatal("submit bridge replaced acquired Session", err, gotSession)
	}
	if err := p.SessionSet(gotSession, x("content"), x("before")); err != nil {
		t.Fatal(err)
	}
	input, err := base.Input.SID.Session()
	if err != nil || input == nil {
		t.Fatal(err)
	}
	marker, err := input.Get(x("content"))
	if err != nil || marker == nil {
		t.Fatal("submit SessionSet not visible to real SID Session", err)
	}
	value, err := marker.ToString()
	if err != nil || value.String() != "before" {
		t.Fatal("submit/SID Session value differs", err, value)
	}
	if id, err := p.Add(owner, auth.NewWAPBBSModel()); !errors.Is(err, auth.ErrWAPBookAddPending) || id != 0 || writes != 0 {
		t.Fatal("unverified normal publication crossed pending Add", id, err, writes)
	}
	err = auth.LoadWAPBookAddSubmit(s, p)
	if !errors.Is(err, auth.ErrWAPBookAddPending) || s.INFO.String() != "" || s.ERROR.String() != "" || s.GetID != 0 || writes != 0 || newBLL != 1 || locks != 1 || clockCalls != 2 || model == nil || model.BookTitle.String() != "plain" || model.BookContent.String() != "ordinary-content" || model.BookPub.String() != "17" || model.BookClassID != 42 || model.UserID != 1000 {
		t.Fatal("normal submit did not stop narrowly at the actual pending Add", err, s.INFO, s.ERROR, s.GetID, writes, newBLL, locks, clockCalls, model)
	}
	tail, err := base.Completion.Tail.Session()
	if err != nil || tail != input {
		t.Fatal("submit split the SID/Tail Session adapter", err)
	}
	marker, err = tail.Get(x("content"))
	if err != nil || marker == nil {
		t.Fatal("pre-Add Session.content mutation disappeared", err)
	}
	value, err = marker.ToString()
	if err != nil || value.String() != "plain" {
		t.Fatal("pending Add reverted the original Session.content mutation", err, value)
	}
	bookListLifecycleLocked(t, f.Sessions, true)
}
