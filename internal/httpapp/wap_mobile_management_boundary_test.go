package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

// The hooks isolate HTTP ownership; they do not replace or accept page gates.
func runMobileManagementBoundary(t *testing.T, f LegacyFlow, h *WAPHomepageHTTP, page string, load func(*auth.WAPLoadBodyState) error, write func(render.WAPMobileAdminRenderSteps) (bool, error)) error {
	t.Helper()
	switch page {
	case "login":
		s, err := auth.NewWAPLoginWapState()
		if err != nil {
			return err
		}
		return f.loadLoginWapHTTPWithHooks(h, s, &wapLoginWapHTTPHooks{
			Load: func(s *auth.WAPLoginWapState, _ auth.WAPHomepageSteps, _ auth.WAPLoginWapPageSteps) error {
				return load(s.WAPLoadBodyState)
			},
			Render: func(_ *auth.WAPLoginWapState, p render.WAPLoginWapRenderSteps) (bool, error) { return write(p) },
		})
	case "modules":
		s, err := auth.NewWAPAdminWAPListState()
		if err != nil {
			return err
		}
		return f.loadAdminWAPListHTTPWithHooks(h, s, &wapAdminWAPListHTTPHooks{
			Load: func(s *auth.WAPAdminWAPListState, _ auth.WAPHomepageSteps) error { return load(s.WAPLoadBodyState) },
			Render: func(_ *auth.WAPAdminWAPListState, p render.WAPAdminWAPListRenderSteps) (bool, error) {
				return write(p.WAPMobileAdminRenderSteps)
			},
		})
	case "classes":
		s, err := auth.NewWAPAdminWAPClassListState()
		if err != nil {
			return err
		}
		return f.loadAdminWAPClassListHTTPWithHooks(h, s, &auth.WAPAdminWAPClassListStaticValues{}, &wapAdminWAPClassListHTTPHooks{
			Load: func(s *auth.WAPAdminWAPClassListState, _ auth.WAPHomepageSteps, _ auth.WAPAdminWAPClassListPageSteps) error {
				return load(s.WAPLoadBodyState)
			},
			Render: func(_ *auth.WAPAdminWAPClassListState, p render.WAPAdminWAPClassListRenderSteps) (bool, error) {
				return write(p.WAPMobileAdminRenderSteps)
			},
		})
	case "owner":
		s, err := auth.NewWAPBaseSiteModifyWMLState()
		if err != nil {
			return err
		}
		return f.loadBaseSiteWMLHTTPWithHooks(h, s, &wapBaseSiteWMLHTTPHooks{
			Load: func(s *auth.WAPBaseSiteModifyWMLState, _ auth.WAPHomepageSteps, _ auth.WAPBaseSiteModifyWMLPageSteps) error {
				return load(s.WAPLoadBodyState)
			},
			Render: func(_ *auth.WAPBaseSiteModifyWMLState, p render.WAPBaseSiteModifyWMLRenderSteps) (bool, error) {
				return write(p.WAPMobileAdminRenderSteps)
			},
		})
	case "superadmin":
		s, err := auth.NewWAPBaseSiteModifyWML00State()
		if err != nil {
			return err
		}
		return f.loadBaseSiteWML00HTTPWithHooks(h, s, &wapBaseSiteWML00HTTPHooks{
			Load: func(s *auth.WAPBaseSiteModifyWML00State, _ auth.WAPHomepageSteps, _ auth.WAPBaseSiteModifyWML00PageSteps) error {
				return load(s.WAPLoadBodyState)
			},
			Render: func(_ *auth.WAPBaseSiteModifyWML00State, p render.WAPBaseSiteModifyWML00RenderSteps) (bool, error) {
				return write(p.WAPMobileAdminRenderSteps)
			},
		})
	default:
		t.Fatal("unknown mobile management page", page)
		return nil
	}
}

func TestWAPMobileManagementHTTPFailurePrefixesAndSessionRelease(t *testing.T) {
	for _, page := range []string{"login", "modules", "classes", "owner", "superadmin"} {
		for _, stage := range []string{"load-error", "load-end", "load-flush-error", "render-buffer-error", "render-flush-error", "render-end"} {
			t.Run(page+"/"+stage, func(t *testing.T) {
				generated, loads, renders, resolves := 0, 0, 0, 0
				f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
					resolves++
					return nil, errors.New("unexpected DB resolution")
				}}}
				h, response := bookAdminTransportHTTP()
				stop := errors.New("mobile management boundary failure")
				prefix := legacy.TextFromString("reached-mobile-prefix")
				load := func(frame *auth.WAPLoadBodyState) error {
					loads++
					bookListLifecycleLocked(t, f.Sessions, true)
					if frame == nil {
						t.Fatal("missing live frame")
					}
					switch stage {
					case "load-error":
						return stop
					case "load-end", "load-flush-error":
						if err := h.Write(prefix); err != nil {
							return err
						}
						if stage == "load-end" {
							return h.End()
						}
						if err := h.Flush(); err != nil {
							return err
						}
						return stop
					}
					return nil
				}
				write := func(p render.WAPMobileAdminRenderSteps) (bool, error) {
					renders++
					bookListLifecycleLocked(t, f.Sessions, true)
					writer, err := p.Response()
					if err != nil {
						return false, err
					}
					if err := writer(prefix); err != nil {
						return false, err
					}
					if stage == "render-end" {
						return true, h.End()
					}
					if stage == "render-flush-error" {
						if err := h.Flush(); err != nil {
							return false, err
						}
					}
					return false, stop
				}
				err := runMobileManagementBoundary(t, f, h, page, load, write)
				ended := strings.HasSuffix(stage, "-end")
				if ended && err != nil || !ended && !errors.Is(err, stop) {
					t.Fatal("End was not isolated from genuine failures", err)
				}
				wantRenders := 1
				if strings.HasPrefix(stage, "load-") {
					wantRenders = 0
				}
				if generated != 1 || loads != 1 || renders != wantRenders || resolves != 0 {
					t.Fatal("failure continued to another stage or eager DB", generated, loads, renders, resolves)
				}
				if len(response.Header().Values("Set-Cookie")) != 1 {
					t.Fatal("request Session cookie was dropped or duplicated", response.Header())
				}
				committed := stage != "load-error" && stage != "render-buffer-error"
				wantBody := ""
				if committed {
					wantBody = prefix.String()
				}
				if h.committed != committed || h.ended != ended || response.Body.String() != wantBody || response.Header().Get("Location") != "" {
					t.Fatal("failure flushed/replaced bytes or synthesized redirect", h.committed, h.ended, response.Body.String(), response.Header())
				}
				if committed && (response.Code != http.StatusOK || response.Header().Get("Content-Type") != "text/html; charset=utf-8") {
					t.Fatal("reached headers changed", response.Code, response.Header())
				}
				if stage == "render-buffer-error" && h.buffer.String() != prefix.String() {
					t.Fatal("failure discarded or flushed unsent bytes", h.buffer)
				}
				bookListLifecycleLocked(t, f.Sessions, false)
			})
		}
	}
}

func TestWAPMobileManagementOwnerGuestUsesOriginalLoginRedirect(t *testing.T) {
	for _, super := range []bool{false, true} {
		name := "BaseSiteModifyWML"
		if super {
			name += "00"
		}
		t.Run(name, func(t *testing.T) {
			generated, resolves := 0, 0
			f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				return nil, errors.New("guest reached password/storage")
			}}}
			h, response := bookAdminTransportHTTP()
			h.context.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test/Admin/"+name+".aspx?siteid=1000&sid=raw", nil)
			prepare := func(frame *auth.WAPLoadBodyState) {
				bookListLifecycleLocked(t, f.Sessions, true)
				frame.HTTPStart, frame.SiteID, frame.ClassID, frame.SID, frame.UserID = legacy.TextFromString("/root/"), legacy.TextFromString("1000"), legacy.TextFromString("7"), legacy.TextFromString("SID"), legacy.TextFromString("0")
			}
			back := legacy.TextFromString("Admin/" + name + ".aspx?siteid=1000&amp;sid=raw")
			var err error
			if super {
				s, _ := auth.NewWAPBaseSiteModifyWML00State()
				err = f.loadBaseSiteWML00HTTPWithHooks(h, s, &wapBaseSiteWML00HTTPHooks{Load: func(s *auth.WAPBaseSiteModifyWML00State, _ auth.WAPHomepageSteps, p auth.WAPBaseSiteModifyWML00PageSteps) error {
					prepare(s.WAPLoadBodyState)
					p.URLQuery = func() (legacy.Text, error) { return back, nil }
					p.KLVersion = func() (legacy.Text, error) { t.Fatal("registration after guest login redirect"); return nil, nil }
					return auth.LoadWAPBaseSiteModifyWML00Page(s, p)
				}, Render: func(*auth.WAPBaseSiteModifyWML00State, render.WAPBaseSiteModifyWML00RenderSteps) (bool, error) {
					t.Fatal("guest rendered superadmin menu")
					return false, nil
				}})
			} else {
				s, _ := auth.NewWAPBaseSiteModifyWMLState()
				err = f.loadBaseSiteWMLHTTPWithHooks(h, s, &wapBaseSiteWMLHTTPHooks{Load: func(s *auth.WAPBaseSiteModifyWMLState, _ auth.WAPHomepageSteps, p auth.WAPBaseSiteModifyWMLPageSteps) error {
					prepare(s.WAPLoadBodyState)
					s.User, s.Class = auth.NewWAPUserModel(), &auth.WAPClassModel{}
					p.URLQuery = func() (legacy.Text, error) { return back, nil }
					return auth.LoadWAPBaseSiteModifyWMLPage(s, p)
				}, Render: func(*auth.WAPBaseSiteModifyWMLState, render.WAPBaseSiteModifyWMLRenderSteps) (bool, error) {
					t.Fatal("guest rendered owner menu")
					return false, nil
				}})
			}
			want := "/root/waplogin.aspx?siteid=1000&classid=7&backurl=" + legacy.URLEncode(back.Replace("&amp;", "&")) + "&sid=SID"
			if err != nil || !h.ended || !h.committed || response.Code != http.StatusFound || response.Header().Get("Location") != want || generated != 1 || resolves != 0 {
				t.Fatal("original guest gate/redirect/session changed", err, response.Code, response.Header(), generated, resolves)
			}
			wantBody := "<html><head><title>Object moved</title></head><body>\r\n<h2>Object moved to <a href=\"" + strings.ReplaceAll(want, "&", "&amp;") + "\">here</a>.</h2>\r\n</body></html>\r\n"
			if response.Body.String() != wantBody || response.Header().Get("Content-Type") != "text/html; charset=utf-8" || len(response.Header().Values("Set-Cookie")) != 1 {
				t.Fatal("original adapter redirect bytes/headers changed", response.Body.String(), response.Header())
			}
			bookListLifecycleLocked(t, f.Sessions, false)
		})
	}
}
