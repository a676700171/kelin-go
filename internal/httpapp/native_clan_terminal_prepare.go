package httpapp

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var ErrNativeClanTerminalSource = errors.New("native clan original terminal source capture is unavailable")

// One real source dependency, called at the exact reached source stages. Nil
// texts are unconfirmed, while an explicit empty WEB is the DIRECT branch.
// ExpectedWEB is independently source-prepared before the actual shell claim.
type NativeClanTerminalOriginalSource struct {
	Top, Down, WEB, Continuation, InheritedRefresh legacy.Text
	ExpectedWEB                                    *frontend.ClanTerminalDocument
}

type NativeClanTerminalWEBMigration struct {
	Document *frontend.ClanTerminalDocument
	Content  *frontend.HomepageContent
}

type NativeClanTerminalRuntime interface {
	// Actual GetUrlQueryString for the three ordinary pages whose IsLogin
	// precedes their DAL/formatting. No request URI reconstruction by frontend.
	LoginContinuation(context.Context, *http.Request, frontend.ClanPageKind, frontend.PageContext) (legacy.Text, error)
	// Capture only original showTop/current inherited Timer, never showDown or
	// a ShowWEB lookup ahead of the body's actual original conversion.
	Capture(context.Context, *http.Request, NativeMemberRulesFrame, *auth.WAPWMLContext, frontend.ClanTerminalKind) (NativeClanTerminalOriginalSource, error)
	SelectWEB(context.Context, *http.Request, NativeMemberRulesFrame, *auth.WAPWMLContext, frontend.ClanTerminalKind) (legacy.Text, *frontend.ClanTerminalDocument, error)
	CaptureDown(context.Context, *http.Request, NativeMemberRulesFrame, *auth.WAPWMLContext, frontend.ClanTerminalKind) (legacy.Text, error)
	// Migrate only the actual already-converted/raw selected full shell. This
	// may not repeat Page_Load, ToWML, source reads, a gate or a password decision.
	MigrateWEB(context.Context, *http.Request, NativeMemberRulesFrame, NativeClanTerminalOriginalSource, string, frontend.ClanTerminalView) (NativeClanTerminalWEBMigration, error)
}

func nativeClanLoginContinuation(source legacy.Text) (string, error) {
	if source == nil {
		return "", ErrNativeClanTerminalSource
	}
	parts := strings.SplitN(source.Replace("&amp;", "&").String(), "?", 2)
	if len(parts) != 2 {
		return "", ErrNativeClanTerminalSource
	}
	var kept []string
	for _, segment := range strings.Split(parts[1], "&") {
		name, _, _ := strings.Cut(segment, "=")
		name, err := url.QueryUnescape(name)
		if err != nil {
			return "", err
		}
		if strings.EqualFold(name, "sid") || nativeClanTerminalCredentialName(name) {
			continue
		}
		kept = append(kept, segment)
	}
	back := parts[0] + "?" + strings.Join(kept, "&")
	if !nativeClanTerminalSecretFreeURL(back, 0) {
		return "", ErrNativeClanTerminalSource
	}
	return back, nil
}

func nativeClanTerminalLang(page nativeMemberResolvedPage, value string) (string, error) {
	text, err := auth.GetWAPLang(legacy.TextFromString(value), page.display.Lang)
	return text.String(), err
}

func nativeClanPasswordContinuation(source legacy.Text, page nativeMemberResolvedPage, kind frontend.ClanPageKind) (frontend.ClanPasswordForm, error) {
	if source == nil {
		return frontend.ClanPasswordForm{}, ErrNativeClanTerminalSource
	}
	value, err := page.filter.ToHtm(source.Replace("needpassword=", "n="))
	if err != nil {
		return frontend.ClanPasswordForm{}, err
	}
	value, err = auth.AdminLayoutURLtoWAP(value)
	if err != nil {
		return frontend.ClanPasswordForm{}, err
	}
	parts := strings.Split(value.Replace("&amp;", "&").String(), "?")
	if len(parts) < 2 {
		return frontend.ClanPasswordForm{}, ErrNativeClanTerminalSource
	}
	path := parts[0]
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if path != nativeClanPath(kind) {
		return frontend.ClanPasswordForm{}, ErrNativeClanTerminalSource
	}
	segments := strings.Split(parts[1], "&")
	kept := make([]string, 0, len(segments))
	var fields []frontend.NativeHiddenField
	seen := ""
	for _, segment := range segments {
		pieces := strings.Split(segment, "=")
		name := pieces[0]
		boundaryName, e := url.QueryUnescape(name)
		if e != nil {
			return frontend.ClanPasswordForm{}, e
		}
		if nativeClanTerminalCredentialName(boundaryName) {
			continue
		}
		kept = append(kept, segment)
		if len(pieces) > 1 && name != "" && !strings.Contains(seen, ","+name+",") {
			seen += "," + name + ","
			fields = append(fields, frontend.NativeHiddenField{Name: name, Value: pieces[1]})
		}
	}
	form := frontend.ClanPasswordForm{ActionURL: path, SID: page.context.SID}
	if page.display.Ver.String() == "1" {
		form.ActionURL += "?" + strings.Join(kept, "&")
	} else {
		form.QueryFields = fields
		form.ClientIP = page.ip
		manager := ""
		if page.user != nil {
			manager = page.user.ManagerLevel
		}
		form.ShowDisableHint = strings.Index("|00|01|", manager) > 0
	}
	if !nativeClanTerminalSecretFreeURL(form.ActionURL, 0) {
		return frontend.ClanPasswordForm{}, ErrNativeClanTerminalSource
	}
	for _, field := range form.QueryFields {
		if (strings.EqualFold(field.Name, "backurl") || strings.EqualFold(field.Name, "return")) && !nativeClanTerminalSecretFreeURL(field.Value, 0) {
			return frontend.ClanPasswordForm{}, ErrNativeClanTerminalSource
		}
	}
	return form, nil
}

func nativeClanTerminalHome(s *NativeClanService, page frontend.PageContext) frontend.ClanLink {
	target := frontend.HomepagePath + "?" + url.Values{"siteid": {page.SiteID}}.Encode()
	return frontend.ClanLink{URL: target, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodGet, frontend.HomepagePath)}
}

func (s *NativeClanService) terminalFragment(ctx context.Context, page nativeMemberResolvedPage, class auth.ClassInfo, source string, descriptors *nativeClanFrame) (*frontend.HomepageContent, error) {
	d := nativeHomepageDefinition{content: &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}}, page: page, class: class, resource: "/", forum: true, moduleTargets: s.ModuleTargets, convertedControls: s.Controls, convertedDescriptors: descriptors, ctx: ctx, forumDefinitions: map[string]*frontend.HomepageContent{}}
	user := "0"
	if page.user != nil {
		user = nativeClanInt(page.user.UserID)
	}
	content, err := d.convertedFragment(source, map[string]string{"siteid": page.context.SiteID, "classid": page.context.ClassID, "sid": page.context.SID, "sitename": page.context.SiteName, "classname": class.Name, "nickname": page.nickname.String(), "userid": user})
	if err != nil {
		return nil, err
	}
	if strings.Contains(content, "native-widget-pending") || strings.Contains(content, "data-native-homepage-pending") {
		return nil, ErrNativeHomepagePending
	}
	d.content.Template = content
	return d.content, nil
}

func (s *NativeClanService) terminalEngine(ctx context.Context, r *http.Request, page nativeMemberResolvedPage, values legacy.RequestValues, class auth.ClassInfo, kind frontend.ClanTerminalKind, title string) (NativeMemberRulesFrame, *auth.WAPWMLContext, auth.WAPToWMLSteps, error) {
	p := s.Presentation
	if p == nil || p.formatting.WML == nil || nativeMemberLoginMissing(p.siteStore) || p.pages.Matching.IndexOf == nil {
		return NativeMemberRulesFrame{}, nil, auth.WAPToWMLSteps{}, ErrNativeMemberRulesFormatting
	}
	site, err := (NativeMemberRulesService{Store: p.siteStore}).rulesSite(ctx, page)
	if err != nil {
		return NativeMemberRulesFrame{}, nil, auth.WAPToWMLSteps{}, err
	}
	frame := nativeMemberRulesFrame("clan", r, values, page, site)
	frame.Class = &class
	if class.ClassID == 0 && class.UserID == 0 {
		frame.Class = nil
	}
	w, err := p.formatting.context(ctx, frame)
	if err != nil {
		return frame, nil, auth.WAPToWMLSteps{}, err
	}
	if err = nativeGamesDisplayContext(page, w, class); err != nil {
		return frame, nil, auth.WAPToWMLSteps{}, err
	}
	w.Title = legacy.TextFromString(title)
	w.UA = legacy.TextFromString(r.UserAgent())
	if kind == frontend.ClanTerminalTip {
		w.Money, w.Experience = 0, 0
		w.DefaultLang, w.ParentID, w.SiteUsername, w.CityCode = legacy.TextFromString("0"), legacy.TextFromString("0"), legacy.Text{}, legacy.Text{}
		w.ShowLink = legacy.TextFromString("1")
		w.ManagerLevel = legacy.TextFromString("02")
		if page.user != nil {
			w.ManagerLevel = legacy.TextFromString(page.user.ManagerLevel)
		}
	}
	if kind == frontend.ClanTerminalPassword {
		return frame, w, auth.WAPToWMLSteps{}, nil
	}
	steps, err := s.terminalWMLSteps(ctx, frame)
	return frame, w, steps, err
}

func (s *NativeClanService) terminalWMLSteps(ctx context.Context, frame NativeMemberRulesFrame) (auth.WAPToWMLSteps, error) {
	p := s.Presentation
	if p == nil || p.formatting.StepBuilder == nil || p.pages.Matching.IndexOf == nil {
		return auth.WAPToWMLSteps{}, ErrNativeMemberRulesFormatting
	}
	var steps auth.WAPToWMLSteps
	if s.Runtime != nil {
		state, err := s.Runtime.request(ctx, frame.Request)
		if err != nil {
			return steps, err
		}
		if s.Runtime.service != s || state.page.context.SiteID != frame.Page.SiteID {
			return steps, ErrNativeClanRuntime
		}
		steps = nativeMemberRulesProductionSteps(ctx, frame, s.Pages, s.Runtime.cache, s.Now)
	} else {
		var err error
		steps, err = p.formatting.StepBuilder(ctx, frame)
		if err != nil {
			return steps, err
		}
	}
	extend := steps.Extend
	if extend == nil {
		return steps, auth.ErrWAPToWMLPending
	}
	steps.Extend = func(value legacy.Text, context *auth.WAPWMLContext) (legacy.Text, error) {
		position, e := p.pages.Matching.IndexOf(value, legacy.TextFromString("[sid2]"))
		if e != nil {
			return nil, e
		}
		if position >= 0 {
			return nil, auth.ErrWAPExtendPending
		}
		return extend(value, context)
	}
	return steps, nil
}

// Reproduce the original source assembly, not frontend templates. The actual
// protected document is always made by the concrete frontend prepare builders.
func nativeClanTerminalBodySource(view frontend.ClanTerminalView, content string, page nativeMemberResolvedPage) (string, error) {
	lang := func(value string) (string, error) { return nativeClanTerminalLang(page, value) }
	homeLabel, err := lang("\u8fd4\u56de\u9996\u9875|\u8fd4\u56de\u9996\u9801|back Index")
	if err != nil {
		return "", err
	}
	home := `<a href="` + view.Home.URL + `">` + homeLabel + `</a>`
	if view.Kind == frontend.ClanTerminalTip {
		back := ""
		if view.Back.Bound {
			labelSource := "\u8fd4 \u56de|\u8fd4 \u56de|Go Back"
			if view.SourceVersion == "1" {
				labelSource = "\u8fd4\u56de|\u8fd4\u56de|back"
			}
			label, e := lang(labelSource)
			if e != nil {
				return "", e
			}
			back = `<a href="` + html.EscapeString(view.Back.URL) + `">` + label + `</a>`
		}
		if view.SourceVersion == "1" {
			if back != "" {
				back = " " + back + " "
			}
			return "<p>" + content + back + "<br/>" + home + "</p>", nil
		}
		subtitle, e := lang("\u6e29\u99a8\u63d0\u793a\uff1a|\u6e29\u99a8\u63d0\u793a\uff1a|Tips:")
		if e != nil {
			return "", e
		}
		body := `<div class="subtitle">` + subtitle + `</div><div class="tip">` + content + `</div>`
		if back != "" {
			body += `<div class="btBox"><div class="bt1">` + back + `</div></div>`
		}
		return body + `<div class="btBox"><div class="bt1">` + home + `</div></div>`, nil
	}
	p := view.Password
	if p == nil {
		return "", ErrNativeClanTerminalSource
	}
	if view.SourceVersion == "1" {
		label, e := lang("\u786e\u5b9a|\u786e\u5b9a|GO")
		if e != nil {
			return "", e
		}
		return `<p>` + content + "\u8f93\u5165\u5bc6\u7801:<br/>" + `<input type="password" name="needpassword"/><br/><anchor><go href="` + p.ActionURL + `" method="post" accept-charset="utf-8"><postfield name="needpassword" value="$(needpassword)"/><postfield name="sid" value="` + p.SID + `"/></go>` + label + `</anchor><br/>` + home + `</p>`, nil
	}
	subtitle, e := lang("\u6e29\u99a8\u63d0\u793a\uff1a|\u6e29\u99a8\u63d0\u793a\uff1a|Tips:")
	if e != nil {
		return "", e
	}
	body := `<div class="subtitle">` + subtitle + `</div><div class="tip">` + content + `</div><div class="content"><form name="go" action="` + p.ActionURL + `" method="post">` + "\u8f93\u5165\u5bc6\u7801:<br/>" + `<input type="password" name="needpassword" class="txt" value=""/><br/>`
	for _, field := range p.QueryFields {
		body += `<input type="hidden" name="` + field.Name + `" value="` + field.Value + `"/>`
	}
	body += `<input type="hidden" name="sid" value="` + p.SID + `"/><input type="submit" name="go" class="btn" value="` + "\u786e\u5b9a" + `"/></form></div><div class="ipline" style="font-size:12px">` + "&nbsp;&nbsp;\u5f53\u524dIP:" + p.ClientIP + "\uff0c\u5982\u679c\u8001\u662f\u63d0\u793a\u8f93\u5165\u5bc6\u7801\uff0c\u770bIP\u662f\u5426\u8001\u662f\u5728\u53d8\u3002"
	if p.ShowDisableHint {
		body += "(\u7ba1\u7406\u5458\u53ef\u770b\uff1a\u6b64\u9a8c\u8bc1\u53ef\u5728web.config\u4e2d\u53c2\u6570KL_WAPAdmin_NeedPassWord\u8bbe\u4e3a1\u5173\u95ed\u3002)"
	}
	return body + `</div><div class="btBox"><div class="bt1">` + home + `</div></div>`, nil
}

func (s *NativeClanService) prepareClanTerminal(ctx context.Context, r *http.Request, page nativeMemberResolvedPage, values legacy.RequestValues, class auth.ClassInfo, kind frontend.ClanPageKind, message, back string, password *nativeClanPasswordDecision) (*frontend.ClanTerminalView, error) {
	if s == nil || ctx == nil || r == nil || nativeMemberLoginMissing(s.Terminals) {
		return nil, ErrNativeClanTerminalSource
	}
	terminalKind := frontend.ClanTerminalTip
	titleSource := "\u63d0\u793a\u4fe1\u606f|\u63d0\u793a\u4fe1\u606f|show Tip"
	if password != nil {
		terminalKind = frontend.ClanTerminalPassword
		titleSource = "\u8bf7\u8f93\u5165\u5bc6\u7801|\u8bf7\u8f93\u5165\u5bc6\u7801|show my password"
	}
	title, err := nativeClanTerminalLang(page, titleSource)
	if err != nil {
		return nil, err
	}
	frame, w, steps, err := s.terminalEngine(ctx, r, page, values, class, terminalKind, title)
	if err != nil {
		return nil, err
	}
	var continuation legacy.Text
	var preparedForm *frontend.ClanPasswordForm
	if password != nil {
		continuation, err = s.Terminals.LoginContinuation(ctx, r, kind, page.context)
		if err != nil {
			return nil, err
		}
		form, e := nativeClanPasswordContinuation(continuation, page, kind)
		if e != nil {
			return nil, e
		}
		switch password.Gate.Outcome {
		case auth.NativeMemberPasswordRequired:
			form.Outcome = frontend.ClanPasswordRequired
			message = "\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801\uff1a<br/>"
		case auth.NativeMemberPasswordRejected:
			form.Outcome = frontend.ClanPasswordRejected
			message = "<b>\u5bc6\u7801\u9519\u8bef\uff01</b><br/>"
		default:
			return nil, ErrNativeClanTerminalSource
		}
		preparedForm = &form
	}
	source, err := s.Terminals.Capture(ctx, r, frame, w, terminalKind)
	if err != nil {
		return nil, err
	}
	if source.Top == nil || source.InheritedRefresh == nil || source.Down != nil || source.WEB != nil || source.ExpectedWEB != nil || source.Continuation != nil {
		return nil, ErrNativeClanTerminalSource
	}
	source.Continuation = continuation
	view := frontend.ClanTerminalView{PageContext: frontend.ClonePageContext(page.context), Page: kind, Kind: terminalKind, SourceVersion: page.display.Ver.String(), Title: title, Home: nativeClanTerminalHome(s, page.context), TerminalConfirmed: true, OriginalPresentationConfirmed: true, Source: &frontend.ClanTerminalSource{SourceConfirmed: true}}
	f := &nativeClanFrame{service: s, page: page, class: class, descriptors: map[string]bool{}}
	if key, e := nativeClanDescriptorKey(http.MethodGet, view.Home.URL); e == nil {
		f.descriptors[key] = true
	}
	if password != nil {
		view.Password = preparedForm
		view.Source.Mode = frontend.ClanPasswordDirect
	} else {
		view.Source.Mode = frontend.ClanTipDirect
		if message == "" {
			return nil, ErrNativeClanTerminalSource
		}
		converted, e := auth.ToWAPWML(legacy.TextFromString(message), w, steps)
		if e != nil {
			return nil, e
		}
		message = converted.String()
		if back != "" {
			if !nativeClanTerminalSecretFreeURL(back, 0) {
				return nil, ErrNativeClanTerminalSource
			}
			target, e := url.Parse(back)
			if e != nil {
				return nil, e
			}
			view.Back = frontend.ClanLink{URL: back, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodGet, target.Path)}
			if key, e := nativeClanDescriptorKey(http.MethodGet, back); e == nil {
				f.descriptors[key] = true
			}
		}
	}
	view.Content, err = s.terminalFragment(ctx, page, class, message, f)
	if err != nil {
		return nil, err
	}
	body, err := nativeClanTerminalBodySource(view, message, page)
	if err != nil {
		return nil, err
	}
	body = frontend.ClanOriginalBodyStart + body + frontend.ClanOriginalBodyEnd
	source.WEB, source.ExpectedWEB, err = s.Terminals.SelectWEB(ctx, r, frame, w, terminalKind)
	if err != nil {
		return nil, err
	}
	if source.WEB == nil {
		return nil, ErrNativeClanTerminalSource
	}
	if source.ExpectedWEB != nil {
		return nil, ErrNativeClanTerminalSource
	}
	var converted string
	if source.WEB.String() == "" {
		source.Down, err = s.Terminals.CaptureDown(ctx, r, frame, w, terminalKind)
		if err != nil {
			return nil, err
		}
		if source.Down == nil {
			return nil, ErrNativeClanTerminalSource
		}
		view.Source.RawInput = source.Top.String() + body + source.Down.String()
		converted = view.Source.RawInput
	} else {
		if view.SourceVersion == "1" {
			return nil, ErrNativeClanTerminalSource
		}
		if password != nil {
			view.Source.Mode = frontend.ClanPasswordWebView
		} else {
			view.Source.Mode = frontend.ClanTipWebList
		}
		assembly := source.WEB.String()
		assembly = strings.ReplaceAll(assembly, "[view]", body)
		if password == nil {
			assembly = strings.ReplaceAll(assembly, "[classname]", page.envelope.Site.SiteName)
		}
		view.Source.RawInput = assembly
		converted = assembly
		if password != nil {
			steps, e := s.terminalWMLSteps(ctx, frame)
			if e != nil {
				return nil, e
			}
			text, e := auth.ToWAPWML(legacy.TextFromString(assembly), w, steps)
			if e != nil {
				return nil, e
			}
			converted = text.String()
		}
	}
	// Preserve the real converted source shell. Only actual page-navigation
	// attributes move to registered native Go controls; source scripts/styles,
	// chrome and the body's original conversion remain in the same program.
	converted, err = s.migrateClanOriginalNavigation(ctx, r, page, f, converted)
	if err != nil {
		return nil, err
	}
	expected, err := frontend.PrepareClanOriginalTerminalExpectation(view, converted, source.InheritedRefresh.String())
	if err != nil {
		return nil, err
	}
	source.ExpectedWEB = expected
	view.Source.ExpectedDocument = expected
	migration, err := s.Terminals.MigrateWEB(ctx, r, frame, source, converted, view)
	if err != nil {
		return nil, err
	}
	if migration.Document == nil || migration.Content != nil {
		return nil, ErrNativeClanTerminalSource
	}
	actual, err := frontend.PrepareClanTerminalDocument(view, *migration.Document)
	if err != nil {
		return nil, err
	}
	if expected.RefreshContent != source.InheritedRefresh.String() || actual.RefreshContent != source.InheritedRefresh.String() {
		return nil, ErrNativeClanTerminalSource
	}
	if err = frontend.ValidateClanTerminalView(view); err != nil {
		return nil, err
	}
	if err = s.bindClanTerminalDocument(r, view, actual); err != nil {
		return nil, err
	}
	return &view, nil
}

func nativeClanOriginalLoginResult(out frontend.ClanPageResult, page nativeMemberResolvedPage, back string) (frontend.ClanPageResult, error) {
	if back != "" && !nativeClanTerminalSecretFreeURL(back, 0) {
		return frontend.ClanPageResult{}, ErrNativeClanTerminalSource
	}
	out.Status = http.StatusFound
	out.View = frontend.ClanPageView{}
	out.Terminal = nil
	out.IndexRedirect = nil
	out.LoginRedirect = &frontend.ClanLoginRedirect{URL: frontend.LoginPath + "?" + url.Values{"siteid": {page.context.SiteID}, "classid": {page.context.ClassID}, "backurl": {back}}.Encode(), SourceConfirmed: true}
	return out, nil
}
