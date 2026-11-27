package frontend

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

func memberRulesTestPage(current int, back string) MemberRulesPage {
	p := MemberRulesPage{PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "rules-fixture", Lang: "0"}, Outcome: RankRulesReady, SourceVersion: "2", FormattingConfirmed: true}
	p.Return = RankRulesLink{Key: "return", Label: "\u8fd4\u56de\u6e90\u6765\u9875", URL: back}
	for i, key := range memberRulesKeys {
		if i == current {
			continue
		}
		q := url.Values{"siteid": {p.SiteID}, "backurl": {back}}
		p.Related = append(p.Related, RankRulesLink{Key: key, Label: memberRulesLabels[i], URL: memberRulesPaths[i] + "?" + q.Encode()})
	}
	return p
}

func memberRulesTestFragment(value string) *BookListFragment {
	return &BookListFragment{Template: `{{.Values.value}}`, Values: map[string]string{"value": value}}
}

func memberRulesTestTime() MemberTimeRulesView {
	return MemberTimeRulesView{MemberRulesPage: memberRulesTestPage(1, "/wapindex.html?siteid=1000&classid=0"), Rules: MemberRulesImageSection{Rows: []MemberRulesImageRow{
		{Range: "1-00010", Image: MemberRulesImage{URL: "/bbs/medal/time-a.gif", Alt: "time-a.gif"}},
		{Range: "11", Image: MemberRulesImage{URL: "/bbs/medal/time-b.gif", Alt: "time-b.gif"}},
	}}}
}

func memberRulesTestLevel() MemberLevelRulesView {
	return MemberLevelRulesView{MemberRulesPage: memberRulesTestPage(2, "/wapindex.html?siteid=1000&classid=0"), MoneyName: "\u8bba\u575b\u5e01", MinuteReward: "-7", Rewards: &MoneyRulesRewards{Post: -1, Reply: 2, Good: 3, Pinned: 4, Recommend: -5}, Rules: MemberRulesLevelSection{Rows: []MemberRulesLevelRow{
		{Range: "1-00010", Title: &BookListFragment{Template: `<font color="#ff0000">{{.Values.title}}</font><img src="/bbs/medal/title.gif" alt="title"/>`, Values: map[string]string{"title": "title-A"}}, Level: memberRulesTestFragment("level-A")},
		{Range: "11", Title: memberRulesTestFragment("title-B"), Level: memberRulesTestFragment("level-B")},
	}}}
}

func memberRulesTestMedals() MemberMedalRulesView {
	return MemberMedalRulesView{MemberRulesPage: memberRulesTestPage(3, "/wapindex.html?siteid=1000&classid=0"), MoneyName: "\u8bba\u575b\u5e01",
		MoneyRules:      MemberRulesImageSection{Rows: []MemberRulesImageRow{{Range: "1-009", Image: MemberRulesImage{URL: "https://assets.example/coin.gif", Alt: "https://assets.example/coin.gif"}}}},
		ExperienceRules: MemberRulesImageSection{Rows: []MemberRulesImageRow{{Range: "1", Image: MemberRulesImage{URL: "medal/experience.gif", Alt: "medal/experience.gif"}}}},
	}
}

func memberRulesTestMain(t *testing.T, document string) string {
	t.Helper()
	start, end := strings.Index(document, `<main `), strings.Index(document, `</main>`)
	if start < 0 || end < start {
		t.Fatal("missing protected original body")
	}
	return document[start : end+len(`</main>`)]
}

func memberRulesTestClasses(t *testing.T, document string) []string {
	t.Helper()
	root, err := html.Parse(strings.NewReader(document))
	if err != nil {
		t.Fatal(err)
	}
	var main *html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "main" {
			main = n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(root)
	if main == nil {
		t.Fatal("no main body")
	}
	var classes []string
	for c := main.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		for _, a := range c.Attr {
			if a.Key == "class" {
				classes = append(classes, a.Val)
			}
		}
	}
	return classes
}

func memberRulesTestHref(t *testing.T, document, key string) string {
	t.Helper()
	z := html.NewTokenizer(strings.NewReader(memberRulesTestMain(t, document)))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		if kind != html.StartTagToken {
			continue
		}
		n := z.Token()
		if n.Data != "a" {
			continue
		}
		var gotKey, href string
		for _, a := range n.Attr {
			if a.Key == "data-link-key" {
				gotKey = a.Val
			}
			if a.Key == "href" {
				href = a.Val
			}
		}
		if gotKey == key {
			return href
		}
	}
	return ""
}

func TestMemberRulesModernOriginalStructureAndNavigation(t *testing.T) {
	time, level, medals := memberRulesTestTime(), memberRulesTestLevel(), memberRulesTestMedals()
	for _, c := range []struct {
		name    string
		current int
		render  func(io.Writer) error
		classes []string
	}{
		{"time", 1, func(w io.Writer) error { return RenderMemberTimeRules(w, time) }, []string{"subtitle", "content", "mylink", "btBox"}},
		{"level", 2, func(w io.Writer) error { return RenderMemberLevelRules(w, level) }, []string{"subtitle", "content", "subtitle", "content", "mylink", "btBox"}},
		{"medals", 3, func(w io.Writer) error { return RenderMemberMedalRules(w, medals) }, []string{"subtitle", "content", "subtitle", "content", "mylink", "btBox"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := c.render(&out); err != nil {
				t.Fatal(err)
			}
			body := memberRulesTestMain(t, out.String())
			if got := memberRulesTestClasses(t, out.String()); !reflect.DeepEqual(got, c.classes) {
				t.Fatalf("original block order: %v", got)
			}
			if !strings.Contains(body, `<div class="btBox"><div class="bt1">`) || strings.Contains(body, "breadcrumb") || strings.Contains(body, "<form") || strings.Contains(body, ".aspx") {
				t.Fatal("added breadcrumb/form/legacy target or changed return block")
			}
			last := -1
			for i, key := range memberRulesKeys {
				position := strings.Index(body, "("+strconv.Itoa(i+1)+")")
				if position <= last {
					t.Fatal("original related numbering/order changed")
				}
				last = position
				href := memberRulesTestHref(t, out.String(), key)
				if i == c.current {
					if href != "" {
						t.Fatal("current rule became a self-link")
					}
					continue
				}
				u, err := url.Parse(href)
				if err != nil || u.Path != memberRulesPaths[i] || len(u.Query()) != 2 || u.Query().Get("siteid") != "1000" || u.Query().Get("backurl") != time.Return.URL {
					t.Fatalf("original qualified related target lost: %s", href)
				}
			}
			if memberRulesTestHref(t, out.String(), "return") != time.Return.URL {
				t.Fatal("return target changed")
			}
		})
	}
}

func TestMemberRulesRelatedOriginalLineBreaks(t *testing.T) {
	for current := 1; current <= 3; current++ {
		p := memberRulesTestPage(current, "/myfile.html?siteid=1000")
		for _, version := range []string{"1", "2"} {
			p.SourceVersion = version
			if version == "1" {
				p.VersionSwitch = memberRulesTestFragment("VS")
			} else {
				p.VersionSwitch = nil
			}
			d, err := memberRulesData(p, current)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			local, err := memberRulesTemplate.Clone()
			if err != nil {
				t.Fatal(err)
			}
			if err := local.ExecuteTemplate(&out, "member-rules-related", d); err != nil {
				t.Fatal(err)
			}
			brs := strings.Count(out.String(), "<br/>")
			want := 5
			if version != "1" && current == 2 {
				want = 1
			}
			if brs != want {
				t.Fatalf("page %d version %s related br count %d", current, version, brs)
			}
			if version != "1" && current == 2 {
				if !strings.Contains(out.String(), "(3)\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219<br/>(4)") || !strings.Contains(out.String(), "</a> (2)") || !strings.Contains(out.String(), "</a> (5)") || !strings.HasSuffix(out.String(), "</a> ") {
					t.Fatal("modern level related inline spacing differs from source")
				}
			}
		}
	}
}

func TestMemberRulesTimeFailureBreaksAndPartialRows(t *testing.T) {
	for _, c := range []struct {
		name    string
		failure MemberRulesFailure
		rows    bool
		want    string
	}{
		{"count", MemberRulesCountMismatch, false, "\u914d\u7f6e\u51fa\u9519\uff0c\u53c2\u6570\u4e2a\u6570\u4e0d\u4e00\u81f4\uff01<br/></div>"},
		{"empty-catch", MemberRulesConfigurationError, false, "\u7ad9\u957f\u8fd8\u6ca1\u6709\u914d\u7f6e\u6b64\u53c2\u6570\uff0c\u6216\u914d\u7f6e\u9519\u8bef\uff01</div>"},
		{"partial-catch", MemberRulesConfigurationError, true, "\u7ad9\u957f\u8fd8\u6ca1\u6709\u914d\u7f6e\u6b64\u53c2\u6570\uff0c\u6216\u914d\u7f6e\u9519\u8bef\uff01</div>"},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := memberRulesTestTime()
			v.Rules.Failure = c.failure
			if c.rows {
				v.Rules.Rows = v.Rules.Rows[:1]
			} else {
				v.Rules.Rows = nil
			}
			var out bytes.Buffer
			if err := RenderMemberTimeRules(&out, v); err != nil {
				t.Fatal(err)
			}
			body := memberRulesTestMain(t, out.String())
			if !strings.Contains(body, c.want) || strings.Contains(body, "System.") {
				t.Fatal("original time catch/mismatch formatting changed")
			}
			if strings.Contains(body, "time-a.gif") != c.rows || strings.Contains(body, "time-b.gif") {
				t.Fatal("partial original rows were erased or invented")
			}
		})
	}
}

func TestMemberRulesLevelRewardsBasisAndPartialException(t *testing.T) {
	v := memberRulesTestLevel()
	v.UseMoneyBasis, v.MoneyName = true, "<actual-money>"
	v.Rules.Rows = v.Rules.Rows[:1]
	v.Rules.Failure, v.Rules.ExceptionText = MemberRulesConfigurationError, "System.FormatException: <actual>\n at source:42"
	var out bytes.Buffer
	if err := RenderMemberLevelRules(&out, v); err != nil {
		t.Fatal(err)
	}
	body := memberRulesTestMain(t, out.String())
	for _, want := range []string{
		"1.\u5728\u7ebf\u4e00\u5206\u949f\u589e\u52a0-7\u4e2a\u3002<br/>", "\u53d1\u5e16\u5956\u52b1\u6570:-1\u4e2a<br/>", "\u63a8\u8350\u5956\u52b1:-5\u4e2a<br/>",
		"&lt;actual-money&gt;-\u5934\u8854-\u7b49\u7ea7", "1-00010:<font color=\"#ff0000\">title-A</font><img src=\"/bbs/medal/title.gif\" alt=\"title\"/>:level-A<br/>",
		"\u7ad9\u957f\u8fd8\u6ca1\u6709\u914d\u7f6e\u6b64\u53c2\u6570\uff0c\u6216\u914d\u7f6e\u9519\u8bef:<br/>----------<br/>System.FormatException: &lt;actual&gt;\n at source:42",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing exact original level display: %s", want)
		}
	}
	if strings.Contains(body, "title-B") || strings.Index(body, "title-A") > strings.Index(body, "System.FormatException") {
		t.Fatal("partial rows were erased/reordered")
	}
	v = memberRulesTestLevel()
	v.MoneyName = ""
	out.Reset()
	if err := RenderMemberLevelRules(&out, v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "\u7ecf\u9a8c-\u5934\u8854-\u7b49\u7ea7") {
		t.Fatal("experience basis was replaced by currency basis")
	}
}

func TestMemberRulesMedalIndependentFailuresAndAllImages(t *testing.T) {
	v := memberRulesTestMedals()
	v.MoneyRules.Rows = nil
	for i := 0; i < 75; i++ {
		v.MoneyRules.Rows = append(v.MoneyRules.Rows, MemberRulesImageRow{Range: strconv.Itoa(i), Image: MemberRulesImage{URL: "/medal/" + strconv.Itoa(i) + ".gif", Alt: strconv.Itoa(i)}})
	}
	v.MoneyRules.Rows = append(v.MoneyRules.Rows, MemberRulesImageRow{Range: "empty-source", Image: MemberRulesImage{}})
	v.ExperienceRules.Rows, v.ExperienceRules.Failure = nil, MemberRulesCountMismatch
	var out bytes.Buffer
	if err := RenderMemberMedalRules(&out, v); err != nil {
		t.Fatal(err)
	}
	body := memberRulesTestMain(t, out.String())
	if strings.Count(body, "<img ") != 76 || !strings.Contains(body, `empty-source:<img src="" alt=""/><br/>`) || !strings.Contains(body, "\u914d\u7f6e\u51fa\u9519\uff0c\u53c2\u6570\u4e2a\u6570\u4e0d\u4e00\u81f4\uff01<br/>") {
		t.Fatal("full original image collection or independent count failure lost")
	}
	if strings.Index(body, "/medal/0.gif") >= strings.Index(body, "/medal/74.gif") {
		t.Fatal("medal rows reordered")
	}
	v = memberRulesTestMedals()
	v.MoneyRules.Failure = MemberRulesConfigurationError
	out.Reset()
	if err := RenderMemberMedalRules(&out, v); err != nil {
		t.Fatal(err)
	}
	body = memberRulesTestMain(t, out.String())
	if !strings.Contains(body, "coin.gif") || !strings.Contains(body, "experience.gif") || !strings.Contains(body, "\u914d\u7f6e\u51fa\u9519\uff0c\u7ad9\u957f\u53ef\u80fd\u8fd8\u6ca1\u6709\u914d\u5236\u6b64\u89c4\u5219\uff01<br/>") {
		t.Fatal("one medal catch erased original rows or other section")
	}
	v.ExperienceRules.Failure = MemberRulesConfigurationError
	out.Reset()
	if err := RenderMemberMedalRules(&out, v); err != nil {
		t.Fatal(err)
	}
	if strings.Count(memberRulesTestMain(t, out.String()), "\u914d\u7f6e\u51fa\u9519\uff0c\u7ad9\u957f\u53ef\u80fd\u8fd8\u6ca1\u6709\u914d\u5236\u6b64\u89c4\u5219\uff01<br/>") != 2 {
		t.Fatal("independent two-zone catches collapsed")
	}
}

func TestMemberRulesTEXTOnlySourceErrorAndGetVS(t *testing.T) {
	time, level, medals := memberRulesTestTime(), memberRulesTestLevel(), memberRulesTestMedals()
	for _, p := range []*MemberRulesPage{&time.MemberRulesPage, &level.MemberRulesPage, &medals.MemberRulesPage} {
		p.SourceVersion, p.SourceError = "1", "<original-ERROR>"
		p.VersionSwitch = &BookListFragment{Template: `<a href="/wapindex.html?siteid=1000">VS-original</a>`}
	}
	level.Rules.Failure, level.Rules.Rows = MemberRulesConfigurationError, level.Rules.Rows[:1]
	for _, render := range []func(io.Writer) error{func(w io.Writer) error { return RenderMemberTimeRules(w, time) }, func(w io.Writer) error { return RenderMemberLevelRules(w, level) }, func(w io.Writer) error { return RenderMemberMedalRules(w, medals) }} {
		var out bytes.Buffer
		if err := render(&out); err != nil {
			t.Fatal(err)
		}
		body := memberRulesTestMain(t, out.String())
		if !strings.Contains(body, `<p>&lt;original-ERROR&gt;`) || !strings.Contains(body, `VS-original</a></p>`) || strings.Contains(body, `class="subtitle"`) || strings.Contains(body, "Exception:") {
			t.Fatal("TEXT original ERROR/GetVS/body or catch changed")
		}
	}
}

func TestMemberRulesOriginalTitlesAndEmptyInlineColumns(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		time, level, medals := memberRulesTestTime(), memberRulesTestLevel(), memberRulesTestMedals()
		time.Lang, level.Lang, medals.Lang = lang, lang, lang
		level.Rules.Rows[0].Title, level.Rules.Rows[0].Level = memberRulesTestFragment(""), memberRulesTestFragment("")
		for _, c := range []struct {
			title  string
			render func(io.Writer) error
		}{
			{"Time online ", func(w io.Writer) error { return RenderMemberTimeRules(w, time) }},
			{"ExpR ", func(w io.Writer) error { return RenderMemberLevelRules(w, level) }},
			{"Time online ", func(w io.Writer) error { return RenderMemberMedalRules(w, medals) }},
		} {
			var out bytes.Buffer
			if err := c.render(&out); err != nil {
				t.Fatal(err)
			}
			if lang == "2" && !strings.Contains(out.String(), "<title>"+c.title) {
				t.Fatal("original English title or trailing space changed")
			}
			if strings.Contains(out.String(), `data-member-rules-kind="level"`) && !strings.Contains(out.String(), "1-00010::<br/>") {
				t.Fatal("genuinely empty original columns were dropped")
			}
		}
	}
}

func TestMemberRulesPendingCapabilitiesDoNotBecomeActive(t *testing.T) {
	v := memberRulesTestTime()
	v.Related[3].URL, v.Related[3].PendingReason = "", "actual group registrar pending"
	var out bytes.Buffer
	if err := RenderMemberTimeRules(&out, v); err != nil {
		t.Fatal(err)
	}
	if memberRulesTestHref(t, out.String(), "group") != "" || !strings.Contains(out.String(), "actual group registrar pending") || !strings.Contains(out.String(), `aria-disabled="true"`) {
		t.Fatal("pending group control became active or disappeared")
	}
	v.Return.URL, v.Return.PendingReason = "", "actual native return pending"
	for i := range v.Related {
		v.Related[i].URL, v.Related[i].PendingReason = "", "actual rule capability pending"
	}
	out.Reset()
	if err := RenderMemberTimeRules(&out, v); err != nil {
		t.Fatal(err)
	}
	if memberRulesTestHref(t, out.String(), "return") != "" {
		t.Fatal("pending return became a forged target")
	}
}

func TestMemberRulesOriginalEmptyCurrencyLabelIsNotAdmissionFailure(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		level, medals := memberRulesTestLevel(), memberRulesTestMedals()
		level.MoneyName, level.UseMoneyBasis, medals.MoneyName = "", true, ""
		level.SourceVersion, medals.SourceVersion = version, version
		if version == "1" {
			level.VersionSwitch, medals.VersionSwitch = memberRulesTestFragment("VS"), memberRulesTestFragment("VS")
		}
		var out bytes.Buffer
		if err := RenderMemberLevelRules(&out, level); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "<b>-\u5934\u8854-\u7b49\u7ea7</b><br/>") {
			t.Fatal("captured empty currency basis was replaced")
		}
		out.Reset()
		if err := RenderMemberMedalRules(&out, medals); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "<b>&#25353;\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219\uff1a</b>") {
			t.Fatal("captured empty medal currency label was rejected or invented")
		}
		level.FormattingConfirmed, medals.FormattingConfirmed = false, false
		out.Reset()
		if err := RenderMemberLevelRules(&out, level); err == nil || out.Len() != 0 {
			t.Fatal("empty label bypassed real formatting provenance")
		}
		if err := RenderMemberMedalRules(&out, medals); err == nil || out.Len() != 0 {
			t.Fatal("empty label bypassed real medal formatting provenance")
		}
	}
}

func TestMemberRulesRejectsMalformedDTOBeforeOutput(t *testing.T) {
	cases := map[string]func(*MemberTimeRulesView){
		"no-attestation":   func(v *MemberTimeRulesView) { v.FormattingConfirmed = false },
		"modern-error":     func(v *MemberTimeRulesView) { v.SourceError = "original TEXT only" },
		"modern-GetVS":     func(v *MemberTimeRulesView) { v.VersionSwitch = memberRulesTestFragment("VS") },
		"TEXT-no-GetVS":    func(v *MemberTimeRulesView) { v.SourceVersion = "1" },
		"count-partial":    func(v *MemberTimeRulesView) { v.Rules.Failure = MemberRulesCountMismatch },
		"empty-success":    func(v *MemberTimeRulesView) { v.Rules.Rows = nil },
		"unknown-branch":   func(v *MemberTimeRulesView) { v.Rules.Failure = "UNKNOWN" },
		"missing-range":    func(v *MemberTimeRulesView) { v.Rules.Rows[0].Range = "" },
		"legacy-image":     func(v *MemberTimeRulesView) { v.Rules.Rows[0].Image.URL = "/old.aspx" },
		"executable-image": func(v *MemberTimeRulesView) { v.Rules.Rows[0].Image.URL = "javascript:alert(1)" },
		"missing-related":  func(v *MemberTimeRulesView) { v.Related = v.Related[:3] },
		"changed-order":    func(v *MemberTimeRulesView) { v.Related[0], v.Related[1] = v.Related[1], v.Related[0] },
		"mixed-case-alias": func(v *MemberTimeRulesView) {
			v.Related[2].URL = strings.Replace(v.Related[2].URL, "toxunzhanginfo", "toXunZhangInfo", 1)
		},
		"duplicate-query": func(v *MemberTimeRulesView) { v.Related[0].URL += "&siteid=1000" },
		"added-class":     func(v *MemberTimeRulesView) { v.Related[0].URL += "&classid=0" },
		"added-sid":       func(v *MemberTimeRulesView) { v.Related[0].URL += "&sid=fake" },
		"return-mismatch": func(v *MemberTimeRulesView) { v.Return.URL = "/myfile.html?siteid=1000" },
		"pending-active":  func(v *MemberTimeRulesView) { v.Related[0].PendingReason = "pending" },
		"unsafe-custom": func(v *MemberTimeRulesView) {
			v.CustomLayout = &NativePageLayout{Template: "<html>missing protected slots</html>"}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			v := memberRulesTestTime()
			mutate(&v)
			var out bytes.Buffer
			if err := RenderMemberTimeRules(&out, v); err == nil || out.Len() != 0 {
				t.Fatal("invalid projection leaked partial output")
			}
		})
	}
	for _, fragment := range []string{`<script>alert(1)</script>`, `<span onclick="alert(1)">row</span>`, `<img src="javascript:alert(1)"/>`, `<a href="/wapindex.html?siteid=1000">invented row action</a>`} {
		v := memberRulesTestLevel()
		v.Rules.Rows[0].Title = &BookListFragment{Template: fragment}
		var out bytes.Buffer
		if err := RenderMemberLevelRules(&out, v); err == nil || out.Len() != 0 {
			t.Fatal("unsafe/non-original row fragment escaped preflight")
		}
	}
	v := memberRulesTestLevel()
	v.Rules.Failure = MemberRulesConfigurationError
	var out bytes.Buffer
	if err := RenderMemberLevelRules(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("missing actual modern exception was fabricated")
	}
	v = memberRulesTestLevel()
	v.Rules.ExceptionText = "not a reached catch"
	if err := RenderMemberLevelRules(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("unreached exception was rendered")
	}
}

func TestMemberRulesCustomBodyAndOriginalResponseEnd(t *testing.T) {
	const custom = `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native kl-native-reference"><div data-custom="member-rules">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</div></body></html>`
	time, level, medals := memberRulesTestTime(), memberRulesTestLevel(), memberRulesTestMedals()
	for _, p := range []*MemberRulesPage{&time.MemberRulesPage, &level.MemberRulesPage, &medals.MemberRulesPage} {
		p.CustomLayout = &NativePageLayout{Template: custom}
	}
	for _, render := range []func(io.Writer) error{func(w io.Writer) error { return RenderMemberTimeRules(w, time) }, func(w io.Writer) error { return RenderMemberLevelRules(w, level) }, func(w io.Writer) error { return RenderMemberMedalRules(w, medals) }} {
		for i := 0; i < 3; i++ {
			var out bytes.Buffer
			if err := render(&out); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), `data-custom="member-rules"`) || !strings.Contains(out.String(), `data-original-response-end="true"`) || memberRulesTestHref(t, out.String(), "return") == "" {
				t.Fatal("custom original body/return/Response.End lost")
			}
			root, err := html.Parse(strings.NewReader(out.String()))
			if err != nil {
				t.Fatal(err)
			}
			var found bool
			var visit func(*html.Node)
			visit = func(n *html.Node) {
				for _, a := range n.Attr {
					if a.Key == "data-original-response-end" {
						found = true
						if n.FirstChild != nil {
							t.Fatal("original skipped showDown content was restored")
						}
					}
				}
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					visit(c)
				}
			}
			visit(root)
			if !found {
				t.Fatal("no protected empty footer marker")
			}
		}
	}
}

func TestMemberRulesDeniedZeroProjectionAndInputImmutability(t *testing.T) {
	p := MemberRulesPage{PageContext: PageContext{SiteID: "1000", ClassID: "7", SID: "PRIVATE-SID", SiteName: "rules-fixture", Lang: "0"}, Outcome: RankRulesDenied, Message: "actual admission denied"}
	for _, render := range []func(io.Writer) error{func(w io.Writer) error { return RenderMemberTimeRules(w, MemberTimeRulesView{MemberRulesPage: p}) }, func(w io.Writer) error { return RenderMemberLevelRules(w, MemberLevelRulesView{MemberRulesPage: p}) }, func(w io.Writer) error { return RenderMemberMedalRules(w, MemberMedalRulesView{MemberRulesPage: p}) }} {
		var out bytes.Buffer
		if err := render(&out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "PRIVATE-SID") || strings.Contains(memberRulesTestMain(t, out.String()), `class="content"`) || !strings.Contains(out.String(), "actual admission denied") {
			t.Fatal("denied page leaked ready/private data")
		}
	}
	v := memberRulesTestLevel()
	before := v
	before.MemberRulesPage = memberRulesClonePage(v.MemberRulesPage)
	before.Rules.Rows = append([]MemberRulesLevelRow(nil), v.Rules.Rows...)
	for i := range before.Rules.Rows {
		before.Rules.Rows[i].Title = memberRulesCloneFragment(v.Rules.Rows[i].Title)
		before.Rules.Rows[i].Level = memberRulesCloneFragment(v.Rules.Rows[i].Level)
	}
	rewards := *v.Rewards
	before.Rewards = &rewards
	for i := 0; i < 3; i++ {
		var out bytes.Buffer
		if err := RenderMemberLevelRules(&out, v); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(v, before) || p.SID != "PRIVATE-SID" || p.ClassID != "7" {
		t.Fatal("renderer mutated caller-owned source projection")
	}
	bad := memberRulesTestTime()
	bad.MemberRulesPage = p
	var out bytes.Buffer
	if err := RenderMemberTimeRules(&out, bad); err == nil || out.Len() != 0 {
		t.Fatal("denied projection accepted ready rows")
	}
}

type memberRulesTestService struct {
	timeResult  MemberTimeRulesResult
	levelResult MemberLevelRulesResult
	medalResult MemberMedalRulesResult
	err         error
	seen        []*http.Request
	contexts    []context.Context
}

func (s *memberRulesTestService) LoadMemberTimeRulesPage(ctx context.Context, r *http.Request) (MemberTimeRulesResult, error) {
	s.seen = append(s.seen, r)
	s.contexts = append(s.contexts, ctx)
	return s.timeResult, s.err
}
func (s *memberRulesTestService) LoadMemberLevelRulesPage(ctx context.Context, r *http.Request) (MemberLevelRulesResult, error) {
	s.seen = append(s.seen, r)
	s.contexts = append(s.contexts, ctx)
	return s.levelResult, s.err
}
func (s *memberRulesTestService) LoadMemberMedalRulesPage(ctx context.Context, r *http.Request) (MemberMedalRulesResult, error) {
	s.seen = append(s.seen, r)
	s.contexts = append(s.contexts, ctx)
	return s.medalResult, s.err
}

func memberRulesTestServices() *memberRulesTestService {
	return &memberRulesTestService{timeResult: MemberTimeRulesResult{Status: 200, View: memberRulesTestTime()}, levelResult: MemberLevelRulesResult{Status: 200, View: memberRulesTestLevel()}, medalResult: MemberMedalRulesResult{Status: 200, View: memberRulesTestMedals()}}
}

func TestMemberRulesExactGETRequestAndNoLegacyOrCaseAliases(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := memberRulesTestServices()
	f, err := NewMemberRulesFrontend(s, s, s)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	if err := f.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if len(engine.Routes()) != 7 {
		t.Fatal("standalone registration must retain three pages and the four existing shared asset handlers")
	}
	for _, path := range []string{MemberTimeRulesPath, MemberLevelRulesPath, MemberMedalRulesPath} {
		r := httptest.NewRequest(http.MethodGet, path+"?siteid=1000&classid=007&sid=original-spelling&backurl=%2Fmyfile.html%3Fsiteid%3D1000&siteid=1000", nil)
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, r)
		if recorder.Code != 200 || s.seen[len(s.seen)-1] != r || s.contexts[len(s.contexts)-1] != r.Context() || r.URL.Query().Get("classid") != "007" || len(r.URL.Query()["siteid"]) != 2 {
			t.Fatal("handler rewrote or normalized the original backend request")
		}
	}
	for _, c := range []struct{ method, path string }{{"POST", MemberTimeRulesPath}, {"POST", MemberLevelRulesPath}, {"POST", MemberMedalRulesPath}, {"GET", "/bbs/toTimeInfo.aspx"}, {"GET", "/bbs/toXunZhangInfo.html"}, {"GET", "/bbs/toGroupInfo.html"}} {
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(c.method, c.path, nil))
		if recorder.Code != http.StatusNotFound {
			t.Fatal("unowned method/legacy/mixed-case alias registered")
		}
	}
	if len(s.seen) != 3 {
		t.Fatal("unregistered aliases reached real service")
	}
}

func TestMemberRulesConstructorAndAtomicRegistration(t *testing.T) {
	s := memberRulesTestServices()
	var typedNil *memberRulesTestService
	for _, c := range []struct {
		time   MemberTimeRulesPageService
		level  MemberLevelRulesPageService
		medals MemberMedalRulesPageService
	}{{nil, s, s}, {s, nil, s}, {s, s, nil}, {typedNil, s, s}} {
		if _, err := NewMemberRulesFrontend(c.time, c.level, c.medals); err == nil {
			t.Fatal("partial/missing real rules service accepted")
		}
	}
	f, err := NewMemberRulesFrontend(s, s, s)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	engine.GET(MemberMedalRulesPath, func(c *gin.Context) { c.String(200, "existing owner") })
	if err := f.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 1 {
		t.Fatal("duplicate late path left partial registration")
	}
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil engine accepted")
	}
}

func TestMemberRulesSharedAssetsExactOwnerAndNoFallback(t *testing.T) {
	s := memberRulesTestServices()
	f, err := NewMemberRulesFrontend(s, s, s)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	if err := registerNativeRoutes(engine, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutesWithSharedAssets(engine); err != nil {
		t.Fatal(err)
	}
	if len(engine.Routes()) != 7 {
		t.Fatal("shared registration duplicated or omitted the existing asset handlers")
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		partial := gin.New()
		partial.Handle(method, StylesheetPath, func(c *gin.Context) { c.String(200, "foreign owner") })
		if err := f.RegisterNativeRoutesWithSharedAssets(partial); err == nil || len(partial.Routes()) != 1 {
			t.Fatal("partial/foreign asset paths triggered a fake standalone fallback")
		}
	}
}

func TestMemberRulesPageEffectsBufferedAfterDisplayAndStatusPreflight(t *testing.T) {
	for _, kind := range []string{"time", "level", "medals"} {
		for _, failure := range []string{"invalid-view", "wrong-status", "redirect-with-view", "service-error", "invalid-cookie"} {
			t.Run(kind+"/"+failure, func(t *testing.T) {
				s := memberRulesTestServices()
				cookies := []string{"qa=must-not-escape; Path=/"}
				s.timeResult.SetCookies, s.levelResult.SetCookies, s.medalResult.SetCookies = cookies, cookies, cookies
				switch failure {
				case "invalid-view":
					s.timeResult.View.FormattingConfirmed, s.levelResult.View.FormattingConfirmed, s.medalResult.View.FormattingConfirmed = false, false, false
				case "wrong-status":
					s.timeResult.Status, s.levelResult.Status, s.medalResult.Status = 500, 500, 500
				case "redirect-with-view":
					s.timeResult.Status, s.levelResult.Status, s.medalResult.Status = 302, 302, 302
					s.timeResult.RedirectURL, s.levelResult.RedirectURL, s.medalResult.RedirectURL = "/waplogin.html?siteid=1000", "/waplogin.html?siteid=1000", "/waplogin.html?siteid=1000"
				case "service-error":
					s.err = errors.New("actual page source failure")
				case "invalid-cookie":
					s.timeResult.SetCookies, s.levelResult.SetCookies, s.medalResult.SetCookies = []string{"qa=x\r\nInjected: value"}, []string{"qa=x\r\nInjected: value"}, []string{"qa=x\r\nInjected: value"}
				}
				f, err := NewMemberRulesFrontend(s, s, s)
				if err != nil {
					t.Fatal(err)
				}
				engine := gin.New()
				if err := f.RegisterNativeRoutes(engine); err != nil {
					t.Fatal(err)
				}
				path := MemberTimeRulesPath
				if kind == "level" {
					path = MemberLevelRulesPath
				}
				if kind == "medals" {
					path = MemberMedalRulesPath
				}
				recorder := httptest.NewRecorder()
				engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path+"?siteid=1000", nil))
				if recorder.Code != 503 || len(recorder.Header().Values("Set-Cookie")) != 0 || recorder.Header().Get("Location") != "" || strings.Contains(recorder.Body.String(), `data-native-slot="body"`) {
					t.Fatal("invalid result leaked original page or staged Cookie/Location")
				}
			})
		}
	}
}

func TestMemberRulesLegitimateRedirectAndDeniedResponses(t *testing.T) {
	s := memberRulesTestServices()
	f, err := NewMemberRulesFrontend(s, s, s)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	if err := f.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	target := "/waplogin.html?siteid=1000"
	s.timeResult = MemberTimeRulesResult{Status: 302, RedirectURL: target, SetCookies: []string{"qa=actual; Path=/"}}
	s.levelResult = MemberLevelRulesResult{Status: 302, RedirectURL: target, SetCookies: []string{"qa=actual; Path=/"}}
	s.medalResult = MemberMedalRulesResult{Status: 302, RedirectURL: target, SetCookies: []string{"qa=actual; Path=/"}}
	for _, path := range []string{MemberTimeRulesPath, MemberLevelRulesPath, MemberMedalRulesPath} {
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path+"?siteid=1000", nil))
		if recorder.Code != 302 || recorder.Header().Get("Location") != target || len(recorder.Header().Values("Set-Cookie")) != 1 || strings.Contains(recorder.Body.String(), `data-native-slot="body"`) {
			t.Fatal("real zero-view redirect was not passed through safely")
		}
	}
	p := MemberRulesPage{PageContext: PageContext{SiteID: "1000", SiteName: "rules-fixture", Lang: "0"}, Outcome: RankRulesDenied, Message: "actual denied"}
	s.timeResult = MemberTimeRulesResult{Status: 403, View: MemberTimeRulesView{MemberRulesPage: p}}
	s.levelResult = MemberLevelRulesResult{Status: 401, View: MemberLevelRulesView{MemberRulesPage: p}}
	s.medalResult = MemberMedalRulesResult{Status: 403, View: MemberMedalRulesView{MemberRulesPage: p}}
	for _, c := range []struct {
		path   string
		status int
	}{{MemberTimeRulesPath, 403}, {MemberLevelRulesPath, 401}, {MemberMedalRulesPath, 403}} {
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, c.path+"?siteid=1000", nil))
		if recorder.Code != c.status || !strings.Contains(recorder.Body.String(), "actual denied") || strings.Contains(memberRulesTestMain(t, recorder.Body.String()), `class="content"`) {
			t.Fatal("actual denied status/message was converted into ready data")
		}
	}
}

func TestMemberRulesCompleteReadFlowKeepsOriginalReturn(t *testing.T) {
	for _, source := range []string{"/wapindex.html?siteid=1000&classid=0", "/myfile.html?siteid=1000"} {
		s := memberRulesTestServices()
		s.timeResult.View.MemberRulesPage, s.levelResult.View.MemberRulesPage, s.medalResult.View.MemberRulesPage = memberRulesTestPage(1, source), memberRulesTestPage(2, source), memberRulesTestPage(3, source)
		f, err := NewMemberRulesFrontend(s, s, s)
		if err != nil {
			t.Fatal(err)
		}
		engine := gin.New()
		if err := f.RegisterNativeRoutes(engine); err != nil {
			t.Fatal(err)
		}
		origin, _ := url.Parse(source)
		engine.GET(origin.Path, func(c *gin.Context) { c.String(200, "actual source sentinel") })
		current := MemberTimeRulesPath + "?" + url.Values{"siteid": {"1000"}, "backurl": {source}}.Encode()
		for _, key := range []string{"level", "medals", "time", "return"} {
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, current, nil))
			if recorder.Code != 200 {
				t.Fatal("in-memory read flow did not render actual fixture service result")
			}
			request := s.seen[len(s.seen)-1]
			if request.URL.Query().Get("backurl") != source {
				t.Fatal("source return changed across rules flow")
			}
			current = memberRulesTestHref(t, recorder.Body.String(), key)
			if current == "" {
				t.Fatal("original next related control missing")
			}
		}
		if current != source || len(s.seen) != 4 {
			t.Fatal("full rule return flow is incomplete")
		}
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, current, nil))
		if recorder.Code != 200 || recorder.Body.String() != "actual source sentinel" {
			t.Fatal("original return did not reach source sentinel")
		}
	}
}
