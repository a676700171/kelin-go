package auth

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func TestWAPPageStaticsLiveMessageReadsSharedOwnerAfterURL(t *testing.T) {
	text := legacy.TextFromString
	owner := &WAPPageStaticValues{PageTop: text("initial-top"), PageDown: text("initial-down")}
	for _, name := range []string{"first", "second"} {
		t.Run(name, func(t *testing.T) {
			s, run := liveTipTestState(), &liveTipTestRun{}
			s.PageStatics = owner
			p := liveTipTestSteps(s, run)
			p.URL = func() (legacy.Text, error) {
				owner.PageTop, owner.PageDown = text(name+"-top"), text(name+"-down")
				return text("url"), nil
			}
			p.Top = func(_ legacy.Text, w *WAPWMLContext) (*WAPTextBuffer, error) {
				if w.GlobalTop.String() != name+"-top" || w.GlobalDown.String() != name+"-down" {
					t.Fatalf("message captured per-request static copies: top=%s down=%s", w.GlobalTop, w.GlobalDown)
				}
				return &WAPTextBuffer{}, nil
			}
			if err := ShowWAPLiveTipInfo(s, text("message"), text(""), p); err != nil {
				t.Fatal(err)
			}
			if s.GlobalTop.String() != "global-top" || s.GlobalDown.String() != "global-down" {
				t.Fatal("bound message rewrote detached frame fields")
			}
		})
	}
	if owner.PageTop.String() != "second-top" || owner.PageDown.String() != "second-down" {
		t.Fatal("static mutations did not survive the request frame")
	}
}

func TestWAPPageStaticsLiveTailReadsEachFieldAtItsOriginalBoundary(t *testing.T) {
	text := legacy.TextFromString
	owner := &WAPPageStaticValues{
		PageTop: text("initial-top"), PageDown: text("initial-down"),
		NotVIPTop: text("initial-nonvip-top"), NotVIPDown: text("initial-nonvip-down"),
		InOpen: text("1"), DelOnlineTime: text("initial-interval"),
	}
	s := &WAPLoadBodyState{
		SIDReadState: &SIDReadState{Ver: text("4"), SiteID: text("1000"), UserID: text("1001")},
		PageStatics:  owner, Site: &struct{}{}, User: &struct{}{}, Class: &WAPClassModel{}, BLL: &struct{}{},
		ClassID: text("0"), GlobalTop: text("detached-top"), GlobalDown: text("detached-down"),
		NonVIPTop: text("detached-nonvip-top"), NonVIPDown: text("detached-nonvip-down"),
		InOpen: text("1"), DeleteOnlineInterval: text("detached-interval"),
		CSS: &WAPCSSBuffer{}, WML: &WAPWMLContext{}, VersionValues: make([]legacy.Text, 12),
	}
	for i := range s.VersionValues {
		s.VersionValues[i] = text("")
	}
	checks, deletes := 0, 0
	stop := errors.New("stop at caller-owned CheckUserView")
	p := WAPLoadTailSteps{
		UserText: func(_ any, property string) (legacy.Text, error) {
			if property == "siteVIP" {
				owner.NotVIPTop, owner.NotVIPDown, owner.InOpen = text("late-nonvip-top"), text("late-nonvip-down"), text("0")
				return text("0"), nil
			}
			return text(""), nil
		},
		UserNumber:  func(any, string) (int64, error) { return 0, nil },
		ClassParent: func(any) (int64, error) { return 0, nil },
		URL: func() (legacy.Text, error) {
			owner.PageTop, owner.PageDown = text("late-top"), text("late-down")
			return text("url"), nil
		},
		Request: func() (*WAPLoadTailRequest, error) {
			return &WAPLoadTailRequest{Cookies: func() (*WAPLoadTailCookies, error) {
				return &WAPLoadTailCookies{Get: func(legacy.Text) (*WAPLoadTailCookie, error) { return nil, nil }}, nil
			}}, nil
		},
		KillNone:   func() (legacy.Text, error) { return text("0"), nil },
		CheckSQL:   func() error { checks++; return nil },
		ClassCount: func() error { return nil },
		Now: func() (time.Time, error) {
			owner.DelOnlineTime = text("late-interval")
			return time.Date(2026, 10, 31, 12, 0, 0, 0, legacy.Shanghai()), nil
		},
		DelOnline: func(bll any, site, interval legacy.Text) error {
			deletes++
			if bll != s.BLL || site.String() != "1000" || interval.String() != "late-interval" {
				t.Fatal("maintenance captured an earlier PageWap static interval")
			}
			return nil
		},
		CheckView: func() error { return stop },
	}
	if err := LoadWAPLiveTail(s, p); err != stop {
		t.Fatalf("tail did not reach the original caller-owned permission boundary: %v", err)
	}
	if checks != 1 || deletes != 1 {
		t.Fatalf("late static gates not observed: CheckSQL=%d DelOnline=%d", checks, deletes)
	}
	if s.WML.GlobalTop.String() != "[div=sysad]late-top[/div][div=sysad]late-nonvip-top[/div]" ||
		s.WML.GlobalDown.String() != "[div=sysad]late-down[/div][div=sysad]late-nonvip-down[/div]" {
		t.Fatalf("tail did not read live static chrome: top=%s down=%s", s.WML.GlobalTop, s.WML.GlobalDown)
	}
	if s.GlobalTop.String() != "detached-top" || s.NonVIPTop.String() != "detached-nonvip-top" ||
		s.InOpen.String() != "1" || s.DeleteOnlineInterval.String() != "detached-interval" {
		t.Fatal("live tail overwrote detached oracle inputs")
	}
	if owner.PageTop.String() != "late-top" || owner.NotVIPTop.String() != "late-nonvip-top" {
		t.Fatal("tail rendering overwrote process-level source chrome")
	}
}

func TestWAPPageStaticsSiteGateReadsSharedOwnerAfterRequest(t *testing.T) {
	text := legacy.TextFromString
	for _, bound := range []bool{false, true} {
		t.Run(map[bool]string{false: "detached", true: "bound"}[bound], func(t *testing.T) {
			owner := &WAPPageStaticValues{OpenRedirect: text("0")}
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{Ver: text("3")}, OpenRedirect: text("0"), VersionValues: make([]legacy.Text, 22)}
			s.VersionValues[20] = text("http://fixture/?a=1&amp;b=2")
			if bound {
				s.PageStatics = owner
			}
			redirects := []string{}
			p := WAPSiteGateSteps{
				RequestValue: func(legacy.Text) (legacy.Text, error) { owner.OpenRedirect = text("1"); return text("o"), nil },
				StartsWith:   func(legacy.Text, legacy.Text) (bool, error) { return true, nil },
				Response: func() (*WAPSiteGateResponse, error) {
					return &WAPSiteGateResponse{Redirect: func(value legacy.Text) error { redirects = append(redirects, value.String()); return nil }}, nil
				},
			}
			if err := ApplyWAPSiteGate(s, nil, p); err != nil {
				t.Fatal(err)
			}
			want := []string{}
			if bound {
				want = []string{"http://fixture/?a=1&b=2"}
			}
			if !reflect.DeepEqual(redirects, want) || s.OpenRedirect.String() != "0" {
				t.Fatalf("shared owner/fallback mismatch: redirects=%v detached=%s", redirects, s.OpenRedirect)
			}
		})
	}
}

func TestWAPPageStaticsDetachedFieldPointersRemainExplicit(t *testing.T) {
	text := legacy.TextFromString
	s := &WAPLoadBodyState{}
	for name, field := range map[string]*legacy.Text{
		"KL_PAGE_TOP": &s.GlobalTop, "KL_PAGE_DOWN": &s.GlobalDown,
		"KL_PAGE_NOTVIP_TOP": &s.NonVIPTop, "KL_PAGE_NOTVIP_DOWN": &s.NonVIPDown,
		"KL_In_Open": &s.InOpen, "KL_DelOnlineTime": &s.DeleteOnlineInterval, "KL_Open_Redirect": &s.OpenRedirect,
	} {
		*field = text(name)
		if got := wapPageStaticField(s, name); got != field || got.String() != name {
			t.Fatalf("detached %s no longer uses its explicit oracle field", name)
		}
	}
}
