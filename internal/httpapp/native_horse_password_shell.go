package httpapp

import (
	"context"
	"errors"
	htmltemplate "html/template"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var _ frontend.HorsePasswordShellService = (*NativeHorseService)(nil)

// The actual Templates owner is repository.Users in main. This consumes the
// existing web-CSS DAL, not the separately selected WAP/style_type=1 CSS.
type nativeHorsePasswordWebCSS interface {
	GetWAPWebCSS(context.Context, legacy.Text, legacy.Text) (legacy.Text, error)
}

func nativeHorsePasswordDocumentClone(d *frontend.HorsePasswordShellDocument) *frontend.HorsePasswordShellDocument {
	if d == nil {
		return nil
	}
	c := nativeHorseCloneContent(&frontend.HomepageContent{Template: d.Template, Values: d.Values, Lists: d.Lists})
	return &frontend.HorsePasswordShellDocument{Template: c.Template, Values: c.Values, Lists: c.Lists, RefreshContent: d.RefreshContent}
}

func nativeHorsePasswordText(t legacy.Text) (string, error) {
	s := t.String()
	if !utf8.ValidString(s) || !reflect.DeepEqual(legacy.TextFromString(s), t) {
		return "", auth.ErrNativeHorseDependency
	}
	return s, nil
}

func nativeHorsePasswordLang(lang, cn, tw, en string) string {
	if lang == "0" {
		return cn
	}
	if lang == "1" {
		return tw
	}
	return en
}

// This is the original subtitle-through-home block, before whole ToWML. It
// never takes a previously converted Content or a migrated layout as input.
func nativeHorsePasswordBody(v frontend.HorseTerminalView, tip string) (string, error) {
	if v.Kind != frontend.HorseTerminalPassword || v.Password == nil || v.SourceVersion != "3" && v.SourceVersion != "4" || v.Page != frontend.HorseIndex && v.Page != frontend.HorseConfig {
		return "", auth.ErrNativeHorseDependency
	}
	p := v.Password
	if p.ActionURL != nativeHorsePath(v.Page) {
		return "", auth.ErrNativeHorseDependency
	}
	var out strings.Builder
	out.WriteString(`<div class="subtitle">` + nativeHorsePasswordLang(v.Lang, "\u6e29\u99a8\u63d0\u793a\uff1a", "\u6e29\u99a8\u63d0\u793a\uff1a", "Tips:") + `</div><div class="tip">` + tip + `</div><div class="content">`)
	out.WriteString(`<form name="go" action="/games/horse/` + string(v.Page) + `.aspx" method="post">`)
	out.WriteString("\u8f93\u5165\u5bc6\u7801:<br/><input type=\"password\" name=\"needpassword\" class=\"txt\" value=\"\"/><br/>")
	for _, field := range p.QueryFields {
		out.WriteString(`<input type="hidden" name="` + field.Name + `" value="` + field.Value + `" />`)
	}
	out.WriteString(`<input type="hidden" name="sid" value="` + v.SID + `" /><input type="submit" name="go" class="btn" value="` + "\u786e\u5b9a" + `"/></form></div>`)
	out.WriteString(`<div class="ipline" style="font-size:12px">&nbsp;&nbsp;` + "\u5f53\u524dIP:" + p.ClientIP + "\uff0c\u5982\u679c\u8001\u662f\u63d0\u793a\u8f93\u5165\u5bc6\u7801\uff0c\u770bIP\u662f\u5426\u8001\u662f\u5728\u53d8\u3002")
	if p.ShowDisableHint {
		out.WriteString("(\u7ba1\u7406\u5458\u53ef\u770b\uff1a\u6b64\u9a8c\u8bc1\u53ef\u5728web.config\u4e2d\u53c2\u6570KL_WAPAdmin_NeedPassWord\u8bbe\u4e3a1\u5173\u95ed\u3002)")
	}
	out.WriteString(`</div><div class="btBox"><div class="bt1"><a href="/wapindex.aspx?siteid=` + v.SiteID + `">` + nativeHorsePasswordLang(v.Lang, "\u8fd4\u56de\u9996\u9875", "\u8fd4\u56de\u9996\u9801", "back Index") + `</a></div></div>`)
	return out.String(), nil
}

func nativeHorsePasswordRaw(model *auth.WAPWebTemplateModel, css legacy.Text, w *auth.WAPWMLContext, v frontend.HorseTerminalView, tip string, indexOf auth.WAPCultureIndexOf, startsWith auth.WAPCultureStartsWith) (string, string, error) {
	if model == nil || w == nil || indexOf == nil {
		return "", "", auth.ErrNativeHorseDependency
	}
	body, config := model.HTML3View, model.Config3View
	if v.SourceVersion == "4" {
		body, config = model.HTML4View, model.Config4View
	}
	if config == nil {
		return "", "", legacy.ErrCLRNullString
	}
	configText, e := nativeHorsePasswordText(config)
	if e != nil {
		return "", "", e
	}
	bodyText, e := nativeHorsePasswordText(body)
	if e != nil {
		return "", "", e
	}
	cssText, e := nativeHorsePasswordText(css)
	if e != nil {
		return "", "", e
	}
	refresh := ""
	expectedRefresh := ""
	if w.Timer != nil && w.Timer.String() != "" {
		if w.URL == nil {
			return "", "", legacy.ErrCLRNullString
		}
		u := w.URL.String()
		// Latest PageWap uses StartsWith("http") and does not append SID here.
		if startsWith == nil {
			return "", "", auth.ErrNativeHorseDependency
		}
		absolute, e := startsWith(w.URL, legacy.TextFromString("http"))
		if e != nil {
			return "", "", e
		}
		if !absolute {
			u = w.HTTPStart.String() + u
		}
		// Bind authority at the original Timer branch, not from converted DOM.
		expectedRefresh = w.Timer.String() + `;url=` + u
		refresh = `<meta http-equiv="refresh" content="` + expectedRefresh + "\" />\n"
	}
	shell := strings.ReplaceAll(configText, "</head>", cssText+refresh+"</head>") + bodyText
	position, e := indexOf(legacy.TextFromString(shell), legacy.TextFromString("</body>"))
	if e != nil {
		return "", "", e
	}
	if len(shell) != 0 && position < 0 {
		shell += "</body></html>"
	}
	block, e := nativeHorsePasswordBody(v, tip)
	if e != nil {
		return "", "", e
	}
	// String.Replace in the source replaces every [view], not just the first.
	source := strings.ReplaceAll(shell, "[view]", block)
	if len(source) > nativeLayoutMaxSource || strings.TrimSpace(source) == "" || !utf8.ValidString(source) {
		return "", "", auth.ErrNativeHorseDependency
	}
	return source, expectedRefresh, nil
}

var errNativeHorsePasswordRefresh = errors.New("Horse custom password refresh differs from original Timer authority")

// Inspect both complete source and complete conversion. Lexical placement is
// checked before HTML parsing can repair misplaced/nested metadata. The source
// Timer is appended immediately before </head>; conversion may not move it.
func nativeHorsePasswordRefreshDocument(source, expected string) error {
	if len(source) > nativeLayoutMaxSource || !utf8.ValidString(source) || strings.TrimSpace(source) == "" {
		return errNativeHorsePasswordRefresh
	}
	void := map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true}
	counts := map[string]int{}
	var headStack []string
	refreshCount := 0
	refreshSeen := false
	z := html.NewTokenizer(strings.NewReader(source))
	for k := z.Next(); k != html.ErrorToken; k = z.Next() {
		t := z.Token()
		switch k {
		case html.StartTagToken, html.SelfClosingTagToken:
			counts[t.Data]++
			if len(headStack) != 0 && refreshSeen {
				return errNativeHorsePasswordRefresh
			}
			if t.Data == "head" {
				if len(headStack) != 0 {
					return errNativeHorsePasswordRefresh
				}
				headStack = append(headStack, "head")
				continue
			}
			if t.Data == "meta" {
				refresh := false
				for _, a := range t.Attr {
					refresh = refresh || a.Key == "http-equiv" && strings.EqualFold(a.Val, "refresh")
				}
				if refresh {
					refreshCount++
					if expected == "" || refreshCount != 1 || len(headStack) != 1 || headStack[0] != "head" || len(t.Attr) != 2 {
						return errNativeHorsePasswordRefresh
					}
					seen := map[string]bool{}
					for _, a := range t.Attr {
						if a.Namespace != "" || seen[a.Key] || a.Key != "http-equiv" && a.Key != "content" || a.Key == "http-equiv" && a.Val != "refresh" || a.Key == "content" && a.Val != expected {
							return errNativeHorsePasswordRefresh
						}
						seen[a.Key] = true
					}
					if !seen["http-equiv"] || !seen["content"] {
						return errNativeHorsePasswordRefresh
					}
					refreshSeen = true
				}
			}
			if len(headStack) != 0 && !void[t.Data] {
				headStack = append(headStack, t.Data)
			}
		case html.EndTagToken:
			if len(headStack) != 0 {
				if headStack[len(headStack)-1] != t.Data {
					return errNativeHorsePasswordRefresh
				}
				headStack = headStack[:len(headStack)-1]
			}
		case html.TextToken:
			if len(headStack) != 0 && refreshSeen && strings.TrimSpace(t.Data) != "" {
				return errNativeHorsePasswordRefresh
			}
		}
	}
	if z.Err() != io.EOF || len(headStack) != 0 || counts["html"] != 1 || counts["head"] != 1 || counts["body"] != 1 || expected != "" && refreshCount != 1 || expected == "" && refreshCount != 0 {
		return errNativeHorsePasswordRefresh
	}
	root, e := html.Parse(strings.NewReader(source))
	if e != nil {
		return e
	}
	parsedCount := 0
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if n.Type == html.ElementNode && n.Data == "meta" && strings.EqualFold(nativeLayoutAttribute(n, "http-equiv"), "refresh") {
			parsedCount++
			if expected == "" || n.Parent == nil || n.Parent.Type != html.ElementNode || n.Parent.Data != "head" || len(n.Attr) != 2 || nativeLayoutAttribute(n, "http-equiv") != "refresh" || nativeLayoutAttribute(n, "content") != expected {
				return errNativeHorsePasswordRefresh
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if e := walk(c); e != nil {
				return e
			}
		}
		return nil
	}
	if e = walk(root); e != nil {
		return e
	}
	if parsedCount != refreshCount {
		return errNativeHorsePasswordRefresh
	}
	return nil
}

func (s *NativeHorseService) finishHorsePasswordTerminal(ctx context.Context, r *http.Request, p NativeWaBaoRequest, v frontend.HorseTerminalView, tip string) (frontend.HorseTerminalView, error) {
	if v.CustomLayout != nil || v.CustomPasswordShell != nil || p.members.Settings == nil {
		return frontend.HorseTerminalView{}, auth.ErrNativeHorseDependency
	}
	open, e := p.members.setting("KL_Open_Web")
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	if open.String() != "1" || v.SourceVersion != "3" && v.SourceVersion != "4" {
		v.Content, e = s.horseDirectDOM(ctx, p, tip)
		return v, e
	}
	if p.members.Templates == nil {
		return frontend.HorseTerminalView{}, auth.ErrNativeHorseDependency
	}
	classID, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(v.ClassID))
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	model, e := p.members.Templates.GetWAPWebTemplate(ctx, p.Actor.SiteID, classID)
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	if model == nil {
		v.Content, e = s.horseDirectDOM(ctx, p, tip)
		return v, e
	}
	if model.SiteID != p.Actor.SiteID || model.ClassID != classID {
		return frontend.HorseTerminalView{}, auth.ErrNativeHorseDependency
	}
	body := model.HTML3View
	if v.SourceVersion == "4" {
		body = model.HTML4View
	}
	if body != nil && (body.String() == "" || body.String() == "<P>&nbsp;</P>") {
		v.Content, e = s.horseDirectDOM(ctx, p, tip)
		return v, e
	}
	cssOwner, ok := p.members.Templates.(nativeHorsePasswordWebCSS)
	if !ok || nativeMemberLoginMissing(cssOwner) || p.resolved == nil || s.WholeBody == nil || nativeMemberLoginMissing(s.WholeBody.siteStore) || s.WholeBody.formatting.WML == nil || s.WholeBody.formatting.StepBuilder == nil {
		return frontend.HorseTerminalView{}, auth.ErrNativeHorseDependency
	}
	site, e := (NativeMemberRulesService{Store: s.WholeBody.siteStore}).rulesSite(ctx, *p.resolved)
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	class := auth.ClassInfo{}
	if p.resolved.class != nil {
		class = *p.resolved.class
	}
	frame := nativeMemberRulesFrame("games", r, p.Values, *p.resolved, site)
	frame.Class = &class
	if class.ClassID == 0 && class.UserID == 0 {
		frame.Class = nil
	}
	w, e := s.WholeBody.formatting.context(ctx, frame)
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	if e = nativeGamesDisplayContext(*p.resolved, w, class); e != nil {
		return frontend.HorseTerminalView{}, e
	}
	w.UA = legacy.TextFromString(r.UserAgent())
	css, e := cssOwner.GetWAPWebCSS(ctx, legacy.TextFromString(v.SiteID), p.resolved.envelope.SIDFields.CS)
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	source, expectedRefresh, e := nativeHorsePasswordRaw(model, css, w, v, tip, p.members.Matching.IndexOf, p.members.Matching.StartsWith)
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	steps, e := s.WholeBody.formatting.StepBuilder(ctx, frame)
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	originalExtend := steps.Extend
	if originalExtend == nil {
		return frontend.HorseTerminalView{}, auth.ErrWAPToWMLPending
	}
	steps.Extend = func(value legacy.Text, context *auth.WAPWMLContext) (legacy.Text, error) {
		position, e := p.members.Matching.IndexOf(value, legacy.TextFromString("[sid2]"))
		if e != nil {
			return nil, e
		}
		if position >= 0 {
			return nil, auth.ErrWAPExtendPending
		}
		return originalExtend(value, context)
	}
	v.Content, e = s.horseDirectDOM(ctx, p, tip)
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	v.CustomPasswordShell = &frontend.HorsePasswordShellSource{SourceConfirmed: true, RawInput: source}
	v.OriginalPresentationConfirmed = true
	return s.prepareHorsePasswordDocument(ctx, r, p, v, w, steps, expectedRefresh)
}

// Called only during the original terminal Resolve. ToWML is a real complete
// orchestration here; the later public callback only claims this prepared DTO.
func (s *NativeHorseService) prepareHorsePasswordDocument(ctx context.Context, r *http.Request, p NativeWaBaoRequest, v frontend.HorseTerminalView, w *auth.WAPWMLContext, steps auth.WAPToWMLSteps, expectedRefresh string) (frontend.HorseTerminalView, error) {
	lease, e := s.horseLease(ctx, r)
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	if ctx.Err() != nil {
		return frontend.HorseTerminalView{}, ctx.Err()
	}
	if v.CustomPasswordShell == nil || v.CustomLayout != nil || v.Kind != frontend.HorseTerminalPassword || v.Page != frontend.HorseIndex && v.Page != frontend.HorseConfig {
		return frontend.HorseTerminalView{}, auth.ErrNativeHorseDependency
	}
	if e = frontend.ValidateHorseTerminalView(v); e != nil {
		return frontend.HorseTerminalView{}, e
	}
	lease.mu.Lock()
	valid := lease.active && lease.resolved && lease.kind == v.Page && !lease.conversionAttempted && !lease.claimed && lease.converted == nil && lease.passwordDocument == nil
	if valid {
		lease.conversionAttempted = true
	}
	lease.mu.Unlock()
	if !valid {
		return frontend.HorseTerminalView{}, auth.ErrNativeHorseDependency
	}
	// A custom Config refresh is never authority, even if ToWML removes it.
	if e = nativeHorsePasswordRefreshDocument(v.CustomPasswordShell.RawInput, expectedRefresh); e != nil {
		return frontend.HorseTerminalView{}, e
	}
	converted, e := auth.ToWAPWML(legacy.TextFromString(v.CustomPasswordShell.RawInput), w, steps)
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	document, page, e := s.projectHorsePasswordDocument(ctx, p, v, converted.String(), expectedRefresh)
	if e != nil {
		return frontend.HorseTerminalView{}, e
	}
	v.PageContext = page
	if e = frontend.ValidateHorseTerminalView(v); e != nil {
		return frontend.HorseTerminalView{}, e
	}
	if e = ctx.Err(); e != nil {
		return frontend.HorseTerminalView{}, e
	}
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if !lease.active || lease.claimed || lease.passwordDocument != nil || lease.converted != nil {
		return frontend.HorseTerminalView{}, auth.ErrNativeHorseDependency
	}
	lease.raw = v.CustomPasswordShell.RawInput
	lease.page = nativeHorseCloneContext(v.PageContext)
	lease.passwordDocument = nativeHorsePasswordDocumentClone(document)
	return frontend.CloneHorseTerminalView(v), nil
}

func (s *NativeHorseService) ConvertHorseCustomPasswordShell(ctx context.Context, kind frontend.HorsePageKind, page frontend.PageContext, raw string) (*frontend.HorsePasswordShellDocument, error) {
	if s == nil || ctx == nil || kind != frontend.HorseIndex && kind != frontend.HorseConfig {
		return nil, auth.ErrNativeHorseDependency
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	lease, ok := ctx.Value(nativeHorseLeaseKey{}).(*nativeHorseConversionLease)
	if !ok || lease == nil {
		return nil, auth.ErrNativeHorseDependency
	}
	if _, e := s.horseLease(ctx, lease.request); e != nil {
		return nil, e
	}
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if !lease.active || !lease.resolved || !lease.conversionAttempted || lease.claimed || lease.converted != nil || lease.passwordDocument == nil || lease.kind != kind || lease.raw != raw || !reflect.DeepEqual(lease.page, page) {
		return nil, auth.ErrNativeHorseDependency
	}
	lease.claimed = true
	result := nativeHorsePasswordDocumentClone(lease.passwordDocument)
	lease.passwordDocument = nil
	lease.raw = ""
	lease.page = frontend.PageContext{}
	return result, nil
}

// Parse the ENTIRE actual converted document. Shared head/chrome are migrated
// by their existing native guards; all converted custom body wrappers/content
// become the owned terminal main, rather than a TIP pasted into an old shell.
func (s *NativeHorseService) projectHorsePasswordDocument(ctx context.Context, p NativeWaBaoRequest, v frontend.HorseTerminalView, converted, expectedRefresh string) (*frontend.HorsePasswordShellDocument, frontend.PageContext, error) {
	bad := func() (*frontend.HorsePasswordShellDocument, frontend.PageContext, error) {
		return nil, frontend.PageContext{}, auth.ErrNativeHorseDependency
	}
	if len(converted) > nativeLayoutMaxSource || !utf8.ValidString(converted) || strings.TrimSpace(converted) == "" || p.resolved == nil {
		return bad()
	}
	if e := nativeHorsePasswordRefreshDocument(converted, expectedRefresh); e != nil {
		return nil, frontend.PageContext{}, e
	}
	z := html.NewTokenizer(strings.NewReader(converted))
	counts := map[string]int{}
	for k := z.Next(); k != html.ErrorToken; k = z.Next() {
		if k != html.StartTagToken && k != html.SelfClosingTagToken {
			continue
		}
		t := z.Token()
		counts[t.Data]++
		seen := map[string]bool{}
		for _, a := range t.Attr {
			if seen[a.Key] || a.Namespace != "" {
				return bad()
			}
			seen[a.Key] = true
		}
	}
	if z.Err() != io.EOF || counts["html"] != 1 || counts["head"] != 1 || counts["body"] != 1 {
		return bad()
	}
	root, e := html.Parse(strings.NewReader(converted))
	if e != nil {
		return nil, frontend.PageContext{}, e
	}
	var head, body *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "head" {
			head = n
		}
		if n.Type == html.ElementNode && n.Data == "body" {
			body = n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(root)
	if head == nil || body == nil {
		return bad()
	}
	page := nativeHorseCloneContext(v.PageContext)
	extraHead := ""
	for n := head.FirstChild; n != nil; n = n.NextSibling {
		if n.Type == html.CommentNode || n.Type == html.TextNode && strings.TrimSpace(n.Data) == "" {
			continue
		}
		if n.Type != html.ElementNode {
			return bad()
		}
		switch n.Data {
		case "title": // Established native protected title/language metadata.
		case "meta":
			// Shared charset/viewport/title replace only protected metadata. Keep
			// actual converted metadata, including the verified source-owned Timer,
			// in its original relative position. Do not regenerate the actual meta.
			if nativeLayoutAttribute(n, "charset") == "" && !strings.EqualFold(nativeLayoutAttribute(n, "name"), "viewport") {
				var markup strings.Builder
				if e = html.Render(&markup, n); e != nil {
					return nil, frontend.PageContext{}, e
				}
				if strings.Contains(markup.String(), "{{") || strings.Contains(markup.String(), "}}") {
					return bad()
				}
				extraHead += markup.String()
			}
		case "script":
			markup, e := nativeHorsePasswordScript(n)
			if e != nil {
				return nil, frontend.PageContext{}, e
			}
			extraHead += markup
		case "style", "link":
			var markup strings.Builder
			if e = html.Render(&markup, n); e != nil {
				return nil, frontend.PageContext{}, e
			}
			plan, e := nativeHomepageStyleDefinition(markup.String())
			if e != nil {
				return nil, frontend.PageContext{}, e
			}
			if len(plan.OmittedScripts) != 0 {
				return bad()
			}
			for _, value := range plan.Stylesheets {
				found := false
				for _, old := range page.Stylesheets {
					found = found || old == value
				}
				if !found {
					page.Stylesheets = append(page.Stylesheets, value)
				}
			}
			for _, value := range plan.InlineCSS {
				found := false
				for _, old := range page.InlineCSS {
					found = found || old == value
				}
				if !found {
					page.InlineCSS = append(page.InlineCSS, value)
				}
			}
		default:
			return bad()
		}
	}
	// Only the original same-page action is remapped, after the full transform.
	// The installed real POST owner must agree with the terminal control ledger.
	var mapForm func(*html.Node) error
	mapForm = func(n *html.Node) error {
		if n.Type == html.ElementNode && n.Data == "form" {
			target := nativeLayoutAttribute(n, "action")
			u, e := url.Parse(target)
			if e != nil || u.Scheme != "" || u.Host != "" || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" {
				return auth.ErrNativeHorseDependency
			}
			if u.Path == "/games/horse/"+string(v.Page)+".aspx" {
				u.Path = nativeHorsePath(v.Page)
				nativeLayoutSetAttribute(n, "action", u.String())
			}
			if nativeLayoutAttribute(n, "action") != v.Password.ActionURL || !strings.EqualFold(nativeLayoutAttribute(n, "method"), "post") || !s.Bindings.Control(http.MethodPost, v.Password.ActionURL, nil, "").Bound {
				return auth.ErrNativeHorseDependency
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if e := mapForm(c); e != nil {
				return e
			}
		}
		return nil
	}
	if e = mapForm(body); e != nil {
		return nil, frontend.PageContext{}, e
	}
	// Preserve ordinary actual converted client scripts. Only validated literal
	// scripts occupy these private projection slots; they are not transformed
	// again, omitted or replaced by a guessed widget/old layout.
	scriptDefinitions := map[string]*frontend.HomepageContent{}
	var scriptSlots func(*html.Node) error
	scriptSlots = func(n *html.Node) error {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == html.ElementNode && c.Data == "script" {
				markup, e := nativeHorsePasswordScript(c)
				if e != nil {
					return e
				}
				id := "horse-converted-script-" + strconv.Itoa(len(scriptDefinitions))
				placeholder := &html.Node{Type: html.ElementNode, Data: "div", Attr: []html.Attribute{{Key: "id", Val: id}}}
				n.InsertBefore(placeholder, c)
				n.RemoveChild(c)
				scriptDefinitions[id] = &frontend.HomepageContent{Template: markup}
			} else {
				if nativeLayoutAttribute(c, "id") != "" && strings.HasPrefix(nativeLayoutAttribute(c, "id"), "horse-converted-script-") {
					return auth.ErrNativeHorseDependency
				}
				if e := scriptSlots(c); e != nil {
					return e
				}
			}
			c = next
		}
		return nil
	}
	if e = scriptSlots(body); e != nil {
		return nil, frontend.PageContext{}, e
	}
	var rawBody strings.Builder
	if len(body.Attr) != 0 {
		wrapper := &html.Node{Type: html.ElementNode, Data: "div", Attr: append([]html.Attribute{}, body.Attr...)}
		for c := body.FirstChild; c != nil; {
			next := c.NextSibling
			body.RemoveChild(c)
			wrapper.AppendChild(c)
			c = next
		}
		if e = html.Render(&rawBody, wrapper); e != nil {
			return nil, frontend.PageContext{}, e
		}
	} else {
		for c := body.FirstChild; c != nil; c = c.NextSibling {
			if e = html.Render(&rawBody, c); e != nil {
				return nil, frontend.PageContext{}, e
			}
		}
	}
	class := auth.ClassInfo{}
	if p.resolved.class != nil {
		class = *p.resolved.class
	}
	resolved := *p.resolved
	resolved.context = page
	definition := nativeHomepageDefinition{content: &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}}, page: resolved, class: class, resource: "/", forum: true, moduleTargets: s.ModuleTargets, convertedControls: nativeWaBaoOriginalControls{Bindings: s.Bindings}, ctx: ctx, forumDefinitions: scriptDefinitions}
	values := map[string]string{"siteid": page.SiteID, "classid": page.ClassID, "sid": page.SID, "sitename": page.SiteName, "classname": class.Name, "nickname": p.Actor.Nickname, "userid": strconv.FormatInt(p.Actor.UserID, 10)}
	definition.content.Template, e = definition.convertedFragment(rawBody.String(), values)
	if e != nil {
		return nil, frontend.PageContext{}, e
	}
	if strings.Contains(definition.content.Template, "native-module-pending") || strings.Contains(definition.content.Template, "native-widget-pending") || strings.Contains(definition.content.Template, "data-native-homepage-pending") {
		return bad()
	}
	if e = nativeHorsePasswordControls(definition.content, v); e != nil {
		return nil, frontend.PageContext{}, e
	}
	doc := &frontend.HorsePasswordShellDocument{Template: `<!doctype html><html lang="{{.Layout.HTMLLang}}" data-kelin-unified="1"><head>{{template "native-page-head" .}}` + extraHead + `</head><body class="kl-native kl-native-reference">{{template "native-header" .Layout}}<main id="main" class="kl-native-main" data-native-slot="body" data-horse-terminal="SHOW_NEED_PASSWORD">` + definition.content.Template + `</main>{{template "native-footer" .Layout}}</body></html>`, Values: definition.content.Values, Lists: definition.content.Lists, RefreshContent: expectedRefresh}
	return nativeHorsePasswordDocumentClone(doc), page, nil
}

// The public frontend repeats its complete document/control guard before any
// writer commit. This private check prevents publishing an altered converted
// form as a prepared result; it executes only escaped native DOM definitions.
func nativeHorsePasswordControls(content *frontend.HomepageContent, v frontend.HorseTerminalView) error {
	if content == nil || v.Password == nil {
		return auth.ErrNativeHorseDependency
	}
	t, e := htmltemplate.New("horse-password-controls").Option("missingkey=error").Parse(content.Template)
	if e != nil {
		return e
	}
	var markup strings.Builder
	if e = t.Execute(&markup, content); e != nil {
		return e
	}
	root, e := html.Parse(strings.NewReader(markup.String()))
	if e != nil {
		return e
	}
	var forms, inputs []*html.Node
	classes := map[string]int{}
	homeCount := 0
	ipText := ""
	var text func(*html.Node) string
	text = func(n *html.Node) string {
		value := ""
		if n.Type == html.TextNode {
			value = n.Data
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			value += text(c)
		}
		return value
	}
	var walk func(*html.Node, *html.Node) error
	walk = func(n, form *html.Node) error {
		if n.Type == html.ElementNode {
			for _, class := range strings.Fields(nativeLayoutAttribute(n, "class")) {
				classes[class]++
				if class == "ipline" {
					ipText = text(n)
				}
			}
			if n.Data == "a" && nativeLayoutAttribute(n, "href") == v.Home.URL {
				homeCount++
			}
			if n.Data == "form" {
				if form != nil {
					return auth.ErrNativeHorseDependency
				}
				forms = append(forms, n)
				form = n
			}
			if n.Data == "input" {
				if form == nil {
					return auth.ErrNativeHorseDependency
				}
				inputs = append(inputs, n)
			}
			switch n.Data {
			case "button", "select", "textarea", "go", "postfield", "anchor":
				return auth.ErrNativeHorseDependency
			}
			for _, a := range n.Attr {
				if a.Key == "formaction" || a.Key == "formmethod" || a.Key == "form" || a.Key == "disabled" || (n.Data == "input" && nativeLayoutAttribute(n, "type") == "password" && a.Key == "readonly") {
					return auth.ErrNativeHorseDependency
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if e := walk(c, form); e != nil {
				return e
			}
		}
		return nil
	}
	if e = walk(root, nil); e != nil {
		return e
	}
	for _, class := range []string{"subtitle", "tip", "content", "ipline", "btBox"} {
		if classes[class] != 1 {
			return auth.ErrNativeHorseDependency
		}
	}
	for _, class := range []string{"kl-native-main", "kl-native-header", "kl-native-footer"} {
		if classes[class] != 0 {
			return auth.ErrNativeHorseDependency
		}
	}
	p := v.Password
	if len(forms) != 1 || len(inputs) != len(p.QueryFields)+3 || homeCount != 1 || !strings.Contains(ipText, p.ClientIP) {
		return auth.ErrNativeHorseDependency
	}
	f := forms[0]
	if nativeLayoutAttribute(f, "name") != "go" || nativeLayoutAttribute(f, "action") != p.ActionURL || !strings.EqualFold(nativeLayoutAttribute(f, "method"), "post") || nativeLayoutAttribute(f, "target") != "" || nativeLayoutAttribute(f, "enctype") != "" {
		return auth.ErrNativeHorseDependency
	}
	first, last := inputs[0], inputs[len(inputs)-1]
	if nativeLayoutAttribute(first, "type") != "password" || nativeLayoutAttribute(first, "name") != "needpassword" || nativeLayoutAttribute(first, "value") != "" || nativeLayoutAttribute(first, "class") != "txt" {
		return auth.ErrNativeHorseDependency
	}
	for i, field := range p.QueryFields {
		n := inputs[i+1]
		if nativeLayoutAttribute(n, "type") != "hidden" || nativeLayoutAttribute(n, "name") != field.Name || nativeLayoutAttribute(n, "value") != field.Value {
			return auth.ErrNativeHorseDependency
		}
	}
	sid := inputs[len(inputs)-2]
	if nativeLayoutAttribute(sid, "type") != "hidden" || nativeLayoutAttribute(sid, "name") != "sid" || nativeLayoutAttribute(sid, "value") != v.SID {
		return auth.ErrNativeHorseDependency
	}
	if nativeLayoutAttribute(last, "type") != "submit" || nativeLayoutAttribute(last, "name") != "go" || nativeLayoutAttribute(last, "class") != "btn" || strings.TrimSpace(nativeLayoutAttribute(last, "value")) == "" {
		return auth.ErrNativeHorseDependency
	}
	return nil
}

func nativeHorsePasswordScript(n *html.Node) (string, error) {
	if n == nil || n.Type != html.ElementNode || n.Data != "script" {
		return "", auth.ErrNativeHorseDependency
	}
	for _, a := range n.Attr {
		if a.Namespace != "" || strings.HasPrefix(strings.ToLower(a.Key), "on") || a.Key == "runat" && strings.EqualFold(a.Val, "server") || a.Key == "language" && strings.Contains(strings.ToLower(a.Val), "c#") || a.Key == "type" && strings.Contains(strings.ToLower(a.Val), "csharp") {
			return "", auth.ErrNativeHorseDependency
		}
	}
	var markup strings.Builder
	if e := html.Render(&markup, n); e != nil {
		return "", e
	}
	value := markup.String()
	if len(value) > nativeLayoutMaxSource || strings.Contains(value, "{{") || strings.Contains(value, "}}") || strings.Contains(value, "<%") || strings.Contains(strings.ToLower(value), ".aspx") {
		return "", auth.ErrNativeHorseDependency
	}
	return value, nil
}
