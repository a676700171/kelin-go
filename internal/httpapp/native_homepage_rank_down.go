package httpapp

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"kelin-go/internal/frontend"
)

// A stored down override is display data. Parse the limited native markup,
// translate only installed page purposes, and never compile stored Go actions.
func nativeRankDownFragment(value string, page frontend.PageContext) (*frontend.BookListFragment, error) {
	if value == "" {
		return nil, nil
	}
	if len(value) > 256<<10 || strings.Contains(value, "{{") || strings.Contains(value, "}}") || strings.Contains(value, "<%") {
		return nil, ErrNativeHomepageRankRules
	}
	value = strings.NewReplacer("[siteid]", page.SiteID, "[classid]", page.ClassID).Replace(value)
	if strings.Contains(value, "[sid]") {
		if page.Navigation == nil || page.Navigation.State != frontend.NativeAccountMember || page.SID == "" {
			return nil, ErrNativeHomepageRankRules
		}
		value = strings.ReplaceAll(value, "[sid]", page.SID)
	}
	nodes, err := html.ParseFragment(strings.NewReader(value), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return nil, err
	}
	paths := map[string]string{"/wapindex.aspx": "/wapindex.html", "/bbs/book_list_rank.aspx": frontend.BookRankPath, "/bbs/book_list.aspx": "/bbs/book_list.html", "/bbs/userinfo.aspx": "/bbs/userinfo.html", "/search.aspx": "/search.html"}
	allowed := map[string]bool{"div": true, "p": true, "span": true, "a": true, "br": true, "b": true, "strong": true, "i": true, "em": true, "font": true, "img": true}
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if n.Type == html.ElementNode {
			if !allowed[n.Data] {
				return ErrNativeHomepageRankRules
			}
			for i, a := range n.Attr {
				if strings.HasPrefix(a.Key, "on") || a.Key == "style" || a.Key == "id" || strings.HasPrefix(a.Key, "data-") {
					return ErrNativeHomepageRankRules
				}
				if a.Key != "href" {
					continue
				}
				u, err := url.Parse(a.Val)
				if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" {
					return ErrNativeHomepageRankRules
				}
				if !strings.HasPrefix(u.Path, "/") {
					u.Path = "/" + u.Path
				}
				if target, ok := paths[strings.ToLower(u.Path)]; ok {
					u.Path = target
				}
				installed := false
				for _, path := range paths {
					if u.Path == path {
						installed = true
						break
					}
				}
				if !installed {
					return ErrNativeHomepageRankRules
				}
				q, err := url.ParseQuery(u.RawQuery)
				if err != nil || len(q["siteid"]) != 1 || q.Get("siteid") != page.SiteID {
					return ErrNativeHomepageRankRules
				}
				for key, values := range q {
					if len(values) != 1 || key != strings.ToLower(key) || strings.ContainsAny(values[0], "\x00\r\n") {
						return ErrNativeHomepageRankRules
					}
					if key == "sid" && (page.Navigation == nil || page.Navigation.State != frontend.NativeAccountMember || values[0] != page.SID) {
						return ErrNativeHomepageRankRules
					}
				}
				n.Attr[i].Val = u.String()
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	var output strings.Builder
	for _, node := range nodes {
		if err := walk(node); err != nil {
			return nil, err
		}
		if err := html.Render(&output, node); err != nil {
			return nil, err
		}
	}
	return &frontend.BookListFragment{Template: output.String()}, nil
}
