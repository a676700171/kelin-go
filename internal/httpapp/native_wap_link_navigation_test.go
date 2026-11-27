package httpapp

import (
	"html"
	"net/url"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeWAPLinkHomepageURLUsesRegisteredPath(t *testing.T) {
	x := legacy.TextFromString
	target, err := nativeWAPLinkHomepageURL(x("1000"), x("8"))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(html.UnescapeString(target.String()))
	if err != nil || u.Path != frontend.HomepagePath || u.IsAbs() ||
		u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "8" || len(u.Query()) != 2 {
		t.Fatalf("unexpected native target %q: %v", target.String(), err)
	}
	for _, input := range [][2]string{{"", "1"}, {"0", "1"}, {"1000&sid=bad", "1"}, {"1000", "-1"}, {"1000", "1/other"}} {
		if _, err := nativeWAPLinkHomepageURL(x(input[0]), x(input[1])); err == nil {
			t.Fatalf("invalid site/class accepted: %q", input)
		}
	}
}
