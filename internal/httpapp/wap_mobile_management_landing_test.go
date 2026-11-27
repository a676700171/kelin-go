package httpapp

import (
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func TestWAPProfileLandingSharedFrameAndSession(t *testing.T) {
	for _, super := range []bool{false, true} {
		generated, rendered, resolves := 0, 0, 0
		f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			return nil, errors.New("unexpected eager DB")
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
				t.Fatal("session/DB changed", err)
			}
			return nil
		}
		write := func(p render.WAPBaseSiteModifyWMLRenderSteps) (bool, error) {
			rendered++
			bookListLifecycleLocked(t, f.Sessions, true)
			if p.Top == nil || p.Down == nil || p.GetLang == nil || p.Response == nil || p.URLEncode == nil {
				t.Fatal("render binding")
			}
			writer, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, writer(legacy.TextFromString("landing"))
		}
		var err error
		if super {
			s, _ := auth.NewWAPBaseSiteModifyWML00State()
			err = f.loadBaseSiteWML00HTTPWithHooks(h, s, &wapBaseSiteWML00HTTPHooks{Load: func(cur *auth.WAPBaseSiteModifyWML00State, b auth.WAPHomepageSteps, p auth.WAPBaseSiteModifyWML00PageSteps) error {
				if cur != s || p.CheckManager == nil || p.KLVersion == nil || p.KLIsReg == nil || p.SystemVersion == nil || p.GetLang == nil {
					t.Fatal("super gates or projection missing")
				}
				return check(s.WAPLoadBodyState, b)
			}, Render: func(cur *auth.WAPBaseSiteModifyWML00State, p render.WAPBaseSiteModifyWML00RenderSteps) (bool, error) {
				return write(p)
			}})
		} else {
			s, _ := auth.NewWAPBaseSiteModifyWMLState()
			err = f.loadBaseSiteWMLHTTPWithHooks(h, s, &wapBaseSiteWMLHTTPHooks{Load: func(cur *auth.WAPBaseSiteModifyWMLState, b auth.WAPHomepageSteps, p auth.WAPBaseSiteModifyWMLPageSteps) error {
				if cur != s || p.IsCheckUserManager == nil || p.ClassAdmin == nil || p.URLQuery == nil || p.UserText == nil {
					t.Fatal("owner gates missing")
				}
				return check(s.WAPLoadBodyState, b)
			}, Render: func(cur *auth.WAPBaseSiteModifyWMLState, p render.WAPBaseSiteModifyWMLRenderSteps) (bool, error) {
				return write(p)
			}})
		}
		if err != nil || generated != 1 || rendered != 1 || resolves != 0 || w.Body.String() != "landing" {
			t.Fatal(super, err, generated, rendered, resolves, w.Body.String())
		}
		bookListLifecycleLocked(t, f.Sessions, false)
	}
}

func TestWAPProfileSignedVersionAndTrialProjection(t *testing.T) {
	s, _ := auth.NewWAPModifyUserInfoState()
	if v, err := personalSelfVersion(s.WAPLoadBodyState); err != nil || v.String() != "0" {
		t.Fatal(v, err)
	}
	s.SelfAuthorization = auth.WAPSelfAuthorizationState{Active: true, Claims: licensing.SelfClaims{Version: "3", Features: []string{"bbs", "trial"}}}
	if v, err := personalSelfVersion(s.WAPLoadBodyState); err != nil || v.String() != "3" {
		t.Fatal(v, err)
	}
	if reg, err := auth.ReadWAPSelfRegistration(s.WAPLoadBodyState); err != nil || reg.String() != "0" {
		t.Fatal(reg, err)
	}
	s.SelfAuthorization.Claims.Features = []string{"bbs"}
	if reg, err := auth.ReadWAPSelfRegistration(s.WAPLoadBodyState); err != nil || reg.String() != "1" {
		t.Fatal(reg, err)
	}
	for _, tc := range []struct{ id, want string }{{"0", "\u4f01\u4e1a\u7248"}, {"1", "\u6807\u51c6\u7248"}, {"2", "\u4e2a\u4eba\u7248"}, {"3", "DIY\u7248"}, {"9", ""}} {
		v, err := personalSystemVersion(legacy.TextFromString(tc.id), legacy.TextFromString("0"))
		if err != nil || v.String() != tc.want {
			t.Fatal(tc, v, err)
		}
	}
	if v, err := personalSystemVersion(nil, legacy.TextFromString("invalid")); err != nil || v == nil || len(v) != 0 {
		t.Fatal("unknown version must not call GetLang", v, err)
	}
	if _, err := personalSelfVersion(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}
