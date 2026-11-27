package auth

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func referenceLayoutLifecycleFixture(t *testing.T, ver string) (*WAPLoadBodyState, WAPHomepageSteps, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	now := time.Date(2026, 10, 30, 10, 1, 0, 0, legacy.Shanghai())
	authority, _, _ := selfWAPFixture(t, "3", now)
	deployment, err := ReadWAPSelfDeployment(authority, "wap.site.test", now)
	if err != nil {
		t.Fatal(err)
	}
	values, err := legacy.ParseRequestValues("siteid=1000&classid=0&sid=-"+ver+"-0-0-0-240", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	s := NewWAPHomepageState()
	s.BLL = new(int)
	s.Random = chromeTestRandom(func(int, int) (int, error) { return 54321, nil })
	s.User = &bodyTestModel{Text: map[string]legacy.Text{}, Number: map[string]int64{}}
	s.GlobalTop, s.GlobalDown, s.NonVIPTop, s.NonVIPDown, s.InOpen = x(""), x(""), x(""), x(""), x("1")
	site := classFixtureSite()
	site.Text["Version"], site.Text["sitemoneyname"], site.Text["siteVIP"] = x("2|0|240"), x("coin"), x("1")
	model := defaultsModelSteps()
	model.GetLang = func(v legacy.Text) (legacy.Text, error) { return v, nil }
	var trace []string
	clocks := 0
	p := WAPHomepageSteps{
		Input: WAPLoadInputSteps{
			Source:  inputFixtureSource(values, legacy.InputFilter{}, x("wap.site.test"), nil),
			Prelude: SIDPrelude{Cache: &SIDCacheState{Enabled: x("0")}},
			SID:     WAPSIDReadSteps{Session: inputFixtureSession(nil)},
		},
		Defaults: WAPLoadDefaultsSteps{LookupSite: func(any, legacy.Text) (any, error) { return site, nil }, Model: model, MoneyName: WAPSiteMoneyName},
		Body: WAPLoadBodySteps{
			LookupCSS: func(legacy.Text, legacy.Text) (*WAPCSSBuffer, error) {
				trace = append(trace, "css")
				return &WAPCSSBuffer{Text: x("width:[width]")}, nil
			},
			Clock: func() (time.Time, error) {
				clocks++
				if clocks == 2 {
					trace = append(trace, "authorization")
				}
				return now, nil
			},
			Response: func() (*WAPPageResponse, error) {
				return &WAPPageResponse{Set: func(v WAPResponseProperty) error {
					if v.Name == "ContentType" {
						trace = append(trace, v.Text.String())
					}
					return nil
				}}, nil
			},
			CheckSite: func(any, legacy.Text, legacy.Text) (legacy.Text, error) {
				trace = append(trace, "site")
				return x(""), nil
			},
			User: model,
		},
		Class: WAPLoadClassSteps{ObserveSet: func(_ *WAPClassModel, field string, _ any) error {
			if field == "classid" {
				trace = append(trace, "class")
			}
			return nil
		}},
		Completion: WAPLoadCompletionSteps{Deployment: deployment, Tail: WAPLoadTailSteps{
			URL:        func() (legacy.Text, error) { return x("bbs/book_view.aspx?id=568"), nil },
			KillNone:   func() (legacy.Text, error) { return x("0"), nil },
			ClassCount: func() error { return nil },
			CheckView:  func() error { trace = append(trace, "old-tail"); return nil },
		}},
	}
	return s, p, &trace
}

func runReferenceLayoutLifecycle(s *WAPLoadBodyState, p WAPHomepageSteps) error {
	return LoadWAPInputBodyClassTail(s, p.Input, p.Defaults, p.Body, p.Class, p.Completion)
}

func TestWAPReferenceLayoutLifecycleDefersCSSUntilAfterClass(t *testing.T) {
	for _, custom := range []bool{false, true} {
		for _, lazy := range []bool{false, true} {
			s, p, trace := referenceLayoutLifecycleFixture(t, "2")
			if lazy {
				deployment := p.Completion.Deployment
				p.Completion.Deployment = nil
				p.Completion.ResolveDeployment = func() (*WAPSelfDeployment, error) { return deployment, nil }
			}
			mode, page := referencePageModeFixture(nil)
			if custom {
				mode.Top = legacy.TextFromString("CUSTOM")
			}
			originalCSS := s.CSS
			p.Completion.ReferenceLayout = &WAPReferenceLayoutLifecycle{
				Prepare: func(current *WAPLoadBodyState) error {
					*trace = append(*trace, "prepare")
					if current != s || s.CSS != originalCSS || s.SelfAuthorization.Active || s.Class.ClassID != 0 || s.UserID.String() != "0" {
						t.Fatal("detached or premature preparation")
					}
					return PrepareWAPReferencePageMode(s, mode, WAPReferencePageModePrepareSteps{Page: page, URL: p.Completion.Tail.URL, LookupCSS: p.Body.LookupCSS})
				},
				Tail: func(current *WAPLoadBodyState, tail WAPLoadTailSteps) error {
					*trace = append(*trace, "reference-tail")
					if current != s || !s.SelfAuthorization.Active || s.WML.Site != s.Site || s.WML.User != s.User || s.WML.Class != s.Class {
						t.Fatal("lost authorized live frame")
					}
					if tail.UserText == nil || tail.UserNumber == nil || tail.RequestValue == nil || tail.Session == nil || tail.Response == nil || tail.Request == nil || tail.Now == nil || tail.ClassParent == nil {
						t.Fatal("tail lost base bindings")
					}
					v, err := tail.RequestValue(legacy.TextFromString("classid"))
					if err != nil || v.String() != "0" {
						t.Fatal(v, err)
					}
					return nil
				},
			}
			if err := runReferenceLayoutLifecycle(s, p); err != nil {
				t.Fatal(err)
			}
			want := []string{"text/html; charset=utf-8", "site", "class", "prepare"}
			if !custom {
				want = append(want, "css")
			}
			want = append(want, "authorization", "reference-tail")
			if !reflect.DeepEqual(*trace, want) {
				t.Fatal(custom, lazy, *trace, want)
			}
			if custom && (s.CSS != originalCSS || s.VersionValues[10].String() != "CUSTOM") || !custom && s.CSS.Text.String() != "width:240" {
				t.Fatal("CSS/custom version result", s.CSS, s.VersionValues)
			}
		}
	}
}

func TestWAPReferenceLayoutLifecyclePreservesNilAndWAP1(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		s, p, trace := referenceLayoutLifecycleFixture(t, ver)
		if ver == "1" {
			p.Completion.ReferenceLayout = &WAPReferenceLayoutLifecycle{
				Prepare: func(*WAPLoadBodyState) error { t.Fatal("WAP1 reference prepare"); return nil },
				Tail:    func(*WAPLoadBodyState, WAPLoadTailSteps) error { t.Fatal("WAP1 reference tail"); return nil },
			}
		}
		if err := runReferenceLayoutLifecycle(s, p); err != nil {
			t.Fatal(err)
		}
		want := []string{"text/vnd.wap.wml; charset=utf-8", "site", "class", "authorization", "old-tail"}
		if ver == "2" {
			want = append([]string{"css", "text/html; charset=utf-8"}, want[1:]...)
		}
		if !reflect.DeepEqual(*trace, want) {
			t.Fatal(ver, *trace, want)
		}
	}
}

func TestWAPReferenceLayoutLifecyclePreparationFailureStopsAuthorizationAndTail(t *testing.T) {
	for _, missing := range []bool{false, true} {
		s, p, trace := referenceLayoutLifecycleFixture(t, "2")
		failure := errors.New("layout selector failure")
		p.Completion.ReferenceLayout = &WAPReferenceLayoutLifecycle{Tail: func(*WAPLoadBodyState, WAPLoadTailSteps) error { t.Fatal("tail after failed prepare"); return nil }}
		if !missing {
			p.Completion.ReferenceLayout.Prepare = func(*WAPLoadBodyState) error { s.VersionValues[10] = legacy.TextFromString("partial"); return failure }
		}
		err := runReferenceLayoutLifecycle(s, p)
		if missing && !errors.Is(err, ErrWAPReferencePageModePending) || !missing && !errors.Is(err, failure) {
			t.Fatal(err)
		}
		if s.SelfAuthorization.Active || !reflect.DeepEqual(*trace, []string{"text/html; charset=utf-8", "site", "class"}) {
			t.Fatal(*trace, s.SelfAuthorization)
		}
		if !missing && s.VersionValues[10].String() != "partial" {
			t.Fatal("partial mutation reverted")
		}
	}
}

func TestWAPReferenceLayoutLifecycleDoesNotSkipPriorGatesOrInventTail(t *testing.T) {
	for _, stage := range []string{"site", "class", "tail"} {
		s, p, trace := referenceLayoutLifecycleFixture(t, "2")
		stop := errors.New(stage + " failure")
		prepared := 0
		p.Completion.ReferenceLayout = &WAPReferenceLayoutLifecycle{Prepare: func(*WAPLoadBodyState) error { prepared++; return nil }}
		switch stage {
		case "site":
			p.Body.CheckSite = func(any, legacy.Text, legacy.Text) (legacy.Text, error) { return nil, stop }
		case "class":
			p.Class.ObserveSet = func(*WAPClassModel, string, any) error { return stop }
		}
		err := runReferenceLayoutLifecycle(s, p)
		if stage == "tail" {
			if !errors.Is(err, ErrWAPReferencePageModePending) || prepared != 1 || !s.SelfAuthorization.Active {
				t.Fatal(err, prepared, s.SelfAuthorization)
			}
		} else if !errors.Is(err, stop) || prepared != 0 || s.SelfAuthorization.Active {
			t.Fatal(stage, err, prepared, s.SelfAuthorization)
		}
		for _, call := range *trace {
			if call == "css" || call == "old-tail" {
				t.Fatal("reference failure used retained fallback", *trace)
			}
		}
	}
}
