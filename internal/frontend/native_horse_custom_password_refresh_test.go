package frontend

import (
	"bytes"
	"context"
	"html/template"
	"io"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// Synthetic complete-document receipts test ownership only, not genuine ToWML.
const horsePasswordRefreshTestMeta = `<meta http-equiv="refresh" content="{{.RefreshContent}}">`

func horsePasswordRefreshTestProvider(ctx context.Context, v HorseTerminalView, content, extra string) *horsePasswordShellTestService {
	s := horsePasswordShellTestProvider(ctx, v)
	s.document.RefreshContent = content
	s.document.Template = strings.Replace(s.document.Template, "</head>", extra+`{{if .RefreshContent}}`+horsePasswordRefreshTestMeta+`{{end}}</head>`, 1)
	return s
}

func horsePasswordRefreshValidBaseline(t *testing.T, ctx context.Context, v HorseTerminalView, s *horsePasswordShellTestService) {
	t.Helper()
	var out bytes.Buffer
	if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err != nil {
		t.Fatalf("legal Timer baseline failed: %v", err)
	}
	contents := horsePasswordRefreshTestContents(t, out.Bytes())
	if len(contents) != 1 || contents[0] != s.document.RefreshContent || s.claimCalls != 1 || s.calls != 0 || s.wholeCalls != 0 {
		t.Fatal("legal Timer baseline lost exact metadata or one-claim ownership")
	}
}

func horsePasswordRefreshTestContents(t *testing.T, body []byte) []string {
	t.Helper()
	var contents []string
	z := html.NewTokenizer(bytes.NewReader(body))
	for k := z.Next(); k != html.ErrorToken; k = z.Next() {
		if k != html.StartTagToken && k != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		if token.Data != "meta" {
			continue
		}
		equiv, content := "", ""
		for _, attr := range token.Attr {
			if attr.Key == "http-equiv" {
				equiv = attr.Val
			}
			if attr.Key == "content" {
				content = attr.Val
			}
		}
		if strings.EqualFold(equiv, "refresh") {
			contents = append(contents, content)
		}
	}
	if z.Err() != io.EOF {
		t.Fatal(z.Err())
	}
	return contents
}

func TestHorseCustomPasswordRefreshPreservesExactTimerURLAndPosition(t *testing.T) {
	for _, version := range []string{"3", "4"} {
		for _, tc := range []struct{ name, content, extra string }{
			{"adjacent-http", "7.5;url=http://fixture.invalid/games/horse/index.html?siteid=1000&b=2&a=1", ""},
			{"after-extra-https", "17;url=https://fixture.invalid/games/horse/index.html?siteid=1000&x=a%2Fb", `<link rel="stylesheet" href="/assets/horse-extra.css"><script src="/assets/horse-extra.js"></script>`},
			{"native-relative", "09;url=/games/horse/index.html?siteid=1000", ""},
		} {
			t.Run(version+"/"+tc.name, func(t *testing.T) {
				ctx := context.Background()
				v := horsePasswordShellTestView(version)
				originalContent := strings.ReplaceAll(tc.content, ".html", ".aspx")
				v.CustomPasswordShell.RawInput = strings.Replace(v.CustomPasswordShell.RawInput, "</head>", `<meta http-equiv="refresh" content="`+template.HTMLEscapeString(originalContent)+`"></head>`, 1)
				s := horsePasswordRefreshTestProvider(ctx, v, tc.content, tc.extra)
				var out bytes.Buffer
				if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err != nil {
					t.Fatal(err)
				}
				contents := horsePasswordRefreshTestContents(t, out.Bytes())
				if len(contents) != 1 || contents[0] != tc.content || strings.Contains(contents[0], "sid=") || strings.Contains(contents[0], "2;url=") {
					t.Fatal("original full Timer/URL changed, duplicated, fixed to two, or acquired SID")
				}
				if tc.extra != "" && !strings.Contains(out.String(), tc.extra+`<meta http-equiv="refresh"`) {
					t.Fatal("owned Timer or extra head resources moved in final output")
				}
				if s.claimCalls != 1 || s.calls != 0 || s.wholeCalls != 0 || !strings.Contains(out.String(), "ACTUAL-FIXTURE-CONVERTED-SHELL") {
					t.Fatal("Timer introduced another claim/resolve/whole conversion or lost converted main")
				}
				var repeat bytes.Buffer
				if err := RenderHorseTerminalWithShell(&repeat, ctx, v, s); err == nil || repeat.Len() != 0 {
					t.Fatal("Timer permitted reuse of original prepared lease")
				}
			})
		}
	}
}

func TestHorseCustomPasswordRefreshEmptyKeepsOriginalDocument(t *testing.T) {
	for _, version := range []string{"3", "4"} {
		ctx := context.Background()
		v := horsePasswordShellTestView(version)
		original := horsePasswordShellTestProvider(ctx, v)
		withEmpty := horsePasswordRefreshTestProvider(ctx, v, "", "")
		var before, after bytes.Buffer
		if err := RenderHorseTerminalWithShell(&before, ctx, v, original); err != nil {
			t.Fatal(err)
		}
		if err := RenderHorseTerminalWithShell(&after, ctx, v, withEmpty); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before.Bytes(), after.Bytes()) || len(horsePasswordRefreshTestContents(t, after.Bytes())) != 0 {
			t.Fatal("empty typed Timer changed original no-refresh output")
		}
	}
}

func TestHorseCustomPasswordRefreshMissingDuplicateMismatchAndAuthorityReject(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prepare func(*HorsePasswordShellDocument)
		edit    func(*HorsePasswordShellDocument)
	}{
		{"missing", nil, func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, horsePasswordRefreshTestMeta, "", 1)
		}},
		{"duplicate", nil, func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, horsePasswordRefreshTestMeta, horsePasswordRefreshTestMeta+horsePasswordRefreshTestMeta, 1)
		}},
		{"mismatch", nil, func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, "{{.RefreshContent}}", "23;url=/games/horse/index.html?siteid=1000", 1)
		}},
		{"forged-fixed-two", nil, func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, "{{.RefreshContent}}", "2;url=/games/horse/index.html?siteid=1000", 1)
		}},
		{"appended-sid", nil, func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, "{{.RefreshContent}}", "7;url=/games/horse/index.html?siteid=1000&amp;sid=synthetic-terminal-sid", 1)
		}},
		{"values-cannot-authorize", func(d *HorsePasswordShellDocument) {
			d.Values["refresh"] = d.RefreshContent
			d.Template = strings.Replace(d.Template, "{{.RefreshContent}}", `{{index .Values "refresh"}}`, 1)
		}, func(d *HorsePasswordShellDocument) {
			d.Values["refresh"] = "23;url=/games/horse/index.html?siteid=1000"
		}},
		{"body", nil, func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, horsePasswordRefreshTestMeta, "", 1)
			d.Template = strings.Replace(d.Template, "</main>", "</main>"+horsePasswordRefreshTestMeta, 1)
		}},
		{"empty-ledger-with-meta", func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, `{{if .RefreshContent}}`+horsePasswordRefreshTestMeta+`{{end}}`, `<meta http-equiv="refresh" content="7;url=/games/horse/index.html?siteid=1000">`, 1)
		}, func(d *HorsePasswordShellDocument) {
			d.RefreshContent = ""
		}},
		{"extra-event", nil, func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, `<meta http-equiv="refresh"`, `<meta onload="alert(1)" http-equiv="refresh"`, 1)
		}},
		{"extra-charset", nil, func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, `<meta http-equiv="refresh"`, `<meta charset="utf-8" http-equiv="refresh"`, 1)
		}},
		{"repeat-content-attribute", nil, func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, `<meta http-equiv="refresh"`, `<meta content="{{.RefreshContent}}" http-equiv="refresh"`, 1)
		}},
		{"form-event-still-rejects", nil, func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, `<form name="go"`, `<form name="go" onsubmit="return false"`, 1)
		}},
		{"password-readonly-still-rejects", nil, func(d *HorsePasswordShellDocument) {
			d.Template = strings.Replace(d.Template, `type="password" name="needpassword"`, `type="password" readonly name="needpassword"`, 1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			v := horsePasswordShellTestView("4")
			baseline := horsePasswordRefreshTestProvider(ctx, v, "7;url=/games/horse/index.html?siteid=1000", "")
			if tc.prepare != nil {
				tc.prepare(baseline.document)
			}
			horsePasswordRefreshValidBaseline(t, ctx, v, baseline)
			s := horsePasswordRefreshTestProvider(ctx, v, "7;url=/games/horse/index.html?siteid=1000", "")
			if tc.prepare != nil {
				tc.prepare(s.document)
			}
			tc.edit(s.document)
			var out bytes.Buffer
			if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err == nil || out.Len() != 0 || s.claimCalls != 1 || s.calls != 0 || s.wholeCalls != 0 {
				t.Fatal("unclaimed/altered Timer or control authority accepted or wrote partial output")
			}
		})
	}
}

func TestHorseCustomPasswordRefreshUnsafeTypedContentRejects(t *testing.T) {
	for _, content := range []string{
		"7", ";url=/games/horse/index.html", "7;url=", "7;URL=/games/horse/index.html",
		strings.Repeat("x", 16385), "7;url=/games/horse/index.html\x00", "7;url=/games/horse/index.html\n", "7;url=/games/horse/index.html\u0085", "7;url=/games/horse/\xff",
		"7;url=javascript:alert(1)", "7;url=data:text/html,fixture", "7;url=ftp://fixture.invalid/index.html", "7;url=http:fixture", "7;url=https:/fixture", "7;url=//fixture.invalid/index.html",
		"7;url=/\\fixture.invalid/index.html",
		"7;url=https://user:password@fixture.invalid/index.html", "7;url=https://fixture.invalid/%ZZ",
		"7;url=https://fixture.invalid/games/horse/index.aspx?siteid=1000", "7;url=/games/horse/index%252Easpx", "7;url=/games/horse/index.html?backurl=%2Fold.aspx",
		"7;url=/games/horse/index.html?N=secret", "7;url=/games/horse/index.html?n=secret", "7;url=/games/horse/index.html?needpassword=secret", "7;url=/games/horse/index.html?Password=secret",
		"7;url=/games/horse/index.html?backurl=%2Fgames%2Fhorse%2Findex.html%3FN%3Dsecret",
	} {
		ctx := context.Background()
		v := horsePasswordShellTestView("3")
		horsePasswordRefreshValidBaseline(t, ctx, v, horsePasswordRefreshTestProvider(ctx, v, "7;url=/games/horse/index.html?siteid=1000", ""))
		s := horsePasswordRefreshTestProvider(ctx, v, "7;url=/games/horse/index.html?siteid=1000", "")
		s.document.RefreshContent = content
		var out bytes.Buffer
		if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err == nil || out.Len() != 0 || s.claimCalls != 1 || s.calls != 0 || s.wholeCalls != 0 {
			t.Fatalf("invalid typed Timer accepted or wrote: %q", content)
		}
	}
}

func TestHorseCustomPasswordRawRefreshCredentialsRejectBeforeClaim(t *testing.T) {
	for _, target := range []string{
		"http://fixture.invalid/old.aspx?N=secret",
		"http://fixture.invalid/old.aspx?n=secret",
		"http://fixture.invalid/old.aspx?backurl=%2Fold.aspx%3Fneedpassword%3Dsecret",
	} {
		ctx := context.Background()
		v := horsePasswordShellTestView("3")
		v.CustomPasswordShell.RawInput = strings.Replace(v.CustomPasswordShell.RawInput, "</head>", `<meta http-equiv="refresh" content="7;url=http://fixture.invalid/old.aspx"></head>`, 1)
		horsePasswordRefreshValidBaseline(t, ctx, v, horsePasswordRefreshTestProvider(ctx, v, "7;url=/games/horse/index.html", ""))
		v.CustomPasswordShell.RawInput = strings.Replace(v.CustomPasswordShell.RawInput, "http://fixture.invalid/old.aspx", template.HTMLEscapeString(target), 1)
		s := horsePasswordRefreshTestProvider(ctx, v, "7;url=/games/horse/index.html", "")
		var out bytes.Buffer
		if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err == nil || out.Len() != 0 || s.claimCalls != 0 {
			t.Fatal("raw original refresh credential reached prepared claim")
		}
	}
}

func TestHorseCustomPasswordRefreshClonePreservesDedicatedAuthority(t *testing.T) {
	d := horsePasswordShellTestDocument(horsePasswordShellTestView("3"))
	d.RefreshContent = "007;url=https://fixture.invalid/index.html?b=2&a=1"
	d.Lists["row"] = []HomepageItem{{Key: "row", Label: "owned"}}
	clone := CloneHorsePasswordShellDocument(d)
	if clone.RefreshContent != d.RefreshContent || clone.Values == nil || clone.Lists["empty"] == nil {
		t.Fatal("clone lost exact typed Timer or changed source data shape")
	}
	clone.RefreshContent = "changed"
	clone.Values["converted_tip"] = "changed"
	clone.Lists["row"][0].Label = "changed"
	if d.RefreshContent == "changed" || d.Values["converted_tip"] == "changed" || d.Lists["row"][0].Label == "changed" || CloneHorsePasswordShellDocument(&HorsePasswordShellDocument{}).RefreshContent != "" {
		t.Fatal("clone aliases metadata or changes optional zero shape")
	}
	zero := CloneHorsePasswordShellDocument(&HorsePasswordShellDocument{})
	empty := CloneHorsePasswordShellDocument(&HorsePasswordShellDocument{Values: map[string]string{}, Lists: map[string][]HomepageItem{}})
	if CloneHorsePasswordShellDocument(nil) != nil || zero.Values != nil || zero.Lists != nil || empty.Values == nil || empty.Lists == nil || len(empty.Values) != 0 || len(empty.Lists) != 0 {
		t.Fatal("clone loses nil versus empty map ownership shape")
	}
}

func TestHorseCustomPasswordRawRefreshAmbiguousAttributesCannotHideCredentials(t *testing.T) {
	for _, meta := range []string{
		`<meta http-equiv="refresh" content="7;url=/old.aspx?N=secret" content="7;url=/old.aspx">`,
		`<meta http-equiv="refresh" http-equiv="other" content="7;url=/old.aspx?N=secret">`,
	} {
		ctx := context.Background()
		v := horsePasswordShellTestView("3")
		safeMeta := strings.ReplaceAll(meta, "?N=secret", "")
		v.CustomPasswordShell.RawInput = strings.Replace(v.CustomPasswordShell.RawInput, "</head>", safeMeta+"</head>", 1)
		horsePasswordRefreshValidBaseline(t, ctx, v, horsePasswordRefreshTestProvider(ctx, v, "7;url=/games/horse/index.html", ""))
		v.CustomPasswordShell.RawInput = strings.Replace(v.CustomPasswordShell.RawInput, safeMeta, meta, 1)
		s := horsePasswordRefreshTestProvider(ctx, v, "7;url=/games/horse/index.html", "")
		var out bytes.Buffer
		if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err == nil || out.Len() != 0 || s.claimCalls != 0 {
			t.Fatal("ambiguous raw refresh hid a credential before claim")
		}
	}
}

func TestHorseCustomPasswordRefreshCannotMaskSharedHeadAlterations(t *testing.T) {
	ctx := context.Background()
	v := horsePasswordShellTestView("3")
	content := "7;url=https://fixture.invalid/games/horse/index.html?siteid=1000"
	s := horsePasswordRefreshTestProvider(ctx, v, content, "")
	var valid bytes.Buffer
	if err := RenderHorseTerminalWithShell(&valid, ctx, v, s); err != nil {
		t.Fatal(err)
	}
	before := CloneHorseTerminalView(v)
	before.CustomPasswordShell = nil
	var baseline bytes.Buffer
	if err := RenderHorseTerminal(&baseline, before); err != nil {
		t.Fatal(err)
	}
	layout, err := newPageLayout(v.PageContext, horseTerminalTitle(v))
	if err != nil {
		t.Fatal(err)
	}
	footer, err := validatedNativeExternalFooterLinks(layout.Footer, layout.SiteID)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"interrupt-shared-head", "before-shared-head", "extra-title", "extra-viewport", "missing-shared-resource"} {
		t.Run(name, func(t *testing.T) {
			doc, err := readLayoutDocument(valid.Bytes(), footer)
			if err != nil {
				t.Fatal(err)
			}
			nodes := significantChildren(doc.head)
			refresh := nodes[len(nodes)-1]
			if refresh.Data != "meta" || nodeAttr(refresh, "http-equiv") != "refresh" || len(nodes) < 3 {
				t.Fatal("fixture lacks final owned Timer and complete shared head")
			}
			switch name {
			case "interrupt-shared-head":
				doc.head.RemoveChild(refresh)
				doc.head.InsertBefore(refresh, nodes[1])
			case "before-shared-head":
				doc.head.RemoveChild(refresh)
				doc.head.InsertBefore(refresh, nodes[0])
			case "extra-title":
				n := &html.Node{Type: html.ElementNode, Data: "title"}
				n.AppendChild(&html.Node{Type: html.TextNode, Data: "extra"})
				doc.head.AppendChild(n)
			case "extra-viewport":
				doc.head.AppendChild(&html.Node{Type: html.ElementNode, Data: "meta", Attr: []html.Attribute{{Key: "name", Val: "viewport"}, {Key: "content", Val: "changed"}}})
			case "missing-shared-resource":
				doc.head.RemoveChild(nodes[len(nodes)-2])
			}
			root := doc.root
			for root.Parent != nil {
				root = root.Parent
			}
			var changed bytes.Buffer
			if err := html.Render(&changed, root); err != nil {
				t.Fatal(err)
			}
			if err := validateHorsePasswordShellDocumentWithRefresh(changed.Bytes(), baseline.Bytes(), v, layout, content); err == nil {
				t.Fatal("owned refresh masked altered/shared-head authority")
			}
		})
	}
	if err := validateHorsePasswordShellDocument(valid.Bytes(), baseline.Bytes(), v, layout); err == nil {
		t.Fatal("legacy empty-ledger validator accepted a refresh")
	}
}

func TestHorseDefaultAndTipCannotClaimCustomPasswordRefresh(t *testing.T) {
	for _, kind := range []HorseTerminalKind{HorseTerminalPassword, HorseTerminalTip} {
		for _, version := range []string{"1", "2", "3", "4"} {
			ctx := context.Background()
			v := horseTestTerminal(kind, version)
			s := &horsePasswordShellTestService{document: &HorsePasswordShellDocument{RefreshContent: "7;url=/games/horse/index.html"}}
			var out bytes.Buffer
			if err := RenderHorseTerminalWithShell(&out, ctx, v, s); err != nil {
				t.Fatal(err)
			}
			if s.claimCalls != 0 || s.calls != 0 || s.wholeCalls != 0 || len(horsePasswordRefreshTestContents(t, out.Bytes())) != 0 || !strings.Contains(out.String(), "actual-terminal-content") {
				t.Fatal("default/tip branch gained custom Timer claim capability")
			}
		}
	}
}
