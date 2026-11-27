package frontend

import (
	"strings"
	"testing"
)

func TestNativeBookViewContentOriginalHeadImage320SupportsFullOriginalTuple(t *testing.T) {
	const alt = "\u5934\u50cf"
	const style = "max-width:320;max-height:320;"
	cases := []struct {
		name   string
		source string
		src    string
		styled bool
	}{
		{"empty head", `<img src="/bbs/head/64.gif" alt="` + alt + `"/>`, "/bbs/head/64.gif", false},
		{"basename", `<img src="/bbs/head/1.gif" style="` + style + `" alt="` + alt + `"/>`, "/bbs/head/1.gif", true},
		{"slashed path", `<img src="/bbs/upload/a.gif" style="` + style + `" alt="` + alt + `"/>`, "/bbs/upload/a.gif", true},
		{"qlogo", `<img src="http://qzapp.qlogo.cn/a" alt="` + alt + `" style="` + style + `"/>`, "http://qzapp.qlogo.cn/a", true},
		{"escaped query", `<img src="/bbs/upload/a.gif?one=1&amp;two=2" style="` + style + `" alt="` + alt + `"/>`, "/bbs/upload/a.gif?one=1&amp;two=2", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			content := &BookViewContent{HTML: tc.source}
			got, err := RenderBookViewContent(content)
			if err != nil || got == "" || content.HTML != tc.source {
				t.Fatalf("original head tuple rejected or mutated: %q, %v", got, err)
			}
			text := string(got)
			if !strings.Contains(text, `src="`+tc.src+`"`) || !strings.Contains(text, `alt="`+alt+`"`) {
				t.Fatalf("original head attributes were lost: %s", text)
			}
			if tc.styled {
				if !strings.Contains(text, `style="`+style+`"`) || strings.Contains(text, "320px") {
					t.Fatalf("original unitless 320 style was changed: %s", text)
				}
			} else if strings.Contains(text, "style=") {
				t.Fatalf("empty head acquired a style: %s", text)
			}
		})
	}
}

func TestNativeBookViewContentOriginalHeadImage320RejectsNonOriginalStyleShapes(t *testing.T) {
	const alt = "\u5934\u50cf"
	const style = "max-width:320;max-height:320;"
	for _, changed := range []string{
		"max-width:319;max-height:320;",
		"max-width:320;max-height:321;",
		"max-width:320px;max-height:320px;",
		"max-width:0320;max-height:320;",
		"max-width:320;",
		"max-height:320;",
		"max-height:320;max-width:320;",
		"max-width:320;max-height:320",
		"max-width:320; max-height:320;",
		"MAX-WIDTH:320;MAX-HEIGHT:320;",
		"max-width:320;max-height:320;font-size:14px;",
		"max-width:320;max-height:320;position:fixed;",
		"max-width:320!important;max-height:320;",
		"max-width:/*x*/320;max-height:320;",
		"max-width:expression(320);max-height:320;",
	} {
		t.Run(changed, func(t *testing.T) {
			got, err := RenderBookViewContent(&BookViewContent{HTML: `<img src="/bbs/head/1.gif" alt="` + alt + `" style="` + changed + `"/>`})
			if err == nil || got != "" {
				t.Fatalf("nonoriginal head style rendered: %q, %v", got, err)
			}
		})
	}
	for name, source := range map[string]string{
		"span":            `<span title="head" alt="` + alt + `" style="` + style + `"></span>`,
		"div":             `<div title="head" style="` + style + `"></div>`,
		"different alt":   `<img src="/bbs/head/1.gif" alt="head" style="` + style + `"/>`,
		"missing alt":     `<img src="/bbs/head/1.gif" style="` + style + `"/>`,
		"missing src":     `<img alt="` + alt + `" style="` + style + `"/>`,
		"extra class":     `<img src="/bbs/head/1.gif" alt="` + alt + `" style="` + style + `" class="head-copy"/>`,
		"extra width":     `<img src="/bbs/head/1.gif" alt="` + alt + `" style="` + style + `" width="320"/>`,
		"extra title":     `<img src="/bbs/head/1.gif" alt="` + alt + `" style="` + style + `" title="head"/>`,
		"duplicate src":   `<img src="/bbs/head/1.gif" src="/bbs/head/2.gif" alt="` + alt + `" style="` + style + `"/>`,
		"duplicate alt":   `<img src="/bbs/head/1.gif" alt="` + alt + `" ALT="` + alt + `" style="` + style + `"/>`,
		"duplicate style": `<img src="/bbs/head/1.gif" alt="` + alt + `" style="` + style + `" STYLE="` + style + `"/>`,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := RenderBookViewContent(&BookViewContent{HTML: source})
			if err == nil || got != "" {
				t.Fatalf("nonoriginal head attributes rendered: %q, %v", got, err)
			}
		})
	}
}

func TestNativeBookViewContentOriginalHeadImage320RetainsURLAndAttributeRejections(t *testing.T) {
	const alt = "\u5934\u50cf"
	const style = "max-width:320;max-height:320;"
	for _, target := range []string{
		"javascript:alert(1)", "java&#x73;cript:alert(1)", "data:image/png;base64,AAAA",
		"vbscript:x", "file:///a.png", "blob:https://example.test/x", "//example.test/a.png",
		"a.gif", "", "/old.ASPX", "/old%252eASPX", "/a.gif?back=%252fold.ASPX",
		"/admin/login.html", "/admin%252flogin.html", "/bbs/view.html?id=9", "/old.ashx",
		"/%252fexample.test/a.gif", "/%252e%252e/a.gif", "/a/../a.gif", "/a.gif%0a",
		"https://user:password@example.test/a.gif", "https://example.test/old.aspx",
		"/a.gif#part-1", "/a.gif?bad=%GG", "/a%GG.gif", " /a.gif", "https:\\example.test/a.gif",
	} {
		t.Run(target, func(t *testing.T) {
			got, err := RenderBookViewContent(&BookViewContent{HTML: `<img src="` + target + `" alt="` + alt + `" style="` + style + `"/>`})
			if err == nil || got != "" {
				t.Fatalf("original style bypassed the existing image URL gate: %q, %v", got, err)
			}
		})
	}
	for name, attribute := range map[string]string{
		"event":     `onerror="alert(1)"`,
		"srcset":    `srcset="/bbs/head/2.gif 1x"`,
		"namespace": `xlink:href="/bbs/head/2.gif"`,
		"runat":     `runat="server"`,
		"unknown":   `data-head="1"`,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := RenderBookViewContent(&BookViewContent{HTML: `<img src="/bbs/head/1.gif" alt="` + alt + `" style="` + style + `" ` + attribute + `/>`})
			if err == nil || got != "" {
				t.Fatalf("original style bypassed the existing attribute gate: %q, %v", got, err)
			}
		})
	}
}

func TestNativeBookViewContentOriginalHeadImage320IsAtomicStableAndNonMutating(t *testing.T) {
	const alt = "\u5934\u50cf"
	const style = "max-width:320;max-height:320;"
	source := `<p>before</p><img src="/bbs/head/1.gif" style="` + style + `" alt="` + alt + `"/><p>between</p><img src="http://qzapp.qlogo.cn/a" alt="` + alt + `" style="` + style + `"/><p>after</p>`
	content := &BookViewContent{HTML: source}
	got, err := RenderBookViewContent(content)
	if err != nil || got == "" || content.HTML != source || strings.Count(string(got), `style="`+style+`"`) != 2 {
		t.Fatalf("original head fragment lost style or mutated its source: %q, %v", got, err)
	}
	previous := -1
	for _, marker := range []string{"before", `/bbs/head/1.gif`, "between", `http://qzapp.qlogo.cn/a`, "after"} {
		position := strings.Index(string(got), marker)
		if position <= previous {
			t.Fatalf("original head fragment was reordered: %s", got)
		}
		previous = position
	}
	rendered := &BookViewContent{HTML: string(got)}
	second, err := RenderBookViewContent(rendered)
	if err != nil || second != got || rendered.HTML != string(got) {
		t.Fatalf("original unitless head tuple is not stable: %q, %v", second, err)
	}
	for _, tail := range []string{
		`<img src="javascript:alert(1)" alt="` + alt + `" style="` + style + `"/>`,
		`<img src="/bbs/head/1.gif" alt="` + alt + `" style="max-width:320px;max-height:320px;"/>`,
		`<script>alert(1)</script>`,
	} {
		bad := &BookViewContent{HTML: source + tail}
		before := bad.HTML
		partial, err := RenderBookViewContent(bad)
		if err == nil || partial != "" || bad.HTML != before {
			t.Fatalf("failed fragment leaked a valid prefix or mutated input: %q, %v", partial, err)
		}
	}
}
