package render

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type loginTouchResult struct {
	output legacy.Text
	calls  []string
	langs  []legacy.Text
	state  *auth.WAPLoginState
	ended  bool
	err    error
}

// Capture the original helper lifecycle and UTF16 output, not browser/native parity.
func loginTouchRender(t *testing.T, page LoginPage, touch bool, custom legacy.Text, mutate func(*auth.WAPLoginState)) loginTouchResult {
	t.Helper()
	r := loginTouchResult{state: loginRenderFrame(t, page)}
	s := r.state
	if mutate != nil {
		mutate(s)
	}
	r.ended, r.err = RenderWAPLogin(s, WAPLoginRenderSteps{
		Touch: touch,
		GetLang: func(value legacy.Text) (legacy.Text, error) {
			r.calls = append(r.calls, "lang")
			r.langs = append(r.langs, append(legacy.Text{}, value...))
			return auth.GetWAPLang(value, s.Lang)
		},
		Response: func() (func(legacy.Text) error, error) {
			r.calls = append(r.calls, "response")
			return func(value legacy.Text) error {
				r.calls = append(r.calls, "write")
				r.output = append(r.output, value...)
				return nil
			}, nil
		},
		Top: func(_ legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			r.calls = append(r.calls, "top")
			if w != s.WML {
				t.Fatal("Top lost shared WML")
			}
			if page.Info == "OK" && (w.Timer.String() != "2" || !slices.Equal(w.URL, s.BackURL)) {
				t.Fatal("old success timer/backurl must precede Top")
			}
			return legacy.TextFromString(blankSiteTop(page)), nil
		},
		WEB: func(classID legacy.Text) (legacy.Text, error) {
			r.calls = append(r.calls, "web")
			if !slices.Equal(classID, s.ClassID) {
				t.Fatal("WEB changed the original classid")
			}
			return custom, nil
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			r.calls = append(r.calls, "vs")
			if w != s.WML {
				t.Fatal("GetVS lost shared WML")
			}
			return legacy.Text{}, nil
		},
		Convert: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			r.calls = append(r.calls, "convert")
			if !slices.Equal(value, custom) || w != s.WML {
				t.Fatal("Convert changed raw custom text/shared WML")
			}
			return value, nil
		},
		Clear: func() error {
			r.calls = append(r.calls, "clear")
			r.output = legacy.Text{}
			return nil
		},
		End: func() error { r.calls = append(r.calls, "end"); return nil },
		Down: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			r.calls = append(r.calls, "down")
			if w != s.WML {
				t.Fatal("Down lost shared WML")
			}
			if page.Ver == "1" {
				return legacy.TextFromString("\n</card>\n</wml>"), nil
			}
			return legacy.TextFromString("\n</body>\n</html>"), nil
		},
	})
	return r
}

func loginTouchContains(haystack, needle legacy.Text) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if slices.Equal(haystack[i:i+len(needle)], needle) {
			return true
		}
	}
	return false
}

func loginTouchNoNewBusiness(t *testing.T, output string) {
	t.Helper()
	for _, forbidden := range []string{
		"geetest", "/Security/", "captcha", "oauth/qq", "action=weixin",
		"static.geetest.com", "cdnjs.cloudflare.com", "window.location", "setInterval", "onsubmit",
	} {
		if strings.Contains(strings.ToLower(output), strings.ToLower(forbidden)) {
			t.Fatalf("touch display imported business/security behavior: %q", forbidden)
		}
	}
}

func loginTouchAssertContainers(t *testing.T, output string) {
	t.Helper()
	start := strings.Index(output, `<div class="kl-modern-login">`)
	if start < 0 {
		t.Fatal("missing touch root container")
	}
	// Matrix fields are plain text; injected dynamic HTML is checked separately.
	tags := regexp.MustCompile(`<(/?)(div|form)\b[^>]*>`).FindAllStringSubmatch(output[start:], -1)
	var stack []string
	for _, tag := range tags {
		if tag[1] == "" {
			stack = append(stack, tag[2])
			continue
		}
		if len(stack) == 0 || stack[len(stack)-1] != tag[2] {
			t.Fatal("touch form/div nesting changed", tag[0], stack)
		}
		stack = stack[:len(stack)-1]
	}
	if len(stack) != 0 {
		t.Fatal("touch containers remain open", stack)
	}
}

func TestWAPLoginTouchKeepsOldControlAndDisabledHTML(t *testing.T) {
	for _, ver := range []string{"1", "2", "3", "4", "5"} {
		for _, lang := range []string{"0", "1", "2"} {
			for _, info := range []string{"", "OK", "IDNULL", "PASSNULL", "NOTEXIST", "PASSERR", "USERLOCK", "MAXLOGIN"} {
				for _, pd := range []bool{false, true} {
					for _, hasCustom := range []bool{false, true} {
						t.Run(fmt.Sprintf("v%s-l%s-%s-pd%t-custom%t", ver, lang, info, pd, hasCustom), func(t *testing.T) {
							page := LoginPage{Ver: ver, Lang: lang, Info: info, PD: pd,
								HTTPStart: "/", SiteID: "1000", ClassID: "42", SID: "member-sid",
								BackURL: "back.aspx?x=1", LoginName: "name", Password: "pass", LoginLimit: "3"}
							custom := legacy.Text{}
							if hasCustom {
								custom = legacy.TextFromString(`<outside class="line2">[sid][view]</outside>`)
							}
							old := loginTouchRender(t, page, false, custom, nil)
							got := loginTouchRender(t, page, true, custom, nil)
							if old.err != nil || got.err != nil || old.ended != got.ended {
								t.Fatal("display changed completion", old.ended, old.err, got.ended, got.err)
							}
							if !hasCustom && old.output.String() != BlankSiteLogin(page) {
								t.Fatal("Touch=false changed the exact legacy blank HTML")
							}
							if !slices.Equal(old.calls, got.calls) || !slices.EqualFunc(old.langs, got.langs, func(a, b legacy.Text) bool { return slices.Equal(a, b) }) {
								t.Fatal("touch changed helper/GetLang order", old.calls, got.calls)
							}
							if !slices.Equal(old.state.WML.Timer, got.state.WML.Timer) || !slices.Equal(old.state.WML.URL, got.state.WML.URL) {
								t.Fatal("display changed WML success state")
							}
							if ver == "1" {
								if !slices.Equal(old.output, got.output) || got.ended {
									t.Fatal("Touch=true changed WAP1 output/custom behavior")
								}
								return
							}
							text := got.output.String()
							for _, marker := range []string{`class="kl-modern-login"`, `class="kl-login-brand"`, `class="subtitle"`} {
								if !strings.Contains(text, marker) {
									t.Fatal("missing touch shell", marker)
								}
							}
							if got.ended != hasCustom || slices.Contains(got.calls, "down") == hasCustom {
								t.Fatal("custom Clear/End/Down behavior changed", got.ended, got.calls)
							}
							wantVS := !hasCustom && info != "OK"
							if slices.Contains(got.calls, "vs") != wantVS {
								t.Fatal("original GetVS condition changed", got.calls)
							}
							wantRegSite := !pd && !hasCustom && info != "OK"
							if strings.Contains(text, "WapRegSite.aspx") != wantRegSite {
								t.Fatal("original PD/custom registration condition changed")
							}
							if strings.Contains(text, `<form name="f"`) != (info != "OK") {
								t.Fatal("success/form condition changed")
							}
							if hasCustom && !strings.HasPrefix(text, `<outside class="line2">[sid]`) {
								t.Fatal("custom template was restyled or token-expanded")
							}
							loginTouchNoNewBusiness(t, text)
							loginTouchAssertContainers(t, text)
						})
					}
				}
			}
		}
	}
}

func TestWAPLoginTouchKeepsRawFieldsAndOriginalLinks(t *testing.T) {
	page := LoginPage{Ver: "5", Lang: "0", HTTPStart: "/", SiteID: "1000", ClassID: "42", SID: "sid", BackURL: "back"}
	marker := append(legacy.Text{0xd800}, legacy.TextFromString(`<div class="line2">[view][sid]<input name="logname" value="raw"></div>`)...)
	marker = append(marker, 0xdc00)
	mutate := func(s *auth.WAPLoginState) {
		s.HTTPStart = loginRenderConcat(legacy.TextFromString("/prefix/"), marker)
		s.LoginName, s.LoginPass = marker, marker
		s.ClassID, s.SiteID, s.SID, s.BackURL = marker, marker, marker, marker
	}
	for _, custom := range []legacy.Text{legacy.Text{}, legacy.TextFromString(`<outer>[view]</outer>`)} {
		got := loginTouchRender(t, page, true, custom, mutate)
		if got.err != nil {
			t.Fatal(got.err)
		}
		tx := legacy.TextFromString
		for _, field := range []struct{ kind, name string }{{"text", "logname"}, {"password", "logpass"}} {
			want := loginRenderConcat(tx(`<input type="`+field.kind+`" name="`+field.name+`" class="txt" value="`), marker, tx(`"/><br/>`))
			if !loginTouchContains(got.output, want) {
				t.Fatal("touch restyled/encoded dynamic field", field.name)
			}
		}
		for _, name := range []string{"classid", "siteid", "sid", "backurl"} {
			want := loginRenderConcat(tx(`<input type="hidden" name="`+name+`" value="`), marker, tx(`"/>`))
			if !loginTouchContains(got.output, want) {
				t.Fatal("hidden raw UTF16/token field changed", name)
			}
		}
		form := loginRenderConcat(tx(`<form name="f" action="`), got.state.HTTPStart, tx(`waplogin.aspx" method="post">`))
		if !loginTouchContains(got.output, form) || !loginTouchContains(got.output, tx(`<input type="hidden" name="action" value="login"/>`)) {
			t.Fatal("form action/name/method changed")
		}
		for _, route := range []string{"wapreg.aspx?siteid=", "wapgetpw.aspx?siteid=", "wapindex.aspx?siteid="} {
			want := loginRenderConcat(tx(`<a href="`), got.state.HTTPStart, tx(route), marker)
			if route == "wapreg.aspx?siteid=" {
				want = loginRenderConcat(want, tx("&amp;classid="), marker)
			}
			want = loginRenderConcat(want, tx("&amp;sid="), marker, tx(`">`))
			if !loginTouchContains(got.output, want) {
				t.Fatal("old route/raw SID transport changed", route)
			}
		}
	}
}

func TestWAPLoginTouchKeepsSelectAndLocalAssets(t *testing.T) {
	const assetBase = "/Template/kelink_default_2_1.0/modern/"
	for _, ver := range []string{"2", "3", "4", "5"} {
		page := LoginPage{Ver: ver, Lang: "0", HTTPStart: "/", SiteID: "1000", SID: "sid"}
		got := loginTouchRender(t, page, true, legacy.Text{}, nil)
		if got.err != nil {
			t.Fatal(got.err)
		}
		text := got.output.String()
		for _, asset := range []string{"modern.css", "integration.css", "modern.js"} {
			if strings.Count(text, assetBase+asset+"?v=20260805-2") != 1 {
				t.Fatal("local display asset missing/repeated", ver, asset)
			}
		}
		if !strings.Contains(text, `<select name="savesid" class="txt">`) || strings.Contains(text, `type="checkbox"`) {
			t.Fatal("display replaced old session select", ver)
		}
		zero, one := strings.Index(text, `<option value="0">`), strings.Index(text, `<option value="1">`)
		if zero < 0 || one < 0 || (one < zero) != (ver == "3" || ver == "4") {
			t.Fatal("old version-specific savesid default changed", ver, zero, one)
		}
		if !strings.Contains(text, `<input type="submit" name="g" class="btn" value="`) {
			t.Fatal("touch submit changed name/class contract", ver)
		}
		loginTouchNoNewBusiness(t, text)
	}
}

func TestWAPLoginTouchSuccessKeepsRawSIDAndBackURL(t *testing.T) {
	page := LoginPage{Ver: "5", Lang: "0", Info: "OK", HTTPStart: "/", BackURL: "back", SID: "sid"}
	marker := append(legacy.Text{0xd800}, legacy.TextFromString(`<div class="line2">[view][sid]</div>`)...)
	marker = append(marker, 0xdc00)
	for _, custom := range []legacy.Text{legacy.Text{}, legacy.TextFromString(`<outside class="line2">[sid][view]</outside>`)} {
		got := loginTouchRender(t, page, true, custom, func(s *auth.WAPLoginState) {
			s.BackURL, s.SID = marker, marker
		})
		if got.err != nil {
			t.Fatal(got.err)
		}
		want := loginRenderConcat(legacy.TextFromString(`<a href="/`), marker, legacy.TextFromString("&amp;sid="), marker, legacy.TextFromString(`">`))
		if !loginTouchContains(got.output, want) || !slices.Equal(got.state.WML.URL, marker) || got.state.WML.Timer.String() != "2" {
			t.Fatal("success changed raw SID/backurl or old WML timer")
		}
		if strings.Contains(got.output.String(), `<form name="f"`) || slices.Contains(got.calls, "vs") {
			t.Fatal("success introduced form/GetVS")
		}
	}
}

func TestWAPLoginTouchFailurePrefixRemainsOriginal(t *testing.T) {
	sentinel := errors.New("touch helper failure")
	for _, touch := range []bool{false, true} {
		s := loginRenderFrame(t, LoginPage{Ver: "5", Lang: "0", ClassID: "42"})
		var calls []string
		_, err := RenderWAPLogin(s, WAPLoginRenderSteps{
			Touch: touch,
			Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
				calls = append(calls, "top")
				return legacy.TextFromString("TOP"), nil
			},
			WEB: func(classID legacy.Text) (legacy.Text, error) {
				calls = append(calls, "web")
				return legacy.TextFromString("[view]"), nil
			},
			GetLang: func(value legacy.Text) (legacy.Text, error) {
				if strings.HasPrefix(value.String(), "\u7528\u6237ID/") {
					calls = append(calls, "label-error")
					return nil, sentinel
				}
				return auth.GetWAPLang(value, s.Lang)
			},
			Write: func(value legacy.Text) error {
				calls = append(calls, "write")
				if value.String() != "TOP" {
					t.Fatal("partial touch body escaped before helper failure")
				}
				return nil
			},
			Clear: func() error { t.Fatal("Clear must follow completed body"); return nil },
		})
		if !errors.Is(err, sentinel) || !slices.Equal(calls, []string{"top", "write", "web", "label-error"}) {
			t.Fatal("touch changed original error prefix", touch, err, calls)
		}
	}
}

func TestWAPLoginTouchCardScopePreservesOriginalBody(t *testing.T) {
	for _, custom := range []legacy.Text{legacy.Text{}, legacy.TextFromString(`<html><head></head><body class="custom-body">[view]</body></html>`)} {
		page := LoginPage{Ver: "5", Lang: "0", HTTPStart: "/", SiteID: "1000", ClassID: "42", SID: "sid"}
		got := loginTouchRender(t, page, true, custom, nil)
		if got.err != nil {
			t.Fatal(got.err)
		}
		output := got.output.String()
		body := "<body>"
		if len(custom) != 0 {
			body = `<body class="custom-body">`
		}
		if !strings.Contains(output, body) || strings.Contains(output, "kelink-merged-page") {
			t.Fatal("touch card styling rewrote the original/custom body attributes")
		}
		for _, selector := range []string{".kl-modern-login > .subtitle {", ".kl-modern-login > form {", ".kl-modern-login form .content {"} {
			if strings.Count(output, selector) != 1 {
				t.Fatal("card fallback lost its exact local scope", selector)
			}
		}
		doc, err := html.Parse(strings.NewReader(output))
		if err != nil {
			t.Fatal(err)
		}
		var root *html.Node
		var visit func(*html.Node)
		visit = func(node *html.Node) {
			for _, attr := range node.Attr {
				if node.Type == html.ElementNode && node.Data == "div" && attr.Key == "class" && attr.Val == "kl-modern-login" {
					root = node
				}
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				visit(child)
			}
		}
		visit(doc)
		if root == nil {
			t.Fatal("missing local touch root")
		}
		var form *html.Node
		for child := root.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == html.ElementNode && child.Data == "form" {
				form = child
			}
		}
		if form == nil || form.FirstChild == nil || form.FirstChild.Data != "div" || len(form.FirstChild.Attr) != 1 || form.FirstChild.Attr[0].Key != "class" || form.FirstChild.Attr[0].Val != "content" {
			t.Fatal("local card selectors no longer match root -> form -> content")
		}
	}
}
