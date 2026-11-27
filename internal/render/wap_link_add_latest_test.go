package render

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func latestLinkRenderFixture() (*auth.WAPLinkAddLatestState, WAPLinkAddLatestRenderSteps, *strings.Builder) {
	base, p, out := linkShellFixture("1")
	s := auth.NewWAPLinkAddLatestState(legacy.TextFromString("saved"), legacy.TextFromString("8"))
	s.WAPLinkAddState = base
	s.LinkPaths = auth.WAPLinkPagePaths{Add: "/link/admin_wapadd.html", List: "/link/book_list.html", Home: "/"}
	s.Title, s.Content = legacy.TextFromString("title"), legacy.TextFromString("content")
	s.Num = 3
	p.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) { panic("latest template must not call GetVS") }
	return s, WAPLinkAddLatestRenderSteps{p}, out
}

func latestLinkAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func latestLinkNodes(root *html.Node, predicate func(*html.Node) bool) []*html.Node {
	var nodes []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if predicate(n) {
			nodes = append(nodes, n)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return nodes
}
func latestLinkForm(n *html.Node) *html.Node {
	for parent := n.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == html.ElementNode && parent.Data == "form" {
			return parent
		}
	}
	return nil
}

func TestRenderWAPLinkAddLatest_DOMContract(t *testing.T) {
	s, p, out := latestLinkRenderFixture()
	if err := RenderWAPLinkAddLatest(s, p); err != nil {
		t.Fatal(err)
	}
	doc, err := html.Parse(strings.NewReader(out.String()))
	if err != nil {
		t.Fatal(err)
	}
	forms := latestLinkNodes(doc, func(n *html.Node) bool { return n.Data == "form" })
	if len(forms) != 2 || latestLinkAttr(forms[0], "name") != "g1" || latestLinkAttr(forms[0], "method") != "get" || latestLinkAttr(forms[1], "name") != "gt" || latestLinkAttr(forms[1], "enctype") != "multipart/form-data" {
		t.Fatal(out.String())
	}
	for _, form := range forms {
		if latestLinkAttr(form, "action") != "/link/admin_wapadd.html" {
			t.Fatal("native form action", out.String())
		}
	}
	options := latestLinkNodes(forms[0], func(n *html.Node) bool { return n.Data == "option" })
	if len(options) != 7 || latestLinkAttr(options[0], "value") != "3" {
		t.Fatal("number options", out.String())
	}
	for i := 1; i <= 6; i++ {
		if latestLinkAttr(options[i], "value") != string(rune('0'+i)) {
			t.Fatal("number option", i)
		}
	}
	files := latestLinkNodes(doc, func(n *html.Node) bool { return n.Data == "input" && latestLinkAttr(n, "type") == "file" })
	if len(files) != 3 {
		t.Fatal("file count", len(files))
	}
	for _, file := range files {
		if latestLinkForm(file) != forms[1] || latestLinkAttr(file, "name") != "book_file" {
			t.Fatal("file form ownership")
		}
	}
	for _, name := range []string{"swidth", "sheight"} {
		nodes := latestLinkNodes(doc, func(n *html.Node) bool { return n.Data == "input" && latestLinkAttr(n, "name") == name })
		if len(nodes) != 1 || latestLinkForm(nodes[0]) != nil || latestLinkAttr(nodes[0], "form") != latestLinkAttr(forms[1], "id") || latestLinkAttr(nodes[0], "form") != "link-add-upload" {
			t.Fatal("dimensions must retain their position and submit with the upload form", name, out.String())
		}
	}
	classes := latestLinkNodes(doc, func(n *html.Node) bool { return latestLinkAttr(n, "name") == "toclassid" })
	if len(classes) != 1 || latestLinkAttr(classes[0], "type") != "hidden" || latestLinkAttr(classes[0], "value") != "42" {
		t.Fatal("unique class hidden", out.String())
	}
	for _, class := range []string{"subtitle", "content", "btBox", "bt2"} {
		if len(latestLinkNodes(doc, func(n *html.Node) bool { return latestLinkAttr(n, "class") == class })) != 1 {
			t.Fatal("class", class, out.String())
		}
	}
	if !strings.HasPrefix(out.String(), "TOP<div class=\"subtitle\">") || !strings.HasSuffix(out.String(), "</div></div>DOWN") || strings.Contains(out.String(), ".aspx") || strings.Contains(out.String(), "&amp;sid=raw-sid\">返回") {
		t.Fatal(out.String())
	}
}

func TestRenderWAPLinkAddLatest_WeChatAndRejectionKeepForm(t *testing.T) {
	s, p, out := latestLinkRenderFixture()
	s.Layout = legacy.TextFromString("1")
	s.INFO = legacy.TextFromString("LOCK")
	s.Classes = nil
	if err := RenderWAPLinkAddLatest(s, p); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"微信名称", "微信号", "book_weixin", "微信地址", "微信简介", "name=\"gt\"", "<select name=\"toclassid\">", "btBox", "DOWN"} {
		if !strings.Contains(out.String(), part) {
			t.Fatal("missing", part, out.String())
		}
	}
	if strings.Contains(out.String(), "swidth") || strings.Contains(out.String(), "name=\"g1\"") {
		t.Fatal(out.String())
	}
}

func TestRenderWAPLinkAddLatest_SuccessAndNativePathRequirement(t *testing.T) {
	s, p, out := latestLinkRenderFixture()
	s.INFO = legacy.TextFromString("OK")
	s.AutoCheck = legacy.TextFromString("1")
	if err := RenderWAPLinkAddLatest(s, p); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "<form") || !strings.Contains(out.String(), "审核后显示") || !strings.HasSuffix(out.String(), "DOWN") {
		t.Fatal(out.String())
	}
	s, p, out = latestLinkRenderFixture()
	s.LinkPaths.Add = ""
	if err := RenderWAPLinkAddLatest(s, p); !errors.Is(err, ErrWAPLinkAddShellPending) || out.Len() != 0 {
		t.Fatal(err, out.String())
	}
}

func TestRenderWAPLinkAddLatest_PropagatesHelperAndWriterErrors(t *testing.T) {
	fault := errors.New("latest render sentinel")
	t.Run("lang", func(t *testing.T) {
		s, p, out := latestLinkRenderFixture()
		p.Lang = func(legacy.Text) (legacy.Text, error) { return nil, fault }
		if err := RenderWAPLinkAddLatest(s, p); !errors.Is(err, fault) || out.Len() != 0 {
			t.Fatal(err, out.String())
		}
	})
	t.Run("writer", func(t *testing.T) {
		s, p, out := latestLinkRenderFixture()
		n := 0
		p.Response = func() (func(legacy.Text) error, error) {
			return func(v legacy.Text) error {
				n++
				if n == 2 {
					return fault
				}
				out.WriteString(v.String())
				return nil
			}, nil
		}
		if err := RenderWAPLinkAddLatest(s, p); !errors.Is(err, fault) || out.String() != "TOP" {
			t.Fatal(err, out.String())
		}
	})
}
