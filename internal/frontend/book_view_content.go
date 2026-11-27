package frontend

import (
	"errors"
	"html/template"
	"io"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	maxBookViewContentSource = 1 << 20
	maxBookViewContentNodes  = 12000
	maxBookViewContentDepth  = 64
)

var ErrBookViewContent = errors.New("book view content is not safe inert HTML")

var bookViewContentElements = map[string]bool{
	"p": true, "div": true, "span": true, "br": true, "hr": true,
	"b": true, "strong": true, "i": true, "em": true, "u": true,
	"s": true, "strike": true, "small": true, "sub": true, "sup": true,
	"blockquote": true, "pre": true, "code": true, "font": true,
	"ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"table": true, "caption": true, "thead": true, "tbody": true, "tfoot": true,
	"tr": true, "th": true, "td": true, "img": true, "a": true,
}

var bookViewContentIdentifier = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.:-]{0,127}$`)
var bookViewContentClass = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,63}$`)
var bookViewContentColor = regexp.MustCompile(`(?i)^#[0-9a-f]{3}([0-9a-f]{3})?$`)
var bookViewContentSize = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(px|em|rem|%)?$`)
var bookViewContentLanguage = regexp.MustCompile(`^[A-Za-z]{1,8}(?:-[A-Za-z0-9]{1,8})*$`)

// The producer's HTML remains untrusted. Token validation precedes parsing so
// document tags, duplicate attributes and markup discarded by HTML repair fail.
func RenderBookViewContent(content *BookViewContent) (template.HTML, error) {
	if content == nil {
		return "", nil
	}
	source := content.HTML
	if len(source) > maxBookViewContentSource || !bookViewContentText(source) || strings.Contains(source, "<%") {
		return "", ErrBookViewContent
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	stack := []*html.Node{root}
	ids := make(map[string]bool)
	nodes, consumed := 0, 0
	z := html.NewTokenizer(strings.NewReader(source))
	z.SetMaxBuf(maxBookViewContentSource)
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		// Raw bytes partition emitted tokens; EOF can otherwise swallow an unfinished tag.
		consumed += len(z.Raw())
		token := z.Token()
		nodes++
		if nodes > maxBookViewContentNodes {
			return "", ErrBookViewContent
		}
		switch kind {
		case html.TextToken:
			if !bookViewContentText(token.Data) {
				return "", ErrBookViewContent
			}
			parent := stack[len(stack)-1]
			if last := parent.LastChild; last != nil && last.Type == html.TextNode {
				last.Data += token.Data
			} else {
				parent.AppendChild(&html.Node{Type: html.TextNode, Data: token.Data})
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			node := &html.Node{Type: html.ElementNode, Data: token.Data, DataAtom: atom.Lookup([]byte(token.Data)), Attr: token.Attr}
			if err := validateBookViewContentElement(node, ids); err != nil {
				return "", err
			}
			void := node.Data == "br" || node.Data == "hr" || node.Data == "img"
			if kind == html.SelfClosingTagToken && !void {
				return "", ErrBookViewContent
			}
			stack[len(stack)-1].AppendChild(node)
			if !void {
				stack = append(stack, node)
				if len(stack)-1 > maxBookViewContentDepth {
					return "", ErrBookViewContent
				}
			}
		case html.EndTagToken:
			if len(stack) <= 1 || stack[len(stack)-1].Data != token.Data || len(token.Attr) != 0 {
				return "", ErrBookViewContent
			}
			stack = stack[:len(stack)-1]
		default:
			return "", ErrBookViewContent
		}
	}
	if z.Err() != io.EOF || len(stack) != 1 || consumed != len(source) {
		return "", ErrBookViewContent
	}
	parsed, err := html.ParseFragment(strings.NewReader(source), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", ErrBookViewContent
	}
	actual := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	ids, nodes = make(map[string]bool), 0
	var validate func(*html.Node, int) error
	validate = func(n *html.Node, depth int) error {
		nodes++
		if nodes > maxBookViewContentNodes || depth > maxBookViewContentDepth {
			return ErrBookViewContent
		}
		if n.Type == html.ElementNode {
			if err := validateBookViewContentElement(n, ids); err != nil {
				return err
			}
		} else if n.Type != html.TextNode || !bookViewContentText(n.Data) {
			return ErrBookViewContent
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := validate(child, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	for _, node := range parsed {
		if err := validate(node, 1); err != nil {
			return "", err
		}
		actual.AppendChild(node)
	}
	// An implicit, attribute-free tbody is benign. Other tree repair must not
	// relocate text, close nested anchors, or change the producer's content order.
	if bookViewContentShape(root) != bookViewContentShape(actual) {
		return "", ErrBookViewContent
	}
	var output layoutBuffer
	for _, node := range parsed {
		if err := html.Render(&output, node); err != nil {
			return "", err
		}
	}
	return template.HTML(output.String()), nil
}

func bookViewContentText(value string) bool {
	if !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return false
		}
	}
	return true
}

func bookViewContentProtected(value string) bool {
	value = strings.ToLower(value)
	switch value {
	case "main", "header", "footer", "body", "head", "window", "document", "location", "forms", "constructor", "__proto__",
		"form1", "key", "type", "logname", "logpass", "savesid", "needpassword":
		return true
	}
	for _, prefix := range []string{"kl-", "native-", "book-view-", "book-list-", "homepage-", "login-", "logout-", "myfile-", "account-", "search-", "member-message-", "message-search-"} {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

func validateBookViewContentElement(n *html.Node, ids map[string]bool) error {
	if n.Namespace != "" || !bookViewContentElements[n.Data] || len(n.Attr) > 16 {
		return ErrBookViewContent
	}
	seen := make(map[string]bool)
	for i := range n.Attr {
		a := &n.Attr[i]
		if a.Namespace != "" || seen[a.Key] || !bookViewContentText(a.Val) {
			return ErrBookViewContent
		}
		seen[a.Key] = true
		valid := false
		switch a.Key {
		case "title":
			valid = true
		case "name":
			// Latest [a] emits an empty local anchor; no form/name capabilities.
			valid = n.Data == "a" && len(n.Attr) == 1 && n.FirstChild == nil && bookViewContentIdentifier.MatchString(a.Val) && !bookViewContentProtected(a.Val) && !ids[a.Val]
			ids[a.Val] = true
		case "id":
			valid = bookViewContentIdentifier.MatchString(a.Val) && !bookViewContentProtected(a.Val) && !ids[a.Val]
			ids[a.Val] = true
		case "class":
			valid = len(a.Val) <= 512 && len(strings.Fields(a.Val)) > 0
			for _, class := range strings.Fields(a.Val) {
				valid = valid && bookViewContentClass.MatchString(class) && !bookViewContentProtected(class)
			}
		case "lang":
			valid = len(a.Val) <= 35 && bookViewContentLanguage.MatchString(a.Val)
		case "dir":
			valid = bookViewContentChoice(a.Val, "ltr", "rtl", "auto")
		case "style":
			// Latest GetHeadImgHTML emits this exact three-attribute image.
			// Preserve its unitless320 tuple without broadening general CSS.
			if n.Data == "img" && len(n.Attr) == 3 && nodeAttr(n, "alt") == "\u5934\u50cf" && a.Val == "max-width:320;max-height:320;" {
				valid = true
			} else {
				style, ok := bookViewContentStyle(a.Val)
				valid, a.Val = ok, style
			}
		case "href":
			value, ok := bookViewContentURL(a.Val, false)
			valid, a.Val = n.Data == "a" && ok, value
		case "src":
			value, ok := bookViewContentURL(a.Val, true)
			valid, a.Val = n.Data == "img" && ok, value
		case "alt":
			valid = n.Data == "img"
		case "width", "height":
			valid = n.Data == "img" && bookViewContentNumber(a.Val, 1, 8192, false)
		case "border":
			valid = (n.Data == "img" || n.Data == "table") && bookViewContentNumber(a.Val, 0, 20, false)
		case "cellpadding", "cellspacing":
			valid = n.Data == "table" && bookViewContentNumber(a.Val, 0, 50, false)
		case "colspan", "rowspan":
			valid = (n.Data == "td" || n.Data == "th") && bookViewContentNumber(a.Val, 1, 1000, false)
		case "scope":
			valid = n.Data == "th" && bookViewContentChoice(a.Val, "row", "col", "rowgroup", "colgroup")
		case "start", "value":
			valid = (a.Key == "start" && n.Data == "ol" || a.Key == "value" && n.Data == "li") && bookViewContentNumber(a.Val, -1000000, 1000000, true)
		case "type":
			valid = n.Data == "ol" && bookViewContentChoice(a.Val, "1", "a", "A", "i", "I")
		case "reversed":
			valid = n.Data == "ol" && (a.Val == "" || a.Val == "reversed")
		case "align":
			valid = bookViewContentChoice(a.Val, "left", "right", "center", "justify")
		case "color":
			valid = n.Data == "font" && bookViewContentSafeColor(a.Val)
		case "size":
			valid = n.Data == "font" && bookViewContentNumber(a.Val, 1, 7, false)
		case "face":
			valid = n.Data == "font" && bookViewContentFont(a.Val)
		case "target":
			valid = n.Data == "a" && bookViewContentChoice(a.Val, "_blank", "_self")
		case "rel":
			valid = n.Data == "a" && len(strings.Fields(a.Val)) > 0
			for _, value := range strings.Fields(a.Val) {
				valid = valid && bookViewContentChoice(value, "noopener", "noreferrer", "nofollow", "ugc")
			}
		}
		if !valid {
			return ErrBookViewContent
		}
	}
	if n.Data == "img" && nodeAttr(n, "src") == "" {
		return ErrBookViewContent
	}
	if n.Data == "a" && nodeAttr(n, "target") == "_blank" {
		rel := strings.Fields(nodeAttr(n, "rel"))
		for _, required := range []string{"noopener", "noreferrer"} {
			if !bookViewContentChoice(required, rel...) {
				rel = append(rel, required)
			}
		}
		for i := range n.Attr {
			if n.Attr[i].Key == "rel" {
				n.Attr[i].Val = strings.Join(rel, " ")
				return nil
			}
		}
		n.Attr = append(n.Attr, html.Attribute{Key: "rel", Val: strings.Join(rel, " ")})
	}
	return nil
}

func bookViewContentChoice(value string, choices ...string) bool {
	for _, choice := range choices {
		if value == choice {
			return true
		}
	}
	return false
}

func bookViewContentNumber(value string, min, max int64, signed bool) bool {
	digits := value
	if signed && strings.HasPrefix(digits, "-") {
		digits = digits[1:]
	}
	if digits == "" || strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }) != -1 {
		return false
	}
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && n >= min && n <= max
}

func bookViewContentDecoded(value string) (string, bool) {
	for i := 0; i < 8; i++ {
		if !bookViewContentText(value) || strings.ContainsAny(value, "\\<>\"'") || strings.IndexFunc(value, unicode.IsControl) != -1 || strings.Contains(strings.ToLower(value), ".aspx") {
			return "", false
		}
		lower := strings.ToLower(strings.TrimSpace(value))
		if strings.HasPrefix(lower, "//") {
			return "", false
		}
		for _, scheme := range []string{"javascript:", "vbscript:", "data:", "file:", "blob:"} {
			if strings.HasPrefix(lower, scheme) {
				return "", false
			}
		}
		next, err := url.PathUnescape(value)
		if err != nil {
			return value, true // A validated URL component may contain a literal percent after decoding.
		}
		if next == value {
			return value, true
		}
		value = next
	}
	return "", false
}

func bookViewContentURL(value string, image bool) (string, bool) {
	if value == "" || len(value) > 8192 || strings.IndexFunc(value, unicode.IsSpace) != -1 {
		return "", false
	}
	if !bookViewContentText(value) || strings.ContainsAny(value, "\\<>\"'") || strings.IndexFunc(value, unicode.IsControl) != -1 {
		return "", false
	}
	if strings.HasPrefix(value, "#") {
		fragment, ok := bookViewContentDecoded(value[1:])
		return value, !image && ok && bookViewContentIdentifier.MatchString(fragment) && !bookViewContentProtected(fragment)
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || u.Opaque != "" || strings.HasPrefix(value, "//") {
		return "", false
	}
	u.Scheme = strings.ToLower(u.Scheme)
	local := u.Scheme == "" && u.Host == ""
	if !local && ((u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "") {
		return "", false
	}
	if _, ok := bookViewContentDecoded(u.Fragment); !ok {
		return "", false
	}
	decodedPath, ok := bookViewContentDecoded(u.EscapedPath())
	if !ok || strings.HasPrefix(decodedPath, "//") {
		return "", false
	}
	for _, part := range strings.Split(decodedPath, "/") {
		if part == "." || part == ".." {
			return "", false
		}
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", false
	}
	for key, values := range query {
		if _, ok := bookViewContentDecoded(key); !ok {
			return "", false
		}
		for _, part := range values {
			if _, ok := bookViewContentDecoded(part); !ok {
				return "", false
			}
		}
	}
	if local {
		lower := strings.ToLower(decodedPath)
		if !strings.HasPrefix(decodedPath, "/") || lower == "/admin" || strings.HasPrefix(lower, "/admin/") {
			return "", false
		}
		if !image && decodedPath != "/" && !strings.HasSuffix(lower, ".html") && !bookViewContentMediaExtension(path.Ext(lower)) {
			return "", false
		}
		if image && strings.HasSuffix(lower, ".html") {
			return "", false
		}
		if bookViewContentChoice(path.Ext(lower), ".asp", ".ashx", ".asmx", ".php", ".jsp", ".cgi", ".exe") {
			return "", false
		}
	}
	if image && !myFileImageURL(u.String()) {
		return "", false
	}
	return u.String(), true
}

func bookViewContentMediaExtension(extension string) bool {
	return bookViewContentChoice(extension, ".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".bmp", ".ico",
		".pdf", ".txt", ".zip", ".rar", ".7z", ".mp3", ".ogg", ".wav", ".mp4", ".webm")
}

func bookViewContentSafeColor(value string) bool {
	return bookViewContentColor.MatchString(value) || bookViewContentChoice(strings.ToLower(value),
		"black", "silver", "gray", "white", "maroon", "red", "purple", "fuchsia", "green", "lime", "olive", "yellow",
		"navy", "blue", "teal", "aqua", "orange", "brown", "pink", "gold", "transparent", "currentcolor")
}

func bookViewContentFont(value string) bool {
	if len(value) == 0 || len(value) > 160 {
		return false
	}
	for _, family := range strings.Split(value, ",") {
		family = strings.TrimSpace(family)
		if len(family) >= 2 && (family[0] == '\'' && family[len(family)-1] == '\'' || family[0] == '"' && family[len(family)-1] == '"') {
			family = family[1 : len(family)-1]
		}
		if family == "" || strings.IndexFunc(family, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-' && r != '_'
		}) != -1 {
			return false
		}
	}
	return true
}

func bookViewContentStyle(value string) (string, bool) {
	if len(value) == 0 || len(value) > 512 || strings.ContainsAny(value, "\\(){}<>!\r\n") || strings.Contains(value, "/*") {
		return "", false
	}
	seen := make(map[string]bool)
	var declarations []string
	for _, declaration := range strings.Split(value, ";") {
		if strings.TrimSpace(declaration) == "" {
			continue
		}
		parts := strings.Split(declaration, ":")
		if len(parts) != 2 {
			return "", false
		}
		property, v := strings.ToLower(strings.TrimSpace(parts[0])), strings.TrimSpace(parts[1])
		if seen[property] {
			return "", false
		}
		seen[property] = true
		valid := false
		switch property {
		case "color", "background-color":
			valid = bookViewContentSafeColor(v)
		case "font-family":
			valid = bookViewContentFont(v)
		case "font-weight":
			valid = bookViewContentChoice(v, "normal", "bold", "bolder", "lighter", "100", "200", "300", "400", "500", "600", "700", "800", "900")
		case "font-style":
			valid = bookViewContentChoice(v, "normal", "italic", "oblique")
		case "text-align":
			valid = bookViewContentChoice(v, "left", "right", "center", "justify", "start", "end")
		case "text-decoration":
			valid = bookViewContentChoice(v, "none", "underline", "line-through", "overline")
		case "white-space":
			valid = bookViewContentChoice(v, "normal", "pre", "pre-wrap", "pre-line", "break-spaces")
		case "vertical-align":
			valid = bookViewContentChoice(v, "baseline", "top", "middle", "bottom", "text-top", "text-bottom", "sub", "super")
		case "font-size", "line-height":
			match := bookViewContentSize.FindStringSubmatch(v)
			if match != nil {
				number, err := strconv.ParseFloat(match[1], 64)
				valid = err == nil && (match[2] == "px" && number >= 8 && number <= 72 ||
					(match[2] == "em" || match[2] == "rem") && number >= 0.5 && number <= 3 ||
					match[2] == "%" && number >= 50 && number <= 300 || property == "line-height" && match[2] == "" && number >= 0.8 && number <= 3)
			}
		}
		if !valid {
			return "", false
		}
		declarations = append(declarations, property+":"+v)
	}
	return strings.Join(declarations, ";"), len(declarations) > 0
}

func bookViewContentShape(root *html.Node) string {
	var shape strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		transparent := n.Type == html.ElementNode && n.Data == "tbody" && len(n.Attr) == 0 && n.Parent != nil && n.Parent.Data == "table"
		if !transparent {
			shape.WriteString(strconv.Itoa(int(n.Type)))
			shape.WriteString(strconv.Quote(n.Data))
			shape.WriteByte('[')
			for _, attr := range n.Attr {
				shape.WriteString(strconv.Quote(attr.Key))
				shape.WriteString(strconv.Quote(attr.Val))
			}
			shape.WriteByte(']')
			shape.WriteByte('{')
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
		if !transparent {
			shape.WriteByte('}')
		}
	}
	visit(root)
	return shape.String()
}
