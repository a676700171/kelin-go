package httpapp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeForumContentTestInput(source string) NativeForumDetailContentInput {
	return NativeForumDetailContentInput{Content: legacy.TextFromString(source), PostID: 3, Page: 1, Size: 100}
}

func TestNativeForumDetailDisplayDate(t *testing.T) {
	for _, tc := range []struct {
		name, source, want string
	}{
		{"seconds", "2026-11-16 08:09:10", "2026-11-16 08:09:10"},
		{"zero-microseconds", "2026-11-16 08:09:10.000000", "2026-11-16 08:09:10"},
		{"nonzero-microseconds", "2026-11-16 08:09:10.123456", "2026-11-16 08:09:10"},
		{"no-rounding-at-midnight", "2026-12-31 23:59:59.999999", "2026-12-31 23:59:59"},
		{"leap-day", "2024-02-29 00:00:00.000001", "2024-02-29 00:00:00"},
		{"year-one-is-not-invented", "0001-01-01 00:00:00.000000", "0001-01-01 00:00:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := tc.source
			got, err := nativeForumDetailDisplayDate(tc.source)
			if err != nil || got != tc.want || tc.source != before {
				t.Fatalf("display=%q want=%q source=%q err=%v", got, tc.want, tc.source, err)
			}
			if strings.Contains(got, ".") {
				t.Fatal("SQL precision escaped into display")
			}
		})
	}
}

func TestNativeForumDetailDisplayDateRejectsUnavailableOrInvalid(t *testing.T) {
	for _, source := range []string{
		"", " ", "2026-11-16", "2026-11-16 08:09", "2026-11-16 8:09:10",
		"2026-11-16T08:09:10", "2026-11-16 08:09:10Z", "2026-11-16 08:09:10+08:00",
		"2026-11-16 08:09:10.1", "2026-11-16 08:09:10.00000", "2026-11-16 08:09:10.0000000",
		"2026-11-16 08:09:10,123456", "2026-11-16 08:09:10.12345x", "2026-11-16 08:09:10.\uff11\uff12\uff13\uff14\uff15\uff16",
		"2026-02-29 08:09:10", "2026-04-31 08:09:10", "2026-11-16 24:09:10",
		"2026-11-16 08:60:10", "2026-11-16 08:09:60", "0000-01-01 00:00:00", "0000-00-00 00:00:00.000000",
		" 2026-11-16 08:09:10", "2026-11-16 08:09:10 ", "2026-11-16 08:09:10\n", "not-a-date",
	} {
		got, err := nativeForumDetailDisplayDate(source)
		if got != "" || !errors.Is(err, ErrNativeForumPublicPending) {
			t.Fatalf("invalid date produced display/fake clock: source=%q display=%q err=%v", source, got, err)
		}
		if strings.Contains(err.Error(), source) && source != "" && source != " " {
			t.Fatalf("invalid date was included in public error: %q", err)
		}
	}
}

func TestNativeForumContentNativeProducer(t *testing.T) {
	producer := NativeForumDetailContentProducer{}
	input := nativeForumContentTestInput(`<p>Hello [b]bold[/b] [id]</p>[url=/bbs/book_list.html?siteid=1]list[/url][img]/bbs/files/a.jpg[/img]`)
	input.View = "all"
	got, err := producer.Produce(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if got.Page != 1 || got.Pages != 1 {
		t.Fatalf("pagination=%+v", got)
	}
	for _, value := range []string{"<b>bold</b>", "Hello", `href="/bbs/book_list.html?siteid=1"`, `src="/bbs/files/a.jpg"`} {
		if !strings.Contains(got.Body.HTML, value) {
			t.Fatalf("missing %q in %q", value, got.Body.HTML)
		}
	}
	if strings.Contains(got.Body.HTML, "[id]") || !strings.Contains(got.Body.HTML, " 3</p>") {
		t.Fatalf("ID substitution=%q", got.Body.HTML)
	}
	if _, err := frontend.RenderBookViewContent(&got.Body); err != nil {
		t.Fatalf("producer output unsafe: %v", err)
	}
}

func TestNativeForumContentFullSourceProtectionBeforePagination(t *testing.T) {
	for _, suffix := range []string{"[reply]private[/reply]", "[buy=1]private[/buy]", "[buyrmb=1]private[/buyrmb]", "[nickname]", "&#91;buy=1&#93;private&#91;/buy&#93;", `<iframe src="/private"></iframe>`, `<script>private</script>`, `<p onclick="x()">private</p>`, `<% private %>`} {
		in := nativeForumContentTestInput(strings.Repeat("a", 100) + suffix)
		got, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), in)
		if !errors.Is(err, ErrNativeForumPublicPending) || got.Body.HTML != "" {
			t.Fatalf("suffix=%q result=%+v err=%v", suffix, got, err)
		}
	}
}

func TestNativeForumContentOriginalUBBDisplay(t *testing.T) {
	// Original Admin/ubb2.aspx documents these five forms. Active anchor
	// buttons are presented as ordinary links governed by the native URL policy.
	for _, tc := range []struct {
		source string
		want   []string
		reject []string
	}{
		{`[forecolor=#FF0000]red[/forecolor][backcolor=#123456]bg[/backcolor][strike]old[/strike]`,
			[]string{`<font color="#FF0000">red</font>`, `style="background-color:#123456"`, `<strike>old</strike>`}, nil},
		{`[anchor=https://example.test/read?a=1&b=2][b]read[/b][/anchor][img=/bbs/files/test.png]A "pic"[/img]`,
			[]string{`href="https://example.test/read?a=1&amp;b=2"`, "<b>read</b>", `src="/bbs/files/test.png"`, `alt="A `}, []string{"onclick", "[anchor="}},
		{`[anchor=javascript:ignored]text[/anchor][backcolor=red;font-weight:bold]kept[/backcolor]`,
			[]string{"text", "kept"}, []string{"href=", "javascript:", "font-weight", "background-color"}},
		{`[forecolor=red][size=3]nested[/size][/forecolor]`, []string{`<font color="red"><font size="3">nested</font></font>`}, nil},
	} {
		i := nativeForumContentTestInput(tc.source)
		i.View = "all"
		got, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), i)
		if err != nil {
			t.Fatal(tc.source, err)
		}
		for _, want := range tc.want {
			if !strings.Contains(got.Body.HTML, want) {
				t.Fatalf("missing %q: %s", want, got.Body.HTML)
			}
		}
		for _, bad := range tc.reject {
			if strings.Contains(got.Body.HTML, bad) {
				t.Fatalf("unexpected %q: %s", bad, got.Body.HTML)
			}
		}
		if _, err := frontend.RenderBookViewContent(&got.Body); err != nil {
			t.Fatal(err)
		}
	}
	for _, raw := range []string{"[size=3]x[/font]", "[strike]x[/strike][login]private[/login]"} {
		i := nativeForumContentTestInput(raw)
		got, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), i)
		if !errors.Is(err, ErrNativeForumPublicPending) || got.Body.HTML != "" {
			t.Fatal("did not fail closed", err)
		}
	}
}

func TestNativeForumContentBreakAndShowHTMLAreDisplayOnly(t *testing.T) {
	raw := "[showhtml]<script>alert(1)</script>[b]literal bold[/b]\nline[br]end[/showhtml]outside[br]next"
	// Exercise the same storage transformation used by the real submit path.
	stored := nativeBookViewAddShowHTML(raw)
	in := nativeForumContentTestInput(stored)
	in.View = "all"
	got, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := frontend.RenderBookViewContent(&got.Body); err != nil {
		t.Fatalf("producer/frontend contract rejected rendered UBB: %v", err)
	}
	codeStart := strings.Index(got.Body.HTML, "<pre><code>")
	codeEnd := strings.Index(got.Body.HTML, "</code></pre>")
	if codeStart < 0 || codeEnd <= codeStart {
		t.Fatalf("showhtml code wrapper missing: %s", got.Body.HTML)
	}
	code := got.Body.HTML[codeStart:codeEnd]
	for _, want := range []string{"&lt;script&gt;", "［b］literal bold［/b］", "\nline", "<br/>end"} {
		if !strings.Contains(code, want) {
			t.Fatalf("showhtml lost literal/formatted content %q: %s", want, code)
		}
	}
	if strings.Contains(code, "<script>") || strings.Contains(code, "<b>literal bold</b>") ||
		!strings.Contains(got.Body.HTML, "outside<br/>next") {
		t.Fatalf("showhtml executed markup or [br] did not render: %s", got.Body.HTML)
	}
}

func TestNativeForumContentShowHTMLKeepsProtectionAndMalformedBounds(t *testing.T) {
	in := nativeForumContentTestInput("[showhtml][reply]private[/reply][/showhtml]")
	in.View = "all"
	got, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), in)
	if err != nil || !strings.Contains(got.Body.HTML, "[reply]private[/reply]") {
		t.Fatalf("protected UBB in code display was executed or rejected: %s %v", got.Body.HTML, err)
	}
	for _, raw := range []string{
		"[showhtml]open code",
		"close code[/showhtml]",
		"[showhtml]outer[showhtml]nested[/showhtml]",
		"[reply]secret[/reply][showhtml]code[/showhtml]",
		"&#91;showhtml&#93;[reply]secret[/reply]&#91;/showhtml&#93;",
	} {
		in := nativeForumContentTestInput(raw)
		in.View = "all"
		got, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), in)
		if !errors.Is(err, ErrNativeForumPublicPending) || got.Body.HTML != "" {
			t.Fatalf("source boundary did not fail closed: %q => %+v, %v", raw, got, err)
		}
	}
}

func TestNativeForumContentCodeBlockCannotBecomeMarkupOnAnotherPage(t *testing.T) {
	raw := "[showhtml]" + strings.Repeat("x", 105) + "[b]literal[/b]" + strings.Repeat("y", 100) + "[/showhtml]"
	in := nativeForumContentTestInput(raw)
	in.Size, in.Page = 100, 2
	got, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), in)
	if !errors.Is(err, ErrNativeForumPublicPending) || got.Body.HTML != "" {
		t.Fatal("code display split across a page", got, err)
	}
}

func TestNativeForumContentOriginalAnchorsAndImageDimensions(t *testing.T) {
	for _, tc := range []struct {
		raw          string
		want, absent []string
		pending      bool
	}{
		{`[a]top[/a][a=top][b]return[/b][/a][a]9[/a][a=9]nine[/a]`,
			[]string{`<a name="top"></a>`, `href="#top"><b>return</b>`, `name="9"`, `href="#9"`}, nil, false},
		{`[img=80,60]/bbs/files/test.png[/img]`, []string{`src="/bbs/files/test.png"`, `width="80"`, `height="60"`, `alt="80X60"`, `border="0"`}, nil, false},
		{`[img=1,8192]/bbs/files/test.png[/img]`, []string{`width="1"`, `height="8192"`}, nil, false},
		{`[img=8193,0]/bbs/files/test.png[/img]`, []string{`src="/bbs/files/test.png"`}, []string{`width=`, `height=`}, false},
		{`[img=80,60]data:bogus[/img]`, []string{"80X60"}, []string{"<img", "data:"}, false},
		{`[a]document[/a][a=document]return[/a]`, []string{"return"}, []string{"name=", "href="}, false},
		{`[a]same[/a][a]same[/a]`, nil, nil, true},
		{`[a=not/a/fragment]x[/a]`, nil, nil, true},
		{`[img=80px,60]/bbs/files/test.png[/img]`, nil, nil, true},
	} {
		i := nativeForumContentTestInput(tc.raw)
		i.View = "all"
		got, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), i)
		if tc.pending {
			if !errors.Is(err, ErrNativeForumPublicPending) || got.Body.HTML != "" {
				t.Fatalf("invalid UBB accepted: %s", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Fatal(tc.raw, err)
		}
		for _, s := range tc.want {
			if !strings.Contains(got.Body.HTML, s) {
				t.Fatal(tc.raw, got.Body.HTML)
			}
		}
		for _, s := range tc.absent {
			if strings.Contains(got.Body.HTML, s) {
				t.Fatal(tc.raw, got.Body.HTML)
			}
		}
	}
	p := NativeForumDetailContentProducer{AllowLocalLink: func(string) bool { return false }}
	if _, ok := p.contentURL("#top", false); ok {
		t.Fatal("fragment bypassed local link policy")
	}
}

func TestNativeForumContentLatestExplicitPages(t *testing.T) {
	for _, tc := range []struct {
		source, view, leave string
		page, pages         int64
		want                string
		pending             bool
	}{
		{"A[next]B[next]", "", "", 1, 2, "A", false},
		{"A[next]B[next]", "", "", 2, 2, "B", false},
		{"A[next]B[next]", "", "", 3, 0, "", true},
		{"A[next]B[next]C", "", "1", 1, 3, "BC", false},
		{"A[next]B", "", "2", 1, 2, "AB", false},
		{"A[next]B", "", "-1", 1, 0, "", true},
		{"A[next]B", "all", "bad", 1, 1, "AB", false},
		{"[next]A", "", "", 1, 1, "A", false},
		{"A\uff3eB[next]C", "", "", 2, 3, "B", false},
	} {
		in := nativeForumContentTestInput(tc.source)
		in.View, in.ViewLeave, in.Page = tc.view, tc.leave, tc.page
		part, page, pages, err := nativeForumDetailContentPage(in)
		if (err != nil) != tc.pending {
			t.Fatalf("case=%+v err=%v", tc, err)
		}
		if !tc.pending && (part.String() != tc.want || page != tc.page || pages != tc.pages) {
			t.Fatalf("case=%+v part=%q page=%d pages=%d", tc, part.String(), page, pages)
		}
	}
}

func TestNativeForumContentLatestUTF16CharacterPages(t *testing.T) {
	in := nativeForumContentTestInput("")
	in.Content = append(legacy.TextFromString(strings.Repeat("a", 99)), 0xd83d, 0xde00, 'B')
	part, page, pages, err := nativeForumDetailContentPage(in)
	if err != nil || len(part) != 100 || part[99] != 0xd83d || page != 1 || pages != 2 {
		t.Fatalf("UTF16 first=%v page=%d pages=%d err=%v", part, page, pages, err)
	}
	in.Page = 2
	part, _, _, err = nativeForumDetailContentPage(in)
	if err != nil || len(part) != 2 || part[0] != 0xde00 || part[1] != 'B' {
		t.Fatalf("UTF16 remaining=%v err=%v", part, err)
	}
	in.Page = 3
	part, _, pages, err = nativeForumDetailContentPage(in)
	if err != nil || len(part) != 0 || pages != 2 {
		t.Fatalf("character out-of-range=%v pages=%d err=%v", part, pages, err)
	}
	in.Page, in.ViewLeave = 1, "1"
	part, _, _, err = nativeForumDetailContentPage(in)
	if err != nil || len(part) != 2 || part[0] != 0xde00 {
		t.Fatalf("leave=%v err=%v", part, err)
	}
	in.ViewLeave = "3"
	part, _, _, err = nativeForumDetailContentPage(in)
	if err != nil || len(part) != 102 {
		t.Fatalf("leave past-end keeps original: %d %v", len(part), err)
	}
	in.ViewLeave = "2147483647"
	if _, _, _, err = nativeForumDetailContentPage(in); !errors.Is(err, ErrNativeForumPublicPending) {
		t.Fatalf("overflow err=%v", err)
	}
	in = nativeForumContentTestInput("")
	part, _, pages, err = nativeForumDetailContentPage(in)
	if err != nil || len(part) != 0 || pages != 0 {
		t.Fatalf("empty pages=%d err=%v", pages, err)
	}
}

func TestNativeForumContentInertHTMLAndLinkCapabilities(t *testing.T) {
	input := nativeForumContentTestInput(`<p class="native-app" id="main"><a href="/bbs/book_view.aspx?id=3">old detail</a><a href="/bbs/missing.html">unknown page</a><a href="/admin/default.html">admin</a><a href="javascript:bad()">bad</a><a href="/bbs/view.html?id=3">native detail</a></p>`)
	input.View = "all"
	got, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{`href="/bbs/book_view.aspx`, `href="/bbs/missing.html`, `href="/admin/`, `javascript:`, `id="main"`, `class="native-app"`} {
		if strings.Contains(got.Body.HTML, value) {
			t.Fatalf("unmigrated/unsafe active value %q in %q", value, got.Body.HTML)
		}
	}
	for _, value := range []string{"old detail", "unknown page", "admin", "bad", `href="/bbs/view.html?id=3"`} {
		if !strings.Contains(got.Body.HTML, value) {
			t.Fatalf("missing %q", value)
		}
	}
	producer := NativeForumDetailContentProducer{AllowLocalLink: func(string) bool { return false }}
	got, err = producer.Produce(context.Background(), input)
	if err != nil || strings.Contains(got.Body.HTML, "href=") {
		t.Fatalf("capability narrowing: %q %v", got.Body.HTML, err)
	}
	input = nativeForumContentTestInput(`[url=https://example.test/docs]external[/url][img]https://example.test/image.png[/img]`)
	input.View = "all"
	got, err = producer.Produce(context.Background(), input)
	if err != nil || !strings.Contains(got.Body.HTML, `href="https://example.test/docs"`) || !strings.Contains(got.Body.HTML, `src="https://example.test/image.png"`) {
		t.Fatalf("remote inert output=%q err=%v", got.Body.HTML, err)
	}
}

func TestNativeForumContentElementAttributeAdaptation(t *testing.T) {
	input := nativeForumContentTestInput(`<table width="100%" cellpadding="2" cellspacing="1" border="1"><tr align="left"><th scope="col" colspan="2">heading</th></tr><tr><td width="70%" height="20px" rowspan="2">cell</td></tr></table><p color="red" size="3" face="Arial" width="100">paragraph</p><font color="red" size="3" face="Arial">font</font><ol start="2" type="a"><li value="4">list</li></ol><img src="/bbs/files/a.jpg" width="400px" height="200" border="0" alt="photo">`)
	input.View = "all"
	got, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{`cellpadding="2"`, `cellspacing="1"`, `border="1"`, `align="left"`, `scope="col"`, `colspan="2"`, `rowspan="2"`, `<p>paragraph</p>`, `color="red"`, `size="3"`, `face="Arial"`, `start="2"`, `type="a"`, `value="4"`, `width="400"`, `height="200"`} {
		if !strings.Contains(got.Body.HTML, value) {
			t.Fatalf("missing adapted value %q in %q", value, got.Body.HTML)
		}
	}
	for _, value := range []string{`width="100%"`, `width="70%"`, `height="20px"`, `width="100"`, `native-content-attribute-probe`} {
		if strings.Contains(got.Body.HTML, value) {
			t.Fatalf("retained invalid/synthetic attribute %q in %q", value, got.Body.HTML)
		}
	}
	if _, err := frontend.RenderBookViewContent(&got.Body); err != nil {
		t.Fatalf("adapted output failed unchanged final validator: %v", err)
	}
}

func TestNativeForumContentStyleAdaptationKeepsOnlyValidatedDeclarations(t *testing.T) {
	input := nativeForumContentTestInput(`<p style="margin:0;padding:10px;color:red;font-size:18px;position:fixed;background-image:url(javascript:bad());color:blue">ordinary paragraph</p><span style="position:fixed">unsupported cosmetic declaration</span>`)
	input.View = "all"
	got, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{`style="color:blue;font-size:18px"`, "ordinary paragraph", `<span>unsupported cosmetic declaration</span>`} {
		if !strings.Contains(got.Body.HTML, value) {
			t.Fatalf("missing safe projection %q in %q", value, got.Body.HTML)
		}
	}
	for _, value := range []string{"margin", "padding", "position", "background-image", "javascript", "color:red"} {
		if strings.Contains(got.Body.HTML, value) {
			t.Fatalf("retained unsupported/unsafe CSS %q in %q", value, got.Body.HTML)
		}
	}
	if _, err := frontend.RenderBookViewContent(&got.Body); err != nil {
		t.Fatalf("filtered styles failed unchanged final validator: %v", err)
	}
}

func TestNativeForumContentContextAndPendingBoundaries(t *testing.T) {
	producer := NativeForumDetailContentProducer{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := producer.Produce(ctx, nativeForumContentTestInput("public")); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel=%v", err)
	}
	for _, in := range []NativeForumDetailContentInput{
		{PostID: 3, Page: 1, Size: 100},
		{Content: legacy.TextFromString("body"), PostID: 0, Page: 1, Size: 100},
		{Content: legacy.TextFromString("body"), PostID: 3, Page: 0, Size: 100},
		{Content: legacy.TextFromString("body"), PostID: 3, Page: 1, Size: 99},
		nativeForumContentTestInput("[b]unclosed"),
		nativeForumContentTestInput(`<unknown>unmigrated</unknown>`),
	} {
		if got, err := producer.Produce(context.Background(), in); !errors.Is(err, ErrNativeForumPublicPending) || got.Body.HTML != "" {
			t.Fatalf("input=%+v result=%+v err=%v", in, got, err)
		}
	}
}
