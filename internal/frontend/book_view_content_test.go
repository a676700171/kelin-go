package frontend

import (
	"strings"
	"testing"
)

func TestNativeBookViewContentEmptyAndEscapedText(t *testing.T) {
	for _, content := range []*BookViewContent{nil, {HTML: ""}} {
		got, err := RenderBookViewContent(content)
		if err != nil || got != "" {
			t.Fatalf("empty content = %q, %v", got, err)
		}
	}
	content := &BookViewContent{HTML: "\t\n\u6b63\u6587 &amp; &lt;script&gt; .aspx {{.Secret}}\n"}
	before := content.HTML
	got, err := RenderBookViewContent(content)
	if err != nil || !strings.Contains(string(got), "\u6b63\u6587 &amp; &lt;script&gt; .aspx {{.Secret}}") || content.HTML != before {
		t.Fatalf("text was executed, lost or mutated: %q, %v", got, err)
	}
	for _, source := range []string{"<", "a < b", "\u6b63\u6587 < 2", "\r\n<\t\u6b63\u6587", "&lt;", "text </"} {
		got, err := RenderBookViewContent(&BookViewContent{HTML: source})
		if err != nil || got == "" || !strings.Contains(string(got), "&lt;") {
			t.Fatalf("literal less-than or Unicode was rejected: %q -> %q, %v", source, got, err)
		}
	}
}

func TestNativeBookViewContentRejectsTruncatedTokenEOF(t *testing.T) {
	for name, fragment := range map[string]string{
		"start name":       "<p",
		"start whitespace": "<p ",
		"attribute name":   "<span title",
		"attribute equals": "<span title=",
		"unquoted value":   "<span title=abc",
		"double quote":     `<span title="abc`,
		"single quote":     `<span title='abc`,
		"after quote":      `<span title="abc"`,
		"self closing":     "<br/",
		"image source":     `<img src="/images/a.png"`,
		"end name":         "</p",
		"end whitespace":   "</p ",
		"end attribute":    "</p title=x",
	} {
		t.Run(name, func(t *testing.T) {
			for _, prefix := range []string{"", "<p>complete</p>\u6b63\u6587"} {
				got, err := RenderBookViewContent(&BookViewContent{HTML: prefix + fragment})
				if err == nil || got != "" {
					t.Fatalf("EOF discarded a tag or attribute fragment: %q -> %q, %v", prefix+fragment, got, err)
				}
			}
		})
	}
}

func TestNativeBookViewContentRichOrderAndSafeAttributes(t *testing.T) {
	source := `<div id="part-1" class="post-copy" lang="zh-CN" dir="ltr" title="A &amp; B"><p>first <strong>bold</strong><br/> second <img src="/uploads/a%20b.png" alt="&lt;one&gt;" width="160" height="90" border="0"/> third <a href="/bbs/view.html?siteid=1000&amp;id=9">local</a> fourth <a href="https://example.test/read?q=hello%20world&amp;rate=50%25" target="_blank" rel="ugc">external</a> fifth <a href="#part-1">fragment</a></p><ol start="-2" type="A" reversed><li value="3">list</li></ol><dl><dt>term</dt><dd>definition</dd></dl><blockquote><pre><code>code &lt; 2</code></pre></blockquote><font color="#ff00aa" size="3" face="Arial">font</font><span style="color:#123; font-weight:bold; font-size:14px; text-align:center; background-color:white; font-family:Arial, sans-serif; line-height:1.5">styled</span><img src="HTTPS://images.test/a.png" alt="remote"/><a href="/files/file.pdf">attachment</a></div>`
	got, err := RenderBookViewContent(&BookViewContent{HTML: source})
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	previous := -1
	for _, marker := range []string{"first", "<strong>bold</strong>", "second", `src="/uploads/a%20b.png"`, "third", ">local</a>", "fourth", ">external</a>", "fifth", ">fragment</a>", ">list</li>", ">definition</dd>", "code &lt; 2", ">font</font>", ">styled</span>", `src="https://images.test/a.png"`, ">attachment</a>"} {
		position := strings.Index(text, marker)
		if position <= previous {
			t.Fatalf("lost or reordered %q: %s", marker, text)
		}
		previous = position
	}
	for _, preserved := range []string{`id="part-1"`, `title="A &amp; B"`, `alt="&lt;one&gt;"`, `start="-2"`, `value="3"`, `rel="ugc noopener noreferrer"`, `style="color:#123;font-weight:bold;font-size:14px;text-align:center;background-color:white;font-family:Arial, sans-serif;line-height:1.5"`} {
		if !strings.Contains(text, preserved) {
			t.Fatalf("safe attribute missing: %s", preserved)
		}
	}
	second, err := RenderBookViewContent(&BookViewContent{HTML: text})
	if err != nil || second != got {
		t.Fatalf("normalization is not stable: %q, %v", second, err)
	}
}

func TestNativeBookViewContentTablesAndFormatting(t *testing.T) {
	for _, source := range []string{
		`before<table border="1" cellpadding="2" cellspacing="0"><tr><th scope="col" colspan="2">head</th></tr><tr><td rowspan="2">one</td><td>two</td></tr></table>after`,
		`<table><caption>caption</caption><thead><tr><th>head</th></tr></thead><tbody title="body"><tr><td>body</td></tr></tbody><tfoot><tr><td>foot</td></tr></tfoot></table>`,
		`<h1>1</h1><h2>2</h2><h3>3</h3><h4>4</h4><h5>5</h5><h6>6</h6><b>b</b><i>i</i><em>e</em><u>u</u><s>s</s><strike>x</strike><small>small</small><sub>sub</sub><sup>sup</sup><hr/>`,
	} {
		got, err := RenderBookViewContent(&BookViewContent{HTML: source})
		if err != nil || got == "" {
			t.Fatalf("safe rich content rejected: %v: %s", err, source)
		}
	}
	got, err := RenderBookViewContent(&BookViewContent{HTML: `<table><tr><td>cell</td></tr></table>`})
	if err != nil || !strings.Contains(string(got), `<tbody><tr><td>cell</td></tr></tbody>`) {
		t.Fatalf("HTML table normalization failed: %q, %v", got, err)
	}
}

func TestNativeBookViewContentRejectsActiveOrAmbiguousMarkup(t *testing.T) {
	attacks := map[string]string{
		"script":                  `<script>alert(1)</script>`,
		"style element":           `<style>body{display:none}</style>`,
		"svg":                     `<svg><a href="/x.html">x</a></svg>`,
		"math":                    `<math><mtext>x</mtext></math>`,
		"iframe":                  `<iframe src="/x.html"></iframe>`,
		"object":                  `<object data="/x.html"></object>`,
		"embed":                   `<embed src="/x.html">`,
		"audio":                   `<audio src="/x.mp3"></audio>`,
		"video":                   `<video src="/x.mp4"></video>`,
		"form":                    `<form action="/bbs/view.html"></form>`,
		"input":                   `<input name="sid" value="fake">`,
		"button":                  `<button>x</button>`,
		"document":                `<html><head></head><body>x</body></html>`,
		"base":                    `<base href="https://example.test/">`,
		"meta":                    `<meta http-equiv="refresh" content="0">`,
		"doctype":                 `<!DOCTYPE html><p>x</p>`,
		"comment":                 `<!-- hidden markup --><p>x</p>`,
		"event":                   `<img src="/a.png" onerror="alert(1)">`,
		"uppercase event":         `<div ONCLICK="alert(1)">x</div>`,
		"duplicate href":          `<a href="/a.html" HREF="javascript:alert(1)">x</a>`,
		"namespace attribute":     `<a xlink:href="/x.html">x</a>`,
		"srcset":                  `<img src="/a.png" srcset="/b.png 1x">`,
		"runat":                   `<div runat="server">x</div>`,
		"server markup":           `<% Response.Write(1); %>`,
		"unclosed":                `<p>x`,
		"truncated tag":           `<p`,
		"misnested":               `<b><i>x</b></i>`,
		"paragraph repair":        `<p>x<div>y</div></p>`,
		"nested anchor repair":    `<a href="/x.html"><a href="/y.html">x</a></a>`,
		"table foster parenting":  `<table>moved<tr><td>x</td></tr></table>`,
		"discarded table section": `<tbody>discarded</tbody>`,
		"nonvoid self closing":    `<span/>`,
		"void closing":            `<br></br>`,
		"unknown element":         `<marquee>x</marquee>`,
		"missing image source":    `<img alt="x">`,
		"unsupported attr":        `<p accesskey="x">x</p>`,
		"huge colspan":            `<table><tr><td colspan="999999">x</td></tr></table>`,
		"negative dimension":      `<img src="/a.png" width="-1">`,
		"ambiguous number":        `<ol start="+1"><li>x</li></ol>`,
		"css url":                 `<span style="background-color:url(/x)">x</span>`,
		"css expression":          `<span style="color:expression(alert(1))">x</span>`,
		"css escape":              `<span style="color:red;\62 ehavior:x">x</span>`,
		"css comment":             `<span style="color:/*x*/red">x</span>`,
		"css duplicate":           `<span style="color:red;color:blue">x</span>`,
		"css overlay":             `<span style="position:fixed">x</span>`,
		"css important":           `<span style="color:red!important">x</span>`,
		"css oversized font":      `<span style="font-size:999px">x</span>`,
		"control":                 "<p>bad\x00data</p>",
		"invalid utf8":            string([]byte{'<', 'p', '>', 0xff, '<', '/', 'p', '>'}),
	}
	for name, source := range attacks {
		t.Run(name, func(t *testing.T) {
			got, err := RenderBookViewContent(&BookViewContent{HTML: source})
			if err == nil || got != "" {
				t.Fatalf("unsafe content rendered: %q, %v", got, err)
			}
		})
	}
}

func TestNativeBookViewContentRejectsUnsafeURLs(t *testing.T) {
	for _, target := range []string{
		"javascript:alert(1)", "java&#x73;cript:alert(1)", "JaVaScRiPt:alert(1)", "data:image/png;base64,AAAA",
		"vbscript:x", "file:///a.png", "blob:https://example.test/x", "//example.test/a.png", "a.html",
		"/old.ASPX", "/old%2easpx", "/old%252eASPX", "/a.png?back=%252fold.ASPX",
		"/x.html?next=javascript%253Aalert%25281%2529", "/a.png?back=%25252fold%25252easpx",
		"/x.html?next=%252f%252fexample.test",
		"/%2fexample.test/a.png", "/%252fexample.test/a.png", "/%252e%252e/a.png", "/a/../a.png",
		"/a.png%0a", "https://user:password@example.test/a.png", "/admin/login.html", "/admin%252flogin.html",
		"/old.ashx", "/old.php", "/a.png?bad=%GG", "/a%GG.png", "https://example.test/old.aspx",
		"/a.png#old%252eASPX", "#main", "#bad%0a", " /a.png", "https:\\example.test/a.png",
	} {
		t.Run(target, func(t *testing.T) {
			for _, source := range []string{`<a href="` + target + `">x</a>`, `<img src="` + target + `">`} {
				got, err := RenderBookViewContent(&BookViewContent{HTML: source})
				if err == nil || got != "" {
					t.Fatalf("unsafe URL rendered: %q, %v", got, err)
				}
			}
		})
	}
	if got, err := RenderBookViewContent(&BookViewContent{HTML: `<img src="/bbs/view.html?id=9">`}); err == nil || got != "" {
		t.Fatalf("dynamic action used as an image: %q, %v", got, err)
	}
}

func TestNativeBookViewContentProtectsNativeSlotsAndIDs(t *testing.T) {
	for _, source := range []string{
		`<div data-native-slot="body">x</div>`, `<span data-account-link="logout">x</span>`,
		`<div id="main">x</div>`, `<div id="book-view-title">x</div>`, `<div id="login-form">x</div>`,
		`<div id="myfile-money">x</div>`, `<div class="kl-native-header">x</div>`,
		`<div class="post-copy kl-myfile-user">x</div>`, `<div id="document">x</div>`,
		`<div id="form1">x</div>`, `<div id="search-title">x</div>`, `<div id="needpassword">x</div>`,
		`<p id="post-note">a</p><p id="post-note">b</p>`,
	} {
		got, err := RenderBookViewContent(&BookViewContent{HTML: source})
		if err == nil || got != "" {
			t.Fatalf("protected slot collision rendered: %q, %v", got, err)
		}
	}
}

func TestNativeBookViewContentResourceLimits(t *testing.T) {
	for name, source := range map[string]string{
		"source": strings.Repeat("x", maxBookViewContentSource+1),
		"depth":  strings.Repeat("<div>", maxBookViewContentDepth+1) + "x" + strings.Repeat("</div>", maxBookViewContentDepth+1),
		"nodes":  strings.Repeat("<br>", maxBookViewContentNodes+1),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := RenderBookViewContent(&BookViewContent{HTML: source})
			if err == nil || got != "" {
				t.Fatalf("resource limit ignored: %d bytes, %v", len(source), err)
			}
		})
	}
}
