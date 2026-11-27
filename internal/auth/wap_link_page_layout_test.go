package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func latestLinkLayoutItem() *WAPLinkLatestLayoutItem {
	x := legacy.TextFromString
	return &WAPLinkLatestLayoutItem{Title: x("title"), Content: x("body"), BookRe: x("3"), BookClick: x("7"), ClassName: x("class"), ClassNameURL: x("/class"), Time: x("2026-11-26 03:04:05"), Num: x("1."), ImageURL: x("/a.jpg"), LinkURL: x("/link")}
}

func latestLinkLayoutSteps(t *testing.T) WAPLinkPageLayoutSteps {
	t.Helper()
	date := func(value legacy.Text) (legacy.CLRDateTimeValue, error) {
		if value == nil {
			return legacy.CLRDateTimeValue{}, legacy.ErrCLRNullString
		}
		v, err := time.Parse("2006-01-02 15:04:05", value.String())
		if err != nil {
			return legacy.CLRDateTimeValue{}, err
		}
		return legacy.CLRBusinessDateTime(v, 0)
	}
	return WAPLinkPageLayoutSteps{IsNumeric: legacy.CLRIsNumericZhCN, IndexOf: latestLinkLayoutIndex, ParseDate: date, Now: func() (legacy.CLRDateTimeValue, error) { return date(legacy.TextFromString("2026-11-26 03:04:06")) }}
}

func latestLinkLayoutIndex(a, b legacy.Text) (int, error) {
	for i := 0; i+len(b) <= len(a); i++ {
		if slices.Equal(a[i:i+len(b)], b) {
			return i, nil
		}
	}
	return -1, nil
}

func latestLinkLayoutRender(t *testing.T, item *WAPLinkLatestLayoutItem, kind string) (legacy.Text, error) {
	t.Helper()
	p := latestLinkLayoutSteps(t)
	p.IndexOf = latestLinkLayoutIndex
	return RenderWAPLinkPageLayout([]*WAPLinkLatestLayoutItem{item}, legacy.TextFromString(kind), &WAPWMLContext{Ver: legacy.TextFromString("2"), Parameter2: legacy.TextFromString("A"), Width: legacy.TextFromString("0")}, legacy.TextFromString("link"), p)
}

func TestWAPLinkPageLayoutRealBranches(t *testing.T) {
	for _, tc := range []struct{ kind, part string }{
		{"0", `<div class="line1"><a href="/link">title</a> </div>`},
		{"1", `[<a href="/class">class</a>]`}, {"2", `<span class="right">11-26</span>`}, {"3", `<span class="left_time">11-26</span>`}, {"4", `<span class="left_num">1.</span>`},
		{"5", `此模块不存在布局 5 的效果`}, {"6*0*0", `width="130"  alt="title"`}, {"7*0*0", `class="thistime">发布时间:2026-11-26`},
		{"8*120*50", `.sliderA{width:120px;}`}, {"9*120*50", `overflow:hidden;height:50;width:100%`}, {"10*121*50", `.numline{ position:absolute; right:55px;`},
		{"11", `</ul></ul></div>`}, {"12", `KL_list12_thistime`}, {"13", `KL_list13_thistime`}, {"14", `layout_bbsre">3`}, {"15", `layout_bbsht">7`}, {"16", `news-list `}, {"1000", `getgood('art0','/article/ajax.aspx?type=good&id=0')`},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			out, err := latestLinkLayoutRender(t, latestLinkLayoutItem(), tc.kind)
			if err != nil || !strings.Contains(out.String(), tc.part) {
				t.Fatal(out.String(), err)
			}
		})
	}
}

func TestWAPLinkPageLayoutUTF16MutationAndErrors(t *testing.T) {
	x := legacy.TextFromString
	i := latestLinkLayoutItem()
	i.Title = append(x(strings.Repeat("a", 15)), 0xd83d, 0xde42)
	out, err := latestLinkLayoutRender(t, i, "4")
	if err != nil || !slices.Contains(out, uint16(0xd83d)) || slices.Contains(out, uint16(0xde42)) {
		t.Fatal("title cut lost UTF16 semantics", out, err)
	}
	i = latestLinkLayoutItem()
	i.Content = x(strings.Repeat("x", 45))
	i.ImageURL = x("no-dot")
	if _, err := latestLinkLayoutRender(t, i, "7"); err != nil || i.Content.String() != strings.Repeat("x", 45)+"..." || i.ContentLen.String() != "45" || i.Time.String() != "2026-11-26" || i.ImageURL.String() != "/NetImages/null.gif" {
		t.Fatal(i, err)
	}
	i = latestLinkLayoutItem()
	i.ImageURL = x("")
	if out, err := latestLinkLayoutRender(t, i, "12"); err != nil || strings.Contains(out.String(), "<img") || i.ImageURL.String() != "" {
		t.Fatal(out.String(), i, err)
	}
	i = latestLinkLayoutItem()
	i.ImageURL = nil
	if _, err := latestLinkLayoutRender(t, i, "8"); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	p := latestLinkLayoutSteps(t)
	p.IndexOf = latestLinkLayoutIndex
	if _, err := RenderWAPLinkPageLayout(nil, x("10"), &WAPWMLContext{Ver: x("2")}, x("link"), p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("layout10 nil count changed", err)
	}
	if out, err := RenderWAPLinkPageLayout(nil, x("8"), &WAPWMLContext{Ver: x("2")}, x("link"), p); err != nil || !strings.Contains(out.String(), "{width:320px;}") {
		t.Fatal(out.String(), err)
	}
	if _, err := RenderWAPLinkPageLayout(nil, nil, nil, x("link"), p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPLinkPageLayoutImageMacroAndWML(t *testing.T) {
	x := legacy.TextFromString
	p := latestLinkLayoutSteps(t)
	p.IndexOf = latestLinkLayoutIndex
	i := latestLinkLayoutItem()
	i.ImageURL = x("[getwml=42]")
	calls := 0
	p.GetWMLContent = func(ver, id, sid, site legacy.Text) (legacy.Text, error) {
		calls++
		if ver.String() != "2" || id.String() != "42" || sid.String() != "s" || site.String() != "1000" {
			t.Fatal(ver, id, sid, site)
		}
		return x("/macro.jpg"), nil
	}
	if _, err := RenderWAPLinkPageLayout([]*WAPLinkLatestLayoutItem{i}, x("6"), &WAPWMLContext{Ver: x("2"), SID: x("s"), SiteID: x("1000")}, x("link"), p); err != nil || calls != 1 || i.ImageURL.String() != "/macro.jpg" {
		t.Fatal(i, calls, err)
	}
	for _, kind := range []string{"6", "7", "8", "9", "10", "11", "12", "13"} {
		i := latestLinkLayoutItem()
		i.ImageURL = x("")
		out, err := RenderWAPLinkPageLayout([]*WAPLinkLatestLayoutItem{i}, x(kind), &WAPWMLContext{Ver: x("1")}, x("link"), p)
		if err != nil || strings.Contains(out.String(), "null.gif") || !strings.Contains(out.String(), `src=""`) {
			t.Fatal(kind, out.String(), err)
		}
		if (kind == "8" || kind == "9" || kind == "10" || kind == "11") && !strings.HasPrefix(out.String(), "<br/>") {
			t.Fatal(kind, out.String())
		}
	}
}

func TestWAPLinkPageLayout100TemplateAndJSON(t *testing.T) {
	x := legacy.TextFromString
	i := latestLinkLayoutItem()
	i.Title = x("<b>T</b>[b]U[/b]")
	i.Content = x("[span=x]yes[/span]hello")
	i.ImageURL = x("/a.jpg|")
	out, err := latestLinkLayoutRender(t, i, "100*pre[forlist]{mod=2}|{id}|{title2}|{content2=4}|{time1}|{time4}|{span=x}|{author}|{imageurl}[/forlist]post")
	if err != nil || out.String() != "pre0|0|TU|[spa...|11-26|1秒前|yes||/a.jpgpost" || i.ImageURL.String() != "/a.jpg" || i.Keywords == nil || i.Descriptions == nil {
		t.Fatal(out.String(), i, err)
	}
	i = latestLinkLayoutItem()
	if out, err := latestLinkLayoutRender(t, i, "100*{mod=0}/{mod=2}"); err != nil || out.String() != "{mod格式错误}/{mod格式错误}" {
		t.Fatal(out.String(), err)
	}
	i = latestLinkLayoutItem()
	if out, err := latestLinkLayoutRender(t, i, "100*{mod=2}/{mod=0}"); err != nil || out.String() != "0/{mod格式错误}" {
		t.Fatal("catch lost earlier substitutions", out.String(), err)
	}
	i = latestLinkLayoutItem()
	i.Time = x("bad")
	if _, err := latestLinkLayoutRender(t, i, "100*literal"); err == nil {
		t.Fatal("dates must parse even when tokens absent")
	}
	i = latestLinkLayoutItem()
	i.Title = x("$&")
	out, err = latestLinkLayoutRender(t, i, "100*[forlist]{title}[/forlist]")
	if err != nil || out.String() != "[forlist]{title}[/forlist]" {
		t.Fatal("forlist replacement expansion", out.String(), err)
	}
	i = latestLinkLayoutItem()
	i.Title = legacy.Text{'<', '\n', 0xd800}
	out, err = latestLinkLayoutRender(t, i, "100*json")
	if err != nil || !strings.HasPrefix(out.String(), `[{"keywords":null,"descriptions":null`) || !slices.Contains(out, uint16(0xd800)) || !strings.Contains(out.String(), `"id":0}]`) {
		t.Fatal(out, err)
	}
	if out, err := RenderWAPLinkPageLayout(nil, x("100*json"), nil, x("link"), WAPLinkPageLayoutSteps{}); err != nil || out.String() != "null" {
		t.Fatal(out, err)
	}
}

func TestWAPLinkPageLayoutReplacementExpansion(t *testing.T) {
	x := legacy.TextFromString
	got := linkLayoutReplaceFirst(x("XabY"), `(a)(b)`, x("$$/$&/$1/${2}/$`/$'/$+/$_/$99"))
	if got.String() != "X$/ab/a/b/X/Y/b/XabY/$99Y" {
		t.Fatal(got.String())
	}
	got = linkLayoutReplaceFirst(legacy.Text{'X', 0xd800, 'Y'}, `X(.)Y`, legacy.Text{'$', '1'})
	if !slices.Equal(got, legacy.Text{0xd800}) {
		t.Fatal("replacement altered isolated UTF16 surrogate", got)
	}
}

func TestWAPLinkPageLayoutNativeArticleCapability(t *testing.T) {
	x := legacy.TextFromString
	items := []*WAPLinkLatestLayoutItem{latestLinkLayoutItem()}
	p := latestLinkLayoutSteps(t)
	for _, path := range []legacy.Text{nil, x(""), x("/article/ajax.aspx"), x("/article/AJAX.ASPX"), x("//host/action"), x("/article/good?type=x"), x("/article/%61spx"), x("/article/good'")} {
		out, err := RenderWAPLinkPageLayoutNative(items, x("1000"), nil, x("link"), WAPLinkPageLayoutNativePaths{ArticleGoodAction: path}, p)
		if len(out) != 0 || !errors.Is(err, ErrWAPLinkPending) {
			t.Fatal("unsafe or absent native action accepted", path, out, err)
		}
	}
	out, err := RenderWAPLinkPageLayoutNative(items, x("1000"), nil, x("link"), WAPLinkPageLayoutNativePaths{ArticleGoodAction: x("/article/good.html")}, p)
	if err != nil || strings.Contains(strings.ToLower(out.String()), ".aspx") || !strings.Contains(out.String(), "getgood('art0','/article/good.html?type=good&id=0')") || !strings.Contains(out.String(), "myajax('GET',gourl,messageid)") {
		t.Fatal(out.String(), err)
	}
	// Capability selection must not overwrite the old default or prune case1000.
	out, err = RenderWAPLinkPageLayout(items, x("1000"), nil, x("link"), p)
	if err != nil || !strings.Contains(out.String(), "/article/ajax.aspx?type=good&id=0") {
		t.Fatal(out.String(), err)
	}
	out, err = RenderWAPLinkPageLayoutNative(items, x("14"), nil, x("link"), WAPLinkPageLayoutNativePaths{}, p)
	if err != nil || !strings.Contains(out.String(), "layout_bbsre") {
		t.Fatal("unrelated branch demanded article capability", out, err)
	}
}
