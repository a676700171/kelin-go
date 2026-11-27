package httpapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

type NativeMemberLayoutOutcome string

const (
	NativeMemberLayoutView             NativeMemberLayoutOutcome = "VIEW"
	NativeMemberLayoutMainLoginView    NativeMemberLayoutOutcome = "MAIN_LOGIN_VIEW"
	NativeMemberLayoutListTip          NativeMemberLayoutOutcome = "LIST_TIP"
	NativeMemberLayoutNoView           NativeMemberLayoutOutcome = "NO_VIEW"
	NativeMemberLayoutMigrationVersion                           = "native-static-view-v1"
)

var (
	ErrNativeMemberLayoutDependency  = errors.New("native member layout dependency is missing")
	ErrNativeMemberLayoutUnsupported = errors.New("native member layout requires unsupported migration")
	ErrNativeMemberLayoutContext     = errors.New("native member layout context is invalid")
)

type NativeMemberLayoutTemplates interface {
	GetWAPWebTemplate(context.Context, int64, int64) (*auth.WAPWebTemplateModel, error)
}

// OpenWeb is the actual configuration value. The caller owns missing-setting
// validation; an explicit value other than "1" disables the original branch.
type NativeMemberLayoutSource struct {
	OpenWeb   string
	Templates NativeMemberLayoutTemplates
}

func (s NativeMemberLayoutSource) Read(ctx context.Context, site, class int64, ver string, outcome NativeMemberLayoutOutcome) (*frontend.NativePageLayout, error) {
	switch outcome {
	case NativeMemberLayoutListTip, NativeMemberLayoutNoView:
		// Latest PageWap.ShowWEB_list is empty; main login OK skips its view.
		return nil, nil
	case NativeMemberLayoutView, NativeMemberLayoutMainLoginView:
	default:
		return nil, ErrNativeMemberLayoutContext
	}
	if s.OpenWeb != "1" || ver != "3" && ver != "4" {
		return nil, nil
	}
	if ctx == nil || site <= 0 || class < 0 {
		return nil, ErrNativeMemberLayoutContext
	}
	if s.Templates == nil {
		return nil, ErrNativeMemberLayoutDependency
	}
	model, err := s.Templates.GetWAPWebTemplate(ctx, site, class)
	if err != nil || model == nil {
		return nil, err
	}
	if model.SiteID != site || model.ClassID != class {
		return nil, fmt.Errorf("%w: template scope mismatch", ErrNativeMemberLayoutContext)
	}
	body, config := model.HTML3View, model.Config3View
	if ver == "4" {
		body, config = model.HTML4View, model.Config4View
	}
	if body == nil {
		return nil, fmt.Errorf("%w: null selected HTML field", ErrNativeMemberLayoutContext)
	}
	if body.String() == "" || body.String() == "<P>&nbsp;</P>" {
		return nil, nil
	}
	if config == nil {
		return nil, fmt.Errorf("%w: null selected config field", ErrNativeMemberLayoutContext)
	}
	return migrateNativeMemberLayout(config.String(), body.String(), outcome == NativeMemberLayoutMainLoginView)
}

const nativeLayoutMaxSource = 256 << 10

var nativeLayoutToken = regexp.MustCompile(`\[/?[A-Za-z][A-Za-z0-9_]*(?:[=|][^\]]*)?\]`)

var nativeLayoutContextTokens = map[string]string{
	"[siteid]": "{{.Page.SiteID}}", "[classid]": "{{.Page.ClassID}}",
	"[sid]": "{{.Page.SID}}", "[sitename]": "{{.Layout.SiteName}}", "[title]": "{{.Layout.Title}}",
}

var nativeLayoutPagePaths = map[string]string{
	"/waplogin.aspx": "/waplogin.html", "/waplogi.aspx": "/waplogi.html",
	"/myfile.aspx": "/myfile.html", "/waplogout.aspx": "/waplogout.html",
	"/wapindex.aspx": "/wapindex.html", "/wapreg.aspx": "/wapreg.html", "/search.aspx": "/search.html",
}

func nativeLayoutPending(reason string) error {
	return fmt.Errorf("%w: %s", ErrNativeMemberLayoutUnsupported, reason)
}

func nativeLayoutAttribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func nativeLayoutSetAttribute(n *html.Node, key, value string) {
	for i := range n.Attr {
		if n.Attr[i].Key == key {
			n.Attr[i].Val = value
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: key, Val: value})
}

func nativeLayoutURL(value string, navigation bool) (string, error) {
	if strings.HasPrefix(value, "#") && navigation {
		return value, nil
	}
	u, err := url.Parse(value)
	if err != nil {
		return "", nativeLayoutPending("invalid stored URL")
	}
	if strings.Contains(strings.ToLower(value), ".aspx") {
		path := u.Path
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		target, supported := nativeLayoutPagePaths[strings.ToLower(path)]
		if !navigation || !supported || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" {
			return "", nativeLayoutPending("unmapped legacy URL")
		}
		u.Path, u.RawPath = target, ""
		value = u.String()
	}
	if navigation {
		if _, err := frontend.NativePageURL(value); err != nil {
			return "", nativeLayoutPending("non-native navigation")
		}
	}
	return value, nil
}

// This parses the stored static shell, not a Go/C# program or legacy response.
// Only [view] and five proven context tokens are translated. A specific page
// must still run its existing frontend validator before committing effects.
func MigrateNativeMemberLayout(config, body string) (*frontend.NativePageLayout, error) {
	return migrateNativeMemberLayout(config, body, false)
}

func migrateNativeMemberLayout(config, body string, mainLogin bool) (*frontend.NativePageLayout, error) {
	if len(config) > nativeLayoutMaxSource || len(body) > nativeLayoutMaxSource-len(config) {
		return nil, nativeLayoutPending("source exceeds display limit")
	}
	source := config + body
	if strings.Contains(source, "{{") || strings.Contains(source, "}}") || strings.Contains(source, "<%") || strings.Contains(source, "\uff3b") || strings.Contains(source, "\uff3d") {
		return nil, nativeLayoutPending("untranslated executable or escaped legacy syntax")
	}
	if strings.Count(source, "[view]") != 1 {
		return nil, nativeLayoutPending("requires one complete view slot")
	}
	starts, ends := map[string]int{}, map[string]int{}
	doctypes := 0
	z := html.NewTokenizer(strings.NewReader(source))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return nil, z.Err()
			}
			break
		}
		token := z.Token()
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			starts[token.Data]++
		} else if kind == html.EndTagToken {
			ends[token.Data]++
		} else if kind == html.DoctypeToken {
			doctypes++
			if token.Data != "html" || doctypes > 1 {
				return nil, nativeLayoutPending("non-HTML or duplicate document declaration")
			}
		}
	}
	for _, name := range []string{"html", "head", "body"} {
		if starts[name] > 1 || ends[name] > 1 {
			return nil, nativeLayoutPending("duplicate document section")
		}
	}
	root, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return nil, err
	}
	var document, head, documentBody *html.Node
	viewCount := 0
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "html":
				document = n
			case "head":
				head = n
			case "body":
				documentBody = n
			case "base", "wml", "card", "anchor", "go", "postfield", "iframe", "object", "embed":
				return nativeLayoutPending("unsupported document element")
			case "script":
				if nativeLayoutAttribute(n, "src") == "" {
					return nativeLayoutPending("inline script requires explicit migration")
				}
			}
			for i, a := range n.Attr {
				if a.Key == "runat" || strings.HasPrefix(a.Key, "on") || strings.Contains(a.Val, "[view]") {
					return nativeLayoutPending("unsupported executable or view attribute")
				}
				if a.Key == "href" || a.Key == "action" || a.Key == "src" {
					navigation := a.Key == "action" || a.Key == "href" && (n.Data == "a" || n.Data == "area")
					value, err := nativeLayoutURL(a.Val, navigation)
					if err != nil {
						return err
					}
					n.Attr[i].Val = value
				}
			}
		}
		if strings.Contains(n.Data, "[view]") {
			if n.Type != html.TextNode {
				return nativeLayoutPending("inactive view slot")
			}
			for p := n.Parent; p != nil; p = p.Parent {
				if p.Type == html.ElementNode && (p.Data == "head" || p.Data == "script" || p.Data == "style" || p.Data == "textarea" || p.Data == "template" || p.Data == "noscript") {
					return nativeLayoutPending("inactive view container")
				}
			}
			viewCount++
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	if document == nil || head == nil || documentBody == nil || viewCount != 1 {
		return nil, nativeLayoutPending("incomplete document or body slot")
	}
	// Shared metadata and redirects are owned by the native page, not old WML.
	for n := head.FirstChild; n != nil; {
		next := n.NextSibling
		if n.Type == html.ElementNode && n.Data == "title" {
			if n.FirstChild == nil || n.FirstChild.Type != html.TextNode || n.FirstChild.NextSibling != nil || (n.FirstChild.Data != "[title]" && n.FirstChild.Data != "[title] - [sitename]") {
				return nil, nativeLayoutPending("custom title needs explicit migration")
			}
			head.RemoveChild(n)
		} else if n.Type == html.ElementNode && n.Data == "meta" {
			if strings.EqualFold(nativeLayoutAttribute(n, "http-equiv"), "refresh") {
				return nil, nativeLayoutPending("stored redirect conflicts with native page")
			}
			if nativeLayoutAttribute(n, "charset") != "" || strings.EqualFold(nativeLayoutAttribute(n, "http-equiv"), "content-type") || strings.EqualFold(nativeLayoutAttribute(n, "name"), "viewport") {
				head.RemoveChild(n)
			}
		}
		n = next
	}
	nativeLayoutSetAttribute(document, "lang", "{{.Layout.HTMLLang}}")
	nativeLayoutSetAttribute(document, "data-kelin-unified", "1")
	classes := strings.Fields(nativeLayoutAttribute(documentBody, "class"))
	for _, class := range classes {
		if class == "kl-native" || class == "kl-native--main-login" {
			return nil, nativeLayoutPending("stored native styling requires explicit migration")
		}
	}
	classText := strings.TrimSpace(strings.Join(classes, " ") + " kl-native")
	if mainLogin {
		classText += " kl-native--main-login"
	}
	nativeLayoutSetAttribute(documentBody, "class", classText)
	var result bytes.Buffer
	result.WriteString("<!doctype html>\n")
	if err := html.Render(&result, document); err != nil {
		return nil, err
	}
	output := result.String()
	for _, token := range nativeLayoutToken.FindAllString(output, -1) {
		if token != "[view]" && nativeLayoutContextTokens[token] == "" {
			return nil, nativeLayoutPending("untranslated dynamic token")
		}
	}
	for token, action := range nativeLayoutContextTokens {
		output = strings.ReplaceAll(output, token, action)
	}
	headAt := strings.Index(output, "<head")
	if headAt < 0 {
		return nil, nativeLayoutPending("custom head boundary missing")
	}
	headStart := strings.Index(output[headAt:], ">") + headAt + 1
	headEndOffset := strings.Index(output[headStart:], "</head>")
	if headStart <= headAt || headEndOffset < 0 {
		return nil, nativeLayoutPending("custom head boundary missing")
	}
	headEnd := headStart + headEndOffset
	output = output[:headStart] + `{{template "native-page-meta" .}}` + output[headStart:]
	headEnd += len(`{{template "native-page-meta" .}}`)
	output = output[:headEnd] + `{{template "native-page-styles" .}}` + output[headEnd:]
	output = strings.Replace(output, "[view]", `{{template "native-page-body" .Page}}`, 1)
	bodyAt := strings.Index(output, "<body")
	if bodyAt < 0 {
		return nil, nativeLayoutPending("document body missing")
	}
	bodyStart := strings.Index(output[bodyAt:], ">") + bodyAt + 1
	output = output[:bodyStart] + `{{template "native-header" .Layout}}` + output[bodyStart:]
	output = strings.Replace(output, "</body>", `{{template "native-footer" .Layout}}</body>`, 1)
	if len(output) > nativeLayoutMaxSource || strings.Contains(strings.ToLower(output), ".aspx") {
		return nil, nativeLayoutPending("untranslated legacy resource or oversized result")
	}
	if _, err := template.New("native-migrated-shell").Parse(output); err != nil {
		return nil, nativeLayoutPending("translated template does not parse")
	}
	return &frontend.NativePageLayout{Template: output}, nil
}
