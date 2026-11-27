package auth

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceTailPrefixTestSteps(s *WAPLoadBodyState, calls *[]string, names map[any]legacy.Text, values map[string]legacy.Text) WAPReferenceTailPrefixSteps {
	x := legacy.TextFromString
	return WAPReferenceTailPrefixSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			*calls = append(*calls, "request:"+key.String())
			return x(""), nil
		}, Session: func() (*WAPLoadTailSession, error) {
			*calls = append(*calls, "session")
			return &WAPLoadTailSession{
				Get: func(key legacy.Text) (*WAPLoadTailObject, error) {
					*calls = append(*calls, "get:"+key.String())
					value, ok := values[key.String()]
					if !ok {
						return nil, nil
					}
					return &WAPLoadTailObject{ToString: func() (legacy.Text, error) {
						*calls = append(*calls, "object:"+key.String())
						return value, nil
					}}, nil
				}, Set: func(key, value legacy.Text) error {
					*calls = append(*calls, "set:"+key.String())
					values[key.String()] = value
					return nil
				},
			}, nil
		}, Response: func() (*WAPIndexRedirect, error) {
			*calls = append(*calls, "response")
			return &WAPIndexRedirect{Redirect: func(value legacy.Text) error {
				*calls = append(*calls, "redirect:"+value.String())
				return nil
			}}, nil
		}, WMLModel: func(w *WAPWMLContext, name string) (any, error) {
			*calls = append(*calls, "wml:"+name)
			return w.Site, nil
		}, SiteText: func(owner any, name string) (legacy.Text, error) {
			*calls = append(*calls, "site:get:"+name)
			return names[owner], nil
		}, SetSiteText: func(owner any, name string, value legacy.Text) error {
			*calls = append(*calls, "site:set:"+name)
			names[owner] = value
			return nil
		}, SetPageModeFlag: func(owner any, name string, value int64) error {
			*calls = append(*calls, "flag:"+name)
			return nil
		},
	}
}

func TestWAPReferenceTailPrefixReturningRedirectPreservesRawTargetAndContinues(t *testing.T) {
	x := legacy.TextFromString
	site := &SiteInfo{}
	s := &WAPLoadBodyState{ClassID: x("0"), Site: site, WML: &WAPWMLContext{Site: site}}
	mode := &WAPReferencePageModeState{Top: x("top"), Down: x("")}
	var calls []string
	names, values := map[any]legacy.Text{}, map[string]legacy.Text{}
	p := referenceTailPrefixTestSteps(s, &calls, names, values)
	requests := map[string]int{}
	p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
		name := key.String()
		calls = append(calls, "request:"+name)
		requests[name]++
		if name == "siteurl" {
			if requests[name] == 1 {
				return x("gate"), nil
			}
			return x(" /relative?a=1&amp;b=2 "), nil
		}
		if name == "sitename" {
			if requests[name] == 1 {
				return x("gate"), nil
			}
			return x("new-name"), nil
		}
		return nil, nil
	}
	var flags []int64
	p.SetPageModeFlag = func(owner any, name string, value int64) error {
		calls = append(calls, "flag:"+name)
		if owner != site {
			t.Fatal(owner)
		}
		flags = append(flags, value)
		return nil
	}
	if err := ApplyWAPReferenceTailPrefix(s, mode, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:m", "request:siteurl", "session", "request:siteurl", "set:siteurl", "session", "get:siteurl", "session", "get:siteurl", "object:siteurl", "response", "redirect: /relative?a=1&b=2 ", "request:sitename", "wml:siteVo", "request:sitename", "site:set:sitename", "session", "wml:siteVo", "site:get:sitename", "set:sitename", "flag:sex", "flag:age"}
	if !slices.Equal(calls, want) || !slices.Equal(flags, []int64{1, 0}) || !slices.Equal(values["sitename"], x("new-name")) {
		t.Fatal(calls, flags, values)
	}
}

func TestWAPReferenceTailPrefixSessionNameReceiverBeforeSecondSessionRead(t *testing.T) {
	x := legacy.TextFromString
	first, next := &SiteInfo{}, &SiteInfo{}
	s := &WAPLoadBodyState{ClassID: x("1"), Site: first, WML: &WAPWMLContext{Site: first}}
	mode := &WAPReferencePageModeState{Top: x(""), Down: x("")}
	var calls []string
	names, values := map[any]legacy.Text{}, map[string]legacy.Text{"sitename": x("restored")}
	p := referenceTailPrefixTestSteps(s, &calls, names, values)
	baseSession, reads := p.Session, 0
	p.Session = func() (*WAPLoadTailSession, error) {
		owner, err := baseSession()
		reads++
		if reads == 2 {
			s.WML = &WAPWMLContext{Site: next}
		}
		return owner, err
	}
	if err := ApplyWAPReferenceTailPrefix(s, mode, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:m", "request:siteurl", "request:sitename", "session", "get:sitename", "wml:siteVo", "session", "get:sitename", "object:sitename", "site:set:sitename", "flag:sex", "flag:age"}
	if !slices.Equal(calls, want) || !slices.Equal(names[first], x("restored")) || names[next] != nil {
		t.Fatal(calls, names)
	}
}

func TestWAPReferenceTailPrefixRequestSetterCapturesThenSessionRereadsSite(t *testing.T) {
	x := legacy.TextFromString
	first, next := &SiteInfo{}, &SiteInfo{}
	s := &WAPLoadBodyState{ClassID: x("1"), Site: first, WML: &WAPWMLContext{Site: first}}
	mode := &WAPReferencePageModeState{Top: x(""), Down: x("")}
	var calls []string
	names, values := map[any]legacy.Text{next: x("next-name")}, map[string]legacy.Text{}
	p := referenceTailPrefixTestSteps(s, &calls, names, values)
	reads := 0
	p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
		calls = append(calls, "request:"+key.String())
		if key.String() != "sitename" {
			return x(""), nil
		}
		reads++
		if reads == 2 {
			s.WML = &WAPWMLContext{Site: next}
			return x("requested"), nil
		}
		return x("gate"), nil
	}
	if err := ApplyWAPReferenceTailPrefix(s, mode, p); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(names[first], x("requested")) || !slices.Equal(values["sitename"], x("next-name")) || reads != 2 {
		t.Fatal(names, values, reads)
	}
}

func TestWAPReferenceTailPrefixFlagsUseCapturedSiteAndPartialStore(t *testing.T) {
	x := legacy.TextFromString
	first, next := &SiteInfo{}, &SiteInfo{}
	s := &WAPLoadBodyState{ClassID: x("1"), Site: first, WML: &WAPWMLContext{Site: first}}
	mode := &WAPReferencePageModeState{Top: nil, Down: x("")}
	var calls []string
	p := referenceTailPrefixTestSteps(s, &calls, map[any]legacy.Text{}, map[string]legacy.Text{})
	fault := errors.New("age setter failure")
	var receivers []any
	var flags []int64
	p.SetPageModeFlag = func(owner any, name string, value int64) error {
		receivers = append(receivers, owner)
		flags = append(flags, value)
		if name == "sex" {
			s.Site = next
			mode.Down = x("late-down")
			return nil
		}
		return fault
	}
	err := ApplyWAPReferenceTailPrefix(s, mode, p)
	if !errors.Is(err, fault) || len(receivers) != 2 || receivers[0] != first || receivers[1] != next || !slices.Equal(flags, []int64{1, 1}) {
		t.Fatal(err, receivers, flags)
	}
}

func TestWAPReferenceTailPrefixNullSessionReceiverStillReadsAssignmentValue(t *testing.T) {
	x := legacy.TextFromString
	s := &WAPLoadBodyState{ClassID: x("1")}
	reads := 0
	p := WAPReferenceTailPrefixSteps{RequestValue: func(key legacy.Text) (legacy.Text, error) {
		if key.String() == "siteurl" {
			reads++
			return x("target"), nil
		}
		return x(""), nil
	}, Session: func() (*WAPLoadTailSession, error) { return nil, nil }}
	err := ApplyWAPReferenceTailPrefix(s, &WAPReferencePageModeState{}, p)
	if !errors.Is(err, legacy.ErrCLRNullString) || reads != 2 {
		t.Fatal(err, reads)
	}
}

func TestWAPReferenceTailPrefixNullWMLVersusNullSiteReceiver(t *testing.T) {
	x := legacy.TextFromString
	for _, w := range []*WAPWMLContext{nil, {Site: (*SiteInfo)(nil)}} {
		s := &WAPLoadBodyState{ClassID: x("1"), WML: w}
		reads := 0
		p := WAPReferenceTailPrefixSteps{RequestValue: func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "sitename" {
				reads++
				return x("name"), nil
			}
			return x(""), nil
		}}
		err := ApplyWAPReferenceTailPrefix(s, &WAPReferencePageModeState{}, p)
		wantReads := 2
		if w == nil {
			wantReads = 1
		}
		if !errors.Is(err, legacy.ErrCLRNullString) || reads != wantReads {
			t.Fatal(err, reads, wantReads)
		}
	}
}

func TestWAPReferenceTailPrefixRedirectTerminationDoesNotReachNameOrFlags(t *testing.T) {
	x := legacy.TextFromString
	site := &SiteInfo{}
	s := &WAPLoadBodyState{ClassID: x("0"), Site: site, WML: &WAPWMLContext{Site: site}}
	var calls []string
	p := referenceTailPrefixTestSteps(s, &calls, map[any]legacy.Text{}, map[string]legacy.Text{"siteurl": x("relative")})
	end := errors.New("Response.End")
	p.Response = func() (*WAPIndexRedirect, error) {
		return &WAPIndexRedirect{Redirect: func(legacy.Text) error { return end }}, nil
	}
	if err := ApplyWAPReferenceTailPrefix(s, &WAPReferencePageModeState{}, p); !errors.Is(err, end) {
		t.Fatal(err)
	}
	for _, call := range calls {
		if call == "request:sitename" || call == "flag:sex" {
			t.Fatal(calls)
		}
	}
}
