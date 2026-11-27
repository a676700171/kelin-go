package httpapp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func TestWAPReferenceGuestbookEditTransportSessionAndEnd(t *testing.T) {
	x := legacy.TextFromString
	for _, kind := range []string{"reply", "delete", "face"} {
		for _, stop := range []string{"none", "load-error", "load-end", "render-error", "render-end"} {
			t.Run(kind+"/"+stop, func(t *testing.T) {
				generated, resolves := 0, 0
				f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
					resolves++
					return nil, errors.New("eager DB")
				}}}
				h, w := friendWriteTestHTTP("POST", "/bbs/userguessbook_re.aspx", "action=go&touserid=99", "action=gomod&touserid=42")
				s := &auth.WAPReferenceGuestbookEditState{WAPReferenceGuestbookState: guestbookTransportState(), ReID: x("9"), Page: x("1")}
				s.ToUserID = x("42")
				renders := 0
				failure := errors.New("transport failure")
				err := f.loadReferenceGuestbookEditHTTP(h, s, kind, &wapReferenceGuestbookEditHooks{
					Load: func(current *auth.WAPReferenceGuestbookEditState, base auth.WAPHomepageSteps, p auth.WAPReferenceGuestbookEditSteps) error {
						bookListLifecycleLocked(t, f.Sessions, true)
						if current != s || resolves != 0 || p.GetModel == nil || p.Update == nil || p.Delete == nil || p.CheckManager == nil || p.ModelText == nil || p.ValidToken == nil || p.ResetToken == nil {
							t.Fatal("missing or eager bindings")
						}
						if v, err := p.Request.FormValue(x("action")); err != nil || v.String() != "gomod" {
							t.Fatal(v, err)
						}
						if v, err := p.Request.RequestValue(x("touserid")); err != nil || v.String() != "42" {
							t.Fatal(v, err)
						}
						a, err := base.Input.SID.Session()
						if err != nil {
							t.Fatal(err)
						}
						b, err := base.Completion.Tail.Session()
						if err != nil || a != b {
							t.Fatal("different Session owner", err)
						}
						if stop == "load-error" {
							return failure
						}
						if stop == "load-end" {
							return h.End()
						}
						return nil
					},
					Render: func(current *auth.WAPReferenceGuestbookEditState, p render.WAPReferenceGuestbookEditRenderSteps) (bool, error) {
						renders++
						bookListLifecycleLocked(t, f.Sessions, true)
						if current != s || p.GetReplyActionToken == nil || p.GetDeleteActionToken == nil || resolves != 0 {
							t.Fatal("render binding")
						}
						reply, err := p.GetReplyActionToken()
						if err != nil {
							t.Fatal(err)
						}
						del, err := p.GetDeleteActionToken()
						if err != nil {
							t.Fatal(err)
						}
						for ns, token := range map[string]legacy.Text{"bbs_guestbook_reply": reply, "bbs_guestbook_delete": del} {
							actual, err := auth.GetWAPReferenceActionToken(x(ns), x("9:42:1000:9"), wapReferenceActionTokenSteps(h.referenceSession))
							if err != nil || actual.String() != token.String() {
								t.Fatal("token session/scope mismatch", ns, err)
							}
						}
						if stop == "render-error" {
							return false, failure
						}
						if stop == "render-end" {
							return true, h.End()
						}
						write, err := p.Response()
						if err != nil {
							return false, err
						}
						return false, write(x("edit-frame"))
					},
				})
				bookListLifecycleLocked(t, f.Sessions, false)
				if strings.HasSuffix(stop, "error") {
					if err != failure {
						t.Fatal(err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				want := 1
				if strings.HasPrefix(stop, "load-") {
					want = 0
				}
				if renders != want || generated != 1 || resolves != 0 {
					t.Fatal(renders, generated, resolves)
				}
				if stop == "none" && (w.Body.String() != "edit-frame" || !h.ended) {
					t.Fatal(w.Body.String(), h.ended)
				}
			})
		}
	}
}

func TestWAPReferenceGuestbookManagerLevelActualAccessorsPreserveZeros(t *testing.T) {
	x := legacy.TextFromString
	f := LegacyFlow{Culture: bookReNLSHTTP(t)}
	h, _ := friendWriteTestHTTP("GET", "/bbs/userguessbook.aspx", "", "")
	s := guestbookTransportState()
	base := auth.WAPHomepageSteps{}
	base.Body.User = auth.WAPUserModelAccessors()
	frame := &wapReferenceUserInfoFrame{page: &auth.WAPReferenceUserInfoState{WAPLoadBodyState: s.WAPLoadBodyState}}
	p := f.bindReferenceGuestbookAdd(context.Background(), s, h, base, nil, frame, auth.WAPReferenceGuestbookPageSteps{})
	r := f.bindReferenceGuestbookRender(context.Background(), s, h, base, nil)
	for _, level := range []string{"00", "01", "0", "1", "07"} {
		u := auth.NewWAPUserModel()
		u.ManagerLevel = x(level)
		for name, get := range map[string]func(any, string) (legacy.Text, error){"add": p.ModelText, "render": r.ModelText} {
			v, err := get(u, "managerlvl")
			if err != nil || v.String() != level {
				t.Fatal(name, level, v, err)
			}
			allowed, err := r.IsUserManager(x("23"), v, x(""))
			if err != nil || allowed != (level == "00" || level == "01") {
				t.Fatal(name, level, allowed, err)
			}
		}
	}
}

func TestWAPReferenceGuestbookEditRealSessionTokenReset(t *testing.T) {
	x := legacy.TextFromString
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() {}), WAPBLL: &repository.WAPBLLRuntime{}}
	session, _, err := f.Sessions.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	object := x("9:42:1000:9")
	for _, kind := range []string{"reply", "delete"} {
		ns := "bbs_guestbook_" + kind
		token, err := auth.GetWAPReferenceActionToken(x(ns), object, wapReferenceActionTokenSteps(session))
		if err != nil {
			t.Fatal(err)
		}
		action := "gomod"
		if kind == "delete" {
			action = "godel"
		}
		form := fmt.Sprintf("action=%s&reid=9&touserid=42&content=hello&actiontoken=%s", action, token.String())
		h, _ := friendWriteTestHTTP("POST", "/bbs/userguessbook_re.aspx", "", form)
		h.context.Request.Header.Set("Cookie", ASPNETSessionCookieName+"="+session.ID())
		s := &auth.WAPReferenceGuestbookEditState{WAPReferenceGuestbookState: guestbookTransportState(), ReID: x("9"), Page: x("1")}
		s.UserID = x("42")
		consumed := false
		err = f.loadReferenceGuestbookEditHTTP(h, s, kind, &wapReferenceGuestbookEditHooks{Load: func(current *auth.WAPReferenceGuestbookEditState, _ auth.WAPHomepageSteps, p auth.WAPReferenceGuestbookEditSteps) error {
			p.IsLogin = func(legacy.Text, legacy.Text) error { return nil }
			p.NewBLL = func(legacy.Text) (any, error) { return "fixture", nil }
			p.GetModel = func(any, int64) (*auth.WAPReferenceGuestbookItem, error) {
				return &auth.WAPReferenceGuestbookItem{ID: 9, SiteID: 1000, UserID: 42, Content: x("")}, nil
			}
			if kind == "reply" {
				// Force ordinary short-content rejection after real token validation.
				get := p.Request.RequestValue
				p.Request.RequestValue = func(key legacy.Text) (legacy.Text, error) {
					if key.String() == "content" {
						return x("x"), nil
					}
					return get(key)
				}
				err = auth.LoadWAPReferenceGuestbookReplyPage(current, p)
			} else {
				p.Delete = func(int64, int64, int64) error { consumed = true; return nil }
				err = auth.LoadWAPReferenceGuestbookDeletePage(current, p)
			}
			if err != nil {
				return err
			}
			valid, err := p.ValidToken(x(ns), object)
			if err != nil || valid {
				t.Fatal("submitted token not reset", kind, valid, err)
			}
			if kind == "delete" && !consumed {
				t.Fatal("delete not reached")
			}
			return h.End()
		}})
		if err != nil {
			t.Fatal(err)
		}
	}
}
