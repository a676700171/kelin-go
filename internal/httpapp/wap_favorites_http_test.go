package httpapp

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func favoritesTestFrame(state any) *auth.WAPLoadBodyState {
	return reflect.ValueOf(state).Elem().FieldByName("WAPLoadBodyState").Interface().(*auth.WAPLoadBodyState)
}

func favoritesBoundCallbacks(t *testing.T, value any) {
	t.Helper()
	var check func(reflect.Value)
	check = func(v reflect.Value) {
		for i := 0; i < v.NumField(); i++ {
			field, name := v.Field(i), v.Type().Field(i).Name
			if field.Kind() == reflect.Struct {
				check(field)
			} else if field.Kind() == reflect.Func && field.IsNil() {
				// Constructors have exact auth defaults; absent culture must stay absent.
				if name != "NewDetail" && name != "NewSubject" && name != "IndexOf" {
					t.Fatal("unbound callback", v.Type(), name)
				}
			}
		}
	}
	check(reflect.ValueOf(value))
}

func favoritesTransportTest[S, P, R any](t *testing.T, create func(legacy.Text) S, run func(LegacyFlow, *WAPHomepageHTTP, S, *wapFavoritesHTTPHooks[S, P, R]) error) {
	t.Helper()
	for _, scenario := range []string{"normal", "bool-only", "load-error", "load-end", "load-ended-nil", "render-error", "render-end"} {
		t.Run(scenario, func(t *testing.T) {
			generated, resolves := 0, 0
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("unexpected eager storage")
			}}}
			rounds := 1
			if scenario == "normal" {
				rounds = 2
			}
			for round := 0; round < rounds; round++ {
				s := create(legacy.TextFromString("saved-instance"))
				frame := favoritesTestFrame(s)
				h, w := bookAdminTransportHTTP()
				if round == 1 {
					h.context.Request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: "abcdefghijklmnopqrstuvwx"})
				}
				loads, renders := 0, 0
				failure := errors.New("transport failure")
				err := run(f, h, s, &wapFavoritesHTTPHooks[S, P, R]{Load: func(current S, base auth.WAPHomepageSteps, p P) error {
					loads++
					if any(current) != any(s) || favoritesTestFrame(current) != frame {
						t.Fatal("load replaced original state/frame")
					}
					favoritesBoundCallbacks(t, p)
					bookListLifecycleLocked(t, f.Sessions, true)
					input, e := base.Input.SID.Session()
					if e != nil {
						return e
					}
					tail, e := base.Completion.Tail.Session()
					if e != nil || input != tail {
						t.Fatal("different Session owners", e)
					}
					if scenario == "load-error" {
						return failure
					}
					if scenario == "load-end" || scenario == "load-ended-nil" {
						if e := h.Write(legacy.TextFromString("load-prefix")); e != nil {
							return e
						}
						e := h.End()
						if scenario == "load-ended-nil" {
							return nil
						}
						return e
					}
					return nil
				}, Render: func(current S, p R) (bool, error) {
					renders++
					if any(current) != any(s) {
						t.Fatal("renderer replaced state")
					}
					bookListLifecycleLocked(t, f.Sessions, true)
					favoritesBoundCallbacks(t, p)
					chrome := reflect.ValueOf(p).FieldByName("WAPBookLockRenderSteps").Interface().(render.WAPBookLockRenderSteps)
					frame.Lang = legacy.TextFromString("0")
					first, e := chrome.GetLang(legacy.TextFromString("first|second|third"))
					if e != nil {
						return false, e
					}
					frame.Lang = legacy.TextFromString("2")
					last, e := chrome.GetLang(legacy.TextFromString("first|second|third"))
					if e != nil || first.String() != "first" || last.String() != "third" {
						t.Fatal("chrome lost live frame language", first, last, e)
					}
					if e := chrome.Write(legacy.TextFromString("discard")); e != nil {
						return false, e
					}
					if e := chrome.Clear(); e != nil {
						return false, e
					}
					writer, e := chrome.Response()
					if e != nil {
						return false, e
					}
					if e := writer(legacy.TextFromString("render-prefix")); e != nil {
						return false, e
					}
					if scenario == "render-end" {
						return false, chrome.End()
					}
					if scenario == "render-error" {
						if e := h.Flush(); e != nil {
							return false, e
						}
						return false, failure
					}
					return scenario == "bool-only", nil
				}})
				wantRenders, wantBody := 1, "render-prefix"
				if scenario == "load-error" {
					wantRenders, wantBody = 0, ""
				} else if scenario == "load-end" || scenario == "load-ended-nil" {
					wantRenders, wantBody = 0, "load-prefix"
				}
				wantFailure := scenario == "load-error" || scenario == "render-error"
				if wantFailure && !errors.Is(err, failure) || !wantFailure && err != nil || loads != 1 || renders != wantRenders || resolves != 0 || generated != 1 || w.Code != 200 || w.Body.String() != wantBody {
					t.Fatal(err, loads, renders, resolves, generated, w.Code, w.Body.String())
				}
				if !wantFailure && !h.ended {
					t.Fatal("response not completed; render bool became a second end decision")
				}
				if got := len(w.Header().Values("Set-Cookie")); got != 1-round {
					t.Fatal("Session cookie emission/reuse", round, got)
				}
				bookListLifecycleLocked(t, f.Sessions, false)
			}
		})
	}
}

func TestWAPFavoritesHTTPTransport(t *testing.T) {
	t.Run("home", func(t *testing.T) {
		favoritesTransportTest(t, auth.NewWAPMyFavoritesState, LegacyFlow.loadMyFavoritesHTTP)
	})
	t.Run("list", func(t *testing.T) {
		favoritesTransportTest(t, auth.NewWAPFavoritesListState, LegacyFlow.loadFavoritesListHTTP)
	})
	t.Run("add", func(t *testing.T) {
		favoritesTransportTest(t, auth.NewWAPFavoritesAddState, LegacyFlow.loadFavoritesAddHTTP)
	})
	t.Run("change", func(t *testing.T) {
		favoritesTransportTest(t, auth.NewWAPFavoritesChangeState, LegacyFlow.loadFavoritesChangeHTTP)
	})
	t.Run("admin", func(t *testing.T) {
		favoritesTransportTest(t, auth.NewWAPFavoritesAdminState, LegacyFlow.loadFavoritesAdminHTTP)
	})
	t.Run("admin-mod", func(t *testing.T) {
		favoritesTransportTest(t, auth.NewWAPFavoritesAdminModState, LegacyFlow.loadFavoritesAdminModHTTP)
	})
	for _, subject := range []bool{false, true} {
		name := "delete"
		if subject {
			name = "subject-delete"
		}
		t.Run(name, func(t *testing.T) {
			favoritesTransportTest(t, auth.NewWAPFavoritesDeleteState, func(f LegacyFlow, h *WAPHomepageHTTP, s *auth.WAPFavoritesDeleteState, hooks *wapFavoritesHTTPHooks[*auth.WAPFavoritesDeleteState, auth.WAPFavoritesDeletePageSteps, render.WAPFavoritesDeleteRenderSteps]) error {
				return f.loadFavoritesDeleteHTTP(h, s, subject, hooks)
			})
		})
	}
}

func TestWAPFavoritesHTTPConstructorBeforeRequest(t *testing.T) {
	f := WAPHomepageRuntime{}
	for _, serve := range []func(*gin.Context) error{f.ServeWAPMyFavorites, f.ServeWAPFavoritesList, f.ServeWAPFavoritesAdd, f.ServeWAPFavoritesChange, f.ServeWAPFavoritesDelete, f.ServeWAPFavoritesAdmin, f.ServeWAPFavoritesAdminMod, f.ServeWAPFavoritesSubjectDelete} {
		if err := serve(nil); !errors.Is(err, auth.ErrWAPFavoritesPending) {
			t.Fatal("request/session before settings", err)
		}
	}
	value := "original-instance"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &value})
	if err != nil {
		t.Fatal(err)
	}
	got, err := (LegacyFlow{WAPSettings: settings}).favoritesInstance()
	if err != nil || got.String() != value {
		t.Fatal("wrong constructor setting", got, err)
	}
}

func TestWAPFavoritesHTTPInvalidStateBeforeTransport(t *testing.T) {
	f := LegacyFlow{}
	for _, call := range []func() error{
		func() error { return f.loadMyFavoritesHTTP(nil, nil, nil) },
		func() error { return f.loadMyFavoritesHTTP(nil, &auth.WAPMyFavoritesState{}, nil) },
		func() error {
			return f.loadMyFavoritesHTTP(nil, &auth.WAPMyFavoritesState{WAPLoadBodyState: &auth.WAPLoadBodyState{}}, nil)
		},
		func() error { return f.loadFavoritesListHTTP(nil, nil, nil) },
		func() error { return f.loadFavoritesListHTTP(nil, &auth.WAPFavoritesListState{}, nil) },
		func() error { return f.loadFavoritesAddHTTP(nil, nil, nil) },
		func() error { return f.loadFavoritesAddHTTP(nil, &auth.WAPFavoritesAddState{}, nil) },
		func() error { return f.loadFavoritesChangeHTTP(nil, nil, nil) },
		func() error { return f.loadFavoritesChangeHTTP(nil, &auth.WAPFavoritesChangeState{}, nil) },
		func() error { return f.loadFavoritesDeleteHTTP(nil, nil, false, nil) },
		func() error { return f.loadFavoritesDeleteHTTP(nil, &auth.WAPFavoritesDeleteState{}, true, nil) },
		func() error { return f.loadFavoritesAdminHTTP(nil, nil, nil) },
		func() error { return f.loadFavoritesAdminHTTP(nil, &auth.WAPFavoritesAdminState{}, nil) },
		func() error { return f.loadFavoritesAdminModHTTP(nil, nil, nil) },
		func() error { return f.loadFavoritesAdminModHTTP(nil, &auth.WAPFavoritesAdminModState{}, nil) },
	} {
		if err := call(); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}

func TestWAPFavoritesHTTPChangeHasNoNewLoginGate(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	s := auth.NewWAPFavoritesChangeState(legacy.TextFromString("original"))
	s.UserID, s.SiteID = legacy.TextFromString("0"), legacy.TextFromString("1000")
	h, w := bookAdminTransportHTTP()
	var calls []string
	err := f.loadFavoritesChangeHTTP(h, s, &wapFavoritesHTTPHooks[*auth.WAPFavoritesChangeState, auth.WAPFavoritesChangePageSteps, render.WAPFavoritesChangeRenderSteps]{
		Load: func(s *auth.WAPFavoritesChangeState, base auth.WAPHomepageSteps, p auth.WAPFavoritesChangePageSteps) error {
			p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
				calls = append(calls, key.String())
				return legacy.Text{}, nil
			}
			p.IsLogin = func(legacy.Text, legacy.Text) error { t.Fatal("new login gate"); return nil }
			p.NewSubjects = func(instance legacy.Text) (any, error) {
				if instance.String() != "original" {
					t.Fatal(instance)
				}
				return "subjects", nil
			}
			p.SubjectList = func(owner any, q auth.WAPFavoritesListQuery) ([]*auth.WAPFavoriteSubject, error) {
				if owner != "subjects" || q.Where.String() != " siteid = 1000 and userid=0" {
					t.Fatal(owner, q)
				}
				return nil, nil
			}
			// Prepared base only: this test proves leaf admission, not a real guest login.
			return auth.LoadWAPFavoritesChangePage(s, p)
		},
		Render: func(_ *auth.WAPFavoritesChangeState, p render.WAPFavoritesChangeRenderSteps) (bool, error) {
			return false, p.Write(legacy.TextFromString("change"))
		},
	})
	if err != nil || w.Body.String() != "change" || !reflect.DeepEqual(calls, []string{"action", "id", "page", "favtypeid", "tofavtypeid"}) {
		t.Fatal(err, w.Body.String(), calls)
	}
}

func TestWAPFavoritesHTTPBoundGuestLogin(t *testing.T) {
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	s := auth.NewWAPMyFavoritesState(legacy.TextFromString("saved"))
	s.UserID, s.SiteID, s.ClassID, s.SID, s.HTTPStart = legacy.TextFromString("0"), legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("guest-sid"), legacy.TextFromString("http://wap.site.test/")
	h, w := bookAdminTransportHTTP()
	err := f.loadMyFavoritesHTTP(h, s, &wapFavoritesHTTPHooks[*auth.WAPMyFavoritesState, auth.WAPMyFavoritesPageSteps, render.WAPMyFavoritesRenderSteps]{Load: func(s *auth.WAPMyFavoritesState, _ auth.WAPHomepageSteps, p auth.WAPMyFavoritesPageSteps) error {
		return p.IsLogin(s.UserID, legacy.TextFromString("myfile.aspx?siteid=1000&x=1"))
	}, Render: func(*auth.WAPMyFavoritesState, render.WAPMyFavoritesRenderSteps) (bool, error) {
		t.Fatal("guest reached renderer")
		return false, nil
	}})
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=myfile.aspx%3fsiteid%3d1000%26x%3d1&sid=guest-sid"
	if err != nil || w.Code != 302 || w.Header().Get("Location") != want || !h.ended {
		t.Fatal(err, w.Code, w.Header())
	}
}

func TestWAPFavoritesHTTPChromeUsesPreparedTopDownAndFrame(t *testing.T) {
	s := auth.NewWAPMyFavoritesState(legacy.Text{})
	s.WML = &auth.WAPWMLContext{}
	h, w := bookAdminTransportHTTP()
	base := auth.WAPHomepageSteps{}
	base.Page.Top = func(title legacy.Text, frame *auth.WAPWMLContext) (legacy.Text, error) {
		if frame != s.WML || title.String() != "original" {
			t.Fatal(title, frame)
		}
		return legacy.TextFromString("top"), nil
	}
	base.Page.Down = func(frame *auth.WAPWMLContext) (legacy.Text, error) {
		if frame != s.WML {
			t.Fatal(frame)
		}
		return legacy.TextFromString("down"), nil
	}
	base.Page.Convert = func(value legacy.Text, frame *auth.WAPWMLContext) (legacy.Text, error) {
		if frame != s.WML {
			t.Fatal(frame)
		}
		return append(value, '!'), nil
	}
	p := (LegacyFlow{}).favoritesChrome(context.Background(), s.WAPLoadBodyState, h, base)
	top, err := p.Top(legacy.TextFromString("original"), s.WML)
	if err != nil {
		t.Fatal(err)
	}
	down, err := p.Down(s.WML)
	if err != nil {
		t.Fatal(err)
	}
	body, err := p.Convert(append(top, down...), s.WML)
	if err != nil || body.String() != "topdown!" || w.Body.Len() != 0 {
		t.Fatal(err, body, w.Body.String())
	}
	if _, err := p.WEB(legacy.TextFromString("[view]")); !errors.Is(err, auth.ErrWAPWebTemplatePending) {
		t.Fatal("missing WEB became empty template", err)
	}
}

var _ WAPMyFavoritesFlow = WAPHomepageRuntime{}
var _ WAPFavoritesListFlow = WAPHomepageRuntime{}
var _ WAPFavoritesAddFlow = WAPHomepageRuntime{}
var _ WAPFavoritesChangeFlow = WAPHomepageRuntime{}
var _ WAPFavoritesDeleteFlow = WAPHomepageRuntime{}
var _ WAPFavoritesAdminFlow = WAPHomepageRuntime{}
var _ WAPFavoritesAdminModFlow = WAPHomepageRuntime{}
var _ WAPFavoritesSubjectDeleteFlow = WAPHomepageRuntime{}
