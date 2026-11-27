package auth

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// SOURCE-derived from new-ubb-20261108/WapTool.cs:6095-6154, not a native oracle.
// Helpers serialize literals only; raw/clamped/adjacent numbers are explicit.
func referenceContentSourceJoin(parts ...legacy.Text) legacy.Text {
	out := legacy.Text{}
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

func referenceContentSourceLoad(total, size, page string, url legacy.Text) legacy.Text {
	t := legacy.TextFromString
	return referenceContentSourceJoin(t(`<div class="btBox"><div class="bt1"><a id="KL_loadmore" href="javascript:;" onclick="KL_show_next('`),
		t(total+`','`+size+`','`+page+`','`), url,
		t(`','vpage')"><span id="KL_show_loadimg" ></span> <span id="KL_show_tip">`+"\u52a0\u8f7d\u66f4\u591a("+page+"/"+total+`)</span></a></div></div><script src="/NetCSS/KL_common.js" language="javascript"></script>`))
}

func referenceContentSourceLinks(page, next, prev string, url legacy.Text) legacy.Text {
	t := legacy.TextFromString
	return referenceContentSourceJoin(t(`<a class="urlbtn" href="`), url, t(`&amp;vpage=`+next+`">`+"\u4e0b\u9875"+`</a> &nbsp;&nbsp;&nbsp;`),
		t(`<a class="urlbtn" href="`), url, t(`&amp;vpage=`+prev+`">`+"\u4e0a\u9875"+`</a> &nbsp;&nbsp;&nbsp;`),
		t(`<a class="urlbtn" href="`), url, t(`&amp;view=all&amp;vpage=`+page+`">`+"\u5168\u90e8"+`</a> &nbsp;&nbsp;&nbsp;`),
		t(`<a class="urlbtn" href="`), url, t(`&amp;viewleave=`+page+`&amp;vpage=`+page+`">`+"\u4f59\u4e0b"+`</a> &nbsp;&nbsp;&nbsp;`))
}

func referenceContentSourceField(name, value legacy.Text) legacy.Text {
	t := legacy.TextFromString
	return referenceContentSourceJoin(t(`<input type="hidden" name="`), name, t(`" value="`), value, t(`" />`))
}

func referenceContentSourceForm(page string, action, fields legacy.Text) legacy.Text {
	t := legacy.TextFromString
	return referenceContentSourceJoin(t(`<form name="go" method="get" action="`), action,
		t(`"><input type="text" name="vpage" value="`+page+`" style="width:30px" data-role="none"/>`), fields,
		t(` &nbsp;<input type="submit" name="go" value="`+"\u7ffb\u9875"+`" data-role="none"/></form>`))
}

func referenceContentSourceWML(page string, url legacy.Text) legacy.Text {
	t := legacy.TextFromString
	return referenceContentSourceJoin(t(`<input title="`+"\u8f93\u5165\u9875\u7801"+`" name="page" format="*N" size="3" maxlength="8" value="`+page+`"/><anchor><go href="`), url,
		t(`" method="get" accept-charset="utf-8"><postfield name="vpage" value="$(page)"/></go>GO</anchor><br/>`))
}

func referenceContentSourceAssert(t *testing.T, version, lang legacy.Text, total, size, page int64, url, want legacy.Text) {
	t.Helper()
	got, err := WAPReferenceGetPageContentLink(version, lang, total, size, page, url)
	if err != nil || got == nil || !slices.Equal(got, want) {
		t.Fatalf("SOURCE UTF16 differs: got=%v want=%v error=%v", got, want, err)
	}
}

func TestWAPReferenceContentPaginationSourceThresholds(t *testing.T) {
	txt := legacy.TextFromString
	versions := []struct {
		name string
		text legacy.Text
		wml  bool
	}{
		{"nil", nil, false}, {"empty", txt(""), false}, {"wml", txt("1"), true},
		{"html2", txt("2"), false}, {"html3", txt("3"), false}, {"not_trimmed", txt(" 1 "), false},
		{"not_numeric", txt("01"), false}, {"surrogate", legacy.Text{0xd800}, false},
	}
	counts := []struct {
		total int64
		load  bool
	}{
		{math.MinInt64, false}, {-1, false}, {0, false}, {1, false}, {2, true}, {3, true},
	}
	for _, version := range versions {
		for _, count := range counts {
			t.Run(fmt.Sprintf("%s/total%d", version.name, count.total), func(t *testing.T) {
				want := txt("")
				if count.load && !version.wml {
					want = referenceContentSourceLoad(fmt.Sprint(count.total), "-7", "99", txt("no query required'\""))
				}
				referenceContentSourceAssert(t, version.text, nil, count.total, -7, 99, txt("no query required'\""), want)
			})
		}
	}
}

func TestWAPReferenceContentPaginationSourceFullShapes(t *testing.T) {
	txt := legacy.TextFromString
	url := txt("/bbs-323.html?lpage=1&amp;sid=RAW")
	fields := referenceContentSourceJoin(referenceContentSourceField(txt("lpage"), txt("1")), referenceContentSourceField(txt("sid"), txt("RAW")))
	links := referenceContentSourceLinks("2", "3", "1", url)
	html := referenceContentSourceJoin(referenceContentSourceLoad("4", "10000", "2", url), txt(`<div class="showpage">`), links,
		referenceContentSourceForm("2", txt("/bbs-323.html"), fields), txt(`</div>`))
	wml := referenceContentSourceJoin(links, referenceContentSourceWML("2", url))
	for _, version := range []legacy.Text{nil, txt(""), txt("2"), txt("3"), txt("5")} {
		referenceContentSourceAssert(t, version, txt("ignored"), 4, 10000, 2, url, html)
	}
	referenceContentSourceAssert(t, txt("1"), nil, 4, 10000, 2, url, wml)
}

func TestWAPReferenceContentPaginationSourceRawBeforeClamp(t *testing.T) {
	txt := legacy.TextFromString
	url := txt("/v?a=b")
	fields := referenceContentSourceField(txt("a"), txt("b"))
	cases := []struct {
		name                               string
		total, page                        int64
		rawTotal, raw, current, next, prev string
	}{
		{"below", 4, -3, "4", "-3", "1", "2", "0"},
		{"zero", 4, 0, "4", "0", "1", "2", "0"},
		{"first", 4, 1, "4", "1", "1", "2", "0"},
		{"last", 4, 4, "4", "4", "4", "5", "3"},
		{"above", 4, 99, "4", "99", "4", "5", "3"},
		{"minimum", 4, math.MinInt64, "4", "-9223372036854775808", "1", "2", "0"},
		{"maximum_clamped", 4, math.MaxInt64, "4", "9223372036854775807", "4", "5", "3"},
		{"unchecked_next", math.MaxInt64, math.MaxInt64, "9223372036854775807", "9223372036854775807", "9223372036854775807", "-9223372036854775808", "9223372036854775806"},
	}
	for _, c := range cases {
		for _, wml := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/wml%t", c.name, wml), func(t *testing.T) {
				version := txt("2")
				links := referenceContentSourceLinks(c.current, c.next, c.prev, url)
				want := referenceContentSourceJoin(referenceContentSourceLoad(c.rawTotal, "0", c.raw, url), txt(`<div class="showpage">`), links,
					referenceContentSourceForm(c.current, txt("/v"), fields), txt(`</div>`))
				if wml {
					version = txt("1")
					want = referenceContentSourceJoin(links, referenceContentSourceWML(c.current, url))
				}
				referenceContentSourceAssert(t, version, nil, c.total, 0, c.page, url, want)
			})
		}
	}
}

func TestWAPReferenceContentPaginationSourceSplitShapes(t *testing.T) {
	txt := legacy.TextFromString
	cases := []struct {
		name, url, action string
		fields            [][2]string
	}{
		{"multiple_question", "/v?a=1?b=2", "/v", [][2]string{{"a", "1"}}},
		{"multiple_equals", "/v?a=1=2", "/v", [][2]string{{"a", "1"}}},
		{"duplicates", "/v?a=1&a=2", "/v", [][2]string{{"a", "1"}, {"a", "2"}}},
		{"empty_names_values", "?=&a=", "", [][2]string{{"", ""}, {"a", ""}}},
		{"html_amp", "/v?a=1&amp;b=2", "/v", [][2]string{{"a", "1"}, {"b", "2"}}},
		{"case_sensitive_amp", "/v?a=1&AMP;b=2", "/v", [][2]string{{"a", "1"}, {"AMP;b", "2"}}},
		{"encoded_not_decoded", "/v?a=%26%3D+%D6%D0", "/v", [][2]string{{"a", "%26%3D+%D6%D0"}}},
		{"quotes_not_escaped", "/v'\"?n'\"=v'\"", "/v'\"", [][2]string{{"n'\"", "v'\""}}},
		{"fragment_not_parsed", "/v?a=1#f", "/v", [][2]string{{"a", "1#f"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			url := txt(c.url)
			fields := legacy.Text{}
			for _, f := range c.fields {
				fields = referenceContentSourceJoin(fields, referenceContentSourceField(txt(f[0]), txt(f[1])))
			}
			want := referenceContentSourceJoin(referenceContentSourceLoad("4", "100", "1", url), txt(`<div class="showpage">`),
				referenceContentSourceLinks("1", "2", "0", url), referenceContentSourceForm("1", txt(c.action), fields), txt(`</div>`))
			referenceContentSourceAssert(t, txt("2"), nil, 4, 100, 1, url, want)
		})
	}
}

func TestWAPReferenceContentPaginationSourceReachedErrors(t *testing.T) {
	txt := legacy.TextFromString
	cases := []struct {
		name string
		url  legacy.Text
		null bool
	}{
		{"null", nil, true}, {"empty", txt(""), false}, {"no_question", txt("/v"), false},
		{"empty_query", txt("/v?"), false}, {"bare_parameter", txt("/v?a"), false},
		{"later_bare", txt("/v?a=1&b"), false}, {"trailing_amp", txt("/v?a=1&"), false},
		{"leading_amp", txt("/v?&a=1"), false}, {"double_amp", txt("/v?a=1&&b=2"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := WAPReferenceGetPageContentLink(txt("2"), nil, 4, 100, 1, c.url)
			var index *WAPPaginationIndexError
			if got != nil || (c.null && !errors.Is(err, legacy.ErrCLRNullString)) || (!c.null && !errors.As(err, &index)) {
				t.Fatalf("reached source failure differs: got=%v error=%v", got, err)
			}
			// Below the threshold and in WML the malformed URL is never split.
			referenceContentSourceAssert(t, txt("2"), nil, 3, 100, 99, c.url, referenceContentSourceLoad("3", "100", "99", c.url))
			referenceContentSourceAssert(t, txt("1"), nil, 4, 100, 1, c.url,
				referenceContentSourceJoin(referenceContentSourceLinks("1", "2", "0", c.url), referenceContentSourceWML("1", c.url)))
		})
	}
}

func TestWAPReferenceContentPaginationSourcePreservesUTF16(t *testing.T) {
	txt := legacy.TextFromString
	action := referenceContentSourceJoin(txt("/v'\""), legacy.Text{0xd800})
	name := referenceContentSourceJoin(txt("n"), legacy.Text{0xdc00})
	value := referenceContentSourceJoin(txt("v"), legacy.Text{0xd800, 0, 0xdc00})
	url := referenceContentSourceJoin(action, txt("?"), name, txt("="), value, txt("&amp;q=\"'"))
	before := slices.Clone(url)
	fields := referenceContentSourceJoin(referenceContentSourceField(name, value), referenceContentSourceField(txt("q"), txt("\"'")))
	want := referenceContentSourceJoin(referenceContentSourceLoad("4", "100", "1", url), txt(`<div class="showpage">`),
		referenceContentSourceLinks("1", "2", "0", url), referenceContentSourceForm("1", action, fields), txt(`</div>`))
	referenceContentSourceAssert(t, txt("2"), legacy.Text{0xd800}, 4, 100, 1, url, want)
	if !slices.Equal(url, before) {
		t.Fatal("URL input mutated")
	}
}

func TestWAPReferenceContentPaginationSourceSizeAndLanguage(t *testing.T) {
	txt := legacy.TextFromString
	url := txt("/v?a=b")
	sizes := []struct {
		number int64
		text   string
	}{
		{math.MinInt64, "-9223372036854775808"}, {-1, "-1"}, {0, "0"}, {10000, "10000"}, {math.MaxInt64, "9223372036854775807"},
	}
	for _, size := range sizes {
		for _, language := range []legacy.Text{nil, txt(""), txt("1"), txt("zh'\""), {0xd800}} {
			referenceContentSourceAssert(t, txt("2"), language, 2, size.number, 7, url, referenceContentSourceLoad("2", size.text, "7", url))
			referenceContentSourceAssert(t, txt("1"), language, 4, size.number, 2, url,
				referenceContentSourceJoin(referenceContentSourceLinks("2", "3", "1", url), referenceContentSourceWML("2", url)))
		}
	}
}
