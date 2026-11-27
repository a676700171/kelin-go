package auth

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// SOURCE-derived from new-ubb-20261108/WapTool.cs:5502-5744, not a native oracle.
// The expectation helpers only serialize literals; cases supply page numbers,
// selected nodes and URLs explicitly, without deriving them from the algorithm.
const layoutPageSourceURL = "/list?siteid=1000&amp;classid=7"
const layoutPageSourceHTML = "/rewrite-[lpage]-[lpage].html"
const layoutPageSourceOpen = `<div class="pgs cl"><div class="pg">`
const layoutPageSourceClose = `</div></div>`
const layoutPageSourceNext = "\u4e0b\u4e00\u9875"
const layoutPageSourcePrev = "\u4e0a\u4e00\u9875"

func layoutPageSourceInput(rewrite bool, style, version string) WAPLayoutPaginationInput {
	t := legacy.TextFromString
	return WAPLayoutPaginationInput{Version: t(version), Language: t("0"), URL: t(layoutPageSourceURL),
		Style: t(style), HTMLURL: t(layoutPageSourceHTML), Total: 30, PageSize: 10, CurrentPage: 1, Rewrite: rewrite}
}

func layoutPageSourceSteps() WAPLayoutPaginationSteps {
	return WAPLayoutPaginationSteps{
		AppString: func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil },
		IndexOf: func(source, search legacy.Text) (int, error) {
			for i := 0; i+len(search) <= len(source); i++ {
				if slices.Equal(source[i:i+len(search)], search) {
					return i, nil
				}
			}
			return -1, nil
		},
	}
}

func layoutPageSourceNumericNormal(nodes, previous, next, pages, url string) string {
	return layoutPageSourceOpen + previous + nodes + `<label><input type="text" name="custompage" class="px" size="2" title="` +
		"\u8f93\u5165\u9875\u7801\uff0c\u6309\u56de\u8f66\u5feb\u901f\u8df3\u8f6c" + `" value="` + next +
		`" onkeydown="if(event.keyCode==13) {window.location='` + url + `&amp;page=' + this.value;; doane(event);}">` +
		`<span title="` + "\u5171 " + pages + " \u9875" + `"> / ` + pages + " \u9875</span></label>" +
		` <a href="` + url + `&amp;page=` + next + `" class="nxt">` + layoutPageSourceNext + `</a>` + layoutPageSourceClose
}

func layoutPageSourceNumericHTML(nodes, previous, next, pages, template, nextURL string) string {
	return layoutPageSourceOpen + previous + nodes + `<label><input type="text" name="custompage" class="px" size="2" title="` +
		"\u8f93\u5165\u9875\u7801\uff0c\u6309\u56de\u8f66\u5feb\u901f\u8df3\u8f6c" + `" value="` + next +
		`" onkeydown="if(event.keyCode==13) {window.location='` + template + `'.replace(/\[lpage\]/,this.value);; doane(event);}">` +
		`<span title="` + "\u5171 " + pages + " \u9875" + `"> / ` + pages + " \u9875</span></label>" +
		` <a href="` + nextURL + `" class="nxt">` + layoutPageSourceNext + `</a>` + layoutPageSourceClose
}

func layoutPageSourceNumericFirst() [2]string {
	return [2]string{
		layoutPageSourceNumericNormal(`<strong>1</strong><a href="`+layoutPageSourceURL+`&amp;page=2" >2</a><a href="`+layoutPageSourceURL+`&amp;page=3" >3</a>`, "", "2", "3", layoutPageSourceURL),
		layoutPageSourceNumericHTML(`<strong>1</strong><a href="/rewrite-2-2.html" >2</a><a href="/rewrite-3-3.html" >3</a>`, "", "2", "3", layoutPageSourceHTML, "/rewrite-2-2.html"),
	}
}

func layoutPageSourceDropdownFirst() string {
	return layoutPageSourceOpen + `<a href="` + layoutPageSourceURL + `&amp;page=0" class="nxt">` + layoutPageSourcePrev + `</a>` +
		`<a><select class="px" name="lp" onChange="window.location='` + layoutPageSourceURL + `&amp;page=' + this.value;">` +
		`<option value='1' selected>` + "\u7b2c1\u9875" + `</option><option value='2'>` + "\u7b2c2\u9875" +
		`</option><option value='3'>` + "\u7b2c3\u9875" + `</option></select></a> <a href="` + layoutPageSourceURL +
		`&amp;page=2" class="nxt">` + layoutPageSourceNext + `</a>` + layoutPageSourceClose
}

func layoutPageSourceLoad(page, pages, size, url string) string {
	return `<div id="KL_show_next_list" style="display:none"></div><div class="btBox"><div class="bt1"><a id="KL_loadmore" href="javascript:;" onclick="KL_show_next('` +
		pages + `','` + size + `','` + page + `','` + url + `','page')"><span id="KL_show_loadimg" ></span> <span id="KL_show_tip">` +
		"\u52a0\u8f7d\u66f4\u591a(" + page + "/" + pages + `)</span></a></div></div><script src="/NetCSS/KL_common.js" language="javascript"></script>`
}

func layoutPageSourceForm(action, page, fields string) string {
	return `<form name="go" method="get" action="` + action + `"><input type="text" name="page" value="` + page +
		`" style="width:30px" data-role="none"/>` + fields + `<input type="submit" name="go" class="urlbtn" value="` +
		"\u7ffb\u9875" + `" data-role="none"/></form>`
}

func layoutPageSourceFields() string {
	return ` <input type="hidden" name="siteid" value="1000" />  <input type="hidden" name="classid" value="7" /> `
}

func layoutPageSourceClassic(nextURL, previousURL, page, pages, total, tail string) string {
	return `<div class="btBox"><div class="bt2"><a href="` + nextURL + `">` + layoutPageSourceNext + `</a> <a href="` + previousURL +
		`">` + layoutPageSourcePrev + `</a> </div></div><div class="showpage">` + "\u7b2c " + page + "/" + pages +
		" \u9875\uff0c\u5171 " + total + " \u6761 " + tail + `</div>`
}

func layoutPageSourceWML(nextURL, previousURL, page, pages, total, url string) string {
	return `<a href="` + nextURL + `">` + layoutPageSourceNext + `</a> <a href="` + previousURL + `">` + layoutPageSourcePrev +
		`</a> <div class="showpage">` + "\u7b2c " + page + "/" + pages + " \u9875\uff0c\u5171 " + total + " \u6761 " +
		`<input title="` + "\u8f93\u5165\u9875\u7801" + `" name="page" format="*N" size="3" maxlength="8" value="` + page +
		`"/><anchor><go href="` + url + `" method="get" accept-charset="utf-8"><postfield name="page" value="$(page)"/></go>` +
		"\u7ffb\u9875" + `</anchor><br/></div>`
}

func layoutPageSourceFullFirst() [2]string {
	form := layoutPageSourceForm("/list", "1", layoutPageSourceFields())
	load := layoutPageSourceLoad("1", "3", "10", layoutPageSourceURL)
	return [2]string{load + layoutPageSourceClassic(layoutPageSourceURL+"&amp;page=2", layoutPageSourceURL+"&amp;page=0", "1", "3", "30", form),
		load + layoutPageSourceClassic("/rewrite-2-2.html", "/rewrite-0-0.html", "1", "3", "30", form)}
}

func layoutPageSourceAssert(t *testing.T, in WAPLayoutPaginationInput, p WAPLayoutPaginationSteps, want legacy.Text) {
	t.Helper()
	got, err := RenderWAPLayoutPagination(in, p)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("SOURCE bytes differ: got=%v want=%v error=%v", got, want, err)
	}
}

func TestWAPLayoutPaginationSourceBranches(t *testing.T) {
	numeric, full := layoutPageSourceNumericFirst(), layoutPageSourceFullFirst()
	dropdown, load := layoutPageSourceDropdownFirst(), layoutPageSourceLoad("1", "3", "10", layoutPageSourceURL)
	wml := [2]string{layoutPageSourceWML(layoutPageSourceURL+"&amp;page=2", layoutPageSourceURL+"&amp;page=0", "1", "3", "30", layoutPageSourceURL),
		layoutPageSourceWML("/rewrite-2-2.html", "/rewrite-0-0.html", "1", "3", "30", layoutPageSourceURL)}
	cases := []struct {
		name, style, version string
		want                 [2]string
	}{
		{"numeric", "3", "4", numeric}, {"version3_overrides_dropdown", "2", "3", numeric},
		{"dropdown", "2", "4", [2]string{dropdown, dropdown}},
		{"load_only", "0", "4", [2]string{load, load}}, {"load_and_form", "1", "4", full},
		{"wml", "1", "1", wml}, {"wml_no_load", "0", "1", [2]string{"", ""}},
		{"unknown", "other", "4", [2]string{"", ""}}, {"style_not_trimmed", " 1 ", "4", [2]string{"", ""}},
		{"style_not_normalized", "01", "4", [2]string{"", ""}},
	}
	for _, c := range cases {
		for profile, rewrite := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/html=%t", c.name, rewrite), func(t *testing.T) {
				in := layoutPageSourceInput(rewrite, c.style, c.version)
				in.Language = nil // Neither source leaf reads language.
				layoutPageSourceAssert(t, in, layoutPageSourceSteps(), legacy.TextFromString(c.want[profile]))
			})
		}
	}
	t.Run("dropdown_last_page_keeps_next", func(t *testing.T) {
		want := layoutPageSourceOpen + `<a href="` + layoutPageSourceURL + `&amp;page=2" class="nxt">` + layoutPageSourcePrev + `</a>` +
			`<a><select class="px" name="lp" onChange="window.location='` + layoutPageSourceURL + `&amp;page=' + this.value;">` +
			`<option value='1'>` + "\u7b2c1\u9875" + `</option><option value='2'>` + "\u7b2c2\u9875" + `</option><option value='3' selected>` +
			"\u7b2c3\u9875" + `</option></select></a> <a href="` + layoutPageSourceURL + `&amp;page=4" class="nxt">` + layoutPageSourceNext + `</a>` + layoutPageSourceClose
		for _, rewrite := range []bool{false, true} {
			in := layoutPageSourceInput(rewrite, "2", "4")
			in.CurrentPage = 3
			layoutPageSourceAssert(t, in, layoutPageSourceSteps(), legacy.TextFromString(want))
		}
	})
	for _, version := range []string{"1", "4"} {
		for profile, rewrite := range []bool{false, true} {
			t.Run(fmt.Sprintf("style0_class0/ver%s/html=%t", version, rewrite), func(t *testing.T) {
				const url = "/list?siteid=1000&amp;classid=0"
				in := layoutPageSourceInput(rewrite, "0", version)
				in.URL = legacy.TextFromString(url)
				nexts := [2]string{url + "&amp;page=2", "/rewrite-2-2.html"}
				prevs := [2]string{url + "&amp;page=0", "/rewrite-0-0.html"}
				want := layoutPageSourceWML(nexts[profile], prevs[profile], "1", "3", "30", url)
				if version == "4" {
					form := layoutPageSourceForm("/list", "1", ` <input type="hidden" name="siteid" value="1000" />  <input type="hidden" name="classid" value="0" /> `)
					want = layoutPageSourceLoad("1", "3", "10", url) + layoutPageSourceClassic(nexts[profile], prevs[profile], "1", "3", "30", form)
				}
				layoutPageSourceAssert(t, in, layoutPageSourceSteps(), legacy.TextFromString(want))
			})
		}
	}
}

func TestWAPLayoutPaginationSourceNumericGroups(t *testing.T) {
	cases := []struct {
		version      string
		page         int64
		normal, html string
	}{
		{"4", 9,
			layoutPageSourceNumericNormal(`<strong>9</strong><a href="`+layoutPageSourceURL+`&amp;page=10" >10</a><a href="`+layoutPageSourceURL+`&amp;page=11" >11</a><a href="`+layoutPageSourceURL+`&amp;page=12" >12</a>`, `<a href="`+layoutPageSourceURL+`&amp;page=8" class="prev">&nbsp;&nbsp;</a>`, "10", "12", layoutPageSourceURL),
			layoutPageSourceNumericHTML(`<strong>9</strong><a href="/rewrite-10-10.html" >10</a><a href="/rewrite-11-11.html" >11</a><a href="/rewrite-12-12.html" >12</a>`, `<a href="/rewrite-8-8.html" class="prev">&nbsp;&nbsp;</a>`, "10", "12", layoutPageSourceHTML, "/rewrite-10-10.html")},
		{"2", 4,
			layoutPageSourceNumericNormal(`<strong>4</strong><a href="`+layoutPageSourceURL+`&amp;page=5" >5</a><a href="`+layoutPageSourceURL+`&amp;page=6" >6</a>`, `<a href="`+layoutPageSourceURL+`&amp;page=3" class="prev">&nbsp;&nbsp;</a>`, "5", "12", layoutPageSourceURL),
			layoutPageSourceNumericHTML(`<strong>4</strong><a href="/rewrite-5-5.html" >5</a><a href="/rewrite-6-6.html" >6</a>`, `<a href="/rewrite-3-3.html" class="prev">&nbsp;&nbsp;</a>`, "5", "12", layoutPageSourceHTML, "/rewrite-5-5.html")},
	}
	for _, c := range cases {
		for profile, rewrite := range []bool{false, true} {
			t.Run(fmt.Sprintf("ver%s/html=%t", c.version, rewrite), func(t *testing.T) {
				in := layoutPageSourceInput(rewrite, "3", c.version)
				in.Total, in.CurrentPage = 120, c.page
				layoutPageSourceAssert(t, in, layoutPageSourceSteps(), legacy.TextFromString([2]string{c.normal, c.html}[profile]))
			})
		}
	}
}

func TestWAPLayoutPaginationSourceStyleAppPriority(t *testing.T) {
	numeric, full := layoutPageSourceNumericFirst(), layoutPageSourceFullFirst()
	cases := []struct {
		name, style string
		app         legacy.Text
		want        [2]string
		indexes     int
	}{
		{"empty_style_defaults", "", legacy.Text{}, [2]string{numeric[0], full[1]}, 0},
		{"whitespace_style_defaults", " \t\r\n", legacy.Text{}, [2]string{numeric[0], full[1]}, 0},
		{"unicode_style_defaults", "\u00a0\u3000", legacy.Text{}, [2]string{numeric[0], full[1]}, 0},
		{"app_overrides", "1", legacy.TextFromString("3"), numeric, 0},
		{"app_whitespace_not_trimmed", "3", legacy.TextFromString(" 3 "), [2]string{"", ""}, 1},
		{"null_app_overrides", "1", nil, [2]string{"", ""}, 1},
	}
	for _, c := range cases {
		for profile, rewrite := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/html=%t", c.name, rewrite), func(t *testing.T) {
				p := layoutPageSourceSteps()
				calls := []string{}
				p.AppString = func(name legacy.Text) (legacy.Text, error) {
					if name.String() != "KL_Default_PageType" {
						t.Fatal("wrong app key", name)
					}
					calls = append(calls, "app")
					return c.app, nil
				}
				index := p.IndexOf
				p.IndexOf = func(url, search legacy.Text) (int, error) { calls = append(calls, "index"); return index(url, search) }
				layoutPageSourceAssert(t, layoutPageSourceInput(rewrite, c.style, "4"), p, legacy.TextFromString(c.want[profile]))
				wantCalls := []string{"app"}
				if c.indexes == 1 {
					wantCalls = append(wantCalls, "index")
				}
				if !slices.Equal(calls, wantCalls) {
					t.Fatal("configuration/index order differs", calls, wantCalls)
				}
			})
		}
	}
}

func TestWAPLayoutPaginationSourceReachedFailures(t *testing.T) {
	probe := errors.New("SOURCE pagination callback failure")
	cases := []struct {
		name   string
		change func(*WAPLayoutPaginationInput, *WAPLayoutPaginationSteps)
		kind   string
		calls  []string
	}{
		{"missing_app_first", func(in *WAPLayoutPaginationInput, p *WAPLayoutPaginationSteps) {
			in.Style = nil
			in.PageSize = 0
			p.AppString = nil
		}, "pending", nil},
		{"app_failure_first", func(in *WAPLayoutPaginationInput, p *WAPLayoutPaginationSteps) {
			in.Style = nil
			in.PageSize = 0
			p.AppString = func(legacy.Text) (legacy.Text, error) { return nil, probe }
		}, "probe", nil},
		{"nil_style_before_override", func(in *WAPLayoutPaginationInput, p *WAPLayoutPaginationSteps) {
			in.Style = nil
			p.AppString = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("3"), nil }
		}, "null", nil},
		{"nil_style_before_division", func(in *WAPLayoutPaginationInput, p *WAPLayoutPaginationSteps) { in.Style = nil; in.PageSize = 0 }, "null", []string{"app"}},
		{"zero_size", func(in *WAPLayoutPaginationInput, p *WAPLayoutPaginationSteps) { in.PageSize = 0; p.IndexOf = nil }, "System.DivideByZeroException", []string{"app"}},
		{"signed_division_overflow", func(in *WAPLayoutPaginationInput, p *WAPLayoutPaginationSteps) {
			in.Total, in.PageSize = math.MinInt64, -1
		}, "System.OverflowException", []string{"app"}},
		{"reached_missing_index", func(in *WAPLayoutPaginationInput, p *WAPLayoutPaginationSteps) {
			in.Style = legacy.TextFromString("0")
			p.IndexOf = nil
		}, "pending", []string{"app"}},
		{"null_url_before_missing_index", func(in *WAPLayoutPaginationInput, p *WAPLayoutPaginationSteps) {
			in.Style = legacy.TextFromString("0")
			in.URL = nil
			p.IndexOf = nil
		}, "null", []string{"app"}},
		{"index_failure", func(in *WAPLayoutPaginationInput, p *WAPLayoutPaginationSteps) {
			in.Style = legacy.TextFromString("other")
			p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, probe }
		}, "probe", []string{"app"}},
		{"null_url_reached_form", func(in *WAPLayoutPaginationInput, p *WAPLayoutPaginationSteps) {
			in.Style = legacy.TextFromString("1")
			in.URL = nil
			p.IndexOf = nil
		}, "null", []string{"app"}},
	}
	for _, c := range cases {
		for _, rewrite := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/html=%t", c.name, rewrite), func(t *testing.T) {
				in, p := layoutPageSourceInput(rewrite, "1", "4"), layoutPageSourceSteps()
				calls := []string{}
				p.AppString = func(legacy.Text) (legacy.Text, error) { calls = append(calls, "app"); return legacy.Text{}, nil }
				c.change(&in, &p)
				got, err := RenderWAPLayoutPagination(in, p)
				matched := false
				switch c.kind {
				case "pending":
					matched = errors.Is(err, ErrWAPLayoutPaginationPending)
				case "null":
					matched = errors.Is(err, legacy.ErrCLRNullString)
				case "probe":
					matched = errors.Is(err, probe)
				default:
					var typed interface{ CLRType() string }
					matched = errors.As(err, &typed) && typed.CLRType() == c.kind
				}
				if got != nil || !matched || !slices.Equal(calls, c.calls) {
					t.Fatal("first reached failure/order differs", got, err, calls, c.calls)
				}
			})
		}
	}
	t.Run("html_url_receiver_reached_only", func(t *testing.T) {
		in := layoutPageSourceInput(true, "3", "4")
		in.HTMLURL = nil
		got, err := RenderWAPLayoutPagination(in, layoutPageSourceSteps())
		if got != nil || !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("nil rewrite receiver did not fail", err)
		}
		in.Style = legacy.TextFromString("2")
		layoutPageSourceAssert(t, in, layoutPageSourceSteps(), legacy.TextFromString(layoutPageSourceDropdownFirst()))
		in.Style = legacy.TextFromString("0")
		layoutPageSourceAssert(t, in, layoutPageSourceSteps(), legacy.TextFromString(layoutPageSourceLoad("1", "3", "10", layoutPageSourceURL)))
	})
	t.Run("shortcircuited_index_and_nil_urls", func(t *testing.T) {
		in := layoutPageSourceInput(false, "1", "1")
		in.URL = nil
		p := layoutPageSourceSteps()
		p.IndexOf = nil
		layoutPageSourceAssert(t, in, p, legacy.TextFromString(layoutPageSourceWML("&amp;page=2", "&amp;page=0", "1", "3", "30", "")))
		in = layoutPageSourceInput(true, "1", "4")
		in.Total, in.URL, in.HTMLURL = 10, nil, nil
		layoutPageSourceAssert(t, in, p, legacy.Text{})
		in = layoutPageSourceInput(false, "3", "4")
		layoutPageSourceAssert(t, in, p, legacy.TextFromString(layoutPageSourceNumericFirst()[0]))
	})
}

func TestWAPLayoutPaginationSourceArithmeticAndUnclampedPages(t *testing.T) {
	cases := []struct {
		name              string
		total, size, page int64
		want              string
	}{
		{"zero_total", 0, 10, 9, ""}, {"one_page", 10, 10, 9, ""},
		{"remainder", 11, 10, 1, layoutPageSourceLoad("1", "2", "10", layoutPageSourceURL)},
		{"lower_page_only", 30, 10, -9, layoutPageSourceLoad("1", "3", "10", layoutPageSourceURL)},
		{"past_last_page", 30, 10, 9, layoutPageSourceLoad("9", "3", "10", layoutPageSourceURL)},
		{"negative_division", -21, -10, 1, layoutPageSourceLoad("1", "3", "-10", layoutPageSourceURL)},
		{"negative_page_count", 21, -10, 1, ""},
		{"large_ceil", math.MaxInt64, 2, 1, layoutPageSourceLoad("1", "4611686018427387904", "2", layoutPageSourceURL)},
	}
	for _, c := range cases {
		for _, rewrite := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/html=%t", c.name, rewrite), func(t *testing.T) {
				in := layoutPageSourceInput(rewrite, "0", "4")
				in.Total, in.PageSize, in.CurrentPage = c.total, c.size, c.page
				layoutPageSourceAssert(t, in, layoutPageSourceSteps(), legacy.TextFromString(c.want))
			})
		}
	}
	t.Run("unchecked_next_page_wraps", func(t *testing.T) {
		for _, rewrite := range []bool{false, true} {
			in := layoutPageSourceInput(rewrite, "1", "4")
			in.CurrentPage = math.MaxInt64
			form := layoutPageSourceForm("/list", "9223372036854775807", layoutPageSourceFields())
			urls := [2]string{layoutPageSourceURL + "&amp;page=-9223372036854775808", "/rewrite--9223372036854775808--9223372036854775808.html"}
			prevs := [2]string{layoutPageSourceURL + "&amp;page=9223372036854775806", "/rewrite-9223372036854775806-9223372036854775806.html"}
			profile := 0
			if rewrite {
				profile = 1
			}
			want := layoutPageSourceLoad("9223372036854775807", "3", "10", layoutPageSourceURL) +
				layoutPageSourceClassic(urls[profile], prevs[profile], "9223372036854775807", "3", "30", form)
			layoutPageSourceAssert(t, in, layoutPageSourceSteps(), legacy.TextFromString(want))
		}
	})
}

func TestWAPLayoutPaginationSourceURLsAndUTF16(t *testing.T) {
	cases := []struct{ name, url, form string }{
		{"extra_equals_and_empty_value", "/raw?x=a=b&amp;empty=", layoutPageSourceForm("/raw", "1", ` <input type="hidden" name="x" value="a" />  <input type="hidden" name="empty" value="" /> `)},
		{"extra_question_segment_ignored", "/raw?x=1?ignored=2", layoutPageSourceForm("/raw", "1", ` <input type="hidden" name="x" value="1" /> `)},
		{"empty_name", "/raw?=v", layoutPageSourceForm("/raw", "1", ` <input type="hidden" name="" value="v" /> `)},
		{"no_decode_or_escape", `/raw?x=%22%26&amp;y="<`, layoutPageSourceForm("/raw", "1", ` <input type="hidden" name="x" value="%22%26" />  <input type="hidden" name="y" value=""<" /> `)},
	}
	for _, c := range cases {
		for _, rewrite := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/html=%t", c.name, rewrite), func(t *testing.T) {
				in := layoutPageSourceInput(rewrite, "1", "4")
				in.URL = legacy.TextFromString(c.url)
				next, prev := c.url+"&amp;page=2", c.url+"&amp;page=0"
				if rewrite {
					next, prev = "/rewrite-2-2.html", "/rewrite-0-0.html"
				}
				want := layoutPageSourceLoad("1", "3", "10", c.url) + layoutPageSourceClassic(next, prev, "1", "3", "30", c.form)
				layoutPageSourceAssert(t, in, layoutPageSourceSteps(), legacy.TextFromString(want))
			})
		}
	}
	for _, url := range []string{"/noquery", "/raw?x", "/raw?x=1&", "/raw?"} {
		for _, rewrite := range []bool{false, true} {
			t.Run(fmt.Sprintf("malformed=%s/html=%t", url, rewrite), func(t *testing.T) {
				in := layoutPageSourceInput(rewrite, "1", "4")
				in.URL = legacy.TextFromString(url)
				got, err := RenderWAPLayoutPagination(in, layoutPageSourceSteps())
				var index *WAPPaginationIndexError
				if got != nil || !errors.As(err, &index) {
					t.Fatal("malformed split was normalized or returned partial HTML", got, err)
				}
			})
		}
	}
	t.Run("classid_is_literal_substring_not_query_parser", func(t *testing.T) {
		for _, rewrite := range []bool{false, true} {
			in := layoutPageSourceInput(rewrite, "other", "4")
			in.URL = legacy.TextFromString("/raw?notclassid=0xyz")
			form := layoutPageSourceForm("/raw", "1", ` <input type="hidden" name="notclassid" value="0xyz" /> `)
			next, prev := "/raw?notclassid=0xyz&amp;page=2", "/raw?notclassid=0xyz&amp;page=0"
			if rewrite {
				next, prev = "/rewrite-2-2.html", "/rewrite-0-0.html"
			}
			layoutPageSourceAssert(t, in, layoutPageSourceSteps(), legacy.TextFromString(layoutPageSourceClassic(next, prev, "1", "3", "30", form)))
		}
	})
	t.Run("injected_index_and_raw_utf16", func(t *testing.T) {
		in := layoutPageSourceInput(true, "0", "4")
		in.URL = append(legacy.Text{0xd800, 0}, legacy.TextFromString(layoutPageSourceURL)...)
		before := slices.Clone(in.URL)
		p := layoutPageSourceSteps()
		calls := 0
		p.IndexOf = func(url, search legacy.Text) (int, error) {
			calls++
			if !slices.Equal(url, before) || search.String() != "classid=0" {
				t.Fatal("index boundary lost UTF16/exact search")
			}
			return -1, nil
		}
		want := legacy.TextFromString(layoutPageSourceLoad("1", "3", "10", "[RAW]"))
		marker := legacy.TextFromString("[RAW]")
		position := -1
		for i := 0; i+len(marker) <= len(want); i++ {
			if slices.Equal(want[i:i+len(marker)], marker) {
				position = i
				break
			}
		}
		if position < 0 {
			t.Fatal("missing expectation marker")
		}
		want = append(append(append(legacy.Text{}, want[:position]...), before...), want[position+len(marker):]...)
		layoutPageSourceAssert(t, in, p, want)
		if calls != 1 || !slices.Equal(in.URL, before) {
			t.Fatal("raw URL mutated or index short circuit changed", calls)
		}
	})
	t.Run("index_return_controls_gate", func(t *testing.T) {
		for profile, rewrite := range []bool{false, true} {
			in := layoutPageSourceInput(rewrite, "other", "4")
			p := layoutPageSourceSteps()
			calls := 0
			p.IndexOf = func(url, search legacy.Text) (int, error) {
				calls++
				if !slices.Equal(url, in.URL) || search.String() != "classid=0" {
					t.Fatal("index inputs changed")
				}
				return 0, nil
			}
			full := layoutPageSourceFullFirst()[profile]
			load := layoutPageSourceLoad("1", "3", "10", layoutPageSourceURL)
			layoutPageSourceAssert(t, in, p, legacy.TextFromString(full[len(load):]))
			if calls != 1 {
				t.Fatal("supplied index result was ignored", calls)
			}
		}
	})
	t.Run("rewrite_raw_utf16_and_all_tokens", func(t *testing.T) {
		in := layoutPageSourceInput(true, "3", "4")
		in.HTMLURL = append(legacy.Text{0xd800, 0}, legacy.TextFromString(layoutPageSourceHTML)...)
		before := slices.Clone(in.HTMLURL)
		plain := legacy.TextFromString(layoutPageSourceNumericFirst()[1])
		needle := legacy.TextFromString("/rewrite")
		want := legacy.Text{}
		inserts := 0
		for i := range plain {
			if i+len(needle) <= len(plain) && slices.Equal(plain[i:i+len(needle)], needle) {
				want = append(want, 0xd800, 0)
				inserts++
			}
			want = append(want, plain[i])
		}
		if inserts != 4 {
			t.Fatal("fixed rewrite expectation does not cover links and raw JS template", inserts)
		}
		layoutPageSourceAssert(t, in, layoutPageSourceSteps(), want)
		if !slices.Equal(in.HTMLURL, before) {
			t.Fatal("rewrite template was mutated")
		}
	})
}

func TestWAPLayoutPaginationSourceOldLeafIsolation(t *testing.T) {
	t.Run("old_wml_leaf_unchanged", func(t *testing.T) {
		txt := legacy.TextFromString
		want := "\u7b2c 1/3 \u9875,\u5171 30 \u6761<br/>" + `<a href="` + layoutPageSourceURL + `&amp;page=2">` + layoutPageSourceNext +
			`</a> <input title="` + "\u8f93\u5165\u9875\u7801" + `" name="page" format="*N" size="3" maxlength="8" value="1"/><anchor><go href="` +
			layoutPageSourceURL + `" method="get" accept-charset="utf-8"><postfield name="page" value="$(page)"/></go>` + "\u7ffb\u9875" + `</anchor><br/>`
		before, err := WAPGetPageLink(txt("1"), txt("0"), 30, 10, 1, txt(layoutPageSourceURL))
		if err != nil || before.String() != want {
			t.Fatal("original leaf expectation differs", before, err)
		}
		in := layoutPageSourceInput(false, "1", "1")
		layoutPageSourceAssert(t, in, layoutPageSourceSteps(), txt(layoutPageSourceWML(layoutPageSourceURL+"&amp;page=2", layoutPageSourceURL+"&amp;page=0", "1", "3", "30", layoutPageSourceURL)))
		after, err := WAPGetPageLink(txt("1"), txt("0"), 30, 10, 1, txt(layoutPageSourceURL))
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatal("new profile changed the old leaf", err)
		}
	})
}
