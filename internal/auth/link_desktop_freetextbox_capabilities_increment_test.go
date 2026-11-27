package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopFTBCapabilityIncrementFixture struct {
	p           LinkDesktopFreeTextBoxCapabilitySteps
	trace       []string
	failure     error
	failOrdinal int
	pages       int
	index       int32
	version     int32
	platform    legacy.Text
	upper       legacy.Text
	identities  []any
}

func desktopFTBCapabilityIncrementFixtureNew() *desktopFTBCapabilityIncrementFixture {
	f := &desktopFTBCapabilityIncrementFixture{failure: &LinkDesktopAddUserSaveException{TypeName: "System.Object", Stage: "original capability throw"}, failOrdinal: -1, index: 0, version: 5, platform: legacy.TextFromString("Win95"), upper: legacy.TextFromString("culture-upper-result")}
	f.p = LinkDesktopFreeTextBoxCapabilitySteps{
		Control: "editor",
		Page: func(control any) (any, error) {
			if control != "editor" {
				panic("wrong control")
			}
			f.pages++
			return "page" + strconv.Itoa(f.pages), f.step("page")
		},
		Request: func(page any) (any, error) { return "request:" + page.(string), f.step("request:" + page.(string)) },
		BrowserCapabilities: func(request any) (any, error) {
			return "browser:" + request.(string), f.step("browser:" + request.(string))
		},
		BrowserName: func(browser any) (legacy.Text, error) {
			f.identities = append(f.identities, browser)
			return legacy.TextFromString("original-name"), f.step("name")
		},
		MajorVersion: func(browser any) (int32, error) {
			f.identities = append(f.identities, browser)
			return f.version, f.step("major")
		},
		Platform: func(browser any) (legacy.Text, error) {
			f.identities = append(f.identities, browser)
			return f.platform, f.step("platform")
		},
		ToUpper: func(value legacy.Text) (legacy.Text, error) {
			if value.String() != "original-name" {
				panic("wrong ToUpper input")
			}
			return f.upper, f.step("upper")
		},
		IndexOf: func(value, search legacy.Text) (int32, error) {
			if !reflect.DeepEqual(value, f.upper) {
				panic("wrong IndexOf input")
			}
			return f.index, f.step("index:" + search.String())
		},
		StringEqual: func(left, right legacy.Text) (bool, error) {
			return (left == nil) == (right == nil) && reflect.DeepEqual(left, right), f.step("equal:" + right.String())
		},
	}
	return f
}

func (f *desktopFTBCapabilityIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if len(f.trace)-1 == f.failOrdinal {
		return f.failure
	}
	return nil
}

func TestLinkDesktopFreeTextBoxCapabilityBasicFreshBrowserChainIncrement(t *testing.T) {
	f := desktopFTBCapabilityIncrementFixtureNew()
	value, err := LinkDesktopFreeTextBoxIsBasicEditorCapable(f.p)
	if err != nil || !value || f.pages != 2 || !reflect.DeepEqual(f.trace, []string{"page", "request:page1", "browser:request:page1", "name", "upper", "index:NETSCAPE", "page", "request:page2", "browser:request:page2", "major"}) || !reflect.DeepEqual(f.identities, []any{"browser:request:page1", "browser:request:page2"}) {
		t.Fatal(value, err, f.trace, f.identities)
	}
}

func TestLinkDesktopFreeTextBoxCapabilityBasicVersionThresholdIncrement(t *testing.T) {
	for _, version := range []int32{-1, 0, 4, 5, 6, 99} {
		f := desktopFTBCapabilityIncrementFixtureNew()
		f.version = version
		value, err := LinkDesktopFreeTextBoxIsBasicEditorCapable(f.p)
		if err != nil || value != (version >= 5) || f.pages != 2 {
			t.Fatal(version, value, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCapabilityBasicIndexOfNotWholeNameIncrement(t *testing.T) {
	for _, index := range []int32{-2, -1, 0, 2, 99} {
		f := desktopFTBCapabilityIncrementFixtureNew()
		f.index = index
		value, err := LinkDesktopFreeTextBoxIsBasicEditorCapable(f.p)
		if err != nil || value != (index > -1) || f.pages != map[bool]int{true: 2, false: 1}[index > -1] {
			t.Fatal(index, value, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCapabilityBasicNoMatchSkipsVersionIncrement(t *testing.T) {
	f := desktopFTBCapabilityIncrementFixtureNew()
	f.index = -1
	f.p.MajorVersion = nil
	f.p.Platform = nil
	value, err := LinkDesktopFreeTextBoxIsBasicEditorCapable(f.p)
	if err != nil || value || len(f.trace) != 6 {
		t.Fatal(value, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxCapabilityBasicCatchesEveryCLRFailureIncrement(t *testing.T) {
	baseline := desktopFTBCapabilityIncrementFixtureNew()
	LinkDesktopFreeTextBoxIsBasicEditorCapable(baseline.p)
	for ordinal := range baseline.trace {
		f := desktopFTBCapabilityIncrementFixtureNew()
		f.failOrdinal = ordinal
		value, err := LinkDesktopFreeTextBoxIsBasicEditorCapable(f.p)
		if value || err != nil || !reflect.DeepEqual(f.trace, baseline.trace[:ordinal+1]) {
			t.Fatal(ordinal, value, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCapabilityMshtmlSingleBrowserIdentityIncrement(t *testing.T) {
	f := desktopFTBCapabilityIncrementFixtureNew()
	value, err := LinkDesktopFreeTextBoxIsMshtmlEditorCapable(f.p)
	if err != nil || !value || f.pages != 1 || !reflect.DeepEqual(f.trace, []string{"page", "request:page1", "browser:request:page1", "name", "upper", "index:IE", "major", "platform", "equal:Win95"}) || !reflect.DeepEqual(f.identities, []any{"browser:request:page1", "browser:request:page1", "browser:request:page1"}) {
		t.Fatal(value, err, f.trace, f.identities)
	}
}

func TestLinkDesktopFreeTextBoxCapabilityMshtmlFivePlatformShortCircuitsIncrement(t *testing.T) {
	for index, platform := range []string{"Win95", "Win98", "WinNT", "WinXP", "Win2000"} {
		f := desktopFTBCapabilityIncrementFixtureNew()
		f.platform = legacy.TextFromString(platform)
		value, err := LinkDesktopFreeTextBoxIsMshtmlEditorCapable(f.p)
		if err != nil || !value || len(f.trace) != 7+2*(index+1) || len(f.identities) != 3+index {
			t.Fatal(platform, value, err, f.trace, f.identities)
		}
		for _, identity := range f.identities {
			if identity != "browser:request:page1" {
				t.Fatal(identity)
			}
		}
	}
}

func TestLinkDesktopFreeTextBoxCapabilityMshtmlUnknownOrNullPlatformIncrement(t *testing.T) {
	for _, platform := range []legacy.Text{nil, {}, legacy.TextFromString("win95"), legacy.TextFromString("Win32NT"), legacy.TextFromString("Linux")} {
		f := desktopFTBCapabilityIncrementFixtureNew()
		f.platform = platform
		value, err := LinkDesktopFreeTextBoxIsMshtmlEditorCapable(f.p)
		if err != nil || value || len(f.trace) != 17 {
			t.Fatal(platform, value, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCapabilityMshtmlPlatformFreshEveryComparisonIncrement(t *testing.T) {
	f := desktopFTBCapabilityIncrementFixtureNew()
	reads := 0
	f.p.Platform = func(browser any) (legacy.Text, error) {
		reads++
		if browser != "browser:request:page1" {
			t.Fatal(browser)
		}
		if reads == 2 {
			return legacy.TextFromString("Win98"), f.step("platform")
		}
		return legacy.TextFromString("Win2000"), f.step("platform")
	}
	value, err := LinkDesktopFreeTextBoxIsMshtmlEditorCapable(f.p)
	if err != nil || !value || reads != 2 || !reflect.DeepEqual(f.trace[7:], []string{"platform", "equal:Win95", "platform", "equal:Win98"}) {
		t.Fatal(value, err, f.trace, reads)
	}
}

func TestLinkDesktopFreeTextBoxCapabilityMshtmlVersionAndBrowserShortCircuitIncrement(t *testing.T) {
	for _, entry := range []struct {
		index, version int32
		calls          int
	}{{-1, 99, 6}, {0, 4, 7}, {2, 5, 9}} {
		f := desktopFTBCapabilityIncrementFixtureNew()
		f.index, f.version = entry.index, entry.version
		value, err := LinkDesktopFreeTextBoxIsMshtmlEditorCapable(f.p)
		if err != nil || value != (entry.calls == 9) || len(f.trace) != entry.calls {
			t.Fatal(entry, value, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCapabilityMshtmlCatchesEveryCLRFailureIncrement(t *testing.T) {
	baseline := desktopFTBCapabilityIncrementFixtureNew()
	baseline.platform = legacy.TextFromString("unknown")
	LinkDesktopFreeTextBoxIsMshtmlEditorCapable(baseline.p)
	for ordinal := range baseline.trace {
		f := desktopFTBCapabilityIncrementFixtureNew()
		f.platform = baseline.platform
		f.failOrdinal = ordinal
		value, err := LinkDesktopFreeTextBoxIsMshtmlEditorCapable(f.p)
		if value || err != nil || !reflect.DeepEqual(f.trace, baseline.trace[:ordinal+1]) {
			t.Fatal(ordinal, value, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCapabilityMissingAdaptersRemainPendingIncrement(t *testing.T) {
	for _, clear := range []func(*LinkDesktopFreeTextBoxCapabilitySteps){
		func(p *LinkDesktopFreeTextBoxCapabilitySteps) { p.Page = nil },
		func(p *LinkDesktopFreeTextBoxCapabilitySteps) { p.Request = nil },
		func(p *LinkDesktopFreeTextBoxCapabilitySteps) { p.BrowserCapabilities = nil },
		func(p *LinkDesktopFreeTextBoxCapabilitySteps) { p.BrowserName = nil },
		func(p *LinkDesktopFreeTextBoxCapabilitySteps) { p.ToUpper = nil },
		func(p *LinkDesktopFreeTextBoxCapabilitySteps) { p.IndexOf = nil },
		func(p *LinkDesktopFreeTextBoxCapabilitySteps) { p.MajorVersion = nil },
	} {
		for _, getter := range []func(LinkDesktopFreeTextBoxCapabilitySteps) (bool, error){LinkDesktopFreeTextBoxIsBasicEditorCapable, LinkDesktopFreeTextBoxIsMshtmlEditorCapable} {
			f := desktopFTBCapabilityIncrementFixtureNew()
			clear(&f.p)
			if value, err := getter(f.p); value || !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
				t.Fatal(value, err, f.trace)
			}
		}
	}
	f := desktopFTBCapabilityIncrementFixtureNew()
	f.p.Platform = nil
	if value, err := LinkDesktopFreeTextBoxIsMshtmlEditorCapable(f.p); value || !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		t.Fatal(value, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxCapabilityWrappedPendingIsNotCLRThrowIncrement(t *testing.T) {
	for _, getter := range []func(LinkDesktopFreeTextBoxCapabilitySteps) (bool, error){LinkDesktopFreeTextBoxIsBasicEditorCapable, LinkDesktopFreeTextBoxIsMshtmlEditorCapable} {
		f := desktopFTBCapabilityIncrementFixtureNew()
		f.failure = fmt.Errorf("adapter: %w", ErrLinkDesktopFreeTextBoxPending)
		f.failOrdinal = 4
		if value, err := getter(f.p); value || err != f.failure {
			t.Fatal(value, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCapabilityNullBrowserNameReachesToUpperIncrement(t *testing.T) {
	f := desktopFTBCapabilityIncrementFixtureNew()
	f.p.BrowserName = func(browser any) (legacy.Text, error) { return nil, f.step("name") }
	f.p.ToUpper = func(value legacy.Text) (legacy.Text, error) {
		if value != nil {
			t.Fatal(value)
		}
		f.step("upper-null")
		return nil, f.failure
	}
	if value, err := LinkDesktopFreeTextBoxIsBasicEditorCapable(f.p); value || err != nil || !reflect.DeepEqual(f.trace, []string{"page", "request:page1", "browser:request:page1", "name", "upper-null"}) {
		t.Fatal(value, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxCapabilityNullPageReachesRequestIncrement(t *testing.T) {
	f := desktopFTBCapabilityIncrementFixtureNew()
	f.p.Page = func(control any) (any, error) { return nil, f.step("page") }
	f.p.Request = func(page any) (any, error) {
		if page != nil {
			t.Fatal(page)
		}
		f.step("request-null")
		return nil, f.failure
	}
	if value, err := LinkDesktopFreeTextBoxIsMshtmlEditorCapable(f.p); value || err != nil || !reflect.DeepEqual(f.trace, []string{"page", "request-null"}) {
		t.Fatal(value, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxCapabilityExactUTF16PlatformEqualityFallbackIncrement(t *testing.T) {
	for _, platform := range []legacy.Text{nil, {}, legacy.TextFromString("Win95"), legacy.TextFromString("win95"), {'W', 'i', 'n', '9', '5', 0xd800}} {
		f := desktopFTBCapabilityIncrementFixtureNew()
		f.p.StringEqual = nil
		f.platform = platform
		value, err := LinkDesktopFreeTextBoxIsMshtmlEditorCapable(f.p)
		if err != nil || value != (platform.String() == "Win95") {
			t.Fatal(platform, value, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCapabilityNoUnneededDependencyDemandIncrement(t *testing.T) {
	f := desktopFTBCapabilityIncrementFixtureNew()
	f.index = -1
	f.p.MajorVersion = nil
	f.p.Platform = nil
	if value, err := LinkDesktopFreeTextBoxIsMshtmlEditorCapable(f.p); value || err != nil {
		t.Fatal(value, err, f.trace)
	}
	f = desktopFTBCapabilityIncrementFixtureNew()
	f.version = 4
	f.p.Platform = nil
	if value, err := LinkDesktopFreeTextBoxIsMshtmlEditorCapable(f.p); value || err != nil {
		t.Fatal(value, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxCapabilityBasicLifecycleErrorMapsToModeThreeIncrement(t *testing.T) {
	capability := desktopFTBCapabilityIncrementFixtureNew()
	capability.failOrdinal = 0
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.p.IsBasicEditorCapable = func() (bool, error) { return LinkDesktopFreeTextBoxIsBasicEditorCapable(capability.p) }
	if err := LinkDesktopFreeTextBoxOnLoad(f.p); err != nil || f.mode != 3 || !reflect.DeepEqual(f.trace, []string{"id", "mode", "set-mode:3", "initialize", "setup"}) || !reflect.DeepEqual(capability.trace, []string{"page"}) {
		t.Fatal(err, f.trace, f.mode, capability.trace)
	}
}

func TestLinkDesktopFreeTextBoxCapabilityGenericAdapterFailureRemainsVisibleIncrement(t *testing.T) {
	for _, getter := range []func(LinkDesktopFreeTextBoxCapabilitySteps) (bool, error){LinkDesktopFreeTextBoxIsBasicEditorCapable, LinkDesktopFreeTextBoxIsMshtmlEditorCapable} {
		f := desktopFTBCapabilityIncrementFixtureNew()
		f.failure = errors.New("adapter infrastructure failure, not a CLR throw")
		f.failOrdinal = 4
		if value, err := getter(f.p); value || err != f.failure || len(f.trace) != 5 {
			t.Fatal(value, err, f.trace)
		}
	}
}
