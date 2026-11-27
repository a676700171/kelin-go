package frontend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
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

func rankRulesTestURL(path string, values map[string]string) string {
	q := url.Values{}
	for key, value := range values {
		q.Set(key, value)
	}
	return path + "?" + q.Encode()
}

func rankRulesTestRank(kind string) BookRankView {
	v := BookRankView{PageContext: PageContext{SiteID: "1000", ClassID: "879", SiteName: "fixture", Lang: "0"}, Outcome: RankRulesReady,
		SourceVersion: "2", ClassName: "original class", MoneyName: "\u8bba\u575b\u5e01", SType: kind, State: BookRankRows,
		Index: 2, KK: 1, Total: 7, PageSize: 2, CurrentPage: 2, PageCount: 4, PageSummary: "\u7b2c 2/4 \u9875,\u5171 7 \u6761"}
	for i := 0; i < 6; i++ {
		filter := BookRankFilter{SType: strconv.Itoa(i)}
		if filter.SType != kind {
			filter.URL = rankRulesTestURL(BookRankPath, map[string]string{"siteid": v.SiteID, "classid": v.ClassID, "stype": filter.SType})
		}
		v.Filters = append(v.Filters, filter)
	}
	back := rankRulesTestURL(BookRankPath, map[string]string{"siteid": v.SiteID, "classid": v.ClassID, "stype": kind, "page": "2"})
	for _, id := range []int64{9, 8} {
		row := BookRankRow{UserID: id, Nickname: fmt.Sprintf("member-%d", id), BBSCount: 41, BBSReCount: 42, Money: -43, Expr: 44, ZoneCount: 45, TJCount: 46}
		row.ProfileURL = rankRulesTestURL("/bbs/userinfo.html", map[string]string{"siteid": v.SiteID, "classid": v.ClassID, "touserid": strconv.FormatInt(id, 10), "backurl": back})
		if kind == "0" {
			row.CountURL = rankRulesTestURL("/bbs/book_list.html", map[string]string{"siteid": v.SiteID, "classid": "0", "key": strconv.FormatInt(id, 10), "action": "search", "type": "pub"})
		} else if kind == "1" {
			row.CountURL = rankRulesTestURL("/bbs/book_re_my.html", map[string]string{"siteid": v.SiteID, "classid": "0", "touserid": strconv.FormatInt(id, 10), "action": "class"})
		}
		v.Rows = append(v.Rows, row)
	}
	for _, page := range []struct{ key, label, value string }{{"next", "\u4e0b\u4e00\u9875", "3"}, {"previous", "\u4e0a\u4e00\u9875", "1"}} {
		v.PageLinks = append(v.PageLinks, RankRulesLink{Key: page.key, Label: page.label, URL: rankRulesTestURL(BookRankPath, map[string]string{"action": "class", "siteid": v.SiteID, "classid": v.ClassID, "getTotal": "7", "stype": kind, "page": page.value})})
	}
	v.PageJump = &BookRankPageJump{ActionURL: BookRankPath, Fields: []BookRankJumpField{{"action", "class"}, {"siteid", v.SiteID}, {"classid", v.ClassID}, {"getTotal", "7"}, {"stype", kind}}}
	v.ReturnLinks = []RankRulesLink{
		{Key: "parent", Label: "\u8fd4\u56de\u4e0a\u7ea7", URL: rankRulesTestURL("/wapindex.html", map[string]string{"siteid": v.SiteID, "classid": v.ClassID})},
		{Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: rankRulesTestURL("/wapindex.html", map[string]string{"siteid": v.SiteID, "classid": "0"})},
	}
	return v
}

func rankRulesTestMoney() MoneyRulesView {
	v := MoneyRulesView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SiteName: "fixture", Lang: "0"}, Outcome: RankRulesReady,
		SourceVersion: "2", MoneyName: "\u8bba\u575b\u5e01", Rewards: &MoneyRulesRewards{Post: 11, Reply: 12, Good: 13, Pinned: 14, Recommend: -15}}
	back := "/wapindex.html?siteid=1000&classid=0"
	v.Purchase = RankRulesLink{Key: "purchase", Label: "\u6211\u8981\u5728\u7ebf\u8d2d\u4e70", URL: rankRulesTestURL("/chinabank_wap/RMBtoMoney.html", map[string]string{"siteid": v.SiteID, "backurl": back})}
	for _, item := range []struct{ key, path, label string }{
		{"time", "/bbs/totimeinfo.html", "\u5728\u7ebf\u65f6\u95f4\u89c4\u5219"},
		{"level", "/bbs/tolvlinfo.html", "\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219"},
		{"medals", "/bbs/toxunzhanginfo.html", "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219"},
		{"group", "/bbs/togroupinfo.html", "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219"},
	} {
		v.Related = append(v.Related, RankRulesLink{Key: item.key, Label: item.label, URL: rankRulesTestURL(item.path, map[string]string{"siteid": v.SiteID, "backurl": back})})
	}
	v.Return = RankRulesLink{Key: "return", Label: "\u8fd4\u56de\u6e90\u6765\u9875", URL: back}
	return v
}

func TestHomepageBookRankAllSixOriginalMetrics(t *testing.T) {
	for i, want := range []string{"\u5e16\u5b50(", "\u56de\u5e16(", "\u8bba\u575b\u5e01(-43)", "\u7ecf\u9a8c(44)", "\u7a7a\u95f4\u4eba\u6c14(45)", "\u5df2\u63a8\u835046\u4e2a\u4f1a\u5458"} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			v := rankRulesTestRank(strconv.Itoa(i))
			var body bytes.Buffer
			if err := RenderBookRank(&body, v); err != nil {
				t.Fatal(err)
			}
			text := body.String()
			for _, expected := range []string{want, "TOP3.", "TOP4.", `class="line1"`, `class="line2"`, "<!--listS-->", "<!--listE-->", `name="page" value="2"`, `name="getTotal" value="7"`, `method="get"`, "\u7ffb\u9875"} {
				if !strings.Contains(text, expected) {
					t.Fatalf("missing original display: %s", expected)
				}
			}
			if strings.Index(text, `data-user-id="9"`) >= strings.Index(text, `data-user-id="8"`) {
				t.Fatal("frontend reordered real query rows")
			}
			if strings.Count(text, `aria-current="true"`) != 1 || strings.Contains(text, ".aspx") {
				t.Fatal("selected filter or native-only targets changed")
			}
			if strings.Index(text, `data-link-key="next"`) >= strings.Index(text, `data-link-key="previous"`) {
				t.Fatal("original next/previous order changed")
			}
			if i == 1 && !strings.Contains(text, "/bbs/book_re_my.html?") {
				t.Fatal("reply metric was generalized to BookList")
			}
		})
	}
}

func TestHomepageBookRankSourceIndexAndNullVsEmpty(t *testing.T) {
	v := rankRulesTestRank("2")
	v.Index, v.KK = 10, -2
	var body bytes.Buffer
	if err := RenderBookRank(&body, v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), "TOP8.") || !strings.Contains(body.String(), "TOP6.") {
		t.Fatal("real source index/increment was replaced")
	}
	for _, state := range []BookRankState{BookRankRows, BookRankNullList} {
		v = rankRulesTestRank("0")
		v.Rows, v.State = nil, state
		v.Total, v.PageCount, v.CurrentPage, v.Index = 0, 0, 0, -2
		v.PageSummary, v.PageLinks, v.PageJump = "", nil, nil
		body.Reset()
		if err := RenderBookRank(&body, v); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(body.String(), "\u6682\u65e0\u8bb0\u5f55\uff01") != (state == BookRankNullList) {
			t.Fatal("null source list and allocated empty list were conflated")
		}
	}
	v.SType = "00"
	for i := range v.Filters {
		v.Filters[i].URL = rankRulesTestURL(BookRankPath, map[string]string{"siteid": v.SiteID, "classid": v.ClassID, "stype": v.Filters[i].SType})
	}
	body.Reset()
	if err := RenderBookRank(&body, v); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body.String(), `aria-current="true"`) || !strings.Contains(body.String(), "original class") {
		t.Fatal("original numeric spelling was normalized into sort zero")
	}
}

func TestHomepageBookRankCompleteMasterPendingAndNickname(t *testing.T) {
	v := rankRulesTestRank("0")
	v.MasterRanking = &RankRulesLink{Key: "master", Label: "\u9ad8\u624b\u6392\u884c\u699c", PendingReason: "actual master capability pending"}
	v.Filters[2].URL, v.Filters[2].PendingReason = "", "actual ranking capability pending"
	v.Rows[0].CountURL, v.Rows[0].CountPendingReason = "", "actual publisher capability pending"
	v.Rows[0].NicknamePresentation = &BookListFragment{Template: `<span style="color:#ff0000">{{.Values.nickname}}</span>`, Values: map[string]string{"nickname": v.Rows[0].Nickname}}
	var body bytes.Buffer
	if err := RenderBookRank(&body, v); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\u9ad8\u624b\u6392\u884c\u699c", "actual master capability pending", "actual publisher capability pending", `style="color:#ff0000"`, `aria-disabled="true"`} {
		if !strings.Contains(body.String(), want) {
			t.Fatalf("missing original admitted/pending display: %s", want)
		}
	}
	if strings.Contains(body.String(), `href=""`) || strings.Contains(body.String(), `href="/bbs/marksix/rank.html`) {
		t.Fatal("pending original control became active")
	}
}

func TestHomepageBookRankRejectsMalformedDTOAtomically(t *testing.T) {
	cases := map[string]func(*BookRankView){
		"missing-source-version":  func(v *BookRankView) { v.SourceVersion = "" },
		"missing-currency":        func(v *BookRankView) { v.MoneyName = "" },
		"missing-filter":          func(v *BookRankView) { v.Filters = v.Filters[:5] },
		"selected-active":         func(v *BookRankView) { v.Filters[0].URL = BookRankPath + "?siteid=1000&classid=879&stype=0" },
		"filter-order":            func(v *BookRankView) { v.Filters[1], v.Filters[2] = v.Filters[2], v.Filters[1] },
		"filter-total-leak":       func(v *BookRankView) { v.Filters[1].URL += "&getTotal=7" },
		"unknown-fabricated-rows": func(v *BookRankView) { v.SType = "00" },
		"null-with-rows":          func(v *BookRankView) { v.State = BookRankNullList },
		"duplicate-user":          func(v *BookRankView) { v.Rows[1].UserID = v.Rows[0].UserID },
		"index-overflow":          func(v *BookRankView) { v.Index = math.MaxInt64 },
		"profile-wrong-user": func(v *BookRankView) {
			v.Rows[0].ProfileURL = strings.Replace(v.Rows[0].ProfileURL, "touserid=9", "touserid=10", 1)
		},
		"count-wrong-scope": func(v *BookRankView) {
			v.Rows[0].CountURL = strings.Replace(v.Rows[0].CountURL, "classid=0", "classid=879", 1)
		},
		"count-private-unconfirmed": func(v *BookRankView) { v.Rows[0].CountURL += "&sid=unconfirmed" },
		"pagination-missing":        func(v *BookRankView) { v.PageLinks = v.PageLinks[:1] },
		"pagination-order":          func(v *BookRankView) { v.PageLinks[0], v.PageLinks[1] = v.PageLinks[1], v.PageLinks[0] },
		"pagination-total": func(v *BookRankView) {
			v.PageLinks[0].URL = strings.Replace(v.PageLinks[0].URL, "getTotal=7", "getTotal=8", 1)
		},
		"jump-missing":     func(v *BookRankView) { v.PageJump = nil },
		"jump-wrong-field": func(v *BookRankView) { v.PageJump.Fields[4].Value = "1" },
		"return-missing":   func(v *BookRankView) { v.ReturnLinks = nil },
		"legacy-fragment": func(v *BookRankView) {
			v.DownNavigation = &BookListFragment{Template: `<a href="/wapindex.aspx">old</a>`}
		},
		"nickname-replaces-profile": func(v *BookRankView) {
			v.Rows[0].NicknamePresentation = &BookListFragment{Template: `<a href="/wapindex.html?siteid=1000">wrong</a>`}
		},
		"invalid-custom": func(v *BookRankView) {
			v.CustomLayout = &NativePageLayout{Template: "<html>missing native slots</html>"}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			v := rankRulesTestRank("0")
			change(&v)
			var body bytes.Buffer
			if err := RenderBookRank(&body, v); err == nil || body.Len() != 0 {
				t.Fatalf("invalid DTO rendered or mutated output: err=%v bytes=%d", err, body.Len())
			}
		})
	}
}

// Inspect original keyed money controls and body hidden fields, not shared chrome.
// Decode query keys instead of matching the "sid=" substring inside "classid=".
func rankRulesTestLatestMoneyDocument(text string) error {
	root, err := html.Parse(strings.NewReader(text))
	if err != nil {
		return err
	}
	bodies := 0
	var walk func(*html.Node, bool) error
	walk = func(n *html.Node, inBody bool) error {
		if n.Type == html.ElementNode {
			if nodeAttr(n, "data-native-slot") == "body" {
				bodies++
				inBody = true
			}
			if inBody && nodeClass(n, "title") {
				return errors.New("outdated money body title restored")
			}
			if inBody && n.Data == "a" && nodeAttr(n, "data-link-key") != "" {
				u, err := url.Parse(nodeAttr(n, "href"))
				if err != nil {
					return err
				}
				q, err := url.ParseQuery(u.RawQuery)
				if err != nil {
					return err
				}
				if q.Has("sid") {
					return errors.New("automatic SID query key restored")
				}
			}
			if inBody && n.Data == "input" && nodeAttr(n, "name") == "sid" {
				return errors.New("automatic SID field restored")
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child, inBody); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, false); err != nil {
		return err
	}
	if bodies != 1 {
		return errors.New("money document must retain one protected body")
	}
	return nil
}

func rankRulesTestResponseEndMarker(t *testing.T, text string) {
	t.Helper()
	doc, err := readLayoutDocument([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	footer := doc.slots["footer"]
	if footer == nil || footer.Data != "div" || footer.FirstChild != nil ||
		!nodeClass(footer, "kl-native-footer") || !nodeClass(footer, "kl-native-footer--reference") ||
		nodeAttr(footer, "data-original-response-end") != "true" || explicitlyHidden(footer) ||
		strings.Count(text, `data-original-response-end="true"`) != 1 {
		t.Fatal("Response.End must retain exactly one empty zero-margin protected marker, not showDown content")
	}
}

func TestHomepageMoneyRulesLatestAllControlsAndRewards(t *testing.T) {
	v := rankRulesTestMoney()
	var body bytes.Buffer
	if err := RenderMoneyRules(&body, v); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\u8bba\u575b\u5e01\u83b7\u53d6\u6216\u6d88\u8d39:", "2.\u7ad9\u957f\u8bbe\u7f6e\u9ed8\u8ba4\u89c4\u5219:", "\u53d1\u5e16\u5956\u52b1\u6570:11\u4e2a", "\u56de\u5e16\u5956\u52b1\u6570:12\u4e2a", "\u52a0\u7cbe\u5956\u52b1\u6570:13\u4e2a", "\u7f6e\u9876\u5956\u52b1\u6570:14\u4e2a", "\u63a8\u8350\u5956\u52b1:-15\u4e2a", "\u8bf4\u660e:\u8fd8\u6709\u6bcf\u4e2a\u680f\u76ee\u5c5e\u6027\u8bbe\u7f6e\u53c2\u6570\u53ef\u80fd\u4e0d\u540c\u3002", "(4)<a", "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219", "(5)<a", "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219", "\u8fd4\u56de\u6e90\u6765\u9875"} {
		if !strings.Contains(body.String(), want) {
			t.Fatalf("latest original control/text omitted: %s", want)
		}
	}
	if err := rankRulesTestLatestMoneyDocument(body.String()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body.String(), ".aspx") {
		t.Fatal("legacy target restored")
	}
	t.Run("shared-empty-sid-is-not-module-sid", func(t *testing.T) {
		fixture := `<!doctype html><html><head></head><body><header><a href="/wapindex.html?siteid=1000&amp;sid=">shared chrome</a><input type="hidden" name="sid" value=""></header><main data-native-slot="body"><nav class="breadcrumb"><a href="/wapindex.html?siteid=1000&amp;sid=">shared breadcrumb</a></nav><a data-link-key="return" href="/wapindex.html?siteid=1000&amp;classid=0">module return</a></main></body></html>`
		if err := rankRulesTestLatestMoneyDocument(fixture); err != nil {
			t.Fatalf("shared fallback empty SID misclassified as module SID: %v", err)
		}
	})
	for _, check := range []struct {
		name, markup string
		invalid      bool
	}{
		{"classid-is-not-sid", `<a data-link-key="return" href="/wapindex.html?siteid=1000&amp;classid=0">return</a>`, false},
		{"body-title", `<div class="title">old title</div>`, true},
		{"sid", `<a data-link-key="return" href="/wapindex.html?siteid=1000&amp;sid=wrong">wrong</a>`, true},
		{"empty-sid", `<a data-link-key="return" href="/wapindex.html?siteid=1000&amp;sid=">wrong</a>`, true},
		{"encoded-sid-key", `<a data-link-key="return" href="/wapindex.html?siteid=1000&amp;%73id=wrong">wrong</a>`, true},
		{"sid-field", `<input type="hidden" name="sid" value="wrong">`, true},
	} {
		t.Run(check.name, func(t *testing.T) {
			fixture := `<!doctype html><html><head></head><body><header><div class="title">shared title</div></header><main data-native-slot="body">` + check.markup + `</main></body></html>`
			if err := rankRulesTestLatestMoneyDocument(fixture); (err != nil) != check.invalid {
				t.Fatalf("query/body assertion misclassified %s: %v", check.name, err)
			}
		})
	}
	if strings.Count(body.String(), `data-link-key="`) != 6 {
		t.Fatal("money original purchase/related/return controls incomplete")
	}
}

func TestHomepageMoneyRulesZeroIsRealAndMissingIsRejected(t *testing.T) {
	v := rankRulesTestMoney()
	v.Rewards = &MoneyRulesRewards{}
	var body bytes.Buffer
	if err := RenderMoneyRules(&body, v); err != nil || !strings.Contains(body.String(), ":0\u4e2a") {
		t.Fatalf("real configured zero reward rejected: %v", err)
	}
	cases := map[string]func(*MoneyRulesView){
		"missing-source-version": func(v *MoneyRulesView) { v.SourceVersion = "" },
		"missing-rewards":        func(v *MoneyRulesView) { v.Rewards = nil },
		"missing-currency":       func(v *MoneyRulesView) { v.MoneyName = "" },
		"old-related-group":      func(v *MoneyRulesView) { v.Related = v.Related[:3] },
		"wrong-order":            func(v *MoneyRulesView) { v.Related[2], v.Related[3] = v.Related[3], v.Related[2] },
		"wrong-target":           func(v *MoneyRulesView) { v.Purchase.URL = BookRankPath + "?siteid=1000" },
		"auto-sid":               func(v *MoneyRulesView) { v.Related[0].URL += "&sid=wrong" },
		"different-backurl":      func(v *MoneyRulesView) { v.Return.URL = "/wapindex.html?siteid=1000&classid=879" },
		"wrong-site": func(v *MoneyRulesView) {
			v.Related[0].URL = strings.Replace(v.Related[0].URL, "siteid=1000", "siteid=1001", 1)
		},
		"active-and-pending": func(v *MoneyRulesView) { v.Purchase.PendingReason = "still pending" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			v := rankRulesTestMoney()
			change(&v)
			body.Reset()
			if err := RenderMoneyRules(&body, v); err == nil || body.Len() != 0 {
				t.Fatalf("invalid rules DTO rendered: err=%v bytes=%d", err, body.Len())
			}
		})
	}
}

func TestHomepageRankRulesEscapingAndOriginalCustomBranch(t *testing.T) {
	const custom = `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}</head><body class="kl-native kl-native-reference"><div data-custom="rank-rules">{{template "native-header" .Layout}}{{template "native-page-body" .Page}}{{template "native-footer" .Layout}}</div></body></html>`
	rank := rankRulesTestRank("2")
	rank.Rows[0].Nickname, rank.MoneyName = "<script>nickname</script>", "<img src=x onerror=1>"
	var body bytes.Buffer
	if err := RenderBookRank(&body, rank); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body.String(), "<script>nickname") || strings.Contains(body.String(), "<img src=x") || !strings.Contains(body.String(), "&lt;script&gt;nickname") {
		t.Fatal("dynamic nickname or currency escaped incorrectly")
	}
	rank = rankRulesTestRank("2")
	rank.CustomLayout, rank.SourceMessage = &NativePageLayout{Template: custom}, "original source diagnostic"
	body.Reset()
	if err := RenderBookRank(&body, rank); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), `data-custom="rank-rules"`) || strings.Contains(body.String(), `data-link-key="parent"`) || strings.Contains(body.String(), "original source diagnostic") || !strings.Contains(body.String(), `data-original-response-end="true"`) {
		t.Fatal("original custom list branch emitted default return/error/showDown tail")
	}
	rankRulesTestResponseEndMarker(t, body.String())
	money := rankRulesTestMoney()
	money.CustomLayout = &NativePageLayout{Template: custom}
	body.Reset()
	if err := RenderMoneyRules(&body, money); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), `data-custom="rank-rules"`) || !strings.Contains(body.String(), `data-link-key="return"`) || !strings.Contains(body.String(), `data-original-response-end="true"`) {
		t.Fatal("latest custom rules branch lost return or appended original skipped showDown")
	}
	rankRulesTestResponseEndMarker(t, body.String())
	for attempt := 0; attempt < 3; attempt++ {
		body.Reset()
		if err := RenderBookRank(&body, rank); err != nil {
			t.Fatal(err)
		}
		rankRulesTestResponseEndMarker(t, body.String())
		body.Reset()
		if err := RenderMoneyRules(&body, money); err != nil {
			t.Fatal(err)
		}
		rankRulesTestResponseEndMarker(t, body.String())
	}
	for _, class := range []string{"kl-native-header", "kl-native-main", "kl-native-footer", "kl-native-search"} {
		t.Run("duplicate-protected-"+class, func(t *testing.T) {
			invalid := strings.Replace(custom, `<div data-custom="rank-rules">`, `<div class="`+class+`"></div><div data-custom="rank-rules">`, 1)
			badRank, badMoney := rankRulesTestRank("2"), rankRulesTestMoney()
			badRank.CustomLayout, badMoney.CustomLayout = &NativePageLayout{Template: invalid}, &NativePageLayout{Template: invalid}
			body.Reset()
			if err := RenderBookRank(&body, badRank); err == nil || body.Len() != 0 {
				t.Fatal("duplicate protected ranking class rendered")
			}
			body.Reset()
			if err := RenderMoneyRules(&body, badMoney); err == nil || body.Len() != 0 {
				t.Fatal("duplicate protected money class rendered")
			}
		})
	}
}

func TestHomepageRankRulesExplicitTEXTVariantAndOriginalTailPositions(t *testing.T) {
	vs := &BookListFragment{Template: `<a href="/wapindex.html?siteid=1000&amp;ver=2">actual-GetVS</a>`}
	rank := rankRulesTestRank("0")
	rank.SourceVersion, rank.TextAlignment, rank.VersionSwitch = "1", "center", vs
	rank.TextTopLinks = append([]RankRulesLink(nil), rank.PageLinks...)
	rank.SourceMessage = "actual-rank-ERROR"
	var body bytes.Buffer
	if err := RenderBookRank(&body, rank); err != nil {
		t.Fatal(err)
	}
	text := body.String()
	for _, want := range []string{`<p align="center">`, "\u4f1a\u5458\u6392\u884c\u699c<br/>\u6309", ".<a", "------------<br/>", "title=\"\u8f93\u5165\u9875\u7801\"", `maxlength="8"`, `form="book-rank-text-go"`, `id="book-rank-text-go"`, "actual-GetVS", "actual-rank-ERROR"} {
		if !strings.Contains(text, want) {
			t.Fatalf("TEXT ranking original structure/control omitted: %s", want)
		}
	}
	if strings.Contains(text, `class="line1"`) || strings.Contains(text, `class="showpage"`) || strings.Count(text, `data-link-key="next"`) != 2 {
		t.Fatal("TEXT ranking silently reused modern rows/pager or omitted linkTOP")
	}
	start := strings.Index(text, `<p align="center">`)
	end := -1
	if start >= 0 {
		end = start + strings.Index(text[start:], "</p>")
	}
	if start < 0 || end <= start || strings.Contains(text[start:end], "<form") || strings.Index(text, "actual-GetVS") > end || strings.Index(text, "actual-rank-ERROR") < end {
		t.Fatal("TEXT p/GetVS/error positions or detached GET form are inconsistent")
	}
	if strings.Index(text, `data-link-key="next"`) > strings.Index(text, "TOP3.") {
		t.Fatal("TEXT linkTOP must precede rows")
	}
	money := rankRulesTestMoney()
	money.SourceVersion, money.VersionSwitch, money.SourceMessage = "1", vs, "actual-money-ERROR"
	body.Reset()
	if err := RenderMoneyRules(&body, money); err != nil {
		t.Fatal(err)
	}
	text = body.String()
	for _, want := range []string{"<p>actual-money-ERROR<b>", "----------<br/>", "(4)<a", "(5)<a", "actual-GetVS"} {
		if !strings.Contains(text, want) {
			t.Fatalf("TEXT rules original branch omitted: %s", want)
		}
	}
	if strings.Contains(text, `class="subtitle"`) || strings.Contains(text, `class="btBox"`) || strings.Index(text, "actual-GetVS") > strings.Index(text, "</p>") {
		t.Fatal("TEXT rules reused modern wrappers or moved GetVS past p")
	}
	for _, family := range []string{"rank", "money"} {
		for _, invalid := range []string{"missing-GetVS", "modern-custom", "block-GetVS"} {
			body.Reset()
			if family == "rank" {
				v := rank
				if invalid == "missing-GetVS" {
					v.VersionSwitch = nil
				} else if invalid == "modern-custom" {
					v.CustomLayout = &NativePageLayout{Template: "not a TEXT branch"}
				} else {
					v.VersionSwitch = &BookListFragment{Template: "<div>block</div>"}
				}
				if err := RenderBookRank(&body, v); err == nil || body.Len() != 0 {
					t.Fatal("invalid TEXT ranking DTO rendered")
				}
			} else {
				v := money
				if invalid == "missing-GetVS" {
					v.VersionSwitch = nil
				} else if invalid == "modern-custom" {
					v.CustomLayout = &NativePageLayout{Template: "not a TEXT branch"}
				} else {
					v.VersionSwitch = &BookListFragment{Template: "<div>block</div>"}
				}
				if err := RenderMoneyRules(&body, v); err == nil || body.Len() != 0 {
					t.Fatal("invalid TEXT rules DTO rendered")
				}
			}
		}
	}
}

type rankRulesTestService struct {
	rank    BookRankResult
	money   MoneyRulesResult
	err     error
	calls   int
	request *http.Request
}

func (s *rankRulesTestService) LoadBookRankPage(_ context.Context, request *http.Request) (BookRankResult, error) {
	s.calls++
	s.request = request
	return s.rank, s.err
}

func (s *rankRulesTestService) LoadMoneyRulesPage(_ context.Context, request *http.Request) (MoneyRulesResult, error) {
	s.calls++
	s.request = request
	return s.money, s.err
}

func rankRulesTestSeed(r *gin.Engine) {
	r.GET(StylesheetPath, frontendStylesheet)
	r.GET(HeaderInteractionScriptPath, frontendHeaderInteraction)
	r.GET(LoginLogoPath, frontendLoginLogo)
	r.GET(LoginBackgroundPath, frontendLoginBackground)
}

func rankRulesTestRoutes(r *gin.Engine) []string {
	var out []string
	for _, route := range r.Routes() {
		out = append(out, fmt.Sprintf("%s %s %x", route.Method, route.Path, reflect.ValueOf(route.HandlerFunc).Pointer()))
	}
	return out
}

func TestHomepageRankRulesRegistrarsDependencyAndStrictness(t *testing.T) {
	s := &rankRulesTestService{}
	rank, err := NewBookRankFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	money, err := NewMoneyRulesFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := rank.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Routes()) != 5 || s.calls != 0 {
		t.Fatal("standalone registration invoked service or changed asset count")
	}
	if err := money.RegisterNativeRoutesWithSharedAssets(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Routes()) != 6 || s.calls != 0 {
		t.Fatal("shared registration added assets or invoked service")
	}
	before := rankRulesTestRoutes(r)
	if err := money.RegisterNativeRoutes(r); err == nil || !reflect.DeepEqual(before, rankRulesTestRoutes(r)) {
		t.Fatal("old standalone strict duplicate behavior changed")
	}
	if err := rank.RegisterNativeRoutesWithSharedAssets(r); err == nil || !reflect.DeepEqual(before, rankRulesTestRoutes(r)) {
		t.Fatal("repeated family was not atomically refused")
	}
	fresh := gin.New()
	if err := rank.RegisterNativeRoutesWithSharedAssets(fresh); err == nil || len(fresh.Routes()) != 0 {
		t.Fatal("shared entry silently fell back")
	}
	foreign := gin.New()
	foreign.GET(StylesheetPath, func(*gin.Context) {})
	foreign.GET(HeaderInteractionScriptPath, frontendHeaderInteraction)
	foreign.GET(LoginLogoPath, frontendLoginLogo)
	foreign.GET(LoginBackgroundPath, frontendLoginBackground)
	before = rankRulesTestRoutes(foreign)
	if err := money.RegisterNativeRoutesWithSharedAssets(foreign); err == nil || !reflect.DeepEqual(before, rankRulesTestRoutes(foreign)) {
		t.Fatal("foreign shared asset owner was accepted")
	}
}

func TestHomepageRankRulesGinDelegatesExactRequestAndReadOnlyMethod(t *testing.T) {
	s := &rankRulesTestService{rank: BookRankResult{Status: 200, View: rankRulesTestRank("0")}, money: MoneyRulesResult{Status: 200, View: rankRulesTestMoney()}}
	rank, _ := NewBookRankFrontend(s)
	money, _ := NewMoneyRulesFrontend(s)
	r := gin.New()
	rankRulesTestSeed(r)
	if err := rank.RegisterNativeRoutesWithSharedAssets(r); err != nil {
		t.Fatal(err)
	}
	if err := money.RegisterNativeRoutesWithSharedAssets(r); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{BookRankPath, MoneyRulesPath} {
		request := httptest.NewRequest(http.MethodGet, path+"?siteid=1000&stype=00&getTotal=0&page=0", nil)
		response := httptest.NewRecorder()
		r.ServeHTTP(response, request)
		if response.Code != 200 || s.request != request || s.request.URL.RawQuery != "siteid=1000&stype=00&getTotal=0&page=0" {
			t.Fatal("native handler reconstructed or normalized the actual service request")
		}
		calls := s.calls
		response = httptest.NewRecorder()
		r.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, nil))
		if response.Code != 404 || s.calls != calls {
			t.Fatal("read-only original GET form was promoted to mutation POST")
		}
	}
}

func TestHomepageRankRulesGinActualOutcomeRedirectErrorAndCookieAtomicity(t *testing.T) {
	for _, family := range []string{"rank", "money"} {
		for _, branch := range []string{"ready", "denied", "redirect", "nonzero-redirect", "bad-status", "service-error", "invalid-cookie"} {
			t.Run(family+"/"+branch, func(t *testing.T) {
				s := &rankRulesTestService{rank: BookRankResult{Status: 200, View: rankRulesTestRank("0")}, money: MoneyRulesResult{Status: 200, View: rankRulesTestMoney()}}
				want := 200
				if branch == "denied" {
					want = 403
					s.rank = BookRankResult{Status: 403, View: BookRankView{PageContext: PageContext{SiteID: "1000", Lang: "0"}, Outcome: RankRulesDenied, Message: "actual denial"}}
					s.money = MoneyRulesResult{Status: 403, View: MoneyRulesView{PageContext: PageContext{SiteID: "1000", Lang: "0"}, Outcome: RankRulesDenied, Message: "actual denial"}}
				} else if branch == "redirect" || branch == "nonzero-redirect" {
					want = 302
					s.rank.Status, s.rank.RedirectURL = 302, "/waplogin.html?siteid=1000"
					s.money.Status, s.money.RedirectURL = 302, "/waplogin.html?siteid=1000"
					if branch == "redirect" {
						s.rank.View, s.money.View = BookRankView{}, MoneyRulesView{}
					} else {
						want = 503
					}
				} else if branch == "bad-status" {
					want, s.rank.Status, s.money.Status = 503, 400, 400
				} else if branch == "service-error" {
					want, s.err = 503, errors.New("actual dependency failure")
				} else if branch == "invalid-cookie" {
					want = 503
					s.rank.SetCookies, s.money.SetCookies = []string{"bad\r\ncookie"}, []string{"bad\r\ncookie"}
				}
				r := gin.New()
				rankRulesTestSeed(r)
				path := BookRankPath
				if family == "rank" {
					f, _ := NewBookRankFrontend(s)
					if err := f.RegisterNativeRoutesWithSharedAssets(r); err != nil {
						t.Fatal(err)
					}
				} else {
					path = MoneyRulesPath
					f, _ := NewMoneyRulesFrontend(s)
					if err := f.RegisterNativeRoutesWithSharedAssets(r); err != nil {
						t.Fatal(err)
					}
				}
				response := httptest.NewRecorder()
				r.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path+"?siteid=1000", nil))
				if response.Code != want || s.calls != 1 {
					t.Fatalf("actual outcome was substituted: code=%d calls=%d want=%d", response.Code, s.calls, want)
				}
				if branch == "invalid-cookie" && len(response.Header().Values("Set-Cookie")) != 0 {
					t.Fatal("rejected cookie was partially committed")
				}
				if branch == "denied" && strings.Contains(response.Body.String(), "member-9") {
					t.Fatal("denied page leaked ready rows")
				}
			})
		}
	}
}

func TestHomepageRankRulesNilAndTypedNilServices(t *testing.T) {
	var typedNil *rankRulesTestService
	if _, err := NewBookRankFrontend(typedNil); err == nil {
		t.Fatal("typed nil ranking service accepted")
	}
	if _, err := NewMoneyRulesFrontend(typedNil); err == nil {
		t.Fatal("typed nil rules service accepted")
	}
	var rank *BookRankFrontend
	var money *MoneyRulesFrontend
	for _, register := range []func(*gin.Engine) error{rank.RegisterNativeRoutes, rank.RegisterNativeRoutesWithSharedAssets, money.RegisterNativeRoutes, money.RegisterNativeRoutesWithSharedAssets, (&BookRankFrontend{service: typedNil}).RegisterNativeRoutesWithSharedAssets, (&MoneyRulesFrontend{service: typedNil}).RegisterNativeRoutesWithSharedAssets} {
		r := gin.New()
		if err := register(r); err == nil || len(r.Routes()) != 0 {
			t.Fatal("nil frontend/service mutated engine")
		}
	}
	s := &rankRulesTestService{}
	rank, _ = NewBookRankFrontend(s)
	money, _ = NewMoneyRulesFrontend(s)
	if rank.RegisterNativeRoutesWithSharedAssets(nil) == nil || money.RegisterNativeRoutesWithSharedAssets(nil) == nil {
		t.Fatal("nil engine accepted")
	}
}
