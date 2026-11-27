package httpapp

import (
	"bytes"
	"context"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/frontend"
)

type nativeGamesDirectoryOriginalTestOwner struct {
	installed map[string]bool
	calls     []string
}

func (o *nativeGamesDirectoryOriginalTestOwner) InstalledGamesControl(path string) bool {
	o.calls = append(o.calls, path)
	return o.installed[path]
}

func TestNativeGamesDirectoryOriginalControlsOnlyInstalledLocalGET(t *testing.T) {
	owner := &nativeGamesDirectoryOriginalTestOwner{installed: map[string]bool{"/clan/main.html": true}}
	controls := nativeGamesDirectoryOriginalControls{Controls: owner}
	if !controls.OriginalGamesControlInstalled(http.MethodGet, "/clan/main.html") {
		t.Fatal("the actual installed directory GET owner was lost")
	}
	for _, input := range []struct{ method, path string }{
		{http.MethodPost, "/clan/main.html"},
		{http.MethodHead, "/clan/main.html"},
		{http.MethodGet, "/clan/missing.html"},
		{http.MethodGet, "https://fixture.invalid/clan/main.html"},
		{http.MethodGet, "//fixture.invalid/clan/main.html"},
		{http.MethodGet, "/clan/main.html?siteid=428"},
		{http.MethodGet, "/clan/main.html#fragment"},
	} {
		if controls.OriginalGamesControlInstalled(input.method, input.path) {
			t.Fatalf("unowned control admitted: %#v", input)
		}
	}
	if strings.Join(owner.calls, ",") != "/clan/main.html,/clan/missing.html" {
		t.Fatalf("invalid methods/targets reached the route owner: %#v", owner.calls)
	}
	var nilOwner *nativeGamesDirectoryOriginalTestOwner
	for _, absent := range []NativeGamesDirectoryControls{nil, nilOwner} {
		if (nativeGamesDirectoryOriginalControls{Controls: absent}).OriginalGamesControlInstalled(http.MethodGet, "/clan/main.html") {
			t.Fatal("an absent owner admitted a route")
		}
	}
}

func nativeGamesDirectoryOriginalTestDOM(t *testing.T, controls NativeGamesOriginalControlSource, source string) string {
	t.Helper()
	content := &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}}
	d := nativeHomepageDefinition{content: content, ctx: context.Background(), convertedControls: controls}
	body, err := d.convertedFragment(source, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	tmpl, err := template.New("converted").Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	var rendered bytes.Buffer
	if err := tmpl.Execute(&rendered, content); err != nil {
		t.Fatal(err)
	}
	return rendered.String()
}

func TestNativeGamesDirectoryOriginalDOMRetainsClanAnchorAndContext(t *testing.T) {
	owner := &nativeGamesDirectoryOriginalTestOwner{installed: map[string]bool{"/clan/main.html": true}}
	source := `<div data-game-key="clan"><a href="/clan/main.html?siteid=428&amp;classid=17">Clan</a></div>`
	body := nativeGamesDirectoryOriginalTestDOM(t, nativeGamesDirectoryOriginalControls{Controls: owner}, source)
	if strings.Contains(body, "native-module-pending") {
		t.Fatal(body)
	}
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var targets []string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			for _, attr := range n.Attr {
				if attr.Key == "href" {
					targets = append(targets, attr.Val)
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	if len(targets) != 1 || targets[0] != "/clan/main.html?siteid=428&classid=17" {
		t.Fatalf("original Clan target changed: %#v", targets)
	}
	target, err := url.Parse(targets[0])
	if err != nil || target.Query().Get("siteid") != "428" || target.Query().Get("classid") != "17" || target.Query().Has("sid") {
		t.Fatalf("directory context changed: %v %v", target, err)
	}
}

func TestNativeGamesDirectoryOriginalDOMDoesNotPromoteMissingOwnerOrPOST(t *testing.T) {
	source := `<a href="/clan/main.html?siteid=428&amp;classid=17">Clan</a>`
	uninstalled := &nativeGamesDirectoryOriginalTestOwner{installed: map[string]bool{}}
	for _, controls := range []NativeGamesOriginalControlSource{
		nil, nativeGamesDirectoryOriginalControls{}, nativeGamesDirectoryOriginalControls{Controls: uninstalled},
	} {
		body := nativeGamesDirectoryOriginalTestDOM(t, controls, source)
		if strings.Contains(body, "<a ") || !strings.Contains(body, "native-module-pending") {
			t.Fatal("uninstalled Clan navigation was promoted", body)
		}
	}
	installed := &nativeGamesDirectoryOriginalTestOwner{installed: map[string]bool{"/clan/main.html": true}}
	body := nativeGamesDirectoryOriginalTestDOM(t, nativeGamesDirectoryOriginalControls{Controls: installed},
		`<form method="post" action="/clan/main.html?siteid=428&amp;classid=17"><input name="x" value="fixture"/></form>`)
	if strings.Contains(body, "<form") || !strings.Contains(body, "native-module-pending") || !strings.Contains(body, `disabled="disabled"`) {
		t.Fatal("GET-only directory ownership enabled a POST form", body)
	}
	if len(installed.calls) != 0 {
		t.Fatal("POST projection queried the GET-only owner", installed.calls)
	}
}
