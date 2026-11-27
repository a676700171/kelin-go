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
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f profileDispatchFlow) ServeWAPBBSAdminList(c *gin.Context) error { return f.serve(c) }

func bbsAdminListHTTPState(t *testing.T) *auth.WAPBBSAdminListState {
	t.Helper()
	s, err := auth.NewWAPBBSAdminListState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-admin-list"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = rightHTTPState(t).WAPLoadBodyState
	s.SelfAuthorization.Active = false
	return s
}

func TestWAPBBSAdminListHTTPRawMethodsCaseAndPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/admin_userlistWAP.aspx", "/BBS/AdMiN_UsErLiStWaP.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?action=gocheckall&state=2&key=q%2526raw", strings.NewReader("action=gotop&state=1&id=9"))
			calls := 0
			f := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, err := io.ReadAll(c.Request.Body)
				if err != nil || c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "action=gocheckall&state=2&key=q%2526raw" || string(body) != "action=gotop&state=1&id=9" {
					t.Fatal("raw admin list request changed", err)
				}
				c.Status(http.StatusOK)
				_, _ = c.Writer.WriteString("admin-list-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "admin-list-prefix" {
				t.Fatal(calls, w.Code, w.Body.String())
			}
			w = httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != 503 {
				t.Fatal("unbound route status", w.Code)
			}
		}
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodPut, path, nil))
		if w.Code != 404 {
			t.Fatal("invented admin list method", w.Code)
		}
	}
}

func TestWAPBBSAdminListHTTPSharedSessionLazyBindingsAndClosedBase(t *testing.T) {
	t.Run("shared-lazy", func(t *testing.T) {
		generated, resolves, renders := 0, 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("eager admin list provider")
		}}}
		s := bbsAdminListHTTPState(t)
		h, w := bookAdminTransportHTTP()
		err := f.loadBBSAdminListHTTPWithHooks(h, s, &wapBBSAdminListHTTPHooks{
			Load: func(cur *auth.WAPBBSAdminListState, base auth.WAPHomepageSteps, p auth.WAPBBSAdminListPageSteps) error {
				bookListLifecycleLocked(t, f.Sessions, true)
				a, err := base.Input.SID.Session()
				if err != nil {
					return err
				}
				b, err := base.Completion.Tail.Session()
				if err != nil || a != b || cur != s || resolves != 0 || p.RequestValue == nil || p.Query == nil || p.CheckManager == nil || p.ShowTip == nil || p.CheckFunction == nil || p.NewBLL == nil || p.GetListCount == nil || p.GetListVo == nil || p.SetTotal == nil || p.UpdateSQL == nil || p.SetClassText == nil || p.SetClassNumber == nil || p.SiteNumber == nil || p.UserText == nil {
					t.Fatal("shared live/lazy binding", err)
				}
				if got, err := p.ParseInt64(legacy.TextFromString(" +009 ")); err != nil || got != 9 {
					t.Fatal(got, err)
				}
				if got, err := p.Int64Text(-9223372036854775808); err != nil || got.String() != "-9223372036854775808" {
					t.Fatal(got, err)
				}
				if got, err := p.URLEncode(legacy.TextFromString("a /&")); err != nil || got.String() != "a+%2f%26" {
					t.Fatal(got, err)
				}
				return nil
			},
			Render: func(cur *auth.WAPBBSAdminListState, p render.WAPBBSAdminListRenderSteps) (bool, error) {
				renders++
				bookListLifecycleLocked(t, f.Sessions, true)
				if cur != s || p.Top == nil || p.Down == nil || p.Convert == nil || p.URLEncode == nil || p.Response == nil {
					t.Fatal("renderer binding")
				}
				write, err := p.Response()
				if err != nil {
					return false, err
				}
				return false, write(legacy.TextFromString("admin-list-transport"))
			},
		})
		if err != nil || generated != 1 || resolves != 0 || renders != 1 || w.Body.String() != "admin-list-transport" {
			t.Fatal(err, generated, resolves, renders, w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	})
	t.Run("closed-base", func(t *testing.T) {
		f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil), WAPStatics: &WAPPageStatics{CloseTip: legacy.TextFromString("closed")}}
		h, w := bookAdminTransportHTTP()
		s, _ := auth.NewWAPBBSAdminListState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
		err := f.loadBBSAdminListHTTPWithHooks(h, s, &wapBBSAdminListHTTPHooks{Render: func(*auth.WAPBBSAdminListState, render.WAPBBSAdminListRenderSteps) (bool, error) {
			t.Fatal("closed base reached render")
			return false, nil
		}})
		if err != nil || !h.ended || w.Code != 200 || w.Body.String() != "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>closed</body></html>" || s.List != nil {
			t.Fatal(err, h.ended, w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	})
	for _, invalid := range []*auth.WAPBBSAdminListState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if err := (LegacyFlow{}).loadBBSAdminListHTTPWithHooks(nil, invalid, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}

func TestWAPBBSAdminListHTTPRealGuestManagerStopsBeforeStorage(t *testing.T) {
	x := legacy.TextFromString
	resolves := 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("guest constructed storage")
	}}}
	s, _ := auth.NewWAPBBSAdminListState(func(legacy.Text) (legacy.Text, error) { return x("saved"), nil })
	s.UserID, s.SiteID, s.ClassID, s.SID, s.HTTPStart = x("0"), x("1000"), x("42"), x("guest-sid"), x("http://wap.site.test/")
	h, w := bookAdminTransportHTTP()
	h.context.Request.URL.Path = "/bbs/admin_userlistWAP.aspx"
	err := f.loadBBSAdminListHTTPWithHooks(h, s, &wapBBSAdminListHTTPHooks{
		Load: func(cur *auth.WAPBBSAdminListState, _ auth.WAPHomepageSteps, p auth.WAPBBSAdminListPageSteps) error {
			p.RequestValue = func(legacy.Text) (legacy.Text, error) { return x("gocheckall"), nil }
			p.Query = func() (legacy.Text, error) { return x("bbs/admin_userlistWAP.aspx?siteid=1000&amp;classid=42"), nil }
			return auth.LoadWAPBBSAdminListPage(cur, p)
		},
		Render: func(*auth.WAPBBSAdminListState, render.WAPBBSAdminListRenderSteps) (bool, error) {
			t.Fatal("guest denial reached renderer")
			return false, nil
		},
	})
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=bbs%2fadmin_userlistWAP.aspx%3fsiteid%3d1000%26classid%3d42&sid=guest-sid"
	if err != nil || resolves != 0 || w.Code != http.StatusFound || w.Header().Get("Location") != want || !h.ended || s.List != nil || s.ERROR.String() != "" {
		t.Fatal(err, resolves, w.Code, w.Header(), s.ERROR)
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPBBSAdminListHTTPRealCollectionsAndModelSetterBoundaries(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ name, query, form, want string }{
		{"query-repeat", "key=q%2526raw&KEY=two%2B", "", "q%26raw,two+"},
		{"empty-form-fallback", "key=query%2526raw", "key=", "query%26raw"},
		{"form-repeat", "", "key=one&KEY=two", "one,two"},
		{"form-wins", "key=ignored&KEY=also-ignored", "key=form%2526raw", "form%26raw"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t)}
			s := bbsAdminListHTTPState(t)
			h, _ := bookAdminTransportHTTP()
			h.context.Request = httptest.NewRequest(http.MethodPost, "/bbs/admin_userlistWAP.aspx?"+tc.query, strings.NewReader(tc.form))
			h.context.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if _, err := h.RequestValue(x("key")); !errors.Is(err, ErrWAPHomepageHTTPPending) {
				t.Fatal("unbound request filter", err)
			}
			base := auth.WAPHomepageSteps{}.WithUserModelAccessors()
			base = f.bindHomepageMessage(base, s.WAPLoadBodyState, h)
			base = f.bindHomepageRequestValue(h, s.WAPLoadBodyState, base)
			if h.options.RequestValue == nil || base.Body.ShowTip == nil {
				t.Fatal("real request/filter/tip prerequisites are absent")
			}
			p := f.bindBBSAdminListPage(context.Background(), s, h, base, auth.WAPBBSAdminListPageSteps{})
			got, err := p.RequestValue(x("key"))
			if err != nil || got.String() != tc.want {
				t.Fatal(err, got)
			}
		})
	}
	t.Run("observer-before-store-saved-receiver", func(t *testing.T) {
		f := LegacyFlow{WAPSettings: bookReplySettings(t)}
		s := bbsAdminListHTTPState(t)
		h, _ := bookAdminTransportHTTP()
		original, next := s.Class, &auth.WAPClassModel{}
		stop := errors.New("observer stop")
		base := auth.WAPHomepageSteps{}
		base.Class.ObserveSet = func(model *auth.WAPClassModel, name string, _ any) error {
			if model != original {
				t.Fatal("setter lost original model")
			}
			s.Class = next
			if name == "siteimg" {
				return stop
			}
			return nil
		}
		p := f.bindBBSAdminListPage(context.Background(), s, h, base, auth.WAPBBSAdminListPageSteps{})
		if err := p.SetClassText(original, "classname", x("new")); err != nil || original.Name.String() != "new" || next.Name != nil {
			t.Fatal(err)
		}
		if err := p.SetClassText(original, "siteimg", x("blocked")); !errors.Is(err, stop) || original.SiteImg.String() == "blocked" {
			t.Fatal(err)
		}
		if err := p.SetClassNumber(original, "classid", 8); err != nil || original.ClassID != 8 || next.ClassID != 0 {
			t.Fatal(err)
		}
		if err := p.SetClassText(nil, "classname", x("null")); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	})
}

func TestWAPBBSAdminListHTTPUnacceptedStorageDoesNotFakeSuccess(t *testing.T) {
	for _, phase := range []string{"read", "write", "setTotal"} {
		t.Run(phase, func(t *testing.T) {
			resolves, renders := 0, 0
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return &repository.WAPBLLConnection{}, nil
			}}}
			s := bbsAdminListHTTPState(t)
			h, w := bookAdminTransportHTTP()
			err := f.loadBBSAdminListHTTPWithHooks(h, s, &wapBBSAdminListHTTPHooks{
				Load: func(cur *auth.WAPBBSAdminListState, _ auth.WAPHomepageSteps, p auth.WAPBBSAdminListPageSteps) error {
					if phase == "write" {
						owner, err := f.WAPBLL.NewUserBLL(legacy.TextFromString("saved-main"))
						if err != nil {
							return err
						}
						cur.BLL = owner
					}
					p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
						if phase == "write" {
							switch key.String() {
							case "action":
								return legacy.TextFromString("gotop"), nil
							case "id", "state":
								return legacy.TextFromString("1"), nil
							}
						}
						return legacy.Text{}, nil
					}
					p.Query = func() (legacy.Text, error) { return legacy.Text{}, nil }
					p.CheckManager = func(legacy.Text, legacy.Text, legacy.Text) error { return nil }
					p.SiteNumber = func(any, string) (int64, error) { return 10, nil }
					p.CheckFunction = func(legacy.Text, int64) error { return nil }
					if phase == "setTotal" {
						p.NewBLL = func(legacy.Text) (any, error) { return "controlled-bbs", nil }
						p.GetListCount = func(any, legacy.Text) (int32, error) { return 21, nil }
						cur.Class.Total = 7
					}
					return auth.LoadWAPBBSAdminListPage(cur, p)
				},
				Render: func(*auth.WAPBBSAdminListState, render.WAPBBSAdminListRenderSteps) (bool, error) {
					renders++
					return false, nil
				},
			})
			if err == nil || renders != 0 || s.List != nil || s.ERROR.String() != "" || w.Body.Len() != 0 {
				t.Fatal("unaccepted storage faked a page", err, resolves, renders, s.ERROR, w.Body.String())
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

func TestWAPBBSAdminListHTTPTransportFailuresPreservePrefix(t *testing.T) {
	marker := errors.New("transport marker")
	for _, phase := range []string{"load-error", "load-end", "render-error", "render-end"} {
		t.Run(phase, func(t *testing.T) {
			f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
			s := bbsAdminListHTTPState(t)
			h, w := bookAdminTransportHTTP()
			renders := 0
			err := f.loadBBSAdminListHTTPWithHooks(h, s, &wapBBSAdminListHTTPHooks{
				Load: func(*auth.WAPBBSAdminListState, auth.WAPHomepageSteps, auth.WAPBBSAdminListPageSteps) error {
					if !strings.HasPrefix(phase, "load") {
						return nil
					}
					if err := h.Write(legacy.TextFromString("prefix")); err != nil {
						return err
					}
					if phase == "load-end" {
						return h.End()
					}
					if err := h.Flush(); err != nil {
						return err
					}
					return marker
				},
				Render: func(*auth.WAPBBSAdminListState, render.WAPBBSAdminListRenderSteps) (bool, error) {
					renders++
					if err := h.Write(legacy.TextFromString("prefix")); err != nil {
						return false, err
					}
					if phase == "render-end" {
						return true, h.End()
					}
					if err := h.Flush(); err != nil {
						return false, err
					}
					return false, marker
				},
			})
			wantRenders := 1
			if strings.HasPrefix(phase, "load") {
				wantRenders = 0
			}
			if strings.HasSuffix(phase, "error") && !errors.Is(err, marker) || strings.HasSuffix(phase, "end") && err != nil || renders != wantRenders || w.Body.String() != "prefix" {
				t.Fatal(err, renders, w.Body.String())
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}

func TestWAPBBSAdminListHTTPConstructorPendingAndBindingOverrides(t *testing.T) {
	generated := 0
	f := WAPHomepageRuntime{LegacyFlow: LegacyFlow{Sessions: bookListLifecycleSession(t, func() { generated++ })}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	if err := f.ServeWAPBBSAdminList(c); !errors.Is(err, auth.ErrWAPBBSAdminListPending) || generated != 0 || w.Body.Len() != 0 {
		t.Fatal(err, generated)
	}
	s := bbsAdminListHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	stop := errors.New("injected")
	p := f.LegacyFlow.bindBBSAdminListPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPBBSAdminListPageSteps{
		RequestValue: func(legacy.Text) (legacy.Text, error) { return nil, stop },
		NewBLL:       func(legacy.Text) (any, error) { return nil, stop },
		UpdateSQL:    func(any, legacy.Text) error { return stop },
		SetTotal:     func(legacy.Text, legacy.Text, int64) error { return stop },
		IsPending:    func(err error) bool { return errors.Is(err, stop) },
	})
	if _, err := p.RequestValue(nil); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if _, err := p.NewBLL(nil); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if err := p.UpdateSQL(nil, nil); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if err := p.SetTotal(nil, nil, 0); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	for _, err := range []error{stop, auth.ErrWAPBBSAdminListPending, repository.ErrWAPBBSListStoragePending, repository.ErrWAPBBSAdminListWritePending, auth.ErrWAPClassTotalPending, auth.ErrWAPRequestValuePending, ErrWAPHomepageResponseEnded, auth.ErrWAPCheckFunctionPending} {
		if !p.IsPending(err) {
			t.Fatal("pending classification lost", err)
		}
	}
	if _, err := p.ExceptionText(stop); !errors.Is(err, auth.ErrWAPBBSAdminListPending) || !errors.Is(err, stop) {
		t.Fatal("Go error impersonated CLR", err)
	}
}

func TestWAPBBSAdminListHTTPOriginalToolInstanceAndSavedMainBoundaries(t *testing.T) {
	x := legacy.TextFromString
	instances := []string{}
	f := LegacyFlow{WAPSettings: bookReplySettings(t), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		instances = append(instances, instance.String())
		return &repository.WAPBLLConnection{}, nil
	}}, WAPCache: &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "InstanceName" {
				return x("tool-instance"), nil
			}
			return legacy.Text{}, nil
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
		Clock:      func() (time.Time, error) { return time.Unix(0, 0), nil },
	}}
	s := bbsAdminListHTTPState(t)
	s.InstanceName = x("page-instance")
	h, _ := bookAdminTransportHTTP()
	p := f.bindBBSAdminListPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPBBSAdminListPageSteps{})
	if len(instances) != 0 {
		t.Fatal("binding initialized a DAL")
	}
	if err := p.SetTotal(x("bad-site"), x("bad-class"), 21); !errors.Is(err, legacy.ErrCLRFormat) || len(instances) != 1 || instances[0] != "tool-instance" {
		t.Fatal("setTotal did not construct before Parse with tool instance", err, instances)
	}
	if err := p.SetTotal(x("1000"), x("18"), 21); !errors.Is(err, repository.ErrWAPClassTotalStoragePending) || !p.IsPending(err) || len(instances) != 2 {
		t.Fatal(err, instances)
	}
	owner, err := f.WAPBLL.NewUserBLL(x("main-instance"))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.UpdateSQL(owner, x("update wap_bbs set book_top=1 where userid=1000 and id=9")); !errors.Is(err, repository.ErrWAPBBSAdminListWritePending) || !p.IsPending(err) {
		t.Fatal("normal write admission escaped", err)
	}
	if len(instances) != 3 || instances[2] != "main-instance" {
		t.Fatal("write reconstructed saved MainBll", instances)
	}
	var null *repository.WAPUserBLL
	for _, owner := range []any{nil, null} {
		if err := p.UpdateSQL(owner, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null receiver", err)
		}
	}
	if err := p.UpdateSQL("wrong", nil); !errors.Is(err, repository.ErrWAPBBSAdminListWritePending) {
		t.Fatal(err)
	}
}

func TestWAPBBSAdminListHTTPRequestToShowPendingStorageComposition(t *testing.T) {
	if os.Getenv("KELIN_TEST_NLS_TABLE") == "" {
		t.Fatal("Request-to-Show composition requires the original private NLS resource")
	}
	engine := bookReNLSHTTP(t)
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, query, form, key, class, phase string
		guest                                bool
	}{
		{"query-quote-wildcards", "key=raw%27%25_%5Bsid%5D", "", "raw\u2018%_[sid]", "18", "count", false},
		{"one-decode-layer", "key=%2527%2525%255F", "", "%27%25%5F", "18", "count", false},
		{"form-wins", "key=ignored%27", "key=form%27%25", "form\u2018%", "18", "count", false},
		{"empty-form-fallback", "key=query%27", "key=", "query\u2018", "18", "count", false},
		{"repeat-case-joined", "key=one&KEY=two%2B", "", "one,two+", "18", "count", false},
		{"whitespace-not-title", "key=%20%09%20", "", " \t ", "18", "count", false},
		{"crlf-filter-before-condition", "key=a%0D%0Ab", "", "a[br]b", "18", "count", false},
		{"lf-not-crlf", "key=a%0Ab", "", "a\nb", "18", "count", false},
		{"filter-escape-order", "key=%26%22%3C%3E%24", "", "&amp;\u201c&lt;&gt;$$", "18", "count", false},
		{"guest-filter-not-manager03", "key=%5Bsid%5D%5Bsid1%5D", "", "[sid2][sid2]", "18", "count", true},
		{"all-forums-heading", "key=raw%27", "", "raw\u2018", "0", "count", false},
		{"supplied-total-reaches-reader", "key=wild%25_%5Ba%5D&getTotal=7&page=1", "", "wild%_[a]", "18", "reader", false},
		{"supplied-total-stops-at-settotal", "key=wild%25_%5Ba%5D&getTotal=8&page=1", "", "wild%_[a]", "18", "setTotal", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := bbsAdminListHTTPState(t)
			s.ClassID = x(tc.class)
			s.Class = &auth.WAPClassModel{ClassID: 18, Name: x("forum"), Admin: x("101"), Total: 7}
			s.Site.(*auth.WAPUserModel).MaxPerPageDefault = 10
			if tc.guest {
				s.UserID = x("0")
			}
			// These are explicit already-verified base-state fixtures, not a
			// login/signature witness. Show alone does not test manager03 admission.
			s.SelfAuthorization.Active = true
			s.SelfAuthorization.Claims.Features = []string{"bbs"}
			resolves, events := 0, []string{}
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: engine, WAPBLL: &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				if instance.String() != s.InstanceName.String() {
					t.Fatal("composition changed the saved BBS instance", instance)
				}
				// No pool: the real saved BLL count/reader must remain Pending.
				return &repository.WAPBLLConnection{}, nil
			}}}
			h, w := bookAdminTransportHTTP()
			h.context.Request = httptest.NewRequest(http.MethodPost, "/bbs/admin_userlistWAP.aspx?"+tc.query, strings.NewReader(tc.form))
			h.context.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			base := auth.WAPHomepageSteps{}.WithUserModelAccessors()
			base = f.bindHomepageMessage(base, s.WAPLoadBodyState, h)
			base = f.bindHomepageRequestValue(h, s.WAPLoadBodyState, base)
			p := f.bindBBSAdminListPage(context.Background(), s, h, base, auth.WAPBBSAdminListPageSteps{})
			condition := " userid=1000"
			heading := "\u7ba1\u7406 \u6240\u6709\u8bba\u575b\u5185\u5bb9:" + tc.key
			if tc.class != "0" {
				condition += " and   book_classid=" + tc.class + " "
				heading = "\u7ba1\u7406 forum:" + tc.key
			}
			if strings.TrimSpace(tc.key) != "" {
				condition += " and book_title like '%" + tc.key + "%' "
			}
			request, newBLL, count, function, setTotal, list := p.RequestValue, p.NewBLL, p.GetListCount, p.CheckFunction, p.SetTotal, p.GetListVo
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				events = append(events, "request:"+name.String())
				return request(name)
			}
			var saved any
			p.NewBLL = func(instance legacy.Text) (any, error) {
				events = append(events, "new")
				var err error
				saved, err = newBLL(instance)
				return saved, err
			}
			p.GetListCount = func(owner any, where legacy.Text) (int32, error) {
				events = append(events, "count")
				if owner != saved || where.String() != condition {
					t.Fatal("count lost saved receiver or filtered predicate", owner, where)
				}
				return count(owner, where)
			}
			p.CheckFunction = func(feature legacy.Text, page int64) error {
				events = append(events, "function")
				return function(feature, page)
			}
			p.SetTotal = func(site, class legacy.Text, total int64) error {
				events = append(events, "setTotal")
				if site.String() != "1000" || class.String() != tc.class || total != 8 {
					t.Fatal("setTotal arguments changed", site, class, total)
				}
				return setTotal(site, class, total)
			}
			p.GetListVo = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSList, error) {
				events = append(events, "list")
				if owner != saved || size != 10 || page != 1 || where.String() != condition || fields.String() != "*" || order.String() != "id" || total != 7 || direction != 1 {
					t.Fatal("reader changed saved receiver/full-view procedure arguments", owner, size, page, where, fields, order, total, direction)
				}
				return list(owner, size, page, where, fields, order, total, direction)
			}
			err := auth.ShowWAPBBSAdminList(s, p)
			wantEvents := []string{"request:key", "new", "request:getTotal", "count"}
			wantErr := repository.ErrWAPBBSListStoragePending
			if tc.phase != "count" {
				wantEvents = []string{"request:key", "new", "request:getTotal", "request:getTotal", "request:page", "request:page", "function"}
				if tc.phase == "setTotal" {
					wantEvents = append(wantEvents, "setTotal")
					wantErr = auth.ErrWAPClassTotalPending
				} else {
					wantEvents = append(wantEvents, "list")
				}
			}
			if !errors.Is(err, wantErr) || !p.IsPending(err) || !reflect.DeepEqual(events, wantEvents) || resolves != 1 {
				t.Fatal("composition must stop at the original unaccepted boundary", err, events, resolves)
			}
			if s.Key.String() != tc.key || s.Condition.String() != condition || s.Class.Name.String() != heading || s.PageSize != 10 || s.List != nil || s.ERROR.String() != "" || w.Body.Len() != 0 || h.ended {
				t.Fatal("Pending was converted to a fabricated page or changed prefix state", s.Key, s.Condition, s.Class.Name, s.ERROR, w.Body.String())
			}
			if tc.class == "0" && (s.Class.ClassID != 0 || s.Class.Position.String() != "left" || s.Class.SiteImg.String() != "NetImages/no.gif") {
				t.Fatal("all-forum prefix mutations changed", s.Class)
			}
		})
	}
}
