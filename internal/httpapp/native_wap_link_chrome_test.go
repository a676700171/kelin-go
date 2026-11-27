package httpapp

import (
	"net/url"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeWAPLinkChromeRewritesOnlyOwnedReadAnchors(t *testing.T) {
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
	input := legacy.TextFromString(
		"<nav data-keep=\"x\"><a class=\"crumb\" href=\"link/index.aspx?siteid=1000&amp;classid=8#top\">Index</a>" +
			"<a href=\"/LINK/BOOK_SEARCH.ASPX?key=a%2Fb&amp;type=title\">Search</a>" +
			"<a href=\"https://LINKS.example.test:443/link/book_list.aspx?action=class&amp;page=2#row\">List</a></nav>",
	)
	got := rewriteNativeWAPLinkChromeHTML(input, w).String()
	for _, want := range []string{
		"<nav data-keep=\"x\">",
		"href=\"/link/list.html?siteid=1000&amp;classid=8#top\"",
		"href=\"/link/book_search.html?key=a%2Fb&amp;type=title\"",
		"href=\"https://LINKS.example.test:443/link/book_list.html?action=class&amp;page=2#row\"",
		">Index</a>",
	} {
		if !containsNativeWAPLinkChrome(got, want) {
			t.Fatalf("rewritten chrome missing %q: %s", want, got)
		}
	}
	base, _ := url.Parse("https://links.example.test/link/book_search.html")
	for _, target := range []string{"/link/list.html?siteid=1000&amp;classid=8#top", "/link/book_search.html?key=a%2Fb&amp;type=title"} {
		u, err := url.Parse(target)
		if err != nil {
			t.Fatal(err)
		}
		resolved := base.ResolveReference(u)
		if resolved.Host != base.Host || (resolved.Path != "/link/list.html" && resolved.Path != "/link/book_search.html") {
			t.Fatalf("rewritten navigation resolves outside a registered root path: %s", resolved)
		}
	}
}

func TestNativeWAPLinkChromeReadsEveryAttributeAndRejectsDuplicateHref(t *testing.T) {
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
	for i, tag := range []string{
		"<a href=\"/link/book_list.aspx?x=1\" class=\"x\">one</a>",
		"<a class=\"x\" href=\"/link/book_list.aspx?x=1\" title=\"y\">two</a>",
		"<a class=\"x\" title=\"y\" href=\"/link/book_list.aspx?x=1\" id=\"z\">three</a>",
		"<a href=\"/link/book_list.aspx?x=1\" class=\"x\" title=\"y\" href=\"/link/book_search.aspx\">duplicate</a>",
	} {
		got := rewriteNativeWAPLinkChromeHTML(legacy.TextFromString(tag), w).String()
		if i < 3 {
			if !containsNativeWAPLinkChrome(got, "href=\"/link/book_list.html?x=1\"") {
				t.Fatalf("href attribute position %d was skipped: %s", i+1, got)
			}
		} else if got != tag {
			t.Fatalf("non-adjacent duplicate href changed: %s", got)
		}
	}
}

func TestNativeWAPLinkChromeLeavesForeignAndNonAnchorTargetsUntouched(t *testing.T) {
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
	input := legacy.TextFromString(
		"<form action=\"/link/book_list.aspx\" method=\"post\"><input name=\"x\"></form>" +
			"<a href=\"https://other.example.test/link/book_list.aspx?x=1\">external</a>" +
			"<a href=\"//other.example.test/link/book_search.aspx\">protocol-relative</a>" +
			"<a href=\"/link/gourl.aspx?id=1_2\">write route</a>" +
			"<a href=\"/link/admin_userlistWAP.aspx\">admin route</a>" +
			"<a href=\"/link/book_list.aspx\" title=\"spacer\" href=\"/link/book_search.aspx\">duplicate href</a>" +
			"<a href=/link/book_list.aspx>unquoted</a>" +
			"<script>const keep = '<a href=\"/link/book_list.aspx\">';</script>",
	)
	got := rewriteNativeWAPLinkChromeHTML(input, w).String()
	for _, unchanged := range []string{
		"action=\"/link/book_list.aspx\"",
		"href=\"https://other.example.test/link/book_list.aspx?x=1\"",
		"href=\"//other.example.test/link/book_search.aspx\"",
		"href=\"/link/gourl.aspx?id=1_2\"",
		"href=\"/link/admin_userlistWAP.aspx\"",
		"href=\"/link/book_list.aspx\" title=\"spacer\" href=\"/link/book_search.aspx\"",
		"href=/link/book_list.aspx",
		"const keep = '<a href=\"/link/book_list.aspx\">'",
	} {
		if !containsNativeWAPLinkChrome(got, unchanged) {
			t.Fatalf("non-anchor or unowned URL changed/lost %q: %s", unchanged, got)
		}
	}
}

func TestNativeWAPLinkChromeSupportsSingleQuotedHref(t *testing.T) {
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
	got := rewriteNativeWAPLinkChromeHTML(legacy.TextFromString("<a href='/link/book_list.aspx?x=1&amp;y=2'>list</a>"), w).String()
	if !containsNativeWAPLinkChrome(got, "href='/link/book_list.html?x=1&amp;y=2'") {
		t.Fatalf("single-quoted href was not rewritten in-place: %s", got)
	}
}

func TestNativeWAPLinkChromePreservesRawTagAndEntityBoundaries(t *testing.T) {
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
	input := `<A CLASS='a&amp;b' HREF="/link/book_list.aspx?x=&quot;&amp;y=2" TITLE="t&#34;z">list</A>`
	want := `<A CLASS='a&amp;b' HREF="/link/book_list.html?x=&quot;&amp;y=2" TITLE="t&#34;z">list</A>`
	if got := rewriteNativeWAPLinkChromeHTML(legacy.TextFromString(input), w).String(); got != want {
		t.Fatalf("tag markup or entity boundary changed: got %q want %q", got, want)
	}
}

func TestNativeWAPLinkChromeRequiresSameOriginForAbsoluteTargets(t *testing.T) {
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("http://links.example.test/")}
	input := legacy.TextFromString(
		"<a href=\"http://links.example.test:443/link/book_list.aspx\">different port</a>" +
			"<a href=\"https://links.example.test/link/book_list.aspx\">different scheme</a>" +
			"<a href=\"/link/%62ook_list.aspx\">encoded path</a>" +
			"<a href=\"javascript:location='/link/book_list.aspx'\">script</a>" +
			"<a href=\"/link/book_list.aspx#row?fragment\">relative</a>",
	)
	got := rewriteNativeWAPLinkChromeHTML(input, w).String()
	for _, want := range []string{
		"href=\"http://links.example.test:443/link/book_list.aspx\"",
		"href=\"https://links.example.test/link/book_list.aspx\"",
		"href=\"/link/%62ook_list.aspx\"",
		"href=\"javascript:location='/link/book_list.aspx'\"",
		"href=\"/link/book_list.html#row?fragment\"",
	} {
		if !containsNativeWAPLinkChrome(got, want) {
			t.Fatalf("unexpected absolute/scheme rewrite %q: %s", want, got)
		}
	}
}

func TestNativeWAPLinkChromeNoOpPreservesOriginalTextIdentity(t *testing.T) {
	input := legacy.TextFromString("<p><a href=\"https://external.example/\">keep</a></p>")
	if got := rewriteNativeWAPLinkChromeHTML(input, &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}); got.String() != input.String() {
		t.Fatalf("unowned chrome changed: %s", got)
	}
	if got := rewriteNativeWAPLinkChromeHTML(input, nil); got.String() != input.String() {
		t.Fatalf("nil WML context changed chrome: %s", got)
	}
}

func TestBindNativeWAPLinkChromeRequiresNativePageOwner(t *testing.T) {
	calls := 0
	original := auth.WAPHomepageSteps{}
	original.Page.Top = func(_ legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		calls++
		return legacy.TextFromString("<a href=\"/link/book_list.aspx\">list</a>"), nil
	}
	original.Page.Down = func(_ *auth.WAPWMLContext) (legacy.Text, error) {
		calls++
		return legacy.TextFromString("<a href=\"/link/book_search.aspx\">search</a>"), nil
	}
	legacyFlow := (LegacyFlow{}).bindNativeWAPLinkChrome(original)
	top, err := legacyFlow.Page.Top(legacy.TextFromString("title"), &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")})
	if err != nil || !containsNativeWAPLinkChrome(top.String(), "book_list.aspx") || calls != 1 {
		t.Fatalf("without route owner the original chrome must remain untouched: %s %v calls=%d", top, err, calls)
	}
}

func TestBindNativeWAPLinkChromeWrapsOnlyRealTopDownCallbacksAndPropagatesErrors(t *testing.T) {
	wantErr := auth.ErrWAPMessagePending
	calls := 0
	base := auth.WAPHomepageSteps{}
	base.Page.Top = func(_ legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		calls++
		return legacy.TextFromString("<a href=\"/link/index.aspx?siteid=1000\">index</a>"), nil
	}
	base.Page.Down = func(_ *auth.WAPWMLContext) (legacy.Text, error) {
		calls++
		return nil, wantErr
	}
	flow := LegacyFlow{WAPReferenceNativePageURL: nativeWAPLinkHomepageURL}.bindNativeWAPLinkChrome(base)
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
	top, err := flow.Page.Top(legacy.TextFromString("title"), w)
	if err != nil || top.String() != "<a href=\"/link/list.html?siteid=1000\">index</a>" || calls != 1 {
		t.Fatalf("native route chrome binding: %s %v calls=%d", top, err, calls)
	}
	if _, err := flow.Page.Down(w); err != wantErr || calls != 2 {
		t.Fatalf("down callback error/call count changed: %v calls=%d", err, calls)
	}
}

func containsNativeWAPLinkChrome(value, part string) bool {
	return indexNativeWAPLinkChrome(value, part) >= 0
}

func indexNativeWAPLinkChrome(value, part string) int {
	for i := 0; i+len(part) <= len(value); i++ {
		if value[i:i+len(part)] == part {
			return i
		}
	}
	return -1
}
