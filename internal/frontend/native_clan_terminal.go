package frontend

import (
	"errors"
	"html"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

func clanTerminalText(s string) bool {
	return utf8.ValidString(s) && len(s) <= maxLayoutSource && !strings.ContainsRune(s, 0)
}

func clanTerminalCredential(name string) bool {
	switch strings.ToLower(name) {
	case "n", "needpassword", "password", "passwd", "logpass":
		return true
	}
	return false
}

// Inspect decoded parameter boundaries without changing original URL spelling.
func clanTerminalURL(target string, depth int) error {
	if depth > 3 || !clanTerminalText(target) || strings.ContainsAny(target, "\r\n\\") {
		return errors.New("clan terminal unsafe URL")
	}
	u, err := url.Parse(target)
	if err != nil || u.User != nil || u.Opaque != "" || u.Fragment != "" || strings.HasPrefix(target, "//") || u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" || u.Scheme != "" && u.Host == "" {
		return errors.New("clan terminal invalid URL transport")
	}
	if layoutURLHasLegacyTarget(target) {
		return errors.New("clan terminal legacy URL")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	for name, values := range q {
		if clanTerminalCredential(name) {
			return errors.New("clan terminal URL contains credential field")
		}
		if strings.EqualFold(name, "backurl") || strings.EqualFold(name, "return") {
			for _, value := range values {
				if err := clanTerminalURL(value, depth+1); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func clanTerminalLabel(v ClanTerminalView, cn, tc, en string) string {
	return clanLang(ClanPageView{PageContext: v.PageContext}, cn, tc, en)
}

func clanTerminalProjection(v ClanTerminalView) error {
	if clanPath(v.Page) == "" || v.Page == ClanIndex || !v.TerminalConfirmed || !v.OriginalPresentationConfirmed || v.SourceVersion != "1" && v.SourceVersion != "2" && v.SourceVersion != "3" && v.SourceVersion != "4" || v.Content == nil || !clanTerminalText(v.Title) {
		return errors.New("clan terminal original projection missing")
	}
	if _, err := newPageLayout(v.PageContext, v.Title); err != nil {
		return err
	}
	for _, l := range []ClanLink{v.Back, v.Home} {
		if !l.Bound {
			if l.URL != "" || l.UnavailableReason != "" {
				return errors.New("clan terminal absent link has fabricated transport")
			}
			continue
		}
		if l.UnavailableReason != "" || clanNativeURL(l.URL) != nil || clanTerminalURL(l.URL, 0) != nil {
			return errors.New("clan terminal invalid original link")
		}
	}
	if !v.Home.Bound {
		return errors.New("clan terminal actual site home link missing")
	}
	home, _ := url.Parse(v.Home.URL)
	homeQuery, err := url.ParseQuery(home.RawQuery)
	if err != nil || home.Path != "/wapindex.html" || len(homeQuery) != 1 || len(homeQuery["siteid"]) != 1 || homeQuery.Get("siteid") != v.SiteID {
		return errors.New("clan terminal original home query changed")
	}
	switch v.Kind {
	case ClanTerminalTip:
		if v.Password != nil || v.Title != clanTerminalLabel(v, "\u63d0\u793a\u4fe1\u606f", "\u63d0\u793a\u4fe1\u606f", "show Tip") {
			return errors.New("clan tip has password or changed original title")
		}
	case ClanTerminalPassword:
		switch v.Page {
		case ClanSetup, ClanDeleteMember, ClanDissolve, ClanQuit:
		default:
			return errors.New("clan password was attached to a foreign producer")
		}
		p := v.Password
		if p == nil || p.Outcome != ClanPasswordRequired && p.Outcome != ClanPasswordRejected || p.SID != v.SID || p.SID == "" || !v.Home.Bound || v.Back.Bound || v.Title != clanTerminalLabel(v, "\u8bf7\u8f93\u5165\u5bc6\u7801", "\u8bf7\u8f93\u5165\u5bc6\u7801", "show my password") {
			return errors.New("clan password actual form/context missing")
		}
		if clanNativeURL(p.ActionURL) != nil || clanTerminalURL(p.ActionURL, 0) != nil {
			return errors.New("clan password continuation unsafe")
		}
		u, _ := url.Parse(p.ActionURL)
		if !strings.EqualFold(u.Path, clanPath(v.Page)) || !clanTerminalText(p.SID) || !clanTerminalText(p.ClientIP) {
			return errors.New("clan password fixed continuation changed")
		}
		if v.SourceVersion == "1" {
			if len(p.QueryFields) != 0 || p.ClientIP != "" || p.ShowDisableHint {
				return errors.New("clan compact password has modern projection")
			}
		} else if u.RawQuery != "" || p.ClientIP == "" {
			return errors.New("clan modern password action/IP changed")
		}
		seen := map[string]bool{}
		for _, f := range p.QueryFields {
			if !nativeHiddenFieldName(f.Name) || clanTerminalCredential(f.Name) || seen[f.Name] || !clanTerminalText(f.Value) {
				return errors.New("clan password exact query field invalid")
			}
			seen[f.Name] = true
			if strings.EqualFold(f.Name, "backurl") || strings.EqualFold(f.Name, "return") {
				if err := clanTerminalURL(f.Value, 0); err != nil {
					return err
				}
			}
		}
	default:
		return errors.New("clan unknown terminal kind")
	}
	return nil
}

func ValidateClanTerminalView(v ClanTerminalView) error {
	if err := clanTerminalProjection(v); err != nil {
		return err
	}
	s := v.Source
	if s == nil || !s.SourceConfirmed || strings.TrimSpace(s.RawInput) == "" || !clanTerminalText(s.RawInput) || s.ExpectedDocument == nil {
		return errors.New("clan terminal same-request source expectation missing")
	}
	switch s.Mode {
	case ClanTipDirect, ClanTipWebList:
		if v.Kind != ClanTerminalTip {
			return errors.New("clan tip source mode mismatch")
		}
	case ClanPasswordDirect, ClanPasswordWebView:
		if v.Kind != ClanTerminalPassword {
			return errors.New("clan password source mode mismatch")
		}
	default:
		return errors.New("clan unknown original terminal source mode")
	}
	if v.SourceVersion == "1" && (s.Mode == ClanTipWebList || s.Mode == ClanPasswordWebView) {
		return errors.New("clan compact original WEB subtitle failure")
	}
	if s.Mode == ClanPasswordWebView && v.SourceVersion != "3" && v.SourceVersion != "4" {
		return errors.New("clan ShowWEB_view is available only for original versions 3/4")
	}
	if (s.Mode == ClanTipWebList || s.Mode == ClanPasswordWebView) && s.ExpectedDocument.Template == clanTerminalDefaultTemplate {
		return errors.New("clan original WEB shell cannot use generic default document")
	}
	if err := inspectClanTerminalSource(s.RawInput); err != nil {
		return err
	}
	return validateClanTerminalDocumentData(s.ExpectedDocument)
}

func clanTerminalRefresh(s string) error {
	if s == "" {
		return nil
	}
	if !clanTerminalText(s) {
		return errors.New("clan terminal inherited refresh invalid")
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return errors.New("clan terminal inherited refresh has control")
		}
	}
	seconds, target, ok := strings.Cut(s, ";url=")
	if !ok || seconds == "" || target == "" {
		return errors.New("clan terminal inherited refresh incomplete")
	}
	return clanTerminalURL(target, 0)
}

func clanTerminalBody(v ClanTerminalView) (string, error) {
	content, err := renderHomepageContent(CloneHomepageContent(v.Content), v.PageContext)
	if err != nil {
		return "", err
	}
	esc := html.EscapeString
	home := string(clanLink(v.Home, esc(clanTerminalLabel(v, "\u8fd4\u56de\u9996\u9875", "\u8fd4\u56de\u9996\u9801", "back Index"))))
	if !v.Home.Bound {
		home = ""
	}
	if v.Kind == ClanTerminalTip {
		back := ""
		if v.Back.Bound {
			label := clanTerminalLabel(v, "\u8fd4 \u56de", "\u8fd4 \u56de", "Go Back")
			if v.SourceVersion == "1" {
				label = clanTerminalLabel(v, "\u8fd4\u56de", "\u8fd4\u56de", "back")
			}
			back = string(clanLink(v.Back, esc(label)))
		}
		if v.SourceVersion == "1" {
			if back != "" {
				back = " " + back + " "
			}
			return "<p>" + string(content) + back + "<br/>" + home + "</p>", nil
		}
		body := `<div class="subtitle">` + esc(clanTerminalLabel(v, "\u6e29\u99a8\u63d0\u793a\uff1a", "\u6e29\u99a8\u63d0\u793a\uff1a", "Tips:")) + `</div><div class="tip">` + string(content) + `</div>`
		for _, link := range []string{back, home} {
			if link != "" {
				body += `<div class="btBox"><div class="bt1">` + link + `</div></div>`
			}
		}
		return body, nil
	}
	p := v.Password
	field := func(name, value string) string {
		return `<input type="hidden" name="` + esc(name) + `" value="` + esc(value) + `"/>`
	}
	input := "\u8f93\u5165\u5bc6\u7801:<br/>"
	if v.SourceVersion == "1" {
		return `<p>` + string(content) + `<form class="kl-compact-controls" action="` + esc(p.ActionURL) + `" method="post" accept-charset="utf-8">` + input + `<input type="password" name="needpassword" value=""/><br/>` + field("sid", p.SID) + `<button type="submit">` + esc(clanTerminalLabel(v, "\u786e\u5b9a", "\u786e\u5b9a", "GO")) + `</button></form><br/>` + home + `</p>`, nil
	}
	body := `<div class="subtitle">` + esc(clanTerminalLabel(v, "\u6e29\u99a8\u63d0\u793a\uff1a", "\u6e29\u99a8\u63d0\u793a\uff1a", "Tips:")) + `</div><div class="tip">` + string(content) + `</div><div class="content"><form name="go" action="` + esc(p.ActionURL) + `" method="post">` + input + `<input type="password" name="needpassword" class="txt" value=""/><br/>`
	for _, f := range p.QueryFields {
		body += field(f.Name, f.Value)
	}
	body += field("sid", p.SID) + `<input type="submit" name="go" class="btn" value="` + "\u786e\u5b9a" + `"/></form></div><div class="ipline" style="font-size:12px">` + "\u00a0\u00a0\u5f53\u524dIP:" + esc(p.ClientIP) + "\uff0c\u5982\u679c\u8001\u662f\u63d0\u793a\u8f93\u5165\u5bc6\u7801\uff0c\u770bIP\u662f\u5426\u8001\u662f\u5728\u53d8\u3002"
	if p.ShowDisableHint {
		body += "(\u7ba1\u7406\u5458\u53ef\u770b\uff1a\u6b64\u9a8c\u8bc1\u53ef\u5728web.config\u4e2d\u53c2\u6570KL_WAPAdmin_NeedPassWord\u8bbe\u4e3a1\u5173\u95ed\u3002)"
	}
	return body + `</div><div class="btBox"><div class="bt1">` + home + `</div></div>`, nil
}

func clanLoginTarget(r *http.Request, p *ClanLoginRedirect) error {
	if r == nil || r.URL == nil || p == nil || !p.SourceConfirmed || clanTerminalURL(p.URL, 0) != nil {
		return errors.New("clan original login redirect missing")
	}
	u, _ := url.Parse(p.URL)
	if u.Path != "/waplogin.html" || u.Host != "" && u.Host != r.Host {
		return errors.New("clan original native login destination changed")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) != 3 {
		return errors.New("clan original login query changed")
	}
	for _, name := range []string{"siteid", "classid", "backurl"} {
		if len(q[name]) != 1 {
			return errors.New("clan original login field absent/repeated")
		}
	}
	// needPassWordToAdmin reaches IsLogin(userid, ""); keep its explicitly
	// present empty backurl, never invent a continuation or omit this field.
	if q.Get("backurl") == "" {
		return nil
	}
	back, err := url.Parse(q.Get("backurl"))
	if err != nil || !strings.HasSuffix(strings.ToLower(back.Path), ".html") || clanTerminalURL(q.Get("backurl"), 0) != nil {
		return errors.New("clan original login backurl unsafe")
	}
	for name := range back.Query() {
		if strings.EqualFold(name, "sid") {
			return errors.New("clan login backurl carries private SID")
		}
	}
	return nil
}

func (f *ClanFrontend) terminal(c *gin.Context, kind ClanPageKind, result ClanPageResult) {
	if kind == ClanIndex || result.IndexRedirect != nil || !reflect.DeepEqual(result.View, ClanPageView{}) || result.Terminal != nil && result.LoginRedirect != nil {
		unavailable(c, errors.New("clan mixed original terminal result"))
		return
	}
	if result.LoginRedirect != nil {
		if result.Status != http.StatusFound || clanLoginTarget(c.Request, result.LoginRedirect) != nil {
			unavailable(c, errors.New("clan actual login redirect status/target mismatch"))
			return
		}
		for _, cookie := range result.SetCookies {
			if strings.ContainsAny(cookie, "\r\n") {
				unavailable(c, errors.New("clan invalid login redirect cookie"))
				return
			}
			if _, err := http.ParseSetCookie(cookie); err != nil {
				unavailable(c, err)
				return
			}
		}
		for _, cookie := range result.SetCookies {
			c.Writer.Header().Add("Set-Cookie", cookie)
		}
		c.Header("Cache-Control", "no-store")
		c.Header("Location", result.LoginRedirect.URL)
		c.Status(result.Status)
		c.Abort()
		return
	}
	if result.Status != http.StatusOK || result.Terminal == nil || result.Terminal.Page != kind {
		unavailable(c, errors.New("clan actual terminal status/kind mismatch"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderClanTerminal(w, c.Request, f.service, *result.Terminal)
	})
}

type clanTerminalDisplay struct {
	Layout         pageLayout
	Context        PageContext
	Values         map[string]string
	Lists          map[string][]HomepageItem
	Body           template.HTML
	RefreshURL     string
	RefreshContent string
}

func RenderClanTerminal(w io.Writer, r *http.Request, service ClanPageService, source ClanTerminalView) error {
	if nativeServiceMissing(w) || r == nil || r.URL == nil || nativeServiceMissing(service) {
		return errors.New("clan terminal identical request/service required")
	}
	if err := r.Context().Err(); err != nil {
		return err
	}
	v := CloneClanTerminalView(source)
	if err := ValidateClanTerminalView(v); err != nil {
		return err
	}
	converter, ok := service.(ClanTerminalService)
	if !ok || nativeServiceMissing(converter) {
		return errors.New("clan source-bound terminal document service required")
	}
	// Fix and validate SOURCE expectations before the actual one-use claim.
	expected := CloneClanTerminalDocument(v.Source.ExpectedDocument)
	var baseline []byte
	var layout pageLayout
	var err error
	if expected != nil && expected.Original != nil {
		baseline, layout, err = renderClanOriginalSourceExpectation(v, expected)
	} else {
		baseline, layout, err = renderClanTerminalDocument(v, expected)
	}
	if err != nil {
		return err
	}
	if err := validateClanTerminalExpected(baseline, v, layout, expected.RefreshContent); err != nil {
		return err
	}
	claimed, err := converter.ClaimClanTerminalDocument(r.Context(), r, CloneClanTerminalView(v))
	if err != nil {
		return err
	}
	d := CloneClanTerminalDocument(claimed)
	if d == nil || d.RefreshContent != expected.RefreshContent {
		return errors.New("clan terminal actual document/timer omitted or changed")
	}
	body, _, err := renderClanTerminalDocument(v, d)
	if err != nil {
		return err
	}
	if err := validateClanTerminalClaim(body, baseline, v, layout, d.RefreshContent); err != nil {
		return err
	}
	if err := r.Context().Err(); err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}
