package httpapp

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func wapLayoutReBindingContext() *auth.WAPWMLContext {
	text := legacy.TextFromString
	return &auth.WAPWMLContext{
		Ver: text("2"), HTTPStart: text("http://fixture.test/"),
		SiteID: text("1000"), ClassID: text("7"), SID: text("keep-sid"),
		Lang: text("0"), DefaultLang: text("0"),
	}
}

func TestWAPLayoutReRuntimeBindingProfiles(t *testing.T) {
	base := runtimeWAPRender(t)
	for _, tc := range []struct {
		name, setting, url string
	}{
		{"rewrite", "1", "http://fixture.test/bbslist-7-1.html?action=re"},
		{"dynamic", "0", "http://fixture.test/bbs/book_list.aspx?action=re&amp;siteid=1000&amp;classid=7"},
		{"not-truthy", "01", "http://fixture.test/bbs/book_list.aspx?action=re&amp;siteid=1000&amp;classid=7"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			flow := base
			value := tc.setting
			settings, err := legacy.NewAppSettings(map[string]*string{"ISAPI_Rewrite3_Open": &value})
			if err != nil {
				t.Fatal(err)
			}
			flow.WAPSettings = settings
			p := flow.wapRendering(context.Background())
			if p.LayoutRe == nil || p.UBB.LayoutRe != nil {
				t.Fatal("runtime must bind the layout callback without enabling post UBB")
			}
			source := legacy.TextFromString("[re=bbs_7]reply[/re]")
			original := append(legacy.Text(nil), source...)
			w := wapLayoutReBindingContext()
			wantContext := wapLayoutReBindingContext()
			if got, err := p.Convert(source, w); err != nil || !slices.Equal(got, original) {
				t.Fatal("default post converter unexpectedly rewrote re", got, err)
			}
			for _, profile := range []string{"layout", "unified"} {
				t.Run(profile, func(t *testing.T) {
					layout := p.ForLayout()
					if profile == "unified" {
						layout = p.ForUnifiedPageLayout()
					}
					if layout.UBB.LayoutRe == nil || !layout.LayoutChrome ||
						!layout.Extend.PreserveLayoutNewlines || !layout.Title.LayoutDate ||
						layout.Mid.CacheKeyPrefix.String() != "layout:" ||
						layout.AllHTMLLayoutChrome != (profile == "unified") ||
						layout.Cache != p.Cache {
						t.Fatal("layout profile did not preserve its existing selection flags")
					}
					got, err := layout.Convert(source, w)
					want := "<a href=\"" + tc.url + "\">reply</a>"
					if err != nil || got.String() != want {
						t.Fatal("real layout converter did not reach the runtime re binding", got, err, want)
					}
					if !slices.Equal(source, original) || !reflect.DeepEqual(w, wantContext) {
						t.Fatal("layout conversion changed its input or shared context")
					}
				})
			}
			if p.UBB.LayoutRe != nil || p.LayoutChrome || p.AllHTMLLayoutChrome ||
				p.Extend.PreserveLayoutNewlines || p.Title.LayoutDate ||
				len(p.Mid.CacheKeyPrefix) != 0 {
				t.Fatal("profile selection mutated the original render steps")
			}
			if got, err := p.Convert(source, w); err != nil || !slices.Equal(got, original) {
				t.Fatal("post converter changed after deriving layout profiles", got, err)
			}
		})
	}
}

func TestWAPLayoutReRuntimeBindingReachedSettings(t *testing.T) {
	base := runtimeWAPRender(t)
	flow := base
	flow.WAPSettings = nil
	p := flow.wapRendering(context.Background())
	// Full conversion still reaches the original StartIntercept before UBB.
	// Missing re dependencies must not conceal or bypass that earlier failure.
	for _, steps := range []auth.WAPRenderSteps{p, p.ForLayout()} {
		for _, source := range []string{"plain", "[re=bbs_7]reply[/re]"} {
			if _, err := steps.Convert(legacy.TextFromString(source), wapLayoutReBindingContext()); !errors.Is(err, auth.ErrWAPStartInterceptPending) {
				t.Fatal("nil settings must preserve the earlier StartIntercept failure", source, err)
			}
		}
	}
	layout := p.ForLayout()
	if layout.UBB.LayoutRe == nil {
		t.Fatal("layout re callback was not activated")
	}
	// Isolate the reached layout callback without claiming that full Convert
	// can skip its original configuration-dependent preceding stages.
	for _, source := range []string{"plain", "[/re]plain"} {
		w := wapLayoutReBindingContext()
		got, err := layout.UBB.LayoutRe(legacy.TextFromString(source), w)
		if err != nil || got.String() != source {
			t.Fatal("unreached re setting was eagerly required", source, got, err)
		}
	}
	source := legacy.TextFromString("[re=bbs_7]reply[/re]")
	if _, err := layout.UBB.LayoutRe(source, wapLayoutReBindingContext()); !errors.Is(err, auth.ErrWAPUBBPending) {
		t.Fatal("reached missing settings object did not preserve Pending", err)
	}
	w := wapLayoutReBindingContext()
	w.Ver = legacy.TextFromString("0")
	got, err := layout.UBB.LayoutRe(source, w)
	want := "<a href=\"javascript:alert('UBB\u94fe\u63a5\u81f3:http://fixture.test/bbs/book_list.aspx?action=re&amp;siteid=1000&amp;classid=7');\">reply</a>"
	if err != nil || got.String() != want {
		t.Fatal("version zero must not read the absent rewrite settings", got, err)
	}
	// A missing dependency differs from an existing collection with a missing
	// or NULL key: the original GetAppString returns empty text for those keys.
	for _, tc := range []struct {
		name   string
		values map[string]*string
	}{
		{"missing-key", map[string]*string{}},
		{"null-key", map[string]*string{"ISAPI_Rewrite3_Open": nil}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings, err := legacy.NewAppSettings(tc.values)
			if err != nil {
				t.Fatal(err)
			}
			flow := base
			flow.WAPSettings = settings
			got, err := flow.wapRendering(context.Background()).ForLayout().Convert(source, wapLayoutReBindingContext())
			want := "<a href=\"http://fixture.test/bbs/book_list.aspx?action=re&amp;siteid=1000&amp;classid=7\">reply</a>"
			if err != nil || got.String() != want {
				t.Fatal("missing or NULL key was confused with a missing settings dependency", got, err)
			}
		})
	}
}

func TestWAPLayoutReRuntimeBindingOrdering(t *testing.T) {
	flow := runtimeWAPRender(t)
	value := "0"
	settings, err := legacy.NewAppSettings(map[string]*string{"ISAPI_Rewrite3_Open": &value})
	if err != nil {
		t.Fatal(err)
	}
	flow.WAPSettings = settings
	p := flow.wapRendering(context.Background())
	bound := p.LayoutRe
	if bound == nil {
		t.Fatal("runtime layout re callback missing")
	}
	w := wapLayoutReBindingContext()
	calls := 0
	p.LayoutRe = func(source legacy.Text, shared *auth.WAPWMLContext) (legacy.Text, error) {
		calls++
		if shared != w || strings.Contains(source.String(), "[/hot]") ||
			!strings.Contains(source.String(), "action=hot") ||
			!strings.Contains(source.String(), "[re=bbs_7]reply[/re]") ||
			!strings.Contains(source.String(), "[good=bbs_7]good[/good]") {
			t.Fatal("real Convert hook must receive post-hot, pre-good source and the same context", source)
		}
		return bound(source, shared)
	}
	source := legacy.TextFromString("[hot=bbs_7]hot[/hot]|[re=bbs_7]reply[/re]|[good=bbs_7]good[/good]")
	original := append(legacy.Text(nil), source...)
	got, err := p.ForLayout().Convert(source, w)
	want := "<a href=\"http://fixture.test/bbs/book_list.aspx?action=hot&amp;siteid=1000&amp;classid=7&amp;sid=keep-sid\">hot</a>|" +
		"<a href=\"http://fixture.test/bbs/book_list.aspx?action=re&amp;siteid=1000&amp;classid=7\">reply</a>|" +
		"<a href=\"http://fixture.test/bbs/book_list.aspx?action=good&amp;siteid=1000&amp;classid=7&amp;sid=keep-sid\">good</a>"
	if err != nil || calls != 1 || got.String() != want ||
		!slices.Equal(source, original) || !reflect.DeepEqual(w, wapLayoutReBindingContext()) ||
		p.UBB.LayoutRe != nil {
		t.Fatal("hot/re/good runtime binding order or original post behavior changed", got, err, calls)
	}
}
