package render

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func originalSettingsNodes(t *testing.T, body string) []*html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var nodes []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			nodes = append(nodes, n)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	return nodes
}

func originalSettingsAttr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func TestNativeAdminSettingsOriginalBodyOrderAndNoRedesign(t *testing.T) {
	for _, body := range []string{
		NativeAdminDomain(AdminNativeDomainPage{Loaded: true, ShowForm: true, Token: "token", Domain: "a.test", ServerIP: "192.0.2.1"}),
		NativeAdminRegistrationPolicy(AdminNativeRegistrationPolicyPage{Loaded: true, Token: "token", Revision: "revision", Remark: "original"}),
	} {
		forms := 0
		var classes []string
		for _, n := range originalSettingsNodes(t, body) {
			if n.Data == "h1" || n.Data == "dl" || n.Data == "textarea" {
				t.Fatal("non-original card/grid/textarea found", n.Data)
			}
			if n.Data == "form" {
				forms++
				if originalSettingsAttr(n, "name") != "f" || originalSettingsAttr(n, "method") != "post" {
					t.Fatal("original form and native POST lost")
				}
			}
			if c := originalSettingsAttr(n, "class"); c == "subtitle" || c == "content" || c == "btBox" || c == "bt1" {
				classes = append(classes, c)
			}
		}
		if forms != 1 || strings.Join(classes, ",") != "subtitle,content,btBox,bt1" {
			t.Fatal("original subtitle/content/return sequence lost", forms, classes)
		}
	}
}

func TestNativeAdminRegistrationOriginalCurrentOptionAndMailChoice(t *testing.T) {
	body := NativeAdminRegistrationPolicy(AdminNativeRegistrationPolicyPage{Loaded: true, Token: "token", Revision: "revision", IsClose: 3})
	var values []string
	for _, n := range originalSettingsNodes(t, body) {
		if n.Data == "option" {
			values = append(values, originalSettingsAttr(n, "value"))
		}
	}
	if strings.Join(values, ",") != "3,0,1,2,3,4,5" || !strings.Contains(body, "5_只开手动注册+邮件验证") {
		t.Fatal("latest original selected sentinel or mail mode omitted", values)
	}
	mail := NativeAdminRegistrationPolicy(AdminNativeRegistrationPolicyPage{Loaded: true, Token: "token", Revision: "revision", IsClose: 5})
	if !strings.Contains(mail, "<form") || !strings.Contains(mail, `<option value="5" selected>`) || strings.Contains(mail, "未识别的注册模式（5）") {
		t.Fatal("latest mail mode is not available with admitted backend state")
	}
}

func TestNativeAdminDomainOriginalBranchesAndEscapedIP(t *testing.T) {
	for _, show := range []bool{false, true} {
		body := NativeAdminDomain(AdminNativeDomainPage{Loaded: true, ShowForm: show, Domain: "existing.test", ServerIP: `<img src=x onerror=evil()>`})
		if strings.Contains(body, "<img src=x") || !strings.Contains(body, "&lt;img src=x onerror=evil()&gt;") || strings.Contains(body, "保存成功") {
			t.Fatal("producer escaping/confirmed result boundary lost")
		}
		if strings.Contains(body, `<form name="f"`) != show || strings.Contains(body, "然后登录空间管理后台，绑定域名。") == show {
			t.Fatal("original direct/external branch lost", show)
		}
	}
}
