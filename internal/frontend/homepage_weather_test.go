package frontend

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const homepageReviewedWeatherURL = "https://tianqi.2345.com/plugin/widget/index.htm?s=3&z=3&t=1&v=0&d=3&bd=0&k=&f=&q=1&e=1&a=1&c=59287&w=105&h=29&align=center"
const homepageReviewedWeatherTemplate = `<div class="xk_t1"><p><span class="native-module-pending">{{.Values.notice}}</span></p><y><iframe allowtransparency="true" frameborder="0" width="105" height="29" scrolling="no" referrerpolicy="no-referrer" src="{{.Values.weatherSourceURL}}"></iframe></y></div>`

func TestHomepageWeatherSourceExactHTTPS(t *testing.T) {
	if !homepageWeatherSourceURL(homepageReviewedWeatherURL) {
		t.Fatal("reviewed weather source rejected")
	}
}

func TestHomepageWeatherSourceRejectsForeignOrPrivateOrigin(t *testing.T) {
	for _, changed := range []string{
		strings.Replace(homepageReviewedWeatherURL, "https:", "http:", 1),
		strings.Replace(homepageReviewedWeatherURL, "tianqi.2345.com", "other.invalid", 1),
		strings.Replace(homepageReviewedWeatherURL, "tianqi.2345.com", "developer@example.invalid", 1),
		strings.Replace(homepageReviewedWeatherURL, "tianqi.2345.com", "tianqi.2345.com:443", 1),
		homepageReviewedWeatherURL + "#forecast",
	} {
		if homepageWeatherSourceURL(changed) {
			t.Fatal("noncanonical weather origin admitted")
		}
	}
}

func TestHomepageWeatherSourceRejectsChangedOrDuplicateQueries(t *testing.T) {
	for _, changed := range []string{
		homepageReviewedWeatherURL + "&sid=member",
		homepageReviewedWeatherURL + "&c=59287",
		strings.Replace(homepageReviewedWeatherURL, "c=59287", "c=1000", 1),
		strings.Replace(homepageReviewedWeatherURL, "&k=", "", 1),
		strings.Replace(homepageReviewedWeatherURL, "w=105", "w=720", 1),
		strings.Replace(homepageReviewedWeatherURL, "plugin/widget", "other/widget", 1),
	} {
		if homepageWeatherSourceURL(changed) {
			t.Fatal("changed weather query admitted")
		}
	}
}

func homepageWeatherTestFrame(t *testing.T, source string) *html.Node {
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
		t.Fatal("fixture frame missing")
	}
	return found
}

func TestHomepageWeatherFramePreservesOriginal105x29Slot(t *testing.T) {
	source := strings.Replace(homepageReviewedWeatherTemplate, "{{.Values.weatherSourceURL}}", homepageReviewedWeatherURL, 1)
	if err := validateHomepageWeatherFrame(homepageWeatherTestFrame(t, source)); err != nil {
		t.Fatal(err)
	}
}

func TestHomepageWeatherFrameRejectsExtraAttributesAndMisplacedSlot(t *testing.T) {
	source := strings.Replace(homepageReviewedWeatherTemplate, "{{.Values.weatherSourceURL}}", homepageReviewedWeatherURL, 1)
	for _, changed := range []string{
		strings.Replace(source, `width="105"`, `width="720"`, 1),
		strings.Replace(source, `width="105"`, `width="105" width="105"`, 1),
		strings.Replace(source, `referrerpolicy="no-referrer"`, "", 1),
		strings.Replace(source, "<iframe ", `<iframe onload="alert(1)" `, 1),
		strings.Replace(source, "<iframe ", `<iframe srcdoc="other" `, 1),
		strings.Replace(source, `class="xk_t1"`, `class="other"`, 1),
		strings.Replace(source, "</y>", "<span>extra</span></y>", 1),
		strings.Replace(source, "</iframe>", "extra</iframe>", 1),
	} {
		if validateHomepageWeatherFrame(homepageWeatherTestFrame(t, changed)) == nil {
			t.Fatal("unreviewed frame shape admitted")
		}
	}
}

func TestHomepageWeatherContentEscapesValuesAndRetainsPendingNotice(t *testing.T) {
	content := &HomepageContent{Template: homepageReviewedWeatherTemplate, Values: map[string]string{
		"weatherSourceURL": homepageReviewedWeatherURL, "notice": "Notice <script>unsafe</script> (pending)",
	}, Lists: map[string][]HomepageItem{}}
	result, err := renderHomepageContent(content, PageContext{SiteID: "1000", ClassID: "0"})
	if err != nil {
		t.Fatal(err)
	}
	text := string(result)
	if !strings.Contains(text, `width="105"`) || !strings.Contains(text, `height="29"`) ||
		!strings.Contains(text, "(pending)") || strings.Contains(text, "<script>unsafe") ||
		strings.Index(text, "(pending)") > strings.Index(text, "<iframe") {
		t.Fatal("weather display changed dimensions, order, pending state or escaping")
	}
}

func TestHomepageWeatherContentRejectsUnadmittedFrame(t *testing.T) {
	content := &HomepageContent{Template: homepageReviewedWeatherTemplate, Values: map[string]string{
		"weatherSourceURL": homepageReviewedWeatherURL + "&sid=member", "notice": "Notice (pending)",
	}, Lists: map[string][]HomepageItem{}}
	if _, err := renderHomepageContent(content, PageContext{SiteID: "1000", ClassID: "0"}); err == nil {
		t.Fatal("unadmitted frame reached final homepage")
	}
}
