package frontend

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestSigninNativeDocumentInvokesBodyAndKeepsBaseUnexecuted(t *testing.T) {
	cases := []struct {
		kind    SigninKind
		content string
	}{
		{SigninIndex, "real mood"},
		{SigninNew, "stored mood"},
		{SigninFengYun, "Top27."},
	}
	for _, item := range cases {
		for _, version := range []string{"1", "2", "11"} {
			view := signinFixture(item.kind)
			view.SourceVersion = version
			view.Admission.Manager = false
			for attempt := 0; attempt < 2; attempt++ {
				var output bytes.Buffer
				if err := RenderSignin(&output, view); err != nil {
					t.Fatal(item.kind, version, attempt, err)
				}
				body := output.String()
				if !strings.HasPrefix(body, "<!doctype html>") || !strings.HasSuffix(strings.TrimSpace(body), "</body></html>") {
					t.Fatal("Signin body was rendered without the native document", item.kind, version)
				}
				for _, tag := range []string{"<!doctype html>", "<html ", "</html>", "<head>", "</head>", "<body ", "</body>"} {
					if strings.Count(body, tag) != 1 {
						t.Fatal("missing or duplicate document tag", tag)
					}
				}
				doc, err := html.Parse(strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				var main, head, documentBody *html.Node
				var slots []string
				var walk func(*html.Node)
				walk = func(n *html.Node) {
					if n.Type == html.ElementNode {
						if n.Data == "head" {
							head = n
						}
						if n.Data == "body" {
							documentBody = n
						}
						if slot := nodeAttr(n, "data-native-slot"); slot != "" {
							slots = append(slots, slot)
							if slot == "body" {
								main = n
							}
						}
					}
					for child := n.FirstChild; child != nil; child = child.NextSibling {
						walk(child)
					}
				}
				walk(doc)
				if strings.Join(slots, ",") != "header,body,footer" || head == nil || documentBody == nil || !nodeClass(documentBody, "kl-native") {
					t.Fatal("Signin did not retain the complete shared native shell")
				}
				if main == nil || main.Data != "main" || nodeAttr(main, "data-signin-kind") != string(item.kind) || nodeAttr(main, "data-source-version") != version {
					t.Fatal("native document did not invoke the prepared Signin page")
				}
				insideBody := false
				for n := main.Parent; n != nil; n = n.Parent {
					if n == documentBody {
						insideBody = true
					}
				}
				renderedMain := renderHTMLNode(main)
				if !insideBody || !strings.Contains(renderedMain, item.content) {
					t.Fatal("Signin branch content was absent from the protected body", item.kind, version)
				}
				if !strings.Contains(renderHTMLNode(head), "<title>") || !strings.Contains(renderHTMLNode(head), "stylesheet") {
					t.Fatal("Signin omitted shared native head resources")
				}
				if _, err := signinTemplate.Clone(); err != nil {
					t.Fatal("Signin executed its reusable base template", err)
				}
			}
		}
	}
}
