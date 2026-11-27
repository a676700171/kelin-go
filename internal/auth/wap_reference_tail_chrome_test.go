package auth

import (
	"errors"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceTailChromeTestState() *WAPLoadBodyState {
	x := legacy.TextFromString
	versions := make([]legacy.Text, 12)
	for i := range versions {
		versions[i] = x("")
	}
	return &WAPLoadBodyState{
		Site: &SiteInfo{}, User: &SiteInfo{}, VersionValues: versions,
		GlobalTop: x(""), GlobalDown: x(""), NonVIPTop: x(""), NonVIPDown: x(""),
		WML: &WAPWMLContext{GlobalTop: x("old-top"), GlobalDown: x("old-down"), ManagerLevel: x("old-manager")},
	}
}

func referenceTailChromeTestSteps(s *WAPLoadBodyState, calls *[]string) WAPReferenceTailChromeSteps {
	x := legacy.TextFromString
	return WAPReferenceTailChromeSteps{
		GlobalText: func(name string) (legacy.Text, error) {
			*calls = append(*calls, "global:"+name)
			switch name {
			case "KL_PAGE_TOP":
				return s.GlobalTop, nil
			case "KL_PAGE_DOWN":
				return s.GlobalDown, nil
			case "KL_PAGE_NOTVIP_TOP":
				return s.NonVIPTop, nil
			case "KL_PAGE_NOTVIP_DOWN":
				return s.NonVIPDown, nil
			default:
				return x("custom"), nil
			}
		}, VersionValue: func(index int) (legacy.Text, error) {
			*calls = append(*calls, "version:"+strconv.Itoa(index))
			return s.VersionValues[index], nil
		}, UserText: func(owner any, name string) (legacy.Text, error) {
			*calls = append(*calls, "user:"+name)
			return x("manager"), nil
		}, SiteText: func(owner any, name string) (legacy.Text, error) {
			*calls = append(*calls, "site:"+name)
			return x("0"), nil
		}, ObserveContext: func(w *WAPWMLContext, name string, value any) error {
			*calls = append(*calls, "set:"+name)
			return nil
		},
	}
}

func TestWAPReferenceTailChromeSourceMarkupAndRepeatedGetterOrder(t *testing.T) {
	x := legacy.TextFromString
	s := referenceTailChromeTestState()
	s.GlobalTop, s.GlobalDown = x(" top raw "), x(" down raw ")
	s.NonVIPTop, s.NonVIPDown = x(" nonvip top "), x(" nonvip down ")
	s.VersionValues[10], s.VersionValues[11] = x(" \uff5cT\uff5c "), x(" \uff5cD\uff5c ")
	var calls []string
	p := referenceTailChromeTestSteps(s, &calls)
	base, cssReads := p.GlobalText, 0
	p.GlobalText = func(name string) (legacy.Text, error) {
		if name != "KL_CSS_DIV_SYSAD_Name" {
			return base(name)
		}
		calls = append(calls, "global:"+name)
		cssReads++
		if cssReads%2 == 1 {
			return x("branch-only"), nil
		}
		return x("css" + strconv.Itoa(cssReads/2)), nil
	}
	if err := ComposeWAPReferenceTailChrome(s, x("ignored"), p); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"set:KL_PAGE_TOP", "global:KL_PAGE_TOP", "global:KL_CSS_DIV_SYSAD_Name", "global:KL_CSS_DIV_SYSAD_Name", "global:KL_PAGE_TOP", "set:KL_PAGE_TOP", "version:10", "version:10", "set:KL_PAGE_TOP",
		"set:KL_PAGE_DOWN", "global:KL_PAGE_DOWN", "global:KL_CSS_DIV_SYSAD_Name", "global:KL_CSS_DIV_SYSAD_Name", "global:KL_PAGE_DOWN", "set:KL_PAGE_DOWN", "version:11", "version:11", "set:KL_PAGE_DOWN",
		"user:managerlvl", "set:managerlvl", "site:siteVIP", "global:KL_PAGE_NOTVIP_TOP", "global:KL_CSS_DIV_SYSAD_Name", "global:KL_CSS_DIV_SYSAD_Name", "global:KL_PAGE_NOTVIP_TOP", "set:KL_PAGE_TOP",
		"global:KL_PAGE_NOTVIP_DOWN", "global:KL_CSS_DIV_SYSAD_Name", "global:KL_CSS_DIV_SYSAD_Name", "global:KL_PAGE_NOTVIP_DOWN", "set:KL_PAGE_DOWN",
	}
	if !slices.Equal(calls, want) || s.WML.GlobalTop.String() != "[div=css1] top raw  [/div]|T|[div=css3] nonvip top  [/div]" || s.WML.GlobalDown.String() != "|D|[div=css2] down raw  [/div][div=css4] nonvip down  [/div]" || s.WML.ManagerLevel.String() != "manager" {
		t.Fatal(calls, s.WML.GlobalTop, s.WML.GlobalDown, s.WML.ManagerLevel)
	}
}

func TestWAPReferenceTailChromeUsesSuppliedSuffixAndLiveDefaultFields(t *testing.T) {
	x := legacy.TextFromString
	s := referenceTailChromeTestState()
	s.GlobalTop, s.GlobalDown = x(" top "), x(" down ")
	s.NonVIPTop, s.NonVIPDown = x(" nt "), x(" nd ")
	s.VersionValues[10], s.VersionValues[11] = x(" \uff5ct\uff5c "), x(" \uff5cd\uff5c ")
	var calls []string
	p := referenceTailChromeTestSteps(s, &calls)
	p.VersionValue = nil
	p.GlobalText = nil
	// With empty ordinary fields no CSS-name dependency is consulted.
	s.GlobalTop, s.GlobalDown, s.NonVIPTop, s.NonVIPDown = x(""), x(""), x(""), x("")
	if err := ComposeWAPReferenceTailChrome(s, x("6000"), p); err != nil || s.WML.GlobalTop.String() != "|t|" || s.WML.GlobalDown.String() != "|d|" {
		t.Fatal(err, s.WML.GlobalTop, s.WML.GlobalDown)
	}
	s.GlobalTop, s.GlobalDown, s.NonVIPTop, s.NonVIPDown = x(" top "), x(" down "), x(" nt "), x(" nd ")
	cssReads := 0
	p.GlobalText = func(name string) (legacy.Text, error) {
		if name == "KL_CSS_DIV_SYSAD_Name" {
			cssReads++
			return x(""), nil
		}
		return referenceTailChromeTestSteps(s, &calls).GlobalText(name)
	}
	if err := ComposeWAPReferenceTailChrome(s, x("6000"), p); err != nil {
		t.Fatal(err)
	}
	if cssReads != 4 || s.WML.GlobalTop.String() != "[div=sysad6000] top  [/div]|t|[div=sysad6000] nt  [/div]" || s.WML.GlobalDown.String() != "|d|[div=sysad6000] down  [/div][div=sysad6000] nd  [/div]" {
		t.Fatal(cssReads, s.WML.GlobalTop, s.WML.GlobalDown)
	}
}

func TestWAPReferenceTailChromeVIPExactComparisonAndNonVIPNullWhitespace(t *testing.T) {
	x := legacy.TextFromString
	for _, vip := range []legacy.Text{x("0"), x("1"), x("00"), x(" 0 "), nil} {
		t.Run("vip="+vip.String(), func(t *testing.T) {
			s := referenceTailChromeTestState()
			s.NonVIPTop, s.NonVIPDown = x(" \t "), nil
			var calls []string
			p := referenceTailChromeTestSteps(s, &calls)
			p.SiteText = func(any, string) (legacy.Text, error) { return vip, nil }
			if err := ComposeWAPReferenceTailChrome(s, nil, p); err != nil {
				t.Fatal(err)
			}
			wantTop, wantDown := "", ""
			if textEqual(vip, "0") {
				wantTop, wantDown = "[div=custom] \t  [/div]", "[div=custom] [/div]"
			}
			if s.WML.GlobalTop.String() != wantTop || s.WML.GlobalDown.String() != wantDown {
				t.Fatal(calls, s.WML.GlobalTop, s.WML.GlobalDown)
			}
		})
	}
}

func TestWAPReferenceTailChromeDefaultGlobalsUseLivePageStatics(t *testing.T) {
	x := legacy.TextFromString
	s := referenceTailChromeTestState()
	s.GlobalTop, s.GlobalDown, s.NonVIPTop, s.NonVIPDown = x("wrong-top"), x("wrong-down"), x("wrong-nt"), x("wrong-nd")
	s.PageStatics = &WAPPageStaticValues{PageTop: x(" static-top "), PageDown: x(" static-down "), NotVIPTop: x(" static-nt "), NotVIPDown: x(" static-nd ")}
	var calls []string
	p := referenceTailChromeTestSteps(s, &calls)
	p.GlobalText, p.VersionValue = nil, nil
	cssReads := 0
	p.CSSName = func() (legacy.Text, error) { cssReads++; return x(""), nil }
	if err := ComposeWAPReferenceTailChrome(s, x("6000"), p); err != nil || cssReads != 4 || s.WML.GlobalTop.String() != "[div=sysad6000] static-top  [/div][div=sysad6000] static-nt  [/div]" || s.WML.GlobalDown.String() != "[div=sysad6000] static-down  [/div][div=sysad6000] static-nd  [/div]" {
		t.Fatal(err, cssReads, s.WML)
	}
}

func TestWAPReferenceTailChromeNullAndRangePreserveCompletedAssignments(t *testing.T) {
	x := legacy.TextFromString
	for _, kind := range []string{"state", "wml", "global-top", "versions-null", "versions-range", "version10-null", "version11-null", "user", "site"} {
		t.Run(kind, func(t *testing.T) {
			s := referenceTailChromeTestState()
			var calls []string
			p := referenceTailChromeTestSteps(s, &calls)
			p.VersionValue = nil
			want := legacy.ErrCLRNullString
			switch kind {
			case "state":
				s = nil
			case "wml":
				s.WML = nil
			case "global-top":
				s.GlobalTop = nil
			case "versions-null":
				s.VersionValues = nil
			case "versions-range":
				s.VersionValues = []legacy.Text{}
				want = ErrWAPLoadTailRange
			case "version10-null":
				s.VersionValues[10] = nil
			case "version11-null":
				s.VersionValues[11] = nil
			case "user":
				s.User = (*SiteInfo)(nil)
			case "site":
				s.Site = (*SiteInfo)(nil)
			}
			if err := ComposeWAPReferenceTailChrome(s, x("6000"), p); !errors.Is(err, want) {
				t.Fatal(err, calls)
			}
			if s == nil || s.WML == nil {
				if len(calls) != 0 {
					t.Fatal(calls)
				}
				return
			}
			wantDown, wantManager := "old-down", "old-manager"
			if kind == "version11-null" || kind == "user" || kind == "site" {
				wantDown = ""
			}
			if kind == "site" {
				wantManager = "manager"
			}
			if s.WML.GlobalTop.String() != "" || s.WML.GlobalDown.String() != wantDown || s.WML.ManagerLevel.String() != wantManager {
				t.Fatal(calls, s.WML.GlobalTop, s.WML.GlobalDown, s.WML.ManagerLevel)
			}
		})
	}
}

func TestWAPReferenceTailChromeWrapperCapturesSetterBeforeGlobalGetter(t *testing.T) {
	x := legacy.TextFromString
	s := referenceTailChromeTestState()
	s.GlobalTop = x("raw")
	first, next := s.WML, &WAPWMLContext{GlobalTop: x("next-top")}
	var calls []string
	p := referenceTailChromeTestSteps(s, &calls)
	base, cssReads := p.GlobalText, 0
	p.GlobalText = func(name string) (legacy.Text, error) {
		value, err := base(name)
		if name == "KL_CSS_DIV_SYSAD_Name" {
			cssReads++
			if cssReads == 2 {
				s.WML = next
			}
		}
		return value, err
	}
	if err := ComposeWAPReferenceTailChrome(s, x("6000"), p); err != nil || first.GlobalTop.String() != "[div=custom]raw [/div]" || next.GlobalTop.String() != "next-top" || next.GlobalDown.String() != "" || next.ManagerLevel.String() != "manager" {
		t.Fatal(err, calls, first, next)
	}
}

func TestWAPReferenceTailChromeVersionCompoundVersusExplicitReceiverOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, index := range []int{10, 11} {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			s := referenceTailChromeTestState()
			s.VersionValues[index] = x(" \uff5cV\uff5c ")
			first, next := s.WML, &WAPWMLContext{GlobalTop: x("next-top"), GlobalDown: x("next-down")}
			var calls []string
			p := referenceTailChromeTestSteps(s, &calls)
			base, reads := p.VersionValue, 0
			p.VersionValue = func(slot int) (legacy.Text, error) {
				value, err := base(slot)
				if slot == index {
					reads++
					if reads == 2 {
						s.WML = next
					}
				}
				return value, err
			}
			if err := ComposeWAPReferenceTailChrome(s, x("6000"), p); err != nil {
				t.Fatal(err)
			}
			if index == 10 && (first.GlobalTop.String() != "|V|" || next.GlobalTop.String() != "next-top" || next.GlobalDown.String() != "") || index == 11 && (first.GlobalDown.String() != "|V|next-down" || next.GlobalDown.String() != "next-down") || reads != 2 || next.ManagerLevel.String() != "manager" {
				t.Fatal(calls, first, next, reads)
			}
		})
	}
}

func TestWAPReferenceTailChromeNullCompoundReceiverStopsBeforeSecondVersion(t *testing.T) {
	x := legacy.TextFromString
	for _, index := range []int{10, 11} {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			s := referenceTailChromeTestState()
			s.VersionValues[index] = x("value")
			next := &WAPWMLContext{GlobalDown: x("next-down")}
			var calls []string
			p := referenceTailChromeTestSteps(s, &calls)
			reads := 0
			p.VersionValue = func(slot int) (legacy.Text, error) {
				if slot == index {
					reads++
					if reads == 1 {
						s.WML = nil
					} else {
						s.WML = next
					}
				}
				return s.VersionValues[slot], nil
			}
			if err := ComposeWAPReferenceTailChrome(s, nil, p); !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(err)
			}
			wantReads := 1
			if index == 11 {
				wantReads = 2
			}
			if reads != wantReads || next.GlobalDown.String() != "next-down" {
				t.Fatal(calls, reads, next)
			}
		})
	}
}

func TestWAPReferenceTailChromeManagerSetterReceiverAndPartialFailure(t *testing.T) {
	x := legacy.TextFromString
	for _, fail := range []bool{false, true} {
		t.Run(strconv.FormatBool(fail), func(t *testing.T) {
			s := referenceTailChromeTestState()
			first, next := s.WML, &WAPWMLContext{ManagerLevel: x("next-manager")}
			fault := errors.New("manager setter failed")
			var calls []string
			p := referenceTailChromeTestSteps(s, &calls)
			p.UserText = func(owner any, name string) (legacy.Text, error) {
				if owner != s.User || name != "managerlvl" {
					t.Fatal(owner, name)
				}
				s.WML = next
				return x("captured-manager"), nil
			}
			observe := p.ObserveContext
			p.ObserveContext = func(w *WAPWMLContext, name string, value any) error {
				if name == "managerlvl" && w != first {
					t.Fatal(w)
				}
				if name == "managerlvl" && fail {
					return fault
				}
				return observe(w, name, value)
			}
			vipReads := 0
			p.SiteText = func(any, string) (legacy.Text, error) { vipReads++; return x("1"), nil }
			err := ComposeWAPReferenceTailChrome(s, nil, p)
			if fail {
				if !errors.Is(err, fault) || first.ManagerLevel.String() != "old-manager" || vipReads != 0 {
					t.Fatal(err, calls, first, vipReads)
				}
			} else if err != nil || first.ManagerLevel.String() != "captured-manager" || vipReads != 1 {
				t.Fatal(err, calls, first, vipReads)
			}
			if next.ManagerLevel.String() != "next-manager" {
				t.Fatal(next)
			}
		})
	}
}

func TestWAPReferenceTailChromeMissingCSSIsPendingAndProgrammingPanicEscapes(t *testing.T) {
	x := legacy.TextFromString
	s := referenceTailChromeTestState()
	s.GlobalTop = x("top")
	if err := ComposeWAPReferenceTailChrome(s, nil, WAPReferenceTailChromeSteps{}); !errors.Is(err, ErrWAPReferencePageModePending) || s.WML.GlobalTop.String() != "" || s.WML.GlobalDown.String() != "old-down" {
		t.Fatal(err, s.WML)
	}
	const fault = "programming panic"
	defer func() {
		if caught := recover(); caught != fault {
			t.Fatal(caught)
		}
	}()
	_ = ComposeWAPReferenceTailChrome(s, nil, WAPReferenceTailChromeSteps{GlobalText: func(string) (legacy.Text, error) { panic(fault) }})
}
