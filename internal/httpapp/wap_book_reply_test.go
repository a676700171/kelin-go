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

func bookReplyHTTPState(t *testing.T) *auth.WAPBookReplyState {
	t.Helper()
	s, err := auth.NewWAPBookReplyState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("kelin"), nil })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func bookReplyHTTP() (*WAPHomepageHTTP, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "http://wap.site.test/bbs/Book_Re.aspx?siteid=1000&id=40&action=query", strings.NewReader("id=41&action=show&reply=form"))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), w
}

func bookReplySettings(t *testing.T) *legacy.AppSettings {
	t.Helper()
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestBookReplyHTTPBindingPreservesCallbacksAndUsesBaseModel(t *testing.T) {
	var input auth.WAPBookReplyPageSteps
	v := reflect.ValueOf(&input).Elem()
	calls := make([]int, v.NumField())
	for i := 0; i < v.NumField(); i++ {
		i := i
		kind := v.Field(i).Type()
		if kind.Kind() != reflect.Func {
			continue
		}
		v.Field(i).Set(reflect.MakeFunc(kind, func([]reflect.Value) []reflect.Value {
			calls[i]++
			out := make([]reflect.Value, kind.NumOut())
			for j := range out {
				out[j] = reflect.Zero(kind.Out(j))
			}
			return out
		}))
	}
	input.Model.UserText = func(any, string) (legacy.Text, error) {
		t.Fatal("reply copied an unrelated model accessor")
		return nil, nil
	}
	marker := errors.New("base model getter")
	base := auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{User: auth.WAPBodyUserSteps{
		UserText: func(any, string) (legacy.Text, error) { return nil, marker },
	}}}
	bound := reflect.ValueOf((LegacyFlow{}).bindBookReplyPage(context.Background(), nil, base, input))
	for i := 0; i < bound.NumField(); i++ {
		field := bound.Field(i)
		if field.Kind() != reflect.Func {
			continue
		}
		args := make([]reflect.Value, field.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(field.Type().In(j))
		}
		field.Call(args)
		if calls[i] != 1 {
			t.Fatal("non-nil HTTP reply callback replaced", bound.Type().Field(i).Name)
		}
	}
	if _, err := bound.Interface().(auth.WAPBookReplyPageSteps).Model.UserText(nil, "Version"); err != marker {
		t.Fatal("HTTP reply did not share base model accessors", err)
	}
}

func TestBookReplyHTTPBindingIsLazyAndPreservesHelperFailures(t *testing.T) {
	configCalls, clockCalls := 0, 0
	cache := &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			configCalls++
			if name.String() == "InstanceName" {
				return legacy.TextFromString("cache-instance"), nil
			}
			return legacy.TextFromString("0"), nil
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
		Clock:      func() (time.Time, error) { clockCalls++; return time.Unix(1000, 0), nil },
	}
	stop := errors.New("real ShowTip/End")
	tips := 0
	base := auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{ShowTip: func(legacy.Text, legacy.Text) error { tips++; return stop }}}
	p := (LegacyFlow{WAPCache: cache}).bindBookReplyPage(context.Background(), nil, base, auth.WAPBookReplyPageSteps{})
	if configCalls != 0 || clockCalls != 0 || tips != 0 {
		t.Fatal("reply binder executed helper dependencies")
	}
	if err := p.ShowTip(nil, nil); err != stop || tips != 1 {
		t.Fatal("reply binder replaced base terminal tip", err)
	}
	if _, err := p.RequestValue(legacy.TextFromString("id")); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null HTTP receiver became default successful input", err)
	}
	value, err := p.ArrayPart(legacy.TextFromString("a|b"), '|', 1)
	if err != nil || value.String() != "b" || configCalls != 6 || clockCalls != 2 {
		t.Fatal("reply array bypassed original cache initialization", value, err, configCalls, clockCalls)
	}
	for _, value := range []legacy.Text{nil, legacy.TextFromString(""), legacy.TextFromString("+41"), legacy.TextFromString("9223372036854775808"), legacy.TextFromString("1.2")} {
		got, err := p.IsNumeric(value)
		want, wantErr := legacy.CLRIsNumericZhCN(value)
		if got != want || err != wantErr || configCalls != 6 || clockCalls != 2 {
			t.Fatal("reply numeric lost CLR semantics or reran WapTool constructor", value, got, err)
		}
	}
	if _, err := p.NewBBSBLL(nil); !errors.Is(err, repository.ErrWAPBBSListStoragePending) {
		t.Fatal("missing forum provider silently succeeded", err)
	}
	if _, err := p.GetModel(nil, 41); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null saved forum BLL did not preserve original receiver failure", err)
	}
	failure := errors.New("static WapTool configuration failed")
	bad := &auth.WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) { return nil, failure },
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) {
			t.Fatal("failed config continued connection")
			return nil, nil
		},
		Clock: func() (time.Time, error) { t.Fatal("failed config continued clock"); return time.Time{}, nil }}
	p = (LegacyFlow{WAPCache: bad}).bindBookReplyPage(context.Background(), nil, base, auth.WAPBookReplyPageSteps{})
	_, first := p.ArrayPart(nil, '|', 31)
	_, second := p.IsNumeric(legacy.TextFromString("41"))
	var typed *auth.WAPToolInitializationError
	if !errors.Is(first, failure) || !errors.As(first, &typed) || first != second {
		t.Fatal("static helper error was defaulted, reinitialized, or lost type", first, second)
	}
}

func TestBookReplyHTTPConstructorAndInvalidFramePrecedeSession(t *testing.T) {
	generated := 0
	runtime := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if err := runtime.ServeWAPBookReply(c); !errors.Is(err, legacy.ErrAppSettingsPending) {
		t.Fatal("reply configuration did not precede missing Request", err)
	}
	if generated != 0 || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("failed reply ctor acquired/published Session")
	}
	for _, s := range []*auth.WAPBookReplyState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadBookReplyHTTP(nil, s); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("invalid reply frame reached Request/Session", err)
		}
	}
	h, response := bookReplyHTTP()
	called := false
	err := (LegacyFlow{}).loadBookReplyHTTPWithHooks(h, bookReplyHTTPState(t), &wapBookReplyHTTPHooks{
		Load: func(*auth.WAPBookReplyState, auth.WAPHomepageSteps, auth.WAPBookReplyPageSteps) error {
			called = true
			return nil
		},
	})
	if !errors.Is(err, ErrSessionStoreDependencies) || called || h.committed || h.ended || response.Body.Len() != 0 || len(response.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("failed Session acquisition entered reply Load", err)
	}
}

func TestBookReplyHTTPIncomingCookieAndGeneratorErrorsPrecedeLoad(t *testing.T) {
	failure := errors.New("Cookie.Value failed")
	for _, boundary := range []string{"incoming", "cookie-value-missing", "cookie-value-error"} {
		t.Run(boundary, func(t *testing.T) {
			generated, loads := 0, 0
			f := LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}
			h, w := bookReplyHTTP()
			want := error(legacy.ErrCLRNullString)
			if boundary == "incoming" {
				h.context.Request = nil
			} else {
				h.context.Request.Header.Set("Cookie", ASPNETSessionCookieName+"=abcdefghijklmnopqrstuvwx")
				cookie := &auth.WAPLoadTailCookie{}
				want = ErrWAPHomepageHTTPPending
				if boundary == "cookie-value-error" {
					cookie.Value = func() (legacy.Text, error) { return nil, failure }
					want = failure
				}
				h.cookieObjects[ASPNETSessionCookieName] = cookie
			}
			err := f.loadBookReplyHTTPWithHooks(h, bookReplyHTTPState(t), &wapBookReplyHTTPHooks{Load: func(*auth.WAPBookReplyState, auth.WAPHomepageSteps, auth.WAPBookReplyPageSteps) error {
				loads++
				return nil
			}})
			if !errors.Is(err, want) || generated != 0 || loads != 0 || h.ended || h.committed || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("failed incoming/cookie boundary acquired Session or entered Load", err, generated, loads)
			}
		})
	}
	for _, invalid := range []bool{false, true} {
		t.Run(map[bool]string{false: "generator-error", true: "invalid-generated-id"}[invalid], func(t *testing.T) {
			generatorFailure := errors.New("session ID source failed")
			store, err := NewASPNETSessionStore(time.Minute, func() time.Time { return time.Unix(1000, 0) }, func() (string, error) {
				if invalid {
					return "invalid", nil
				}
				return "", generatorFailure
			})
			if err != nil {
				t.Fatal(err)
			}
			h, w := bookReplyHTTP()
			called := false
			err = (LegacyFlow{Sessions: store}).loadBookReplyHTTPWithHooks(h, bookReplyHTTPState(t), &wapBookReplyHTTPHooks{Load: func(*auth.WAPBookReplyState, auth.WAPHomepageSteps, auth.WAPBookReplyPageSteps) error {
				called = true
				return nil
			}})
			want := generatorFailure
			if invalid {
				want = ErrSessionStoreDependencies
			}
			if err != want || called || len(store.entries) != 0 || h.ended || h.committed || w.Body.Len() != 0 || len(w.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("failed Session ID source published Session or entered Load", err)
			}
		})
	}
}

func TestBookReplyHTTPClosedBaseKeepsRealSessionAndStops(t *testing.T) {
	for _, header := range []string{"", ASPNETSessionCookieName + "=ABCDEFGHIJKLMNOPQRSTUVWX", ASPNETSessionCookieName + "=invalid"} {
		t.Run(header, func(t *testing.T) {
			generated := 0
			f := LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ }),
				WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")},
				Now:        func() time.Time { t.Fatal("closed reply entered business clock"); return time.Time{} },
				TickCount:  func() (int32, error) { t.Fatal("closed reply entered Random"); return 0, nil }}
			h, w := bookReplyHTTP()
			h.context.Request.Header.Set("Cookie", header)
			s := bookReplyHTTPState(t)
			frame, html := s.WAPLoadBodyState, s.HTML
			if err := f.loadBookReplyHTTP(h, s); err != nil {
				t.Fatal(err)
			}
			want := "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>closed</body></html>"
			if w.Code != 200 || w.Body.String() != want || !h.ended || !h.committed || s.WAPLoadBodyState != frame || s.HTML != html || len(*html) != 0 || s.BBSBLL != nil || s.Book != nil || s.Site != nil || s.ReplyList != nil {
				t.Fatal("closed base entered reply Page_Load or invented output", w.Body.String())
			}
			cookies := w.Header().Values("Set-Cookie")
			if header == ASPNETSessionCookieName+"=ABCDEFGHIJKLMNOPQRSTUVWX" {
				if generated != 0 || len(cookies) != 0 {
					t.Fatal("valid Session ID replaced", generated, cookies)
				}
			} else {
				wantCookie, _ := ASPNETSessionCookieHeader("abcdefghijklmnopqrstuvwx")
				if generated != 1 || len(cookies) != 1 || cookies[0] != wantCookie {
					t.Fatal("missing/invalid Session handling changed", generated, cookies)
				}
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

// Storage and showclass are controlled here. Request, Page_Load preparation,
// shared frame, lazy helpers, Session and locking use production bindings.
func TestBookReplyHTTPBoundOrderSameFrameSessionAndRendererFailure(t *testing.T) {
	var stages []string
	s, err := auth.NewWAPBookReplyState(func(name legacy.Text) (legacy.Text, error) {
		stages = append(stages, name.String())
		return legacy.TextFromString("kelin"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	frame, wml, html := s.WAPLoadBodyState, s.WML, s.HTML
	s.Output = legacy.TextFromString("FORBIDDEN_INDEX_OUTPUT")
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { stages = append(stages, "session") })}
	f.WAPCache = &auth.WAPCacheRuntime{Config: f.WAPSettings.GetAppString,
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
		Clock:      func() (time.Time, error) { return time.Unix(1000, 0), nil }}
	h, w := bookReplyHTTP()
	err = f.loadBookReplyHTTPWithHooks(h, s, &wapBookReplyHTTPHooks{Load: func(got *auth.WAPBookReplyState, base auth.WAPHomepageSteps, page auth.WAPBookReplyPageSteps) error {
		stages = append(stages, "load")
		bookListLifecycleLocked(t, f.Sessions, true)
		if got != s || got.WAPLoadBodyState != frame || got.WML != wml || got.HTML != html || got.BBSBLL != nil || got.Book != nil {
			t.Fatal("reply loader replaced shared frame or constructed a fake book")
		}
		if base.Body.ShowTip == nil || base.Page.Visit == nil || base.Page.Top == nil || page.RequestValue == nil || page.NewBBSBLL == nil || page.GetModel == nil || page.Model.UserText == nil {
			t.Fatal("reply/base helper bindings missing")
		}
		value, err := page.RequestValue(legacy.TextFromString("id"))
		if err != nil || value.String() != "41" {
			t.Fatal("reply request lost Form-before-Query", value, err)
		}
		input, err := base.Input.SID.Session()
		if err != nil || input == nil {
			t.Fatal("reply SID Session missing", err)
		}
		if err := input.Set(legacy.TextFromString("reply-scope"), legacy.TextFromString("same-session")); err != nil {
			t.Fatal(err)
		}
		tail, err := base.Completion.Tail.Session()
		if err != nil || tail != input {
			t.Fatal("reply Session/Tail owners diverged", err)
		}
		item, err := tail.Get(legacy.TextFromString("reply-scope"))
		if err != nil || item == nil {
			t.Fatal("reply Session value missing", err)
		}
		value, err = item.ToString()
		if err != nil || value.String() != "same-session" {
			t.Fatal("reply shared Session value changed", value, err)
		}
		got.ClassID, got.SiteID = legacy.TextFromString("7"), legacy.TextFromString("1000")
		got.Class.TypePath = legacy.TextFromString("BBS/INDEX.ASPX")
		parts := make([]string, 32)
		parts[31] = "1"
		site := auth.NewWAPUserModel()
		site.Version = legacy.TextFromString(strings.Join(parts, "|"))
		got.Site = site
		book := auth.NewWAPBBSModel()
		owner := &struct{ name string }{"saved-reply-bll"}
		page.NewBBSBLL = func(instance legacy.Text) (any, error) {
			stages = append(stages, "bbs")
			if instance.String() != "kelin" {
				t.Fatal("Page_Load changed constructor instance", instance)
			}
			return owner, nil
		}
		page.GetModel = func(saved any, id int64) (*auth.WAPBBSModel, error) {
			stages = append(stages, "getmodel")
			if saved != owner || got.BBSBLL != owner || id != 41 {
				t.Fatal("Page_Load lost saved owner or real form ID", saved, id)
			}
			return book, nil
		}
		page.ShowClass = func(current *auth.WAPBookReplyState) error {
			stages = append(stages, "showclass")
			bookListLifecycleLocked(t, f.Sessions, true)
			if current != got || current.WAPLoadBodyState != frame || current.Book != book || current.Site != site || current.HTML != html || current.NeedPasswordFlag.String() != "1" || current.Reply.String() != "form" || current.Action.String() != "show" {
				t.Fatal("bound Page_Load lost live shared frame or original stores")
			}
			return nil
		}
		return auth.LoadWAPBookReplyPage(got, page)
	}, Render: func(got *auth.WAPBookReplyState, _ render.WAPBookReplyRenderSteps) (bool, error) {
		stages = append(stages, "render")
		bookListLifecycleLocked(t, f.Sessions, true)
		if got != s || got.WAPLoadBodyState != frame || got.HTML != html {
			t.Fatal("reply renderer did not receive the loaded frame")
		}
		return false, auth.ErrWAPBookReplyPending
	}})
	if err != auth.ErrWAPBookReplyPending {
		t.Fatal("injected reply renderer failure became success", err)
	}
	if !reflect.DeepEqual(stages, []string{"InstanceName", "KL_CheckBBSreCount", "KL_CheckIPTime", "session", "load", "bbs", "getmodel", "showclass", "render"}) || h.ended || h.committed || w.Body.Len() != 0 {
		t.Fatal("reply lifecycle order/pending transport changed", stages, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestBookReplyHTTPFailurePreservesPrefixAndUnlocks(t *testing.T) {
	for _, failure := range []error{auth.ErrWAPBookReplyPending, repository.ErrWAPBBSListStoragePending, ErrWAPHomepageResponseEnded, errors.New("native reply error")} {
		t.Run(failure.Error(), func(t *testing.T) {
			f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
			h, w := bookReplyHTTP()
			err := f.loadBookReplyHTTPWithHooks(h, bookReplyHTTPState(t), &wapBookReplyHTTPHooks{Load: func(*auth.WAPBookReplyState, auth.WAPHomepageSteps, auth.WAPBookReplyPageSteps) error {
				bookListLifecycleLocked(t, f.Sessions, true)
				if err := h.Write(legacy.TextFromString("partial")); err != nil {
					return err
				}
				return failure
			}})
			if err != failure || h.ended || h.committed || h.buffer.String() != "partial" || w.Body.Len() != 0 {
				t.Fatal("reply failure was erased, swallowed, or falsely completed", err, w.Body.String())
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

func TestBookReplyHTTPActualEndAndUnrelatedError(t *testing.T) {
	for _, result := range []string{"sentinel", "already-ended", "ordinary-error"} {
		t.Run(result, func(t *testing.T) {
			f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
			h, w := bookReplyHTTP()
			failure := errors.New("unrelated after End")
			err := f.loadBookReplyHTTPWithHooks(h, bookReplyHTTPState(t), &wapBookReplyHTTPHooks{Load: func(*auth.WAPBookReplyState, auth.WAPHomepageSteps, auth.WAPBookReplyPageSteps) error {
				if err := h.Write(legacy.TextFromString("terminal")); err != nil {
					return err
				}
				end := h.End()
				if result == "already-ended" {
					return nil
				}
				if result == "ordinary-error" {
					return failure
				}
				return end
			}})
			if result == "ordinary-error" && err != failure || result != "ordinary-error" && err != nil {
				t.Fatal("actual End swallowed unrelated error or failed sentinel handling", err)
			}
			if !h.ended || !h.committed || w.Body.String() != "terminal" {
				t.Fatal("actual reply End duplicated/lost output", w.Body.String())
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}
