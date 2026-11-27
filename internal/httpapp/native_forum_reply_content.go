package httpapp

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"kelin-go/internal/frontend"
)

// The admitted reply page supplies the site; it is not inferred from stored
// markup or a callback shared with unrelated detail pages.
type NativeForumReplyContextContentLoader interface {
	ProduceReply(context.Context, NativeForumDetailContentInput, int64) (NativeForumDetailContentResult, error)
}

type NativeForumReplyContentProducer struct {
	Base NativeForumDetailContentProducer
}

func (p NativeForumReplyContentProducer) Produce(ctx context.Context, in NativeForumDetailContentInput) (NativeForumDetailContentResult, error) {
	return p.Base.Produce(ctx, in)
}

func (s NativeForumReplyService) produceReplyContent(ctx context.Context, in NativeForumDetailContentInput, site int64) (NativeForumDetailContentResult, error) {
	if producer, ok := s.Content.(NativeForumReplyContextContentLoader); ok {
		return producer.ProduceReply(ctx, in, site)
	}
	return s.Content.Produce(ctx, in)
}

func nativeReplyContentNumber(value string) bool {
	number, err := strconv.ParseInt(value, 10, 64)
	return err == nil && number > 0 && strconv.FormatInt(number, 10) == value
}

func nativeReplyContentProfile(value string, site int64) bool {
	if site <= 0 || strings.ContainsAny(value, "\\<>\"'") || strings.HasPrefix(value, "//") {
		return false
	}
	target, err := url.Parse(value)
	if err != nil || target.Scheme != "" || target.Host != "" || target.User != nil || target.Opaque != "" ||
		target.Path != frontend.MemberUserInfoPath || target.RawPath != "" || target.Fragment != "" {
		return false
	}
	query, err := url.ParseQuery(target.RawQuery)
	return err == nil && len(query) == 2 && len(query["siteid"]) == 1 && len(query["touserid"]) == 1 &&
		query.Get("siteid") == strconv.FormatInt(site, 10) && nativeReplyContentNumber(query.Get("touserid"))
}

func nativeReplyContentAttr(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func nativeReplyContentProfileNode(node *html.Node, site int64) bool {
	if node == nil || node.Type != html.ElementNode || node.Data != "a" || len(node.Attr) != 1 ||
		node.Attr[0].Key != "href" || !nativeReplyContentProfile(node.Attr[0].Val, site) {
		return false
	}
	var nickname strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.TextNode {
			return false
		}
		nickname.WriteString(child.Data)
	}
	return strings.TrimSpace(nickname.String()) != ""
}

// Keep the original quote tuple, not arbitrary CSS classes or repaired profile
// anchors. V4 repeats these context checks on the complete response DTO.
func nativeReplyContentMarkup(node *html.Node, site int64) error {
	if node.Type == html.ElementNode {
		class := nativeReplyContentAttr(node, "class")
		if class == "huifu" {
			if node.Data != "div" || len(node.Attr) != 1 || node.FirstChild == nil ||
				node.FirstChild.Type != html.TextNode || node.FirstChild.Data != "@" {
				return nativeForumContentPending("native reply original quote prefix")
			}
			profile := node.FirstChild.NextSibling
			if !nativeReplyContentProfileNode(profile, site) || profile.NextSibling == nil ||
				profile.NextSibling.Type != html.TextNode || !strings.HasPrefix(profile.NextSibling.Data, "\uff1a") ||
				node.LastChild == nil || node.LastChild.Type != html.ElementNode ||
				node.LastChild.Data != "span" || nativeReplyContentAttr(node.LastChild, "class") != "right" {
				return nativeForumContentPending("native reply original quote order")
			}
		}
		if class == "right" {
			if node.Data != "span" || len(node.Attr) != 1 || node.Parent == nil || node.Parent.Data != "div" ||
				nativeReplyContentAttr(node.Parent, "class") != "huifu" || node.Parent.LastChild != node ||
				node.FirstChild == nil || node.FirstChild.Type != html.TextNode || node.FirstChild.NextSibling != nil ||
				!strings.HasPrefix(node.FirstChild.Data, "#") || !nativeReplyContentNumber(strings.TrimPrefix(node.FirstChild.Data, "#")) {
				return nativeForumContentPending("native reply original quote floor")
			}
		}
		if node.Data == "a" {
			target, err := url.Parse(nativeReplyContentAttr(node, "href"))
			if err == nil && target.Path == frontend.MemberUserInfoPath && !nativeReplyContentProfileNode(node, site) {
				return nativeForumContentPending("native reply inert same-site profile")
			}
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if err := nativeReplyContentMarkup(child, site); err != nil {
			return err
		}
	}
	return nil
}

func (p NativeForumReplyContentProducer) sanitize(node, parent *html.Node, depth int, nodes *int, site int64) error {
	*nodes++
	if depth > 64 || *nodes > 12000 {
		return nativeForumContentPending("native reply content tree boundary")
	}
	if node.Type == html.CommentNode {
		return nil
	}
	if node.Type == html.TextNode {
		parent.AppendChild(&html.Node{Type: html.TextNode, Data: node.Data})
		return nil
	}
	if node.Type != html.ElementNode || node.Namespace != "" || !nativeForumContentElements[node.Data] {
		return nativeForumContentPending("native reply unsupported HTML element")
	}
	copy := &html.Node{Type: html.ElementNode, Data: node.Data, DataAtom: atom.Lookup([]byte(node.Data))}
	seen := map[string]bool{}
	active, image, alt := false, false, ""
	for _, attr := range node.Attr {
		if attr.Namespace != "" || seen[attr.Key] {
			return nativeForumContentPending("native reply HTML attribute boundary")
		}
		seen[attr.Key] = true
		switch attr.Key {
		case "class":
			if attr.Val == "huifu" && node.Data == "div" || attr.Val == "right" && node.Data == "span" {
				copy.Attr = append(copy.Attr, attr)
			} else if strings.Contains(attr.Val, "huifu") || strings.Contains(attr.Val, "right") {
				return nativeForumContentPending("native reply unsupported quote class")
			}
		case "href":
			if node.Data == "a" {
				target, err := url.Parse(attr.Val)
				if err == nil && target.Path == frontend.MemberUserInfoPath {
					if !nativeReplyContentProfile(attr.Val, site) {
						return nativeForumContentPending("native reply profile target")
					}
					copy.Attr = append(copy.Attr, attr)
					active = true
				} else if value, ok := p.Base.contentURL(attr.Val, false); ok {
					copy.Attr = append(copy.Attr, html.Attribute{Key: "href", Val: value})
					active = true
				}
			}
		case "src":
			if node.Data == "img" {
				if value, ok := p.Base.contentURL(attr.Val, true); ok {
					copy.Attr = append(copy.Attr, html.Attribute{Key: "src", Val: value})
					image = true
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
			if value, ok := nativeForumContentScalarAttribute(node.Data, attr); ok {
				copy.Attr = append(copy.Attr, value)
			}
		}
	}
	if node.Data == "img" && !image {
		if alt != "" {
			parent.AppendChild(&html.Node{Type: html.TextNode, Data: alt})
		}
		return nil
	}
	if node.Data == "a" && !active {
		copy = parent
	} else {
		parent.AppendChild(copy)
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if err := p.sanitize(child, copy, depth+1, nodes, site); err != nil {
			return err
		}
	}
	return nil
}

func (p NativeForumReplyContentProducer) ProduceReply(ctx context.Context, in NativeForumDetailContentInput, site int64) (NativeForumDetailContentResult, error) {
	if ctx == nil || site <= 0 {
		return NativeForumDetailContentResult{}, nativeForumContentPending("native reply content context")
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
		return NativeForumDetailContentResult{}, nativeForumContentPending("native reply HTML parsing")
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div, Attr: []html.Attribute{{Key: "style", Val: "white-space:pre-wrap"}}}
	nodes := 0
	for _, part := range parts {
		if err := p.sanitize(part, root, 1, &nodes, site); err != nil {
			return NativeForumDetailContentResult{}, err
		}
	}
	if err := nativeReplyContentMarkup(root, site); err != nil {
		return NativeForumDetailContentResult{}, err
	}
	var output strings.Builder
	if err := html.Render(&output, root); err != nil {
		return NativeForumDetailContentResult{}, err
	}
	body := frontend.BookViewContent{HTML: output.String()}
	validated, err := frontend.RenderBookViewContent(&body)
	if err != nil {
		return NativeForumDetailContentResult{}, nativeForumContentPending("native reply inert content validation")
	}
	if err := ctx.Err(); err != nil {
		return NativeForumDetailContentResult{}, err
	}
	body.HTML = string(validated)
	return NativeForumDetailContentResult{Body: body, Page: page, Pages: pages}, nil
}
