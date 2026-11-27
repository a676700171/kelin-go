package httpapp

import (
	"bytes"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"kelin-go/internal/frontend"
)

func nativeHomepageWidgetPage() frontend.PageContext {
	return frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "member&part=one", Lang: "0",
		Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember}}
}

func TestNativeHomepageStoredNoticeAndMoreResolveToNativeList(t *testing.T) {
	page := nativeHomepageWidgetPage()
	for _, class := range []string{"204571", "874", "873", "0"} {
		t.Run(class, func(t *testing.T) {
			stored := "/bbslist-" + class + "-1.html?" + url.Values{"sid": {page.SID}}.Encode()
			got, err := nativeHomepageForumStoredTarget(stored, page)
			u, parseErr := url.Parse(got)
			if err != nil || parseErr != nil || u.Path != frontend.BookListPath ||
				u.Query().Get("siteid") != page.SiteID || u.Query().Get("classid") != class ||
				u.Query().Get("page") != "1" || u.Query().Get("sid") != page.SID || len(u.Query()) != 4 {
				t.Fatalf("native stored target=%q err=%v", got, err)
			}
		})
	}
	for _, path := range []string{"bbs/book_list.aspx", frontend.BookListPath} {
		got, err := nativeHomepageForumStoredTarget(path+"?siteid=1000&classid=874&page=2", page)
		u, _ := url.Parse(got)
		if err != nil || u.Path != frontend.BookListPath || u.Query().Get("classid") != "874" || u.Query().Get("page") != "2" {
			t.Fatalf("stored explicit list=%q err=%v", got, err)
		}
	}
}

func TestNativeHomepageStoredListRejectsForeignAmbiguousOrPrivateTargets(t *testing.T) {
	page := nativeHomepageWidgetPage()
	for _, source := range []string{
		"https://other.invalid/bbslist-874-1.html", "//other.invalid/bbslist-874-1.html",
		"/bbslist-874-1.html?siteid=999", "/bbslist-874-1.html?siteid=1000&SiteID=1000",
		"/bbslist-874-1.html?classid=873", "/bbslist-874-1.html?page=2",
		"/bbslist-874-1.html?page=1&page=1", "/bbslist-874-1.html?sid=other",
		"/bbslist-874-1.html?sid=a&SID=b", "/bbslist-874-1.html?userid=1000",
		"/bbslist-874-1.html?password=secret", "/bbslist-874-1.html?csrf=token",
		"/bbslist-0874-1.html", "/bbslist-874-0.html", "/bbslist-0-0.html",
		"/bbslist-9223372036854775808-1.html", "/bbslist-874-1.html#fragment",
		"/%62bslist-874-1.html", "/bbslist-874-1.html?key=%zz", "/other.html",
	} {
		t.Run(source, func(t *testing.T) {
			if got, err := nativeHomepageForumStoredTarget(source, page); err == nil || got != "" {
				t.Fatalf("unconfirmed stored target admitted: %q => %q", source, got)
			}
		})
	}
	for _, site := range []string{"", "0", "01000", "other", "9223372036854775808"} {
		bad := page
		bad.SiteID = site
		if _, err := nativeHomepageForumStoredTarget("/bbslist-874-1.html", bad); err == nil {
			t.Fatalf("unconfirmed selected site %q admitted", site)
		}
	}
}

func TestNativeHomepageStoredListDoesNotExposeMemberSIDToGuest(t *testing.T) {
	page := nativeHomepageWidgetPage()
	source := "/bbslist-874-1.html?" + url.Values{"sid": {page.SID}}.Encode()
	for _, navigation := range []*frontend.NativeAccountNavigation{nil, {State: frontend.NativeAccountGuest}} {
		page.Navigation = navigation
		if _, err := nativeHomepageForumStoredTarget(source, page); err == nil {
			t.Fatal("member SID activated in guest navigation")
		}
	}
	page.SID = ""
	got, err := nativeHomepageForumStoredTarget("/bbslist-874-1.html?sid=", page)
	if err != nil || strings.Contains(got, "member") {
		t.Fatalf("guest reference=%q err=%v", got, err)
	}
}

const nativeHomepageWidgetWeatherURL = "http://tianqi.2345.com/plugin/widget/index.htm?s=3&z=3&t=1&v=0&d=3&bd=0&k=&f=&q=1&e=1&a=1&c=59287&w=105&h=29&align=center"
const nativeHomepageWidgetWeatherMarkup = `<div class="xk_t1"><p><a href="/bbslist-204571-1.html">Notice &lt;title&gt;</a></p><y><iframe allowtransparency="true" frameborder="0" width="105" height="29" scrolling="no" src="` + nativeHomepageWidgetWeatherURL + `"></iframe></y></div>`

func nativeHomepageWidgetFrame(t *testing.T, source string) *html.Node {
	t.Helper()
	nodes, err := html.ParseFragment(strings.NewReader(source), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		t.Fatal(err)
	}
	var found *html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "iframe" {
			found = n
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	for _, node := range nodes {
		visit(node)
	}
	if found == nil {
		t.Fatal("test frame missing")
	}
	return found
}

func TestNativeHomepageReviewedWeatherUsesOriginalSlotAndHTTPS(t *testing.T) {
	for _, source := range []string{nativeHomepageWidgetWeatherMarkup, strings.Replace(nativeHomepageWidgetWeatherMarkup, "http:", "https:", 1)} {
		got, ok := nativeHomepageReviewedWeather(nativeHomepageWidgetFrame(t, source))
		if !ok || got != strings.Replace(nativeHomepageWidgetWeatherURL, "http:", "https:", 1) {
			t.Fatalf("reviewed weather=%q ok=%v", got, ok)
		}
	}
}

func TestNativeHomepageReviewedWeatherRejectsChangedProviderOrShape(t *testing.T) {
	for _, source := range []string{
		strings.Replace(nativeHomepageWidgetWeatherMarkup, "tianqi.2345.com", "other.invalid", 1),
		strings.Replace(nativeHomepageWidgetWeatherMarkup, "tianqi.2345.com", "developer@example.invalid", 1),
		strings.Replace(nativeHomepageWidgetWeatherMarkup, "c=59287", "c=1000", 1),
		strings.Replace(nativeHomepageWidgetWeatherMarkup, "align=center", "align=center&sid=member", 1),
		strings.Replace(nativeHomepageWidgetWeatherMarkup, "align=center", "align=center&c=59287", 1),
		strings.Replace(nativeHomepageWidgetWeatherMarkup, "&k=", "", 1),
		strings.Replace(nativeHomepageWidgetWeatherMarkup, `width="105"`, `width="720"`, 1),
		strings.Replace(nativeHomepageWidgetWeatherMarkup, `width="105"`, `width="105" width="105"`, 1),
		strings.Replace(nativeHomepageWidgetWeatherMarkup, "<iframe ", `<iframe onload="other()" `, 1),
		strings.Replace(nativeHomepageWidgetWeatherMarkup, `class="xk_t1"`, `class="other"`, 1),
		strings.Replace(nativeHomepageWidgetWeatherMarkup, "</y>", "<span>extra</span></y>", 1),
		strings.Replace(nativeHomepageWidgetWeatherMarkup, "</iframe>", "extra</iframe>", 1),
	} {
		if got, ok := nativeHomepageReviewedWeather(nativeHomepageWidgetFrame(t, source)); ok || got != "" {
			t.Fatalf("changed weather source/shape admitted: %s", source)
		}
	}
}

func TestNativeHomepageStoredWidgetsProduceRealEscapedHomepage(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", Lang: "0"}
	d := nativeHomepageDefinition{content: &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}},
		page: nativeMemberResolvedPage{context: page}, forum: true}
	markup, err := d.fragment(nativeHomepageWidgetWeatherMarkup + `<a href="/bbslist-874-1.html">Software</a><a href="/bbslist-873-1.html">Troll</a>`)
	if err != nil {
		t.Fatal(err)
	}
	d.content.Template = markup
	var output bytes.Buffer
	if err := frontend.RenderHomepage(&output, frontend.HomepageView{PageContext: page, Outcome: frontend.HomepageReady, Title: "real homepage", Content: d.content}); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	if !strings.Contains(text, `width="105" height="29"`) || !strings.Contains(text, `referrerpolicy="no-referrer"`) ||
		!strings.Contains(text, "https://tianqi.2345.com/") || strings.Contains(text, "native-widget-pending") ||
		strings.Contains(text, "/bbslist-") || strings.Contains(text, ".aspx") ||
		!strings.Contains(text, "Notice &lt;title&gt;") || strings.Index(text, "Notice") > strings.Index(text, "<iframe") {
		t.Fatal("real converted homepage changed display, escaping or active native targets")
	}
	for _, class := range []string{"204571", "874", "873"} {
		if !strings.Contains(text, "classid="+class) {
			t.Fatalf("original list target for class %s missing", class)
		}
	}
}
