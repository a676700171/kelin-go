package frontend

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func nativeLayoutDownloadTestBaseline(t *testing.T, view MemberAlbumView) ([]byte, nativeLayoutData) {
	t.Helper()
	view.CustomLayout = nil
	var baseline bytes.Buffer
	if err := RenderMemberAlbum(&baseline, view); err != nil {
		t.Fatal("default resize baseline failed", err)
	}
	album, err := memberAlbumPrepare(view)
	if err != nil {
		t.Fatal(err)
	}
	page := ClonePageContext(album.View.PageContext)
	page.Stylesheets = append(page.Stylesheets, MemberAlbumStylesheetPath+"?v=20261117-original-v1")
	album.Layout, err = newPageLayout(page, album.View.Title)
	if err != nil {
		t.Fatal(err)
	}
	data := nativeLayoutData{Layout: album.Layout, Page: album}
	if err := validateLayoutDocument(baseline.Bytes(), baseline.Bytes(), data); err != nil {
		t.Fatal("complete baseline approval failed", err)
	}
	return append([]byte(nil), baseline.Bytes()...), data
}

func TestNativeLayoutApprovedResizeDownloadsRepeatDefaultAndCustom(t *testing.T) {
	for _, variant := range []string{"HTML", "TEXT"} {
		for _, success := range []bool{false, true} {
			view := memberAlbumFixture(MemberAlbumResize, variant)
			if success {
				view = memberAlbumFixtureSuccess(MemberAlbumResize)
				view.Variant = variant
			}
			baseline, data := nativeLayoutDownloadTestBaseline(t, view)
			for _, custom := range []bool{false, true} {
				if custom {
					view.CustomLayout = memberAlbumNativeWiringCustomLayout(".Page")
				}
				before, err := json.Marshal(view)
				if err != nil {
					t.Fatal(err)
				}
				var first bytes.Buffer
				for repeat := 0; repeat < 3; repeat++ {
					var output bytes.Buffer
					if err := RenderMemberAlbum(&output, view); err != nil {
						t.Fatal("repeat default/custom resize failed", variant, success, custom, repeat, err)
					}
					if repeat == 0 {
						first.Write(output.Bytes())
					} else if !bytes.Equal(first.Bytes(), output.Bytes()) {
						t.Fatal("resize output changed between private render instances")
					}
					if err := validateLayoutDocument(output.Bytes(), baseline, data); err != nil {
						t.Fatal("custom changed complete protected download body", err)
					}
					album := data.Page.(memberAlbumData)
					links := append([]BookListLink{*album.View.Editor.OriginalDownload}, album.GeneratedFiles...)
					for _, link := range links {
						if strings.Count(output.String(), nativeLayoutAlbumDownloadSignature(link)) != 1 {
							t.Fatal("actual original/generated download anchor was lost or duplicated", link.Key)
						}
					}
				}
				after, err := json.Marshal(view)
				if err != nil || !bytes.Equal(before, after) {
					t.Fatal("approval mutated actual producer state", err)
				}
				if clone, err := memberAlbumTemplate.Clone(); err != nil || clone == memberAlbumTemplate {
					t.Fatal("shared album template was executed instead of privately cloned", err)
				}
			}
		}
	}
}

func TestNativeLayoutApprovedDownloadRejectsAnchorMutationsAndMovement(t *testing.T) {
	baseline, data := nativeLayoutDownloadTestBaseline(t, memberAlbumFixtureSuccess(MemberAlbumResize))
	album := data.Page.(memberAlbumData)
	original := nativeLayoutAlbumDownloadSignature(*album.View.Editor.OriginalDownload)
	if strings.Count(string(baseline), original) != 1 {
		t.Fatal("attack fixture lacks exact original anchor")
	}
	mutations := map[string]func(string) string{
		"removed":   func(s string) string { return strings.Replace(s, original, "", 1) },
		"duplicate": func(s string) string { return strings.Replace(s, original, original+original, 1) },
		"label": func(s string) string {
			return strings.Replace(s, original, strings.Replace(original, "Original download", "Changed download", 1), 1)
		},
		"attribute": func(s string) string {
			return strings.Replace(s, original, strings.Replace(original, "<a ", `<a download="new" `, 1), 1)
		},
		"external": func(s string) string {
			return strings.Replace(s, original, strings.Replace(original, "/album/upload/p7.jpg", "https://example.invalid/p7.jpg", 1), 1)
		},
		"legacy": func(s string) string {
			return strings.Replace(s, original, strings.Replace(original, "/album/upload/p7.jpg", "/album/upload/p7.aspx", 1), 1)
		},
		"encoded-legacy": func(s string) string {
			return strings.Replace(s, original, strings.Replace(original, "/album/upload/p7.jpg", "/album/upload/p7%252easpx", 1), 1)
		},
		"traversal": func(s string) string {
			return strings.Replace(s, original, strings.Replace(original, "/album/upload/p7.jpg", "/album/upload/%2e%2e/p7.jpg", 1), 1)
		},
		"other-file": func(s string) string {
			return strings.Replace(s, original, strings.Replace(original, "p7.jpg", "other.jpg", 1), 1)
		},
		"wrapped": func(s string) string { return strings.Replace(s, original, "<div>"+original+"</div>", 1) },
		"body-position": func(s string) string {
			return strings.Replace(strings.Replace(s, original, "", 1), "</main>", original+"</main>", 1)
		},
		"outside-body-slot": func(s string) string {
			return strings.Replace(strings.Replace(s, original, "", 1), "</body>", original+"</body>", 1)
		},
		"head": func(s string) string {
			return strings.Replace(strings.Replace(s, original, "", 1), "</head>", original+"</head>", 1)
		},
		"footer": func(s string) string {
			return strings.Replace(strings.Replace(s, original, "", 1), "</footer>", original+"</footer>", 1)
		},
		"area": func(s string) string { return strings.Replace(s, original, `<area href="/album/upload/p7.jpg">`, 1) },
		"form-action": func(s string) string {
			return strings.Replace(s, original, `<form action="/album/upload/p7.jpg"></form>`, 1)
		},
		"srcset-legacy": func(s string) string {
			return strings.Replace(s, original, original+`<img srcset="/album/upload/p7.aspx 1x">`, 1)
		},
		"server-script": func(s string) string {
			return strings.Replace(s, original, original+`<script language="C#"></script>`, 1)
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			changed := mutate(string(baseline))
			if changed == string(baseline) {
				t.Fatal("mutation did not reach fixture")
			}
			if err := validateLayoutDocument([]byte(changed), baseline, data); err == nil {
				t.Fatal("download approval widened beyond exact protected baseline node")
			}
		})
	}
}

func TestNativeLayoutApprovedDownloadRejectsCustomInjectionAtomically(t *testing.T) {
	for _, extra := range []string{
		`<a href="/album/upload/p7.jpg" data-album-link="original">Original download</a>`,
		`<a href="https://example.invalid/p7.jpg">External file</a>`,
		`<a href="/album/upload/%2e%2e/p7.jpg">Traversal</a>`,
		`<form action="/album/upload/p7.jpg"></form>`,
		`<img srcset="/album/upload/p7.aspx 1x">`,
		`<script runat="server"></script>`,
	} {
		view := memberAlbumFixtureSuccess(MemberAlbumResize)
		view.CustomLayout = memberAlbumNativeWiringCustomLayout(".Page")
		view.CustomLayout.Template = strings.Replace(view.CustomLayout.Template, "</body>", extra+"</body>", 1)
		var output bytes.Buffer
		if err := RenderMemberAlbum(&output, view); err == nil || output.Len() != 0 {
			t.Fatal("custom download injection did not fail atomically", extra)
		}
	}
}

func TestNativeLayoutDownloadLedgerRequiresActualTypedAdmissionAndReceipt(t *testing.T) {
	baseline, data := nativeLayoutDownloadTestBaseline(t, memberAlbumFixtureSuccess(MemberAlbumResize))
	for _, change := range []string{"untyped", "safe", "password", "wrong-kind", "missing-admission", "missing-receipt", "no-readback", "changed-generated"} {
		view := memberAlbumFixtureSuccess(MemberAlbumResize)
		album, err := memberAlbumPrepare(view)
		if err != nil {
			t.Fatal(err)
		}
		bad := data
		switch change {
		case "untyped":
			bad.Page = view
		case "safe":
			album.Safe = true
		case "password":
			album.PasswordGate = true
		case "wrong-kind":
			album.View.Kind = MemberAlbumEdit
		case "missing-admission":
			album.View.Admission = nil
		case "missing-receipt":
			album.View.Receipt = nil
		case "no-readback":
			album.View.Receipt.ReadBackVerified = false
		case "changed-generated":
			album.GeneratedFiles[0].URL = "/album/upload/other.jpg"
		}
		if change != "untyped" {
			bad.Page = album
		}
		if err := validateLayoutDocument(baseline, baseline, bad); err == nil {
			t.Fatal("unvalidated data gained file-anchor permission", change)
		}
	}
}

func TestNativeLayoutDownloadLedgerConsumesCompleteNodeSlotPositionAndCount(t *testing.T) {
	baseline, data := nativeLayoutDownloadTestBaseline(t, memberAlbumFixtureSuccess(MemberAlbumResize))
	approved, err := nativeLayoutBaselineDownloads(baseline, data)
	if err != nil || len(approved) != 2 {
		t.Fatal("original and actual generated approvals are missing", err)
	}
	root, err := html.Parse(bytes.NewReader(baseline))
	if err != nil {
		t.Fatal(err)
	}
	remaining := approved.copy()
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if key, ok := nativeLayoutDownloadNodeKey(n); ok && approved[key] > 0 {
			if !remaining.consume(n) || remaining.consume(n) {
				t.Fatal("download ledger did not enforce exact baseline count")
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	if !remaining.complete() || approved.complete() {
		t.Fatal("baseline and custom approval ledgers shared mutable state")
	}
}

func TestNativeLayoutDownloadLegacyReadersRemainClosed(t *testing.T) {
	baseline, data := nativeLayoutDownloadTestBaseline(t, memberAlbumFixture(MemberAlbumResize, "HTML"))
	if _, err := readLayoutDocument(baseline); err == nil {
		t.Fatal("untyped document reader gained URL-only download permission")
	}
	album := data.Page.(memberAlbumData)
	anchor, err := html.Parse(strings.NewReader(nativeLayoutAlbumDownloadSignature(*album.View.Editor.OriginalDownload)))
	if err != nil {
		t.Fatal(err)
	}
	var find func(*html.Node) *html.Node
	find = func(n *html.Node) *html.Node {
		if n.Type == html.ElementNode && n.Data == "a" {
			return n
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if found := find(child); found != nil {
				return found
			}
		}
		return nil
	}
	if node := find(anchor); node == nil || validateLayoutURLs(node) == nil {
		t.Fatal("legacy per-node URL validator gained file permission")
	}
}

func TestNativeLayoutDownloadBaselineCannotInventOrDuplicateTypedAnchor(t *testing.T) {
	baseline, data := nativeLayoutDownloadTestBaseline(t, memberAlbumFixture(MemberAlbumResize, "HTML"))
	album := data.Page.(memberAlbumData)
	original := nativeLayoutAlbumDownloadSignature(*album.View.Editor.OriginalDownload)
	for _, changed := range []string{
		strings.Replace(string(baseline), original, "", 1),
		strings.Replace(string(baseline), original, original+original, 1),
		strings.Replace(string(baseline), original, original+`<a href="/album/upload/other.jpg">Other file</a>`, 1),
	} {
		if err := validateLayoutDocument([]byte(changed), []byte(changed), data); err == nil {
			t.Fatal("baseline was mistaken for unconditional file-anchor authority")
		}
	}
}

func TestNativeLayoutApprovedSourceHTTPAndHTTPSDownloadsKeepDescriptorParity(t *testing.T) {
	for _, scheme := range []string{"http", "https"} {
		for _, variant := range []string{"HTML", "TEXT"} {
			for _, success := range []bool{false, true} {
				view := memberAlbumFixture(MemberAlbumResize, variant)
				if success {
					view = memberAlbumFixtureSuccess(MemberAlbumResize)
					view.Variant = variant
					view.Editor.GeneratedDownloads[len(view.Editor.GeneratedDownloads)-1].URL = scheme + "://example.invalid/album/upload/resized7.jpg"
				}
				view.Editor.OriginalDownload.URL = scheme + "://example.invalid/album/upload/p7.jpg"
				if err := memberAlbumFileURL(view.Editor.OriginalDownload.URL); err != nil {
					t.Fatal("fixture is not approved by the existing source file validator", err)
				}
				if err := memberAlbumDownload(*view.Editor.OriginalDownload, view); err != nil {
					t.Fatal("fixture is not approved by the existing source download validator", err)
				}
				baseline, data := nativeLayoutDownloadTestBaseline(t, view)
				view.CustomLayout = memberAlbumNativeWiringCustomLayout(".Page")
				for repeat := 0; repeat < 2; repeat++ {
					var output bytes.Buffer
					if err := RenderMemberAlbum(&output, view); err != nil {
						t.Fatal("custom layout narrowed existing source-approved HTTP/HTTPS downloads", scheme, variant, success, err)
					}
					if err := validateLayoutDocument(output.Bytes(), baseline, data); err != nil {
						t.Fatal("custom did not preserve exact source-approved descriptor body", err)
					}
				}
				original := nativeLayoutAlbumDownloadSignature(*view.Editor.OriginalDownload)
				for name, changed := range map[string]string{
					"origin":                     strings.Replace(string(baseline), original, strings.Replace(original, "example.invalid", "other.invalid", 1), 1),
					"new-anchor":                 strings.Replace(string(baseline), "</main>", original+"</main>", 1),
					"new-approved-origin-anchor": strings.Replace(string(baseline), "</main>", strings.Replace(original, "example.invalid", "other.invalid", 1)+"</main>", 1),
				} {
					if err := validateLayoutDocument([]byte(changed), baseline, data); err == nil {
						t.Fatal("source-approved external descriptor became URL/origin-wide permission", name)
					}
				}
			}
		}
	}
}

func TestNativeLayoutSourceDownloadParityKeepsExistingRejectedValuesClosed(t *testing.T) {
	for _, value := range []string{
		"https://example.invalid/album/upload/p7.jpg?secret=x",
		"http://example.invalid/album/upload/p7.jpg?password=x",
		"https://example.invalid/album/upload/p7.jpg?sid=x",
		"javascript:alert(1)",
		"data:image/png;base64,AAAA",
		"//example.invalid/album/upload/p7.jpg",
		"https://example.invalid/album/upload/%2e%2e/p7.jpg",
		"/album/upload/../p7.jpg",
		"https://example.invalid/album/upload/p7.aspx",
		"/album/upload/p7%252easpx",
	} {
		view := memberAlbumFixture(MemberAlbumResize, "HTML")
		view.Editor.OriginalDownload.URL = value
		if err := memberAlbumFileURL(value); err == nil {
			t.Fatal("negative test invented a restriction not present in the source validator", value)
		}
		if err := memberAlbumDownload(*view.Editor.OriginalDownload, view); err == nil {
			t.Fatal("source download validator unexpectedly admits a rejected file", value)
		}
		if err := nativeLayoutApprovedAlbumFile(*view.Editor.OriginalDownload, view); err == nil {
			t.Fatal("layout parity bypassed existing file rejection", value)
		}
		view.CustomLayout = memberAlbumNativeWiringCustomLayout(".Page")
		var output bytes.Buffer
		if err := RenderMemberAlbum(&output, view); err == nil || output.Len() != 0 {
			t.Fatal("source-rejected file was rendered by custom layout", value)
		}
	}
}
