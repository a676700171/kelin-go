package render

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func registrationTouchTestPage(c registrationOracleCase) RegistrationPage {
	return RegistrationPage{
		Ver: c.Ver, Lang: c.Lang, Info: c.Info, HTTPStart: c.HTTPStart, SiteID: c.SiteID, ClassID: c.ClassID, SID: c.SID,
		R: c.Random, TJ: c.TJ, Username: c.Username, Nickname: c.Nickname, Password: c.Password, Mobile: c.Mobile,
		Sex: c.Sex, Email: c.Email, Code: c.Code, RegCode: c.RegCode, IsClose: c.IsClose, Remark: c.Remark,
		MinimumLength: "2", SMSOrder: "REG", SMSOrderID: 7, RegCodeUserID: c.RegCodeUserID, UserID: 1001,
		RecentNames: []string{"abcdefgh", "short"}, LicenseVisible: c.License, CheckIPTime: "30", CheckCodeInfo: "2345",
		SiteName: "\u6d4b\u8bd5\u7ad9", EmailInfo: "MAIL-STUB", EmailAttempted: true,
	}
}

// Compare visible text and every transport/control attribute against the
// independent old golden. CSS-only classes and external theme assets are UI.
func registrationTouchTestContract(source string) []string {
	z := html.NewTokenizer(strings.NewReader(source))
	var result []string
	body, raw := false, ""
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return result
		}
		token := z.Token()
		if kind == html.StartTagToken && token.Data == "body" {
			body = true
			continue
		}
		if !body {
			continue
		}
		if kind == html.EndTagToken && token.Data == "body" {
			body = false
			continue
		}
		if raw != "" {
			if kind == html.EndTagToken && token.Data == raw {
				raw = ""
			}
			continue
		}
		if kind == html.StartTagToken && (token.Data == "script" || token.Data == "style") {
			raw = token.Data
			continue
		}
		if kind == html.TextToken && strings.TrimSpace(token.Data) != "" {
			result = append(result, "text:"+token.Data)
			continue
		}
		switch token.Data {
		case "a", "form", "input", "select", "option":
			var item strings.Builder
			fmt.Fprintf(&item, "%d:%s", kind, token.Data)
			for _, attr := range token.Attr {
				if attr.Key != "class" {
					fmt.Fprintf(&item, ";%s=%q", attr.Key, attr.Val)
				}
			}
			result = append(result, item.String())
		}
	}
}

func TestWAPRegistrationTouchPreservesOriginalContract(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_registration_render.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []registrationOracleCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &oracle); err != nil || len(oracle.Cases) != 600 {
		t.Fatal("original registration golden differs", err, len(oracle.Cases))
	}
	for i, c := range oracle.Cases {
		t.Run(fmt.Sprintf("case_%03d", i), func(t *testing.T) {
			p := registrationTouchTestPage(c)
			if got := Registration(p); got != c.HTML {
				t.Fatal("default false changed the original golden")
			}
			p.Touch = true
			got := Registration(p)
			if p.Ver == "1" {
				if got != c.HTML {
					t.Fatal("touch flag changed the original WML page")
				}
				return
			}
			if !reflect.DeepEqual(registrationTouchTestContract(got), registrationTouchTestContract(c.HTML)) {
				t.Fatal("touch changed original status/text/form/input/hidden/link behavior")
			}
			if strings.Contains(strings.ToLower(got), "geetest") || strings.Contains(got, "cdnjs.cloudflare.com") {
				t.Fatal("new authentication or external font dependency was introduced")
			}
		})
	}
}

func TestWAPRegistrationTouchProfiles(t *testing.T) {
	for _, version := range []string{"0", "1", "2", "3", "4", "5"} {
		for _, touch := range []bool{false, true} {
			t.Run(fmt.Sprintf("ver_%s_touch_%t", version, touch), func(t *testing.T) {
				p := RegistrationPage{Ver: version, Touch: touch, Lang: "0", IsClose: "0", SiteID: "1000", ClassID: "0", SID: "old-auth-token", R: "23456"}
				got := Registration(p)
				latest := touch && version != "1"
				if strings.Contains(got, WAPTouchAssets().String()) != latest || strings.Contains(got, WAPTouchScript().String()) != latest {
					t.Fatal("touch assets escaped the opted-in rich profile")
				}
				if !latest {
					p.Touch = false
					if got != Registration(p) {
						t.Fatal("legacy profile output changed")
					}
					return
				}
				if strings.Count(got, WAPTouchAssets().String()) != 1 || strings.Count(got, WAPTouchScript().String()) != 1 || !strings.Contains(got, `<div class="subtitle">`) || !strings.Contains(got, `<div class="btBox"><div class="bt2 bt1">`) {
					t.Fatal("rich UI classes/assets are missing or duplicated")
				}
				if !(strings.Index(got, WAPTouchAssets().String()) < strings.Index(got, "</head>") && strings.Index(got, WAPTouchScript().String()) < strings.Index(got, "</body>")) {
					t.Fatal("theme assets were inserted outside their page boundaries")
				}
			})
		}
	}
}

func TestWAPRegistrationTouchRichUIScenarios(t *testing.T) {
	cases := []struct {
		name, close, info, sms string
		form                   bool
	}{
		{"manual", "0", "", "", true},
		{"invitation", "4", "", "", true},
		{"sms", "1", "", "", false},
		{"mixed", "3", "", "", true},
		{"closed", "2", "CLOSE", "", false},
		{"success", "0", "OK", "", false},
		{"configured_sms", "0", "", "123|456", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := RegistrationPage{Ver: "5", Touch: true, Lang: "0", IsClose: tc.close, Info: tc.info, SMSAllReg: tc.sms,
				HTTPStart: "/", SiteID: "1000", ClassID: "7", SID: "auth-5-266-0-0-320", R: "23456", RegCode: "invite", Code: "2345", SMSOrder: "REG"}
			got := Registration(p)
			if strings.Contains(got, `<form name="f" action="/wapreg.aspx" method="post">`) != tc.form || strings.Contains(got, `class="btn" name="g"`) != tc.form {
				t.Fatal("touch changed the original manual/SMS/locked/success decision")
			}
			if tc.form && (!strings.Contains(got, `<input type="text" class="txt" name="tousername"`) || !strings.Contains(got, `<select class="txt" name="tosex">`)) {
				t.Fatal("SOURCE text/select rich classes missing")
			}
			p.Touch = false
			if !reflect.DeepEqual(registrationTouchTestContract(got), registrationTouchTestContract(Registration(p))) {
				t.Fatal("original registration branch contents differ")
			}
		})
	}
}

func TestWAPRegistrationTouchPreservesRawTransport(t *testing.T) {
	t.Run("raw_fields_and_urls", func(t *testing.T) {
		p := RegistrationPage{Ver: "5", Touch: true, Lang: "0", IsClose: "4", HTTPStart: "/raw/", SiteID: "1000", ClassID: "7",
			SID: "raw-token-5-266-2-UA-320", R: "23456", TJ: "42", RegCode: "invite<&", Code: "1234", CheckCodeInfo: "<img src='/captcha?x=1'/>",
			Username: "name<&", Nickname: "\u6635\u79f0<&", Password: "secret<&", Email: "raw@example.test", Remark: "raw remark", LicenseVisible: true}
		before := p
		got := Registration(p)
		for _, field := range [][2]string{{"tousername", p.Username}, {"tonickname", p.Nickname}, {"topassword", p.Password}, {"toemail", p.Email}, {"regcode", p.RegCode}, {"codecheck", p.Code}, {"action", "goadd"}, {"classid", p.ClassID}, {"siteid", p.SiteID}, {"codechecks", p.R}, {"tomobile", "13"}, {"sid", p.SID}} {
			if !strings.Contains(got, `name="`+field[0]+`" value="`+field[1]+`"`) {
				t.Fatal("original field name/value was altered", field[0])
			}
		}
		for _, literal := range []string{p.CheckCodeInfo, "\u63a8\u8350\u4eba:" + p.TJ,
			`href="/raw/wapreg.aspx?siteid=1000&amp;classid=7&amp;lice=view&amp;sid=` + p.SID + `"`,
			`href="/raw/waplogin.aspx?siteid=1000&amp;classid=7&amp;sid=` + p.SID + `"`,
			`href="/raw/wapindex.aspx?siteid=1000&amp;classid=7&amp;sid=` + p.SID + `"`} {
			if !strings.Contains(got, literal) {
				t.Fatal("captcha/referral/license/return URL changed", literal)
			}
		}
		if !reflect.DeepEqual(p, before) {
			t.Fatal("touch rendering mutated its page fields")
		}
	})
}

func registrationTouchTestHasClass(node *html.Node, class string) bool {
	for _, attr := range node.Attr {
		if attr.Key == "class" {
			for _, value := range strings.Fields(attr.Val) {
				if value == class {
					return true
				}
			}
		}
	}
	return false
}

func registrationTouchTestFindNodes(root *html.Node, match func(*html.Node) bool) []*html.Node {
	var result []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if match(node) {
			result = append(result, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return result
}

func TestWAPRegistrationTouchCSSStructure(t *testing.T) {
	cases := []struct {
		name, ver, close, info, sms string
		touch, form, smsContent     bool
	}{
		{"manual", "5", "0", "", "", true, true, false},
		{"invitation", "5", "4", "", "", true, true, false},
		{"sms", "5", "1", "", "", true, false, true},
		{"mixed", "5", "3", "", "", true, true, true},
		{"closed", "5", "2", "CLOSE", "", true, false, false},
		{"success", "5", "0", "OK", "", true, false, false},
		{"configured_sms", "5", "0", "", "123|456", true, false, true},
		{"legacy_html", "5", "0", "", "", false, true, false},
		{"legacy_wml", "1", "0", "", "", true, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := RegistrationPage{Ver: tc.ver, Touch: tc.touch, Lang: "0", IsClose: tc.close, Info: tc.info, SMSAllReg: tc.sms,
				HTTPStart: "/", SiteID: "1000", ClassID: "7", SID: "auth-5-266-0-0-320", R: "23456", RegCode: "invite", Code: "2345", SMSOrder: "REG", Remark: "raw remark"}
			got := Registration(p)
			if !tc.touch || tc.ver == "1" {
				p.Touch = false
				if got != Registration(p) || strings.Contains(got, `class="kl-modern-login"`) {
					t.Fatal("CSS structure change leaked into the original HTML/WML profile")
				}
				return
			}
			document, err := html.Parse(strings.NewReader(got))
			if err != nil {
				t.Fatal(err)
			}
			roots := registrationTouchTestFindNodes(document, func(node *html.Node) bool {
				return node.Type == html.ElementNode && registrationTouchTestHasClass(node, "kl-modern-login")
			})
			if len(roots) != 1 {
				t.Fatal("expected exactly one scoped theme root", len(roots))
			}
			root := roots[0]
			for _, class := range []string{"subtitle", "tip", "btBox"} {
				nodes := registrationTouchTestFindNodes(root, func(node *html.Node) bool {
					return node.Type == html.ElementNode && registrationTouchTestHasClass(node, class)
				})
				if len(nodes) == 0 {
					t.Fatal("missing direct theme child", class)
				}
				for _, node := range nodes {
					if node.Parent != root {
						t.Fatal("theme child lost its direct scoped ancestor", class)
					}
				}
			}
			navigation := registrationTouchTestFindNodes(root, func(node *html.Node) bool {
				return node.Type == html.ElementNode && registrationTouchTestHasClass(node, "bt2") && registrationTouchTestHasClass(node, "bt1")
			})
			if len(navigation) != 1 || navigation[0].Parent == nil || !registrationTouchTestHasClass(navigation[0].Parent, "btBox") || navigation[0].Parent.Parent != root {
				t.Fatal("return links lost the root > btBox > bt2.bt1 selector chain")
			}
			forms := registrationTouchTestFindNodes(root, func(node *html.Node) bool { return node.Type == html.ElementNode && node.Data == "form" })
			if len(forms) != map[bool]int{false: 0, true: 1}[tc.form] {
				t.Fatal("manual form branch changed", len(forms))
			}
			for _, form := range forms {
				if form.Parent != root {
					t.Fatal("theme > form selector has no direct match")
				}
				contents := registrationTouchTestFindNodes(form, func(node *html.Node) bool {
					return node.Type == html.ElementNode && registrationTouchTestHasClass(node, "content")
				})
				if len(contents) != 1 || contents[0].Parent != form {
					t.Fatal("expected root > form > content")
				}
				controls := registrationTouchTestFindNodes(form, func(node *html.Node) bool {
					return node.Type == html.ElementNode && (node.Data == "input" || node.Data == "select")
				})
				if len(controls) == 0 {
					t.Fatal("manual controls disappeared")
				}
				for _, control := range controls {
					if control.Parent != contents[0] {
						t.Fatal("original fields/hidden/submit escaped form content")
					}
				}
			}
			rootContents := 0
			for child := root.FirstChild; child != nil; child = child.NextSibling {
				if child.Type == html.ElementNode && registrationTouchTestHasClass(child, "content") {
					rootContents++
				}
			}
			if rootContents != map[bool]int{false: 0, true: 1}[tc.smsContent] {
				t.Fatal("SMS content lost its separate root wrapper", rootContents)
			}
		})
	}
}
