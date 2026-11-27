package auth

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// SOURCE-derived from new-ubb-20261108/WapTool.cs:3645-3648. These exercise the
// existing UBBWAP regex chain, not a replacement implementation or native oracle.
func referenceLoginSourceJoin(parts ...legacy.Text) legacy.Text {
	out := legacy.Text{}
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

func referenceLoginSourceGuest(start, site, sid legacy.Text) legacy.Text {
	t := legacy.TextFromString
	return referenceLoginSourceJoin(t(`<span class="infoTip">`+"\u6d4f\u89c8\u6b64\u5904\u5185\u5bb9\u9700\u8981\u5148\u767b\u5f55\uff0c"+`<a href="`),
		start, t("waplogin.aspx?siteid="), site, t("&amp;classid=0&amp;sid"), sid,
		t(`">`+"\u70b9\u51fb\u6b64\u767b\u9646"+`</a>`+"\u3002"+`</span>`))
}

func referenceLoginSourceOldGuest(start, site, sid legacy.Text) legacy.Text {
	t := legacy.TextFromString
	return referenceLoginSourceJoin(t("{\u6b64\u5904\u5185\u5bb9\u987b"+`<a href="`), start,
		t("waplogin.aspx?siteid="), site, t("&amp;classid=0&amp;sid"), sid,
		t(`">`+"\u767b\u9646"+`</a>`+"\u540e\u624d\u80fd\u6d4f\u89c8}"))
}

func referenceLoginSourceContext(version, user string) *WAPWMLContext {
	t := legacy.TextFromString
	return &WAPWMLContext{Ver: t(version), UserID: t(user), HTTPStart: t("/"), SiteID: t("1000"), SID: t("RAW")}
}

func referenceLoginSourceAssert(t *testing.T, source legacy.Text, w *WAPWMLContext, p WAPUBBSteps, want legacy.Text) {
	t.Helper()
	before := slices.Clone(source)
	got, err := UBBWAP(source, w, p)
	if err != nil || !slices.Equal(got, want) || !slices.Equal(source, before) {
		t.Fatalf("SOURCE UBB UTF16 differs: got=%v want=%v error=%v", got, want, err)
	}
}

func TestWAPReferenceUBBLoginSourcePredicatesAndOrdering(t *testing.T) {
	txt := legacy.TextFromString
	cases := []struct {
		name, version, user string
		denied, zero        bool
	}{
		{"ver0_guest", "0", "0", true, true}, {"ver0_member", "0", "1000", true, true},
		{"wml_guest", "1", "0", true, false}, {"html_guest", "3", "0", true, false},
		{"nonliteral_ver0", "00", "0", true, false}, {"member", "3", "1000", false, false},
		{"wml_member", "1", "1000", false, false}, {"empty_user_is_not_zero", "3", "", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := referenceLoginSourceContext(c.version, c.user)
			p := layoutReTestUBBSteps()
			events := []string{}
			p.ObserveRegex = func(pattern string) error {
				if pattern != wapUBBRegexPatterns[35] {
					t.Fatal("unexpected regex", pattern)
				}
				events = append(events, "regex")
				return nil
			}
			p.LoginDeniedMessage = func(context *WAPWMLContext) (legacy.Text, error) {
				if context != w || !slices.Equal(events, []string{"regex"}) {
					t.Fatal("hint preceded regex or received a copied context", events)
				}
				events = append(events, "hint")
				return WAPReferenceLoginDeniedMessage(context)
			}
			p.ObserveRegexReplace = func(string, legacy.Text, legacy.Text, int32, legacy.Text) error {
				events = append(events, "replace")
				return nil
			}
			want := txt("secret\nline")
			wantEvents := []string{"regex", "replace"}
			if c.denied {
				want = referenceLoginSourceGuest(w.HTTPStart, w.SiteID, w.SID)
				if c.zero {
					want = txt(`<span class="infoTip">` + "\u6b64\u5904\u5185\u5bb9\u987b\u767b\u9646\u540e\u624d\u80fd\u6d4f\u89c8" + `</span>`)
				}
				wantEvents = []string{"regex", "hint", "replace"}
			}
			referenceLoginSourceAssert(t, txt("[login]secret\nline[/login]"), w, p, want)
			if !slices.Equal(events, wantEvents) {
				t.Fatal("predicate/callback order changed", events, wantEvents)
			}
		})
	}
	t.Run("null_user_is_not_zero", func(t *testing.T) {
		w := referenceLoginSourceContext("3", "0")
		w.UserID = nil
		p := layoutReTestUBBSteps()
		p.LoginDeniedMessage = func(*WAPWMLContext) (legacy.Text, error) { t.Fatal("null user treated as guest"); return nil, nil }
		referenceLoginSourceAssert(t, txt("[login]secret[/login]"), w, p, txt("secret"))
	})
}

func TestWAPReferenceUBBLoginSourceNilRetainsOldMessages(t *testing.T) {
	txt := legacy.TextFromString
	p := layoutReTestUBBSteps()
	if p.LoginDeniedMessage != nil {
		t.Fatal("old fixture unexpectedly opts into reference message")
	}
	for _, c := range []struct{ version, user string }{{"0", "0"}, {"0", "1000"}, {"1", "0"}, {"3", "0"}, {"3", "1000"}} {
		t.Run(fmt.Sprintf("ver%s/user%s", c.version, c.user), func(t *testing.T) {
			w := referenceLoginSourceContext(c.version, c.user)
			want := txt("secret")
			if c.version == "0" {
				want = txt("{\u6b64\u5904\u5185\u5bb9\u987b\u767b\u9646\u540e\u624d\u80fd\u6d4f\u89c8}")
			} else if c.user == "0" {
				want = referenceLoginSourceOldGuest(w.HTTPStart, w.SiteID, w.SID)
			}
			referenceLoginSourceAssert(t, txt("[login]secret[/login]"), w, p, want)
		})
	}
}

func TestWAPReferenceUBBLoginSourceGateAndErrors(t *testing.T) {
	txt := legacy.TextFromString
	stop := errors.New("reference login hint boundary")
	for _, version := range []string{"0", "3"} {
		t.Run("error_ver"+version, func(t *testing.T) {
			w, p := referenceLoginSourceContext(version, "0"), layoutReTestUBBSteps()
			calls, replacements := 0, 0
			p.LoginDeniedMessage = func(context *WAPWMLContext) (legacy.Text, error) {
				if context != w {
					t.Fatal("wrong context")
				}
				calls++
				return txt("must not render"), stop
			}
			p.ObserveRegexReplace = func(string, legacy.Text, legacy.Text, int32, legacy.Text) error { replacements++; return nil }
			got, err := UBBWAP(txt("[login]secret[/login]"), w, p)
			if got != nil || err != stop || calls != 1 || replacements != 0 {
				t.Fatal("callback error swallowed or advanced", got, err, calls, replacements)
			}
		})
	}
	for _, source := range []string{"plain", "[login]unclosed", "[/login][login]secret[/login]"} {
		t.Run("gate_"+source, func(t *testing.T) {
			p := layoutReTestUBBSteps()
			p.LoginDeniedMessage = func(*WAPWMLContext) (legacy.Text, error) { t.Fatal("unreached hint called"); return nil, stop }
			// The full UBB chain reads context for form rendering before the
			// login gate, even when this particular closing tag is absent.
			referenceLoginSourceAssert(t, txt(source), referenceLoginSourceContext("3", "0"), p, txt(source))
		})
	}
	t.Run("null_context_precedes_hint", func(t *testing.T) {
		p := layoutReTestUBBSteps()
		p.LoginDeniedMessage = func(*WAPWMLContext) (legacy.Text, error) { t.Fatal("nil context reached hint"); return nil, stop }
		if got, err := UBBWAP(txt("[login]secret[/login]"), nil, p); got != nil || !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(got, err)
		}
		if got, err := WAPReferenceLoginDeniedMessage(nil); got != nil || !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("direct null callback boundary", got, err)
		}
	})
}

func TestWAPReferenceUBBLoginSourceUTF16AndRawURL(t *testing.T) {
	txt := legacy.TextFromString
	w := referenceLoginSourceContext("3", "0")
	w.HTTPStart = referenceLoginSourceJoin(txt("/prefix'\""), legacy.Text{0xd800})
	w.SiteID = referenceLoginSourceJoin(txt("site&"), legacy.Text{0xdc00})
	w.SID = referenceLoginSourceJoin(txt("sid'\"&"), legacy.Text{0xdfff})
	source := referenceLoginSourceJoin(legacy.Text{0xd800}, txt("[login]secret[/login]"), legacy.Text{0xdc00})
	beforeStart, beforeSite, beforeSID := slices.Clone(w.HTTPStart), slices.Clone(w.SiteID), slices.Clone(w.SID)
	p := WAPRenderSteps{UBB: layoutReTestUBBSteps()}.WithReferenceLoginHint()
	want := referenceLoginSourceJoin(legacy.Text{0xd800}, referenceLoginSourceGuest(w.HTTPStart, w.SiteID, w.SID), legacy.Text{0xdc00})
	referenceLoginSourceAssert(t, source, w, p.UBB, want)
	if !slices.Equal(w.HTTPStart, beforeStart) || !slices.Equal(w.SiteID, beforeSite) || !slices.Equal(w.SID, beforeSID) {
		t.Fatal("hint mutated context fields")
	}
	w.HTTPStart, w.SiteID, w.SID = nil, nil, nil
	referenceLoginSourceAssert(t, txt("[login]secret[/login]"), w, p.UBB, referenceLoginSourceGuest(nil, nil, nil))
}

func TestWAPReferenceUBBLoginProfileValueCopyAndCustom(t *testing.T) {
	txt := legacy.TextFromString
	w := referenceLoginSourceContext("3", "0")
	base := WAPRenderSteps{Cache: &WAPCacheRuntime{}, UBB: layoutReTestUBBSteps(), IncludeBBSReplies: true, LayoutChrome: true, LatestLayoutOnly: true}
	base.Mid.CacheKeyPrefix = txt("retain-prefix")
	profile := base.WithReferenceLoginHint()
	if base.UBB.LoginDeniedMessage != nil || profile.UBB.LoginDeniedMessage == nil || profile.Cache != base.Cache ||
		profile.IncludeBBSReplies != base.IncludeBBSReplies || profile.LayoutChrome != base.LayoutChrome || profile.LatestLayoutOnly != base.LatestLayoutOnly ||
		!slices.Equal(profile.Mid.CacheKeyPrefix, base.Mid.CacheKeyPrefix) {
		t.Fatal("profile altered original or other rendering settings")
	}
	source := txt("[login]secret[/login]")
	referenceLoginSourceAssert(t, source, w, base.UBB, referenceLoginSourceOldGuest(w.HTTPStart, w.SiteID, w.SID))
	referenceLoginSourceAssert(t, source, w, profile.UBB, referenceLoginSourceGuest(w.HTTPStart, w.SiteID, w.SID))
	calls := 0
	custom := base
	custom.UBB.LoginDeniedMessage = func(context *WAPWMLContext) (legacy.Text, error) {
		if context != w {
			t.Fatal("custom hint lost context")
		}
		calls++
		return txt("CUSTOM"), nil
	}
	copy := custom.WithReferenceLoginHint().WithReferenceLoginHint()
	referenceLoginSourceAssert(t, txt("pre[login]one[/login]post[login]two[/login]"), w, copy.UBB, txt("preCUSTOMpostCUSTOM"))
	referenceLoginSourceAssert(t, source, w, custom.UBB, txt("CUSTOM"))
	if calls != 2 || base.UBB.LoginDeniedMessage != nil {
		t.Fatal("custom callback replaced or repeated per regex match", calls)
	}
}
