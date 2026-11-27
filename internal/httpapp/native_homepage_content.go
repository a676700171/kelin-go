package httpapp

import (
	"context"
	"fmt"
	stdhtml "html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var nativeHomepageUBB = regexp.MustCompile(`\[(/?)([A-Za-z][A-Za-z0-9_]*)(?:=([^\]]*))?\]`)
var nativeHomepageBBSArguments = regexp.MustCompile("^[0-9]+(?:_[0-9]+){4}$")

type nativeHomepageDefinition struct {
	content              *frontend.HomepageContent
	page                 nativeMemberResolvedPage
	class                auth.ClassInfo
	resource             string
	forum                bool
	moduleTargets        NativeHomepageModuleTargetSource
	convertedControls    NativeGamesOriginalControlSource
	convertedDescriptors NativeOriginalNavigationDescriptorSource
	disabledForm         int
	next                 int
	ctx                  context.Context
	forumSummary         *NativeHomepageForumProvider
	forumDefinitions     map[string]*frontend.HomepageContent
	originalSources      *[]string
}

func (s NativeHomepageService) content(page nativeMemberResolvedPage, class auth.ClassInfo, rows []*auth.WAPClassModel) (*frontend.HomepageContent, error) {
	return s.contentContext(context.Background(), page, class, rows)
}

func (s NativeHomepageService) contentContext(ctx context.Context, page nativeMemberResolvedPage, class auth.ClassInfo, rows []*auth.WAPClassModel) (*frontend.HomepageContent, error) {
	return s.contentContextSources(ctx, page, class, rows, nil)
}

func (s NativeHomepageService) contentContextSources(ctx context.Context, page nativeMemberResolvedPage, class auth.ClassInfo, rows []*auth.WAPClassModel, originalSources *[]string) (*frontend.HomepageContent, error) {
	d := nativeHomepageDefinition{content: &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}},
		page: page, class: class, resource: s.HTTPStart, forum: s.ForumEnabled, moduleTargets: s.ModuleTargets, ctx: ctx, forumSummary: s.ForumSummary, forumDefinitions: map[string]*frontend.HomepageContent{}, originalSources: originalSources}
	var source strings.Builder
	source.WriteString(`<section class="native-site-index">`)
	if class.SiteImg != "" && class.SiteImg != "UploadFiles/no.gif" && class.SiteImg != "NetImages/no.gif" {
		d.content.Values["logo"] = s.HTTPStart + strings.TrimPrefix(class.SiteImg, "/")
		source.WriteString(`<div class="logo"><img src="{{.Values.logo}}" alt="LOGO"></div>`)
	}
	if class.SiteList == 1 {
		nickname := "\u6e38\u5ba2"
		if page.user != nil {
			nickname = page.user.Nickname
		}
		context := page.context
		params := url.Values{"siteid": {context.SiteID}, "classid": {context.ClassID}, "sid": {context.SID}}
		items := []frontend.HomepageItem{{Key: "member", Label: nativeHomepageLanguage(nickname, context.Lang), URL: frontend.MyFilePath + "?" + params.Encode()}}
		if page.user == nil {
			params.Set("backurl", frontend.HomepagePath+"?"+url.Values{"siteid": {context.SiteID}, "classid": {context.ClassID}}.Encode())
			items = append(items, frontend.HomepageItem{Key: "login", Label: nativeMyFileLang("\u767b\u5f55|\u767b\u9304|Login", context.Lang), URL: frontend.LoginPath + "?" + params.Encode()})
			registration := url.Values{"siteid": {context.SiteID}, "classid": {context.ClassID}, "sid": {context.SID}}
			items = append(items, frontend.HomepageItem{Key: "register", Label: nativeMyFileLang("\u6ce8\u518c|\u6ce8\u518a|Register", context.Lang), URL: frontend.RegistrationPath + "?" + registration.Encode()})
			for _, item := range []struct{ key, label string }{{"skin", "\u76ae\u80a4|\u76ae\u819a|Skin"}, {"language", "\u8bed\u8a00|\u8a9e\u8a00|Language"}, {"mobile-agent", "\u673a\u578b|\u6a5f\u578b|MobileAgent"}} {
				items = append(items, frontend.HomepageItem{Key: item.key, Label: nativeMyFileLang(item.label, context.Lang), PendingReason: "\u6b64\u529f\u80fd\u7684\u539f\u751f HTML \u9875\u9762\u5c1a\u672a\u63a5\u5165"})
			}
		}
		d.content.Lists["member"] = items
		source.WriteString(`<nav class="btBox">{{range .Lists.member}}{{if .URL}}<a href="{{.URL}}">{{.Label}}</a>{{else}}<span title="{{.PendingReason}}">{{.Label}} <small>({{.PendingReason}})</small></span>{{end}} {{end}}</nav>`)
	}
	introduce, err := d.fragment(class.Introduce)
	if err != nil {
		return nil, err
	}
	source.WriteString(introduce)
	d.content.Lists["children"] = []frontend.HomepageItem{}
	for i, row := range rows {
		if row == nil || row.ClassID <= 0 {
			return nil, ErrNativeMemberPageSource
		}
		remark, err := d.fragment(row.RowRemark.String())
		if err != nil {
			return nil, err
		}
		source.WriteString(remark)
		if row.IsHidden != 0 {
			continue
		}
		item := frontend.HomepageItem{Key: strconv.FormatInt(row.ClassID, 10), Label: nativeHomepageLanguage(row.Name.String(), page.context.Lang)}
		if nativeHomepageContainerPath(row.TypePath.String()) {
			item.URL = frontend.HomepagePath + "?" + url.Values{"siteid": {page.context.SiteID}, "classid": {item.Key}, "sid": {page.context.SID}}.Encode()
		} else if s.ForumEnabled && (strings.EqualFold(strings.TrimPrefix(row.TypePath.String(), "/"), "bbs/index.aspx") || strings.EqualFold(strings.TrimPrefix(row.TypePath.String(), "/"), "bbs/book_list.aspx")) {
			item.URL = frontend.HomepagePath + "?" + url.Values{"siteid": {page.context.SiteID}, "classid": {item.Key}, "sid": {page.context.SID}}.Encode()
		} else if _, owned := nativeHomepageModulePath(row.TypePath.String()); owned && s.ModuleTargets != nil {
			targetPage := page.context
			targetPage.ClassID = item.Key
			item.URL, err = s.ModuleTargets.ResolveNativeHomepageModuleTarget(ctx, row.TypePath.String(), targetPage)
			if err != nil {
				return nil, err
			}
		} else if strings.HasPrefix(strings.ToLower(row.TypePath.String()), "http") {
			targetPage := page.context
			targetPage.ClassID = item.Key
			_, item.ExternalURL, err = nativeHomepageModuleTarget(row.TypePath.String(), targetPage)
			if err != nil {
				return nil, err
			}
		} else {
			item.PendingReason = "\u6b64\u680f\u76ee\u6a21\u5757\u7684\u539f\u751f HTML \u529f\u80fd\u5c1a\u672a\u63a5\u5165"
		}
		if row.SmallImg.String() != "" && row.SmallImg.String() != "UploadFiles/no.gif" && row.SmallImg.String() != "NetImages/no.gif" {
			item.ImageURL, item.ImageAlt = s.HTTPStart+strings.TrimPrefix(row.SmallImg.String(), "/"), item.Label
		}
		key := "child" + strconv.Itoa(i)
		d.content.Lists[key] = []frontend.HomepageItem{item}
		d.content.Lists["children"] = append(d.content.Lists["children"], item)
		source.WriteString(`{{range .Lists.` + key + `}}<div class="native-column">{{if .ImageURL}}<img src="{{.ImageURL}}" alt="{{.ImageAlt}}">{{end}}{{if .URL}}<a href="{{.URL}}">{{.Label}}</a>{{else if .ExternalURL}}<a href="{{.ExternalURL}}">{{.Label}}</a>{{else}}<span>{{.Label}} <small>({{.PendingReason}})</small></span>{{end}}</div>{{end}}`)
	}
	down, err := d.fragment(class.DownTip)
	if err != nil {
		return nil, err
	}
	source.WriteString(down)
	source.WriteString(`</section>`)
	d.content.Template = source.String()
	return d.content, nil
}

func (d *nativeHomepageDefinition) value(text string) string {
	key := "text" + strconv.Itoa(d.next)
	d.next++
	d.content.Values[key] = text
	return "{{.Values." + key + "}}"
}

// Stored content becomes a Go display definition. Context substitutions are
// values, never trusted HTML or executable templates. Unknown dynamic UBB is
// reported instead of being silently removed or evaluated by the old runtime.
func (d *nativeHomepageDefinition) fragment(source string) (string, error) {
	if len(source) > nativeLayoutMaxSource || strings.Contains(source, "{{") || strings.Contains(source, "}}") || strings.Contains(source, "<%") || strings.Contains(source, "kl-native-forum-") {
		return "", fmt.Errorf("%w: stored content contains executable syntax", ErrNativeHomepagePending)
	}
	nickname, userID := "\u6e38\u5ba2", "0"
	if d.page.user != nil {
		nickname, userID = d.page.user.Nickname, strconv.FormatInt(d.page.user.UserID, 10)
	}
	context := map[string]string{"siteid": d.page.context.SiteID, "classid": d.page.context.ClassID,
		"sid": d.page.context.SID, "sitename": d.page.context.SiteName, "classname": d.class.Name, "nickname": nickname, "userid": userID}
	var tokenErr error
	translate := func(token string) string {
		if tokenErr != nil {
			return token
		}
		parts := nativeHomepageUBB.FindStringSubmatch(token)
		name, closing, arg := strings.ToLower(parts[2]), parts[1] != "", parts[3]
		if value, ok := context[name]; ok && !closing && arg == "" {
			return stdhtml.EscapeString(value)
		}
		switch name {
		case "month", "day", "weekday":
			if closing || arg != "" || d.page.envelope.RequestTime.IsZero() {
				tokenErr = fmt.Errorf("%w: request clock for display token", ErrNativeHomepagePending)
				return token
			}
			now := d.page.envelope.RequestTime.In(legacy.Shanghai())
			if name == "month" {
				return strconv.Itoa(int(now.Month()))
			}
			if name == "day" {
				return strconv.Itoa(now.Day())
			}
			week := []string{"\u65e5", "\u4e00", "\u4e8c", "\u4e09", "\u56db", "\u4e94", "\u516d"}
			if d.page.context.Lang == "2" {
				return now.Weekday().String()
			}
			return week[int(now.Weekday())]
		case "bbs":
			if closing || !nativeHomepageBBSArguments.MatchString(arg) {
				tokenErr = fmt.Errorf("%w: unsupported forum display selector", ErrNativeHomepagePending)
				return token
			}
			column := strings.Split(arg, "_")[0]
			if _, err := strconv.ParseInt(column, 10, 64); err != nil {
				tokenErr = ErrNativeHomepagePending
				return token
			}
			if d.forumSummary != nil {
				summary, err := d.forumSummary.LoadForumSummary(d.ctx, d.page.context, arg)
				if err != nil {
					tokenErr = err
					return token
				}
				key := "forum" + strconv.Itoa(len(d.forumDefinitions))
				definition, err := summary.Definition(key)
				if err != nil {
					tokenErr = err
					return token
				}
				marker := "kl-native-forum-" + key
				d.forumDefinitions[marker] = definition
				for name, items := range definition.Lists {
					d.content.Lists[name] = items
				}
				return `<div id="` + marker + `"></div>`
			}
			return "<div class=\"native-module-pending\">\u8bba\u575b\u5185\u5bb9\u5217\u8868\uff08\u680f\u76ee " + column + "\uff09\u5c1a\u672a\u63a5\u5165\u539f\u751f\u6570\u636e\u6765\u6e90\u3002</div>"
		case "br":
			return "<br>"
		case "b", "i", "u", "strong", "em", "p", "center":
			if closing {
				return "</" + name + ">"
			}
			return "<" + name + ">"
		case "div", "span":
			if closing {
				return "</" + name + ">"
			}
			if arg == "" {
				return "<" + name + ">"
			}
			return "<" + name + ` class="` + stdhtml.EscapeString(arg) + `">`
		case "url":
			if closing {
				return "</a>"
			}
			if arg != "" {
				return `<a href="` + stdhtml.EscapeString(arg) + `">`
			}
		}
		tokenErr = fmt.Errorf("%w: display token %s", ErrNativeHomepagePending, token)
		return token
	}
	var err error
	source, err = nativeHomepageTranslateDisplayTokens(source, translate)
	if err != nil {
		return "", err
	}
	if tokenErr != nil {
		return "", tokenErr
	}
	if d.originalSources != nil {
		*d.originalSources = append(*d.originalSources, source)
	}
	return d.convertedFragment(source, context)
}

// Parse already-converted ToWML output without invoking UBB/content a second
// time. Text and attributes still become escaped Go values, not raw HTML.
func (d *nativeHomepageDefinition) convertedFragment(source string, context map[string]string) (string, error) {
	nodes, err := html.ParseFragment(strings.NewReader(source), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", err
	}
	var out strings.Builder
	var render func(*html.Node) error
	render = func(n *html.Node) error {
		switch n.Type {
		case html.TextNode:
			out.WriteString(d.value(n.Data))
		case html.CommentNode:
			return nil
		case html.ElementNode:
			name := n.Data
			if name == "div" && len(n.Attr) == 1 && n.Attr[0].Key == "id" {
				if definition, ok := d.forumDefinitions[n.Attr[0].Val]; ok {
					out.WriteString(definition.Template)
					return nil
				}
			}
			if name == "iframe" {
				if target, ok := nativeHomepageReviewedWeather(n); ok {
					d.content.Values["weatherSourceURL"] = target
					out.WriteString(`<iframe allowtransparency="true" frameborder="0" width="105" height="29" scrolling="no" referrerpolicy="no-referrer" src="{{.Values.weatherSourceURL}}"></iframe>`)
					return nil
				}
				target := nativeLayoutAttribute(n, "src")
				u, err := url.Parse(target)
				if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || strings.ContainsAny(target, "\\\r\n\x00") || strings.Contains(strings.ToLower(target), ".aspx") {
					return ErrNativeHomepagePending
				}
				out.WriteString("<div class=\"native-widget-pending\">" + d.value("\u5929\u6c14\u63d2\u4ef6\u5c1a\u672a\u63a5\u5165\u539f\u751f\u5c55\u793a\u3002") + " <a href=\"" + d.value(target) + "\">" + d.value("\u5929\u6c14\u4fe1\u606f") + "</a></div>")
				return nil
			}
			if name == "style" {
				var css strings.Builder
				for child := n.FirstChild; child != nil; child = child.NextSibling {
					css.WriteString(child.Data)
				}
				if err := nativeHomepageCSS(css.String()); err != nil {
					return err
				}
				out.WriteString("<style>" + css.String() + "</style>")
				return nil
			}
			if name == "script" {
				var script strings.Builder
				for child := n.FirstChild; child != nil; child = child.NextSibling {
					script.WriteString(child.Data)
				}
				if nativeHomepageKnownTabWidget(script.String()) {
					out.WriteString("<p class=\"native-widget-pending\" data-native-homepage-pending=\"tabBox1\">" + d.value("\u6807\u7b7e\u5207\u6362\u63a7\u4ef6\u5c1a\u672a\u63a5\u5165\uff0c\u5185\u5bb9\u6309\u539f\u987a\u5e8f\u5c55\u5f00\u663e\u793a\u3002") + "</p>")
					return nil
				}
				css, err := nativeHomepageSearchBackground(script.String())
				if err != nil {
					return err
				}
				out.WriteString("<style>" + css + "</style>")
				return nil
			}
			if name == "link" {
				seen := map[string]bool{}
				for _, attr := range n.Attr {
					if attr.Namespace != "" || seen[attr.Key] || attr.Key != "rel" && attr.Key != "href" && attr.Key != "type" {
						return ErrNativeHomepagePending
					}
					seen[attr.Key] = true
				}
				var stylesheet strings.Builder
				if err := html.Render(&stylesheet, n); err != nil {
					return err
				}
				plan, err := nativeHomepageStyleDefinition(stylesheet.String())
				if err != nil {
					return err
				}
				if len(plan.Stylesheets) != 1 || len(plan.InlineCSS) != 0 || len(plan.OmittedScripts) != 0 {
					return ErrNativeHomepagePending
				}
			}
			if name == "font" {
				if err := nativeHomepageOriginalColorFont(n); err != nil {
					return err
				}
			}
			switch name {
			case "fieldset":
				if d.convertedControls == nil {
					return ErrNativeHomepagePending
				}
			case "p", "div", "section", "span", "br", "hr", "b", "strong", "i", "em", "u", "small", "center", "ul", "ol", "li", "table", "tbody", "thead", "tr", "td", "th", "h1", "h2", "h3", "h4", "h5", "h6", "a", "img", "link", "form", "label", "input", "select", "option", "textarea", "button", "y", "font":
			default:
				return fmt.Errorf("%w: stored element %s", ErrNativeHomepagePending, name)
			}
			var attrs strings.Builder
			pending := ""
			for _, attr := range n.Attr {
				if strings.HasPrefix(attr.Key, "on") || attr.Key == "data-native-slot" || attr.Key == "id" && (attr.Val == "main" || strings.HasPrefix(attr.Val, "homepage-")) {
					return fmt.Errorf("%w: stored protected/event attribute", ErrNativeHomepagePending)
				}
				value := attr.Val
				if attr.Key == "href" || attr.Key == "action" || attr.Key == "src" || attr.Key == "value" {
					var err error
					value, err = nativeHomepageContextAttribute(attr.Key, value, context)
					if err != nil {
						return err
					}
				}
				if attr.Key == "style" {
					if err := nativeHomepageCSS(value); err != nil {
						return err
					}
					attrs.WriteString(" style=\"" + stdhtml.EscapeString(value) + "\"")
					continue
				}
				// A validated stylesheet is a resource, not a page-navigation target.
				if attr.Key == "action" || attr.Key == "href" && name != "link" {
					mapped, mapErr := nativeHomepageStoredNavigation(value)
					originalControl := false
					if d.convertedControls != nil || d.convertedDescriptors != nil {
						method := http.MethodGet
						if name == "form" {
							method = strings.ToUpper(nativeLayoutAttribute(n, "method"))
							if method == "" {
								method = http.MethodGet
							}
						}
						if target, e := frontend.NativePageURL(value); e == nil {
							u, e := url.Parse(target)
							if e == nil && d.convertedDescriptors != nil && d.convertedDescriptors.OriginalNativeDescriptor(method, target, d.page.context) {
								mapped, mapErr, originalControl = target, nil, true
							}
							if e == nil && !originalControl && d.convertedControls != nil && d.convertedControls.OriginalGamesControlInstalled(method, u.Path) {
								mapped, mapErr, originalControl = target, nil, true
							}
						}
					}
					if d.forum && !originalControl {
						if target, err := nativeHomepageForumStoredTarget(value, d.page.context); err == nil {
							mapped, mapErr = target, nil
						}
					}
					if !originalControl && name == "a" && attr.Key == "href" && d.moduleTargets != nil {
						if _, owned := nativeHomepageModulePath(value); owned {
							mapped, mapErr = d.moduleTargets.ResolveNativeHomepageModuleTarget(d.ctx, value, d.page.context)
						}
					}
					if mapErr != nil {
						if name != "a" && name != "form" {
							return mapErr
						}
						pending = "\u539f\u751f HTML \u529f\u80fd\u5c1a\u672a\u63a5\u5165"
						continue
					}
					value = mapped
				}
				if attr.Key == "src" && !strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "http") {
					value = d.resource + value
				}
				attrs.WriteString(" " + attr.Key + `="` + d.value(value) + `"`)
			}
			wasForm := name == "form" && pending != ""
			if pending != "" {
				if wasForm {
					name = "div"
					d.disabledForm++
				} else {
					name = "span"
				}
				attrs.Reset()
				attrs.WriteString(` class="native-module-pending"`)
			}
			if d.disabledForm > 0 && (name == "input" || name == "button" || name == "select" || name == "textarea") {
				attrs.WriteString(` disabled="disabled"`)
			}
			out.WriteString("<" + name + attrs.String() + ">")
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				if err := render(child); err != nil {
					return err
				}
			}
			if pending != "" {
				out.WriteString(" <small>" + d.value("("+pending+")") + "</small>")
			}
			if wasForm {
				d.disabledForm--
			}
			if name != "br" && name != "hr" && name != "img" && name != "input" && name != "link" {
				out.WriteString("</" + name + ">")
			}
		default:
			return fmt.Errorf("%w: unsupported stored node", ErrNativeHomepagePending)
		}
		return nil
	}
	for _, node := range nodes {
		if err := render(node); err != nil {
			return "", err
		}
	}
	return out.String(), nil
}

// Translate markup text, not JavaScript array indices or CSS selectors. Raw
// client scripts are classified later and never become UBB execution inputs.
func nativeHomepageTranslateDisplayTokens(source string, translate func(string) string) (string, error) {
	z := html.NewTokenizer(strings.NewReader(source))
	var out strings.Builder
	rawElement := ""
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return "", z.Err()
			}
			break
		}
		raw := string(z.Raw())
		token := z.Token()
		if kind == html.TextToken && rawElement == "" {
			raw = nativeHomepageUBB.ReplaceAllStringFunc(raw, translate)
		}
		out.WriteString(raw)
		if kind == html.StartTagToken && (token.Data == "script" || token.Data == "style") {
			rawElement = token.Data
		}
		if kind == html.EndTagToken && token.Data == rawElement {
			rawElement = ""
		}
	}
	return out.String(), nil
}

func nativeHomepageContextAttribute(attribute, value string, context map[string]string) (string, error) {
	replace := func(value string) string {
		return nativeHomepageUBB.ReplaceAllStringFunc(value, func(token string) string {
			parts := nativeHomepageUBB.FindStringSubmatch(token)
			if parts[1] == "" && parts[3] == "" {
				if text, ok := context[strings.ToLower(parts[2])]; ok {
					return text
				}
			}
			return token
		})
	}
	if attribute == "value" {
		return replace(value), nil
	}
	if attribute != "href" && attribute != "action" && attribute != "src" {
		return value, nil
	}
	if replace(value) == value {
		return value, nil
	}
	u, err := url.Parse(value)
	if err != nil {
		return "", ErrNativeHomepagePending
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", ErrNativeHomepagePending
	}
	// Replace query values separately so a SID/name containing '&' or quotes
	// remains one parameter rather than becoming navigation syntax.
	for key, values := range query {
		for i, text := range values {
			values[i] = replace(text)
		}
		query[key] = values
	}
	u.Path, u.RawPath, u.Fragment = replace(u.Path), "", replace(u.Fragment)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func nativeHomepageStoredNavigation(value string) (string, error) {
	if strings.HasPrefix(value, "#") {
		return value, nil
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || strings.ContainsAny(value, "\r\n\x00\\") {
		return "", ErrNativeHomepagePending
	}
	if u.Scheme == "http" || u.Scheme == "https" {
		if u.Host == "" || strings.Contains(strings.ToLower(value), ".aspx") {
			return "", ErrNativeHomepagePending
		}
		return value, nil
	}
	if u.Scheme != "" || u.Host != "" {
		return "", ErrNativeHomepagePending
	}
	path := "/" + strings.TrimPrefix(u.Path, "/")
	if mapped, ok := nativeLayoutPagePaths[strings.ToLower(path)]; ok {
		path = mapped
	}
	switch path {
	case frontend.HomepagePath, frontend.LoginPath, frontend.GeneralLoginPath, frontend.MyFilePath, frontend.LogoutPath:
		u.Path, u.RawPath = path, ""
		if _, err := frontend.NativePageURL(u.String()); err != nil {
			return "", err
		}
		return u.String(), nil
	}
	return "", ErrNativeHomepagePending
}
