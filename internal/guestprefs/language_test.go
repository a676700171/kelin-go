package guestprefs

import (
	"errors"
	"net/url"
	"testing"

	"kelin-go/internal/legacy"
)

func TestDisplaySIDLanguageKeepsOriginalSegments(t *testing.T) {
	sid, err := ParseDisplaySID("-3-29-1-804-360")
	if err != nil {
		t.Fatal(err)
	}
	got, err := sid.WithLanguage("2")
	if err != nil || got != "-3-29-2-804-360" {
		t.Fatalf("language SID = %q, %v", got, err)
	}
	if _, err := ParseDisplaySID("user-token-3-29-1-804-360"); err == nil {
		t.Fatal("identity-bearing SID accepted as guest preference")
	}
	if _, err := sid.WithLanguage("3"); err == nil {
		t.Fatal("unsupported language accepted")
	}
}

func TestReturnWithDisplaySIDPreservesRawQueryAndReplacesOnlySID(t *testing.T) {
	got, err := ReturnWithDisplaySID("/bbs/book_list.html?page=03&keyword=a%2Bb&sid=-3-29-1-804-360", "1000", "-3-29-2-804-360")
	want := "/bbs/book_list.html?page=03&keyword=a%2Bb&sid=-3-29-2-804-360"
	if err != nil || got != want {
		t.Fatalf("return URL = %q, %v; want %q", got, err, want)
	}
}

func TestReturnWithSIDKeepsOnlyTheVerifiedMemberPrefix(t *testing.T) {
	got, err := ReturnWithSID("wapindex.html?siteid=1000&sid=membertoken-3-29-1-804-360", "1000", "membertoken", "membertoken-3-29-2-804-360")
	want := "/wapindex.html?siteid=1000&sid=membertoken-3-29-2-804-360"
	if err != nil || got != want {
		t.Fatalf("member return URL = %q, %v; want %q", got, err, want)
	}
	if _, err := ReturnWithSID("/path?siteid=1000", "1000", "othertoken", "membertoken-3-29-2-804-360"); !errors.Is(err, ErrGuestPreferenceURL) {
		t.Fatal("unverified SID1 prefix accepted")
	}
}

func TestReturnWithSIDMapsOnlyRegisteredLegacyHomepage(t *testing.T) {
	got, err := ReturnWithDisplaySID("wapindex.aspx?siteid=1000&classid=0", "1000", "-3-29-2-804-360")
	want := "/wapindex.html?siteid=1000&classid=0&sid=-3-29-2-804-360"
	if err != nil || got != want {
		t.Fatalf("native homepage return = %q, %v; want %q", got, err, want)
	}
	unknown, err := ReturnWithDisplaySID("/bbs/book_list.aspx?siteid=1000", "1000", "-3-29-2-804-360")
	if err != nil || unknown != "/bbs/book_list.aspx?siteid=1000&sid=-3-29-2-804-360" {
		t.Fatalf("unowned legacy path was broadly rewritten: %q, %v", unknown, err)
	}
}

func TestReturnWithSIDPreservesTheSourceSiteRoot(t *testing.T) {
	got, err := ReturnWithSID("/", "1000", "", "-3-29-1-804-360")
	want := "/?sid=-3-29-1-804-360"
	if err != nil || got != want {
		t.Fatalf("source site-root return = %q, %v; want %q", got, err, want)
	}
}

func TestLanguageBackURLDoubleDecodesAndMapsRegisteredHomepage(t *testing.T) {
	legacyTarget := "wapindex.aspx?siteid=1000&classid=0"
	wire := "backurl=" + url.QueryEscape(url.QueryEscape(legacyTarget))
	values, err := legacy.ParseRequestValues(wire, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	back, err := LanguageBackURL(values.Query)
	if err != nil || back != legacyTarget {
		t.Fatalf("source double decode = %q, %v; want %q", back, err, legacyTarget)
	}
	got, err := ReturnWithDisplaySID(back, "1000", "-4-12-2-804-360")
	want := "/wapindex.html?siteid=1000&classid=0&sid=-4-12-2-804-360"
	if err != nil || got != want {
		t.Fatalf("native return = %q, %v; want %q", got, err, want)
	}
}

func TestPreferenceBackURLsRetainsTheOriginalEncodingStages(t *testing.T) {
	back := "/bbs/book_list.html?key=a%2Bb&page=03"
	wire := "backurl=" + url.QueryEscape(url.QueryEscape(back))
	values, err := legacy.ParseRequestValues(wire, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	first, decoded, err := PreferenceBackURLs(values.Query)
	if err != nil || first != url.QueryEscape(back) || decoded != back {
		t.Fatalf("backurl stages = %q / %q, %v", first, decoded, err)
	}
}

func TestOptionalPreferenceBackURLsDistinguishesMissingFromExplicitEmpty(t *testing.T) {
	first, decoded, found, err := OptionalPreferenceBackURLs(nil)
	if err != nil || found || first != "" || decoded != "" {
		t.Fatalf("missing backurl = %q/%q found=%v err=%v", first, decoded, found, err)
	}
	values, err := legacy.ParseRequestValues("backurl=", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	first, decoded, found, err = OptionalPreferenceBackURLs(values.Query)
	if err != nil || !found || first != "" || decoded != "" {
		t.Fatalf("empty backurl = %q/%q found=%v err=%v", first, decoded, found, err)
	}
	if _, _, err := PreferenceBackURLs(values.Query); !errors.Is(err, ErrGuestPreferenceRequest) {
		t.Fatalf("strict preference backurl accepted explicit empty value: %v", err)
	}
}

func TestReturnWithDisplaySIDRejectsCrossSiteAndAmbiguousInputs(t *testing.T) {
	for _, raw := range []string{
		"https://elsewhere.invalid/path?siteid=1000",
		"//elsewhere.invalid/path?siteid=1000",
		"/path?siteid=2",
		"/path?siteid=1000&siteid=1000",
		"/path?siteid=1000&SITEID=2",
		"/path?sid=one&sid=two",
		"/path?sid=one&SID=two",
		"/path?siteid=1000&sid=identity-token-3-29-1-804-360",
		"/path\\other?siteid=1000",
		"/path?siteid=1000#fragment",
		"/path?siteid=1000\t&x=1",
		"javascript:alert(1)",
		"/path?siteid=1000&sid=identity-token-3-29-1-804-360",
	} {
		if _, err := ReturnWithDisplaySID(raw, "1000", "-2-0-1-0-320"); !errors.Is(err, ErrGuestPreferenceURL) {
			t.Errorf("accepted unsafe return URL %q: %v", raw, err)
		}
	}
}
