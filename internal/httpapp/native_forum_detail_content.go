package httpapp

import (
	"context"
	"fmt"
	stdhtml "html"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const nativeForumDetailContentLimit = 1 << 19

// AllowLocalLink can narrow the verified read-only native destinations further.
// No archived ASPX target is rewritten or made active by this producer.
type NativeForumDetailContentProducer struct {
	AllowLocalLink func(string) bool
}

var nativeForumContentMacro = regexp.MustCompile(`(?i)\[/?([a-z][a-z0-9_]*)(?:=[^\]]*)?\]`)
var nativeForumContentDynamicHTML = regexp.MustCompile(`(?i)<\s*/?\s*(script|iframe|object|embed|form|input|button|textarea|select|video|audio|canvas|svg|math|style|link|meta|base|applet)\b|\bon[a-z]+\s*=`)
var nativeForumContentPairs = []struct {
	re  *regexp.Regexp
	tag string
}{
	{regexp.MustCompile(`(?is)\[b\](.*?)\[/b\]`), "b"},
	{regexp.MustCompile(`(?is)\[i\](.*?)\[/i\]`), "i"},
	{regexp.MustCompile(`(?is)\[u\](.*?)\[/u\]`), "u"},
	{regexp.MustCompile(`(?is)\[s\](.*?)\[/s\]`), "s"},
	{regexp.MustCompile(`(?is)\[strike\](.*?)\[/strike\]`), "strike"},
	{regexp.MustCompile(`(?is)\[quote\](.*?)\[/quote\]`), "blockquote"},
	{regexp.MustCompile(`(?is)\[code\](.*?)\[/code\]`), "code"},
}
var nativeForumContentURLPair = regexp.MustCompile(`(?is)\[url(?:=([^\]]*))?\](.*?)\[/url\]`)
var nativeForumContentImagePair = regexp.MustCompile(`(?is)\[img\](.*?)\[/img\]`)
var nativeForumContentImageAlt = regexp.MustCompile(`(?is)\[img=([^\[\]?&]+\.(?:gif|jpe?g|bmp|png))\]([^\[]*)\[/img\]`)
var nativeForumContentSizedImage = regexp.MustCompile(`(?is)\[img=([0-9]{1,4}),([0-9]{1,4})\]([^\[]+)\[/img\]`)
var nativeForumContentNamedAnchor = regexp.MustCompile(`(?i)\[a\]([a-z0-9]{1,128})\[/a\]`)
var nativeForumContentAnchorLink = regexp.MustCompile(`(?is)\[a=([a-z0-9]{1,128})\](.*?)\[/a\]`)
var nativeForumContentAnchorID = regexp.MustCompile(`^[A-Za-z0-9]{1,128}$`)
var nativeForumContentAnchor = regexp.MustCompile(`(?is)\[anchor=([^\[\]]+)\](.*?)\[/anchor\]`)
var nativeForumContentShowHTML = regexp.MustCompile(`(?is)\[showhtml\](.*?)\[/showhtml\]`)
var nativeForumContentShowHTMLMarker = regexp.MustCompile(`(?i)\[/?showhtml\]`)

type nativeForumContentTagPair struct {
	tag string
	re  *regexp.Regexp
}

var nativeForumContentFontPairs = func() []nativeForumContentTagPair {
	var pairs []nativeForumContentTagPair
	for _, tag := range []string{"color", "size", "font", "forecolor", "backcolor"} {
		pairs = append(pairs, nativeForumContentTagPair{tag, regexp.MustCompile(`(?is)\[` + tag + `=([^\[\]]*)\]([^\[]*)\[/` + tag + `\]`)})
	}
	return pairs
}()

func nativeForumContentPending(detail string) error {
	return fmt.Errorf("%w: %s", ErrNativeForumPublicPending, detail)
}

// Validate stored wall-clock fields, then project seconds for display only.
// The caller must retain the original Date/cells for CAS, sorting and effects.
func nativeForumDetailDisplayDate(value string) (string, error) {
	const seconds = "2006-01-02 15:04:05"
	layout := seconds
	switch len(value) {
	case len(seconds):
	case len(seconds) + 7:
		if value[len(seconds)] != '.' {
			return "", nativeForumContentPending("native display date boundary")
		}
		for n := len(seconds) + 1; n < len(value); n++ {
			if value[n] < '0' || value[n] > '9' {
				return "", nativeForumContentPending("native display date boundary")
			}
		}
		layout += ".000000"
	default:
		return "", nativeForumContentPending("native display date boundary")
	}
	date, err := time.Parse(layout, value)
	if err != nil || date.Year() < 1 || date.Format(layout) != value {
		return "", nativeForumContentPending("native display date boundary")
	}
	return date.Format(seconds), nil
}

// Inspect the complete unpaged source. Otherwise a page boundary can remove a
// closing protection marker and disclose the protected prefix as public text.
func nativeForumDetailContentGuard(content legacy.Text) error {
	if content == nil || len(content) > nativeForumDetailContentLimit {
		return nativeForumContentPending("native content source boundary")
	}
	value, err := nativeForumContentWithoutShowHTML(content.String())
	if err != nil {
		return err
	}
	for pass := 0; pass < 8; pass++ {
		if strings.Contains(value, "<%") || nativeForumContentDynamicHTML.MatchString(value) {
			return nativeForumContentPending("native dynamic content provider")
		}
		for _, match := range nativeForumContentMacro.FindAllStringSubmatch(value, -1) {
			switch strings.ToLower(match[1]) {
			case "id", "next", "go", "br", "b", "i", "u", "s", "strike", "quote", "code", "url", "anchor", "a", "img", "color", "forecolor", "backcolor", "size", "font":
			default:
				return nativeForumContentPending("native protected or unknown macro provider")
			}
		}
		next := stdhtml.UnescapeString(value)
		if next == value {
			return nil
		}
		value = next
	}
	return nativeForumContentPending("native encoded content boundary")
}

// Hide only complete showhtml blocks from executable-markup checks. Their body
// is rendered later as escaped text, never fed back through the UBB parser.
func nativeForumContentWithoutShowHTML(source string) (string, error) {
	var outside strings.Builder
	last := 0
	for _, m := range nativeForumContentShowHTML.FindAllStringSubmatchIndex(source, -1) {
		if nativeForumContentShowHTMLMarker.MatchString(source[last:m[0]]) ||
			nativeForumContentShowHTMLMarker.MatchString(source[m[2]:m[3]]) {
			return "", nativeForumContentPending("native unmatched or nested showhtml boundary")
		}
		outside.WriteString(source[last:m[0]])
		outside.WriteByte(' ')
		last = m[1]
	}
	if nativeForumContentShowHTMLMarker.MatchString(source[last:]) {
		return "", nativeForumContentPending("native unmatched showhtml boundary")
	}
	outside.WriteString(source[last:])
	return outside.String(), nil
}

func nativeForumContentIndex(text, needle legacy.Text) int {
	for i := 0; i+len(needle) <= len(text); i++ {
		if slices.Equal(text[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}

func nativeForumContentSplit(text legacy.Text, separator uint16) []legacy.Text {
	start := 0
	var parts []legacy.Text
	for end, unit := range text {
		if unit == separator {
			parts = append(parts, slices.Clone(text[start:end]))
			start = end + 1
		}
	}
	return append(parts, slices.Clone(text[start:]))
}

func nativeForumContentInt32(value string) (int64, error) {
	n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value))
	if err != nil || n < -2147483648 || n > 2147483647 {
		return 0, nativeForumContentPending("native content Int32 boundary")
	}
	return n, nil
}

func nativeForumDetailContentPage(in NativeForumDetailContentInput) (legacy.Text, int64, int64, error) {
	if in.PostID <= 0 || in.Page < 1 || in.Page > 2147483647 || in.Size < 100 || in.Size > 2147483647 {
		return nil, 0, 0, nativeForumContentPending("native content page boundary")
	}
	content := in.Content.Replace("[id]", strconv.FormatInt(in.PostID, 10))
	pages, page := int64(1), in.Page
	if in.View != "all" {
		leave := int64(0)
		if in.ViewLeave != "" {
			var err error
			leave, err = nativeForumContentInt32(in.ViewLeave)
			if err != nil {
				return nil, 0, 0, err
			}
		}
		if nativeForumContentIndex(content, legacy.TextFromString("[next]")) > 0 {
			for _, match := range nativeForumContentShowHTML.FindAllStringSubmatch(content.String(), -1) {
				if strings.Contains(match[1], "[next]") || strings.ContainsRune(match[1], '\uff3e') {
					return nil, 0, 0, nativeForumContentPending("native code display page boundary")
				}
			}
			content = content.Replace("[next]", "\uff3e")
			parts := nativeForumContentSplit(content, 0xff3e)
			pages = int64(len(parts))
			if len(parts[len(parts)-1]) == 0 {
				pages--
			}
			if in.ViewLeave != "" {
				if leave < 0 {
					return nil, 0, 0, nativeForumContentPending("native negative content leave")
				}
				if leave < pages {
					content = legacy.Text{}
					for _, part := range parts[leave:pages] {
						content = append(content, part...)
					}
				}
			} else {
				if page > pages {
					return nil, 0, 0, nativeForumContentPending("native explicit content page range")
				}
				content = parts[page-1]
			}
		} else {
			length := int64(len(content))
			pages = length / in.Size
			if length > pages*in.Size {
				pages++
			}
			if in.ViewLeave != "" {
				start := leave * in.Size
				if start < -2147483648 || start > 2147483647 || start < 0 {
					return nil, 0, 0, nativeForumContentPending("native content leave multiplication boundary")
				}
				if start < length {
					if nativeForumContentCutsShowHTML(content, start) {
						return nil, 0, 0, nativeForumContentPending("native code display page boundary")
					}
					content = slices.Clone(content[start:])
				}
			} else if page > pages {
				content = legacy.Text{}
			} else if pages > 1 {
				start := (page - 1) * in.Size
				end := min(length, start+in.Size)
				if nativeForumContentCutsShowHTML(content, start, end) {
					return nil, 0, 0, nativeForumContentPending("native code display page boundary")
				}
				content = slices.Clone(content[start:end])
			}
		}
	}
	return content.Replace("[next]", "").Replace("[go]", "").Replace("\uff3e", ""), page, pages, nil
}

func nativeForumContentCutsShowHTML(content legacy.Text, offsets ...int64) bool {
	source := content.String()
	last := 0
	var total int64
	for _, m := range nativeForumContentShowHTML.FindAllStringIndex(source, -1) {
		start := total + int64(len(legacy.TextFromString(source[last:m[0]])))
		end := start + int64(len(legacy.TextFromString(source[m[0]:m[1]])))
		for _, offset := range offsets {
			if start < offset && offset < end {
				return true
			}
		}
		last, total = m[1], end
	}
	return false
}

func nativeForumContentUBB(source string) (string, error) {
	var protected strings.Builder
	last := 0
	for _, loc := range nativeForumContentShowHTML.FindAllStringSubmatchIndex(source, -1) {
		plain, err := nativeForumContentUBBPlain(source[last:loc[0]])
		if err != nil {
			return "", err
		}
		protected.WriteString(plain)
		protected.WriteString("<pre><code>")
		code := stdhtml.EscapeString(source[loc[2]:loc[3]])
		// The original post sanitizer intentionally restores [br] inside this
		// code-display wrapper; other bracket syntax remains literal text.
		protected.WriteString(strings.ReplaceAll(code, "[br]", "<br/>"))
		protected.WriteString("</code></pre>")
		last = loc[1]
	}
	if last != 0 {
		plain, err := nativeForumContentUBBPlain(source[last:])
		if err != nil {
			return "", err
		}
		return protected.String() + plain, nil
	}
	return nativeForumContentUBBPlain(source)
}

func nativeForumContentUBBPlain(source string) (string, error) {
	source = strings.ReplaceAll(source, "[br]", "<br/>")
	for pass := 0; pass < 64; pass++ {
		before := source
		for _, pair := range nativeForumContentPairs {
			source = pair.re.ReplaceAllString(source, "<"+pair.tag+">$1</"+pair.tag+">")
		}
		source = nativeForumContentURLPair.ReplaceAllStringFunc(source, func(value string) string {
			match := nativeForumContentURLPair.FindStringSubmatch(value)
			dest, label := match[1], match[2]
			if dest == "" {
				dest = label
				label = stdhtml.EscapeString(label)
			}
			return `<a href="` + stdhtml.EscapeString(strings.TrimSpace(dest)) + `">` + label + `</a>`
		})
		source = nativeForumContentImagePair.ReplaceAllStringFunc(source, func(value string) string {
			match := nativeForumContentImagePair.FindStringSubmatch(value)
			return `<img src="` + stdhtml.EscapeString(strings.TrimSpace(match[1])) + `" alt="">`
		})
		source = nativeForumContentImageAlt.ReplaceAllStringFunc(source, func(value string) string {
			match := nativeForumContentImageAlt.FindStringSubmatch(value)
			return `<img src="` + stdhtml.EscapeString(strings.TrimSpace(match[1])) + `" alt="` + stdhtml.EscapeString(match[2]) + `">`
		})
		source = nativeForumContentSizedImage.ReplaceAllStringFunc(source, func(value string) string {
			match := nativeForumContentSizedImage.FindStringSubmatch(value)
			return `<img src="` + stdhtml.EscapeString(strings.TrimSpace(match[3])) + `" alt="` + match[1] + "X" + match[2] +
				`" width="` + match[1] + `" height="` + match[2] + `" border="0">`
		})
		source = nativeForumContentNamedAnchor.ReplaceAllString(source, `<a name="$1"></a>`)
		source = nativeForumContentAnchorLink.ReplaceAllString(source, `<a href="#$1">$2</a>`)
		// Native links pass through contentURL; never copy the archived onclick.
		source = nativeForumContentAnchor.ReplaceAllStringFunc(source, func(value string) string {
			match := nativeForumContentAnchor.FindStringSubmatch(value)
			return `<a href="` + stdhtml.EscapeString(strings.TrimSpace(match[1])) + `">` + match[2] + `</a>`
		})
		for _, formatting := range nativeForumContentFontPairs {
			tag, pair := formatting.tag, formatting.re
			source = pair.ReplaceAllStringFunc(source, func(value string) string {
				match := pair.FindStringSubmatch(value)
				v := match[1]
				if tag == "backcolor" {
					// Validate as a single color, not a caller-provided CSS declaration.
					if !nativeForumContentAttributeAllowed("font", html.Attribute{Key: "color", Val: v}) {
						return match[2]
					}
					return `<span style="background-color:` + stdhtml.EscapeString(v) + `">` + match[2] + `</span>`
				}
				attr := tag
				switch tag {
				case "font":
					attr = "face"
				case "forecolor":
					attr = "color"
				}
				return `<font ` + attr + `="` + stdhtml.EscapeString(v) + `">` + match[2] + `</font>`
			})
		}
		if source == before {
			break
		}
	}
	if nativeForumContentMacro.MatchString(source) {
		return "", nativeForumContentPending("native unmatched content markup")
	}
	return source, nil
}

func nativeForumContentMedia(ext string, image bool) bool {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".bmp", ".ico":
		return true
	case ".pdf", ".txt", ".zip", ".rar", ".7z", ".mp3", ".ogg", ".wav", ".mp4", ".webm":
		return !image
	}
	return false
}

func (p NativeForumDetailContentProducer) contentURL(value string, image bool) (string, bool) {
	if name, ok := strings.CutPrefix(value, "#"); ok {
		return value, !image && nativeForumContentSafeAnchor(name) && (p.AllowLocalLink == nil || p.AllowLocalLink(value))
	}
	if value == "" || len(value) > 8192 || strings.IndexFunc(value, unicode.IsSpace) >= 0 || strings.ContainsAny(value, "\\<>\"'") {
		return "", false
	}
	decoded := value
	for pass := 0; pass < 8; pass++ {
		if strings.Contains(strings.ToLower(decoded), ".aspx") || strings.IndexFunc(decoded, unicode.IsControl) >= 0 || strings.ContainsAny(decoded, "\\<>\"'") {
			return "", false
		}
		next, err := url.PathUnescape(decoded)
		if err != nil {
			return "", false
		}
		if next == decoded {
			break
		}
		if pass == 7 {
			return "", false
		}
		decoded = next
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || u.Opaque != "" || strings.HasPrefix(value, "//") {
		return "", false
	}
	local := u.Scheme == "" && u.Host == ""
	if !local && ((u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "") {
		return "", false
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return "", false
		}
	}
	if image && !nativeForumContentMedia(path.Ext(u.Path), true) {
		return "", false
	}
	if local {
		if !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(strings.ToLower(u.Path), "/admin") {
			return "", false
		}
		if !image && !nativeForumContentMedia(path.Ext(u.Path), false) {
			switch u.Path {
			case frontend.HomepagePath, frontend.SearchPath, frontend.BookListPath, frontend.BookViewPath, frontend.LoginPath, frontend.GeneralLoginPath, frontend.MyFilePath:
			default:
				return "", false
			}
			if p.AllowLocalLink != nil && !p.AllowLocalLink(u.String()) {
				return "", false
			}
		}
	}
	return u.String(), true
}

func nativeForumContentSafeAnchor(name string) bool {
	if !nativeForumContentAnchorID.MatchString(name) {
		return false
	}
	_, err := frontend.RenderBookViewContent(&frontend.BookViewContent{HTML: `<a name="` + name + `"></a>`})
	return err == nil
}

var nativeForumContentElements = map[string]bool{
	"p": true, "div": true, "span": true, "br": true, "hr": true, "b": true, "strong": true, "i": true, "em": true,
	"u": true, "s": true, "strike": true, "small": true, "sub": true, "sup": true, "blockquote": true, "pre": true, "code": true, "font": true,
	"ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"table": true, "caption": true, "thead": true, "tbody": true, "tfoot": true, "tr": true, "th": true, "td": true, "img": true, "a": true,
}

// Probe only an inert, synthetic fragment against the existing final validator.
// This avoids a second CSS/value allowlist drifting from the frontend boundary.
func nativeForumContentAttributeAllowed(tag string, attr html.Attribute) bool {
	if len(attr.Val) > 8192 {
		return false
	}
	value := " " + attr.Key + `="` + stdhtml.EscapeString(attr.Val) + `"`
	var probe string
	switch tag {
	case "img":
		probe = `<img src="/native-content-attribute-probe.png"` + value + `>`
	case "br", "hr":
		probe = `<` + tag + value + `>`
	case "td", "th":
		probe = `<table><tbody><tr><` + tag + value + `></` + tag + `></tr></tbody></table>`
	case "tr":
		probe = `<table><tbody><tr` + value + `></tr></tbody></table>`
	case "thead", "tbody", "tfoot":
		probe = `<table><` + tag + value + `><tr></tr></` + tag + `></table>`
	case "caption":
		probe = `<table><caption` + value + `></caption></table>`
	case "li":
		probe = `<ul><li` + value + `></li></ul>`
	case "a":
		probe = `<a href="/wapindex.html"` + value + `></a>`
	default:
		probe = `<` + tag + value + `></` + tag + `>`
	}
	_, err := frontend.RenderBookViewContent(&frontend.BookViewContent{HTML: probe})
	return err == nil
}

func nativeForumContentScalarAttribute(tag string, attr html.Attribute) (html.Attribute, bool) {
	allowed := false
	switch attr.Key {
	case "title", "lang", "dir":
		allowed = true
	case "align":
		switch tag {
		case "p", "div", "h1", "h2", "h3", "h4", "h5", "h6", "table", "tr", "td", "th", "img":
			allowed = true
		}
	case "color", "size", "face":
		allowed = tag == "font"
	case "width", "height":
		allowed = tag == "img"
		if allowed && strings.HasSuffix(strings.ToLower(attr.Val), "px") {
			attr.Val = attr.Val[:len(attr.Val)-2]
		}
	case "border":
		allowed = tag == "img" || tag == "table"
	case "cellpadding", "cellspacing":
		allowed = tag == "table"
	case "colspan", "rowspan":
		allowed = tag == "td" || tag == "th"
	case "scope":
		allowed = tag == "th"
	case "start", "type", "reversed":
		allowed = tag == "ol"
	case "value":
		allowed = tag == "li"
	case "target", "rel":
		allowed = tag == "a"
	}
	return attr, allowed && nativeForumContentAttributeAllowed(tag, attr)
}

func nativeForumContentStyle(value string) string {
	if len(value) > 8192 {
		return ""
	}
	var safe []string
	positions := make(map[string]int)
	for _, declaration := range strings.Split(value, ";") {
		parts := strings.Split(declaration, ":")
		if len(parts) != 2 {
			continue
		}
		property := strings.ToLower(strings.TrimSpace(parts[0]))
		declaration = property + ":" + strings.TrimSpace(parts[1])
		if !nativeForumContentAttributeAllowed("span", html.Attribute{Key: "style", Val: declaration}) {
			continue
		}
		// CSS uses the last valid declaration. Keep one value per property so the
		// final strict duplicate-property check remains unchanged.
		if position, found := positions[property]; found {
			safe[position] = declaration
		} else {
			positions[property] = len(safe)
			safe = append(safe, declaration)
		}
	}
	for len(safe) > 0 {
		joined := strings.Join(safe, ";")
		if nativeForumContentAttributeAllowed("span", html.Attribute{Key: "style", Val: joined}) {
			return joined
		}
		safe = safe[:len(safe)-1]
	}
	return ""
}

func (p NativeForumDetailContentProducer) sanitizeNode(node *html.Node, parent *html.Node, depth int, nodes *int) error {
	*nodes++
	if depth > 64 || *nodes > 12000 {
		return nativeForumContentPending("native content tree boundary")
	}
	if node.Type == html.CommentNode {
		return nil
	}
	if node.Type == html.TextNode {
		parent.AppendChild(&html.Node{Type: html.TextNode, Data: node.Data})
		return nil
	}
	if node.Type != html.ElementNode || node.Namespace != "" || !nativeForumContentElements[node.Data] {
		return nativeForumContentPending("native unsupported HTML element")
	}
	copy := &html.Node{Type: html.ElementNode, Data: node.Data, DataAtom: atom.Lookup([]byte(node.Data))}
	seen := make(map[string]bool)
	linkActive, imageActive := false, false
	alt := ""
	for _, attr := range node.Attr {
		if attr.Namespace != "" || seen[attr.Key] {
			return nativeForumContentPending("native HTML attribute boundary")
		}
		seen[attr.Key] = true
		switch attr.Key {
		case "name":
			if node.Data == "a" && len(node.Attr) == 1 && node.FirstChild == nil && nativeForumContentSafeAnchor(attr.Val) {
				copy.Attr = append(copy.Attr, attr)
				linkActive = true
			}
		case "href":
			if node.Data == "a" {
				if value, ok := p.contentURL(attr.Val, false); ok {
					copy.Attr = append(copy.Attr, html.Attribute{Key: "href", Val: value})
					linkActive = true
				}
			}
		case "src":
			if node.Data == "img" {
				if value, ok := p.contentURL(attr.Val, true); ok {
					copy.Attr = append(copy.Attr, html.Attribute{Key: "src", Val: value})
					imageActive = true
				}
			}
		case "alt":
			alt = attr.Val
			if node.Data == "img" {
				copy.Attr = append(copy.Attr, attr)
			}
		case "style":
			if style := nativeForumContentStyle(attr.Val); style != "" {
				copy.Attr = append(copy.Attr, html.Attribute{Key: "style", Val: style})
			}
		default:
			if value, allowed := nativeForumContentScalarAttribute(node.Data, attr); allowed {
				copy.Attr = append(copy.Attr, value)
			}
		}
	}
	if node.Data == "img" && !imageActive {
		if alt != "" {
			parent.AppendChild(&html.Node{Type: html.TextNode, Data: alt})
		}
		return nil
	}
	if node.Data == "a" && !linkActive {
		copy = parent
	} else {
		parent.AppendChild(copy)
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if err := p.sanitizeNode(child, copy, depth+1, nodes); err != nil {
			return err
		}
	}
	return nil
}

func (p NativeForumDetailContentProducer) Produce(ctx context.Context, in NativeForumDetailContentInput) (NativeForumDetailContentResult, error) {
	if ctx == nil {
		return NativeForumDetailContentResult{}, nativeForumContentPending("native content context")
	}
	if err := ctx.Err(); err != nil {
		return NativeForumDetailContentResult{}, err
	}
	if err := nativeForumDetailContentGuard(in.Content); err != nil {
		return NativeForumDetailContentResult{}, err
	}
	content, page, pages, err := nativeForumDetailContentPage(in)
	if err != nil {
		return NativeForumDetailContentResult{}, err
	}
	source, err := nativeForumContentUBB(content.String())
	if err != nil {
		return NativeForumDetailContentResult{}, err
	}
	parts, err := html.ParseFragment(strings.NewReader(source), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return NativeForumDetailContentResult{}, nativeForumContentPending("native HTML parsing")
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div, Attr: []html.Attribute{{Key: "style", Val: "white-space:pre-wrap"}}}
	nodes := 0
	for _, part := range parts {
		if err := p.sanitizeNode(part, root, 1, &nodes); err != nil {
			return NativeForumDetailContentResult{}, err
		}
	}
	var output strings.Builder
	if err := html.Render(&output, root); err != nil {
		return NativeForumDetailContentResult{}, err
	}
	body := frontend.BookViewContent{HTML: output.String()}
	validated, err := frontend.RenderBookViewContent(&body)
	if err != nil {
		return NativeForumDetailContentResult{}, nativeForumContentPending("native inert content validation")
	}
	if err := ctx.Err(); err != nil {
		return NativeForumDetailContentResult{}, err
	}
	body.HTML = string(validated)
	return NativeForumDetailContentResult{Body: body, Page: page, Pages: pages}, nil
}
