package httpapp

import (
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeWAPLinkSharedNavigationRewritesOnlyRegisteredOwners(t *testing.T) {
	routes := []gin.RouteInfo{
		{Method: "GET", Path: frontend.LoginPath},
		{Method: "POST", Path: frontend.HomepagePath},
		{Method: "GET", Path: frontend.HomepagePath},
		{Method: "GET", Path: NativeWAPLinkListPath},
		{Method: "GET", Path: frontend.SearchPath},
	}
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
	input := legacy.TextFromString(
		`<a href="/waplogin.aspx?siteid=1000&amp;classid=0&amp;backurl=wapindex.aspx%3fsiteid%3d1000%26classid%3d0">Login</a>` +
			`<a href="/WAPINDEX.ASPX?siteid=1000">Home</a>` +
			`<a href="https://LINKS.example.test:443/wapindex.aspx?siteid=1000&amp;classid=891">Home</a>` +
			`<a href="/link/list.aspx?go=first&amp;classid=891">Friend-list dispatcher</a>` +
			`<a href="/wapreg.aspx?siteid=1000">Unmapped registration</a>` +
			`<a href="/utility/IP/">Unmapped utility</a>`)
	got := rewriteNativeWAPLinkSharedNavigationHTML(input, w, routes).String()
	for _, want := range []string{
		`href="/waplogin.html?siteid=1000&amp;classid=0&amp;backurl=%2Fwapindex.html%3Fsiteid%3D1000%26classid%3D0"`,
		`href="/wapindex.html?siteid=1000"`,
		`href="https://LINKS.example.test:443/wapindex.html?siteid=1000&amp;classid=891"`,
		`href="/link/list.aspx?go=first&amp;classid=891"`,
		`href="/wapreg.aspx?siteid=1000"`,
		`href="/utility/IP/"`,
	} {
		if !containsNativeWAPLinkChrome(got, want) {
			t.Fatalf("shared navigation output missing %q: %s", want, got)
		}
	}
}

func TestNativeWAPLinkSharedLoginCapturesUsableHomepageBackURL(t *testing.T) {
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
	routes := []gin.RouteInfo{{Method: "GET", Path: frontend.LoginPath}, {Method: "GET", Path: frontend.HomepagePath}}
	input := `/waplogin.aspx?siteid=1000&classid=0&backurl=wapindex.aspx%3fsiteid%3d1000%26classid%3d0`
	if got, ok := nativeWAPLinkSharedNavigationTarget(input, w, nativeWAPLinkSharedNavigationTargets(routes)); !ok {
		t.Fatal("captured login URL did not bind")
	} else {
		login, err := url.Parse(got)
		if err != nil || login.Path != frontend.LoginPath {
			t.Fatalf("invalid native login href: %q %v", got, err)
		}
		values, err := legacy.ParseRequestValues(login.RawQuery, nil, "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		back, err := nativeMemberLoginBackURL(values, "1000")
		if err != nil || back.String() != frontend.HomepagePath+"?siteid=1000&classid=0" {
			t.Fatalf("native login cannot return to the captured homepage: %v %v", back, err)
		}
	}
	tag := `<A CLASS='a&amp;b' HREF="/waplogin.aspx?siteid=1000&amp;k=%2b+%2f&amp;backurl=wapindex.aspx%253fsiteid%253d1000%2526classid%253d0&amp;x=&amp;classid=0#row" TITLE="t&#34;z">Login</A>`
	want := `<A CLASS='a&amp;b' HREF="/waplogin.html?siteid=1000&amp;k=%2b+%2f&amp;backurl=%2Fwapindex.html%3Fsiteid%3D1000%26classid%3D0&amp;x=&amp;classid=0#row" TITLE="t&#34;z">Login</A>`
	if got := rewriteNativeWAPLinkSharedNavigationHTML(legacy.TextFromString(tag), w, routes).String(); got != want {
		t.Fatalf("unrelated query bytes or attributes were reserialized: got %q want %q", got, want)
	}
}

func TestNativeWAPLinkSharedLoginLeavesUnqualifiedBackURLUnchanged(t *testing.T) {
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
	login := gin.RouteInfo{Method: "GET", Path: frontend.LoginPath}
	home := gin.RouteInfo{Method: "GET", Path: frontend.HomepagePath}
	const known = "wapindex.aspx%3Fsiteid%3D1000%26classid%3D0"
	for _, tc := range []struct {
		name, query string
		hasHome     bool
	}{
		{"missing home owner", "backurl=" + known, false},
		{"duplicate outer", "backurl=" + known + "&BACKURL=" + known, true},
		{"encoded duplicate outer", "backurl=" + known + "&%u0062ackurl=" + known, true},
		{"duplicate site", "backurl=wapindex.aspx%3Fsiteid%3D1000%26siteid%3D1001", true},
		{"duplicate class", "backurl=wapindex.aspx%3Fsiteid%3D1000%26classid%3D0%26classid%3D1", true},
		{"foreign", "backurl=https%3A%2F%2Fother.example.test%2F" + known, true},
		{"protocol relative", "backurl=%2F%2Fother.example.test%2F" + known, true},
		{"unknown path", "backurl=wapreg.aspx%3Fsiteid%3D1000", true},
		{"nested backurl", "backurl=" + known + "%26backurl%3Dtest", true},
		{"unknown field", "backurl=" + known + "%26action%3Dother", true},
		{"missing site", "backurl=wapindex.aspx%3Fclassid%3D0", true},
		{"fragment", "backurl=" + known + "%23row", true},
		{"empty", "backurl=", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			routes := []gin.RouteInfo{login}
			if tc.hasHome {
				routes = append(routes, home)
			}
			if _, ok := nativeWAPLinkSharedNavigationTarget("/waplogin.aspx?"+tc.query, w, nativeWAPLinkSharedNavigationTargets(routes)); ok {
				t.Fatal("unqualified return URL must not be sent to the native login")
			}
		})
	}
	if got, ok := nativeWAPLinkSharedNavigationTarget("/waplogin.aspx?siteid=1000", w, nativeWAPLinkSharedNavigationTargets([]gin.RouteInfo{login})); !ok || got != "/waplogin.html?siteid=1000" {
		t.Fatalf("normal header login was changed beyond its path: %q %v", got, ok)
	}
}

func TestNativeWAPLinkSharedNavigationRequiresExactRegisteredGETTarget(t *testing.T) {
	for name, routes := range map[string][]gin.RouteInfo{
		"missing":       nil,
		"post-only":     {{Method: "POST", Path: frontend.HomepagePath}},
		"case-mismatch": {{Method: "GET", Path: "/WAPINDEX.HTML"}},
	} {
		t.Run(name, func(t *testing.T) {
			input := legacy.TextFromString(`<a href="/wapindex.aspx?siteid=1000">home</a>`)
			got := rewriteNativeWAPLinkSharedNavigationHTML(input, &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}, routes)
			if got.String() != input.String() {
				t.Fatalf("unregistered owner rewrote href: %s", got)
			}
		})
	}
}

func TestNativeWAPLinkSharedNavigationColumnRequiresItsOwnDispatcher(t *testing.T) {
	x := legacy.TextFromString
	input := x(`<a href="/link/list.aspx?go=first&amp;classid=891">column</a>`)
	w := &auth.WAPWMLContext{HTTPStart: x("https://links.example.test/")}
	for _, registered := range []struct {
		method, path string
		want         string
	}{
		{"GET", NativeWAPLinkListPath, input.String()},
		{"POST", NativeWAPLinkColumnPath, input.String()},
		{"GET", NativeWAPLinkColumnPath, `<a href="/link/column.html?go=first&amp;classid=891">column</a>`},
	} {
		got := rewriteNativeWAPLinkSharedNavigationHTML(input, w, []gin.RouteInfo{{Method: registered.method, Path: registered.path}})
		if got.String() != registered.want {
			t.Fatal("column route owner mismatch", got.String(), registered)
		}
	}
}

func TestNativeWAPLinkSharedNavigationLeavesFormsAndUnsafeTargetsUntouched(t *testing.T) {
	routes := []gin.RouteInfo{
		{Method: "GET", Path: frontend.LoginPath},
		{Method: "GET", Path: frontend.HomepagePath},
		{Method: "GET", Path: NativeWAPLinkListPath},
	}
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
	input := legacy.TextFromString(
		`<form id="search-form" action="/bbs/book_search.aspx?siteid=1000&amp;classid=876"><input name="key"></form>` +
			`<a href="https://other.example.test/waplogin.aspx">foreign</a>` +
			`<a href="//other.example.test/wapindex.aspx">protocol-relative</a>` +
			`<a href="http://links.example.test/wapindex.aspx">different-scheme</a>` +
			`<a href="/wapindex%2easpx?siteid=1000">encoded path</a>` +
			`<a href="/utility/IP/">unregistered</a>` +
			`<a href="javascript:;" onclick="document.getElementById('search-form').submit();">search action</a>` +
			`<script>const keep = '<a href="/waplogin.aspx">';</script>`)
	got := rewriteNativeWAPLinkSharedNavigationHTML(input, w, routes).String()
	for _, unchanged := range []string{
		`action="/bbs/book_search.aspx?siteid=1000&amp;classid=876"`,
		`href="https://other.example.test/waplogin.aspx"`,
		`href="//other.example.test/wapindex.aspx"`,
		`href="http://links.example.test/wapindex.aspx"`,
		`href="/wapindex%2easpx?siteid=1000"`,
		`href="/utility/IP/"`,
		`href="javascript:;" onclick="document.getElementById('search-form').submit();"`,
		`const keep = '<a href="/waplogin.aspx">'`,
	} {
		if !containsNativeWAPLinkChrome(got, unchanged) {
			t.Fatalf("non-owned target changed or lost %q: %s", unchanged, got)
		}
	}
}

func TestNativeWAPLinkSharedNavigationPreservesUnchangedTextIdentity(t *testing.T) {
	input := legacy.TextFromString(`<a href="/utility/IP/">keep</a>`)
	got := rewriteNativeWAPLinkSharedNavigationHTML(input, &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}, nil)
	if len(got) == 0 || &got[0] != &input[0] {
		t.Fatal("no-op rewrite should preserve the original text slice")
	}
}

func TestNativeWAPLinkSharedNavigationPreservesRawAliasAndRejectsDuplicateHref(t *testing.T) {
	routes := []gin.RouteInfo{{Method: "GET", Path: frontend.HomepagePath}}
	w := &auth.WAPWMLContext{HTTPStart: legacy.TextFromString("https://links.example.test/")}
	for _, tc := range []struct {
		name, input, want string
	}{
		{
			name:  "uppercase alias",
			input: `<A CLASS='a&amp;b' HREF="/WAPINDEX.ASPX?siteid=1000&amp;classid=891#row" TITLE="t&#34;z">home</A>`,
			want:  `<A CLASS='a&amp;b' HREF="/wapindex.html?siteid=1000&amp;classid=891#row" TITLE="t&#34;z">home</A>`,
		},
		{
			name:  "entity in unrelated attribute",
			input: `<a title='one&amp;two' data-x="&#34;kept&#34;" href="/wapindex.aspx?siteid=1000">home</a>`,
			want:  `<a title='one&amp;two' data-x="&#34;kept&#34;" href="/wapindex.html?siteid=1000">home</a>`,
		},
		{
			name:  "non-adjacent duplicate href",
			input: `<a href="/wapindex.aspx?siteid=1000" class="x" title="y" href="/waplogin.aspx">home</a>`,
			want:  `<a href="/wapindex.aspx?siteid=1000" class="x" title="y" href="/waplogin.aspx">home</a>`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := rewriteNativeWAPLinkSharedNavigationHTML(legacy.TextFromString(tc.input), w, routes).String()
			if got != tc.want {
				t.Fatalf("raw tag rewrite differs: got %q want %q", got, tc.want)
			}
		})
	}
}
