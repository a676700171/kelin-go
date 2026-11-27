package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceTailLayoutKeepsBusinessAndDoesNotRepeatModelsOrRedirect(t *testing.T) {
	s, p, trace := referenceLayoutLifecycleFixture(t, "2")
	mode, page := referencePageModeFixture(nil)
	u := defaultsModelSteps()
	counters, views, prefixes := 0, 0, 0
	p.Completion.ReferenceLayout = &WAPReferenceLayoutLifecycle{
		Prepare: func(*WAPLoadBodyState) error {
			return PrepareWAPReferencePageMode(s, mode, WAPReferencePageModePrepareSteps{Page: page, URL: p.Completion.Tail.URL, LookupCSS: p.Body.LookupCSS})
		},
		Tail: func(_ *WAPLoadBodyState, tail WAPLoadTailSteps) error {
			tail.ClassCount = func() error { counters++; *trace = append(*trace, "count"); return nil }
			tail.CheckView = func() error { views++; *trace = append(*trace, "view"); return nil }
			tail.RequestValue = func(legacy.Text) (legacy.Text, error) { t.Fatal("repeated late siteurl"); return nil, nil }
			tail.ObserveContext = func(name string, _ any) error {
				if name == "siteVo" || name == "classVo" || name == "userVo" {
					t.Fatal("reassigned prepared model")
				}
				return nil
			}
			tail.ReferenceLayout = &WAPReferenceTailLayout{
				Prefix: func() error { prefixes++; *trace = append(*trace, "prefix"); return nil },
				Chrome: func(suffix legacy.Text) error {
					*trace = append(*trace, "chrome")
					if s.WML.Ver.String() != "2" || s.WML.CSS.String() != "width:240" || len(suffix) != 0 {
						t.Fatal("chrome before WML context", s.WML, suffix)
					}
					return ComposeWAPReferenceTailChrome(s, suffix, WAPReferenceTailChromeSteps{UserText: u.UserText, SiteText: u.UserText, CSSName: func() (legacy.Text, error) { return legacy.Text{}, nil }})
				},
			}
			return LoadWAPLiveTail(s, tail)
		},
	}
	if err := runReferenceLayoutLifecycle(s, p); err != nil {
		t.Fatal(err)
	}
	if counters != 1 || views != 1 || prefixes != 1 || !reflect.DeepEqual((*trace)[len(*trace)-4:], []string{"prefix", "chrome", "count", "view"}) {
		t.Fatal(*trace, counters, views, prefixes)
	}
}

func TestWAPReferenceTailLayoutFailureDoesNotBypassAccessGate(t *testing.T) {
	for _, fail := range []string{"prefix", "chrome", "view"} {
		s, p, _ := referenceLayoutLifecycleFixture(t, "2")
		mode, page := referencePageModeFixture(nil)
		stop := errors.New(fail)
		counts, views := 0, 0
		p.Completion.ReferenceLayout = &WAPReferenceLayoutLifecycle{
			Prepare: func(*WAPLoadBodyState) error {
				return PrepareWAPReferencePageMode(s, mode, WAPReferencePageModePrepareSteps{Page: page, URL: p.Completion.Tail.URL, LookupCSS: p.Body.LookupCSS})
			},
			Tail: func(_ *WAPLoadBodyState, tail WAPLoadTailSteps) error {
				tail.ClassCount = func() error { counts++; return nil }
				tail.CheckView = func() error { views++; return stop }
				tail.ReferenceLayout = &WAPReferenceTailLayout{Prefix: func() error {
					if fail == "prefix" {
						return stop
					}
					return nil
				}, Chrome: func(legacy.Text) error {
					if fail == "chrome" {
						return stop
					}
					return nil
				}}
				return LoadWAPLiveTail(s, tail)
			},
		}
		if err := runReferenceLayoutLifecycle(s, p); !errors.Is(err, stop) {
			t.Fatal(fail, err)
		}
		want := 0
		if fail == "view" {
			want = 1
		}
		if counts != want || views != want {
			t.Fatal(fail, counts, views)
		}
	}
}
