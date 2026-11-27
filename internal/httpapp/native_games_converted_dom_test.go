package httpapp

import (
	"context"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

func TestNativeGamesConvertedDOMPreservesLiteralUBBAndEscapesValues(t *testing.T) {
	d := nativeHomepageDefinition{content: &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}}, ctx: context.Background(), resource: "/", forumDefinitions: map[string]*frontend.HomepageContent{}}
	body, err := d.convertedFragment(`<div class="line1">[img]literal[/img] &lt;script&gt; {{untrusted}}</div>`, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "<script>") || strings.Contains(body, "{{untrusted}}") || strings.Contains(body, "native-widget-pending") {
		t.Fatal(body)
	}
	values := ""
	for _, value := range d.content.Values {
		values += value
	}
	if !strings.Contains(values, "[img]literal[/img]") || !strings.Contains(values, "<script>") || !strings.Contains(values, "{{untrusted}}") {
		t.Fatal("converted text was lost or re-executed", values)
	}
}

func TestNativeGamesClassZeroDoesNotInventModelOwner(t *testing.T) {
	page := nativeMemberResolvedPage{context: frontend.PageContext{ClassID: "0"}}
	page.envelope.Site = &auth.SiteInfo{SiteID: 1000}
	class, err := nativeGamesClass(page)
	if err != nil || class.UserID != 0 || class.ClassID != 0 || class.Name != "\u6e38\u620f\u5927\u5385" {
		t.Fatal(class, err)
	}
}
