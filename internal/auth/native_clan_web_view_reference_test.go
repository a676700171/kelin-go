package auth

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// AUTHORED_NOTRUN. These execute the actual reached source producer, not a
// frontend template, and leave the older retained oracle unchanged.
func nativeClanWEBFixture(url string) (*WAPLoadBodyState, WAPLiveIndexWebSteps, *[]string) {
	x := legacy.TextFromString
	calls := []string{}
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: x("1000"), Ver: x("3"), CS: x("actual-cs")}, WML: &WAPWMLContext{Timer: x("7"), URL: x(url), HTTPStart: x("https://fixture/"), SID: x("do-not-append")}}
	m := &WAPWebTemplateModel{HTML3View: x("<body>[view]"), Config3View: x("<html><head></head>")}
	p := WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { calls = append(calls, "open"); return x("1"), nil }, Template: WAPWebTemplateSteps{
		Config: func(name legacy.Text) (legacy.Text, error) {
			calls = append(calls, "config:"+name.String())
			return x("instance"), nil
		},
		Factory: func(v legacy.Text) error { calls = append(calls, "factory:"+v.String()); return nil },
		Lookup:  func(site, class int64) (*WAPWebTemplateModel, error) { calls = append(calls, "lookup"); return m, nil },
		CSS: func(site, cs legacy.Text) (legacy.Text, error) {
			calls = append(calls, "css:"+cs.String())
			return x("<style>actual</style>"), nil
		},
		StartsWith: func(value, prefix legacy.Text) (bool, error) {
			calls = append(calls, "prefix:"+prefix.String())
			return strings.HasPrefix(value.String(), prefix.String()), nil
		},
		IndexOf: func(value, needle legacy.Text) (int, error) {
			calls = append(calls, "index")
			return strings.Index(value.String(), needle.String()), nil
		},
	}}
	return s, p, &calls
}

func TestNativeClanReferenceWEBLatestRefreshAndOrder(t *testing.T) {
	s, p, calls := nativeClanWEBFixture("httpx:literal")
	got, err := ShowNativeClanReferenceWEBView(s, legacy.TextFromString("2"), p)
	if err != nil || !strings.Contains(got.String(), `content="7;url=httpx:literal"`) || strings.Contains(got.String(), "do-not-append") {
		t.Fatalf("latest source refresh: %q %v", got.String(), err)
	}
	if strings.Join(*calls, ",") != "open,config:InstanceName,factory:instance,lookup,css:actual-cs,prefix:http,index" {
		t.Fatalf("reached order: %v", *calls)
	}
}

func TestNativeClanReferenceWEBRelativeWithoutSID(t *testing.T) {
	s, p, _ := nativeClanWEBFixture("clan/buyPower.html?siteid=1000")
	got, err := ShowNativeClanReferenceWEBView(s, legacy.TextFromString("2"), p)
	if err != nil || !strings.Contains(got.String(), "7;url=https://fixture/clan/buyPower.html?siteid=1000") || strings.Contains(got.String(), "sid=") {
		t.Fatalf("relative source: %q %v", got.String(), err)
	}
}

func TestNativeClanReferenceWEBClosedSkipsFutureDependencies(t *testing.T) {
	s, p, calls := nativeClanWEBFixture("x")
	s.WML = nil
	p.OpenWeb = func() (legacy.Text, error) { *calls = append(*calls, "closed"); return legacy.TextFromString("0"), nil }
	p.Template = WAPWebTemplateSteps{}
	got, err := ShowNativeClanReferenceWEBView(s, nil, p)
	if err != nil || got == nil || len(got) != 0 || strings.Join(*calls, ",") != "closed" {
		t.Fatalf("closed: %v %v %v", got, err, *calls)
	}
}

func TestNativeClanReferenceWEBStopsAfterActualCSSFailure(t *testing.T) {
	s, p, calls := nativeClanWEBFixture("x")
	stop := errors.New("CSS unavailable")
	p.Template.CSS = func(legacy.Text, legacy.Text) (legacy.Text, error) {
		*calls = append(*calls, "css-stop")
		return nil, stop
	}
	got, err := ShowNativeClanReferenceWEBView(s, legacy.TextFromString("2"), p)
	if got != nil || !errors.Is(err, stop) || strings.Contains(strings.Join(*calls, ","), "prefix:") {
		t.Fatalf("future callback after source failure: %v %v %v", got, err, *calls)
	}
}
