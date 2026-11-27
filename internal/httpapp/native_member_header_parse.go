package httpapp

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var nativeHeaderIndexPath = regexp.MustCompile(`^/wapindex-([0-9]+)-([0-9]+)\.html$`)

// Project selected display fields, never stored scripts/events or account UBB.
// Search keeps Book_Search's native GET target and its hidden class selector;
// account URLs remain the responsibility of confirmed native Navigation.
func nativeMemberHeaderPresentation(top, down, siteID string) (*frontend.NativeHeaderPresentation, error) {
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(siteID))
	if err != nil || site <= 0 {
		return nil, nativeHeaderParseError("invalid selected site")
	}
	if strings.TrimSpace(top) == "" && strings.TrimSpace(down) == "" {
		return nil, nil
	}
	topNodes, err := nativeHeaderParseSource(top)
	if err != nil {
		return nil, err
	}
	downNodes, err := nativeHeaderParseSource(down)
	if err != nil {
		return nil, err
	}
	headers := nativeHeaderFind(topNodes, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "header" })
	if len(headers) != 1 {
		return nil, nativeHeaderParseError("missing or ambiguous source header")
	}
	logos := nativeHeaderFind([]*html.Node{headers[0]}, func(n *html.Node) bool {
		return n.Type == html.ElementNode && nativeHeaderHasClass(n, "logo")
	})
	if len(logos) != 1 {
		return nil, nativeHeaderParseError("missing or ambiguous logo container")
	}
	images := nativeHeaderFind([]*html.Node{logos[0]}, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "img" })
	if len(images) != 1 || nativeHeaderRepeatedAttribute(images[0], "src") || nativeHeaderRepeatedAttribute(images[0], "alt") {
		return nil, nativeHeaderParseError("missing or ambiguous source logo")
	}
	logo, err := nativeHomepageContextAttribute("src", nativeLayoutAttribute(images[0], "src"), map[string]string{"siteid": siteID})
	if err != nil {
		return nil, err
	}
	result := &frontend.NativeHeaderPresentation{LogoURL: logo, LogoAlt: nativeLayoutAttribute(images[0], "alt")}
	if nativeHomepageUBB.MatchString(result.LogoURL) || nativeHomepageUBB.MatchString(result.LogoAlt) {
		return nil, nativeHeaderParseError("unresolved logo display token")
	}
	asides := nativeHeaderFind(downNodes, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "aside" })
	var menus []*html.Node
	for _, aside := range asides {
		menus = append(menus, nativeHeaderFind([]*html.Node{aside}, func(n *html.Node) bool {
			return n.Type == html.ElementNode && nativeHeaderHasClass(n, "nv")
		})...)
	}
	if len(menus) != 1 {
		return nil, nativeHeaderParseError("missing or ambiguous public menu")
	}
	lists := nativeHeaderFind([]*html.Node{menus[0]}, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "ul" })
	if len(lists) != 1 {
		return nil, nativeHeaderParseError("missing or ambiguous public menu list")
	}
	for child := lists[0].FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode || child.Data != "li" {
			continue
		}
		anchors := nativeHeaderFind([]*html.Node{child}, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" })
		if len(anchors) != 1 || nativeHeaderRepeatedAttribute(anchors[0], "href") {
			return nil, nativeHeaderParseError("missing or ambiguous public menu anchor")
		}
		label := nativeHeaderPlainText(anchors[0])
		if label == "" || nativeHomepageUBB.MatchString(label) {
			return nil, nativeHeaderParseError("missing or unresolved public menu label")
		}
		href, err := nativeHomepageContextAttribute("href", nativeLayoutAttribute(anchors[0], "href"), map[string]string{"siteid": siteID})
		if err != nil {
			return nil, err
		}
		item := frontend.NativeHeaderLink{Label: label}
		item.URL, item.PendingReason, err = nativeHeaderPublicTarget(href, siteID)
		if err != nil {
			return nil, err
		}
		// Do not deduplicate repeated original menu entries or reorder them.
		result.Menu = append(result.Menu, item)
	}
	result.Search, err = nativeHeaderSearchPresentation(headers[0], siteID)
	if err != nil {
		return nil, err
	}
	result.GuestAccountLabels, err = nativeHeaderGuestLabels(asides, siteID)
	if err != nil {
		return nil, err
	}
	result.ThirdParty, err = nativeHeaderThirdPartyPresentation(asides, siteID)
	if err != nil {
		return nil, err
	}
	if err := frontend.ValidateNativeHeaderPresentation(result); err != nil {
		return nil, nativeHeaderParseError(err.Error())
	}
	return result, nil
}

func nativeHeaderParseError(message string) error {
	return fmt.Errorf("%w: selected header %s", ErrNativeMemberPagePending, message)
}

func nativeHeaderParseSource(source string) ([]*html.Node, error) {
	if len(source) > nativeLayoutMaxSource || !utf8.ValidString(source) || strings.Contains(source, "{{") || strings.Contains(source, "<%") {
		return nil, nativeHeaderParseError("invalid or executable source")
	}
	return html.ParseFragment(strings.NewReader(source), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
}

func nativeHeaderFind(nodes []*html.Node, predicate func(*html.Node) bool) []*html.Node {
	var result []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if predicate(n) {
			result = append(result, n)
		}
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "template") {
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	for _, node := range nodes {
		visit(node)
	}
	return result
}

func nativeHeaderHasClass(n *html.Node, class string) bool {
	for _, name := range strings.Fields(nativeLayoutAttribute(n, "class")) {
		if name == class {
			return true
		}
	}
	return false
}

func nativeHeaderRepeatedAttribute(n *html.Node, name string) bool {
	count := 0
	for _, attribute := range n.Attr {
		if attribute.Key == name {
			count++
		}
	}
	return count > 1
}

func nativeHeaderPlainText(node *html.Node) string {
	var text strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
		}
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "template") {
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(node)
	return strings.Join(strings.Fields(text.String()), " ")
}

func nativeHeaderPublicTarget(value, siteID string) (target, pending string, err error) {
	const unmigrated = "\u6b64\u83dc\u5355\u7684\u539f\u751f HTML \u529f\u80fd\u5c1a\u672a\u63a5\u5165"
	if value == "" || strings.HasPrefix(value, "#") {
		return "", unmigrated, nil
	}
	if err := nativeHeaderPublicInput(value, siteID, 0); err != nil {
		return "", "", err
	}
	u, _ := url.Parse(value)
	query, _ := url.ParseQuery(u.RawQuery)
	if indexes := nativeHeaderIndexPath.FindStringSubmatch(u.Path); indexes != nil {
		if !nativeHeaderSameSite(indexes[1], siteID) {
			return "", "", nativeHeaderParseError("SEO menu site mismatch")
		}
		class, parseErr := strconv.ParseInt(indexes[2], 10, 64)
		if parseErr != nil || class < 0 {
			return "", "", nativeHeaderParseError("invalid SEO menu class")
		}
		u.Path, u.RawPath = frontend.HomepagePath, ""
		query.Set("classid", strconv.FormatInt(class, 10))
	}
	if u.Path == "/" {
		u.Path = frontend.HomepagePath
	}
	if u.Path == frontend.HomepagePath || strings.EqualFold(u.Path, "/wapindex.aspx") || strings.EqualFold(u.Path, "wapindex.aspx") {
		// Canonical public context carries only selected site/class, never SID.
		for name := range query {
			if name != strings.ToLower(name) && (strings.EqualFold(name, "siteid") || strings.EqualFold(name, "classid")) {
				values := query[name]
				delete(query, name)
				query[strings.ToLower(name)] = values
			}
		}
		query.Set("siteid", siteID)
		if _, present := query["classid"]; !present {
			query.Set("classid", "0")
		}
		u.RawQuery = query.Encode()
	}
	mapped, mapErr := nativeHomepageStoredNavigation(u.String())
	if mapErr != nil {
		return "", unmigrated, nil
	}
	if _, err := frontend.NativePageURL(mapped); err != nil {
		return "", "", nativeHeaderParseError(err.Error())
	}
	return mapped, "", nil
}

func nativeHeaderPublicInput(value, siteID string, depth int) error {
	if depth > 4 || len(value) > 8192 || !utf8.ValidString(value) || strings.ContainsAny(value, "\x00\r\n\\") || nativeHomepageUBB.MatchString(value) {
		return nativeHeaderParseError("invalid public menu target")
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" {
		return nativeHeaderParseError("nonlocal public menu target")
	}
	publicPath := "/" + strings.TrimPrefix(u.Path, "/")
	cleanExpected := strings.TrimSuffix(publicPath, "/")
	if cleanExpected == "" {
		cleanExpected = "/"
	}
	if u.Path != "" && path.Clean(publicPath) != cleanExpected {
		return nativeHeaderParseError("unclean public menu path")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nativeHeaderParseError("invalid public menu query")
	}
	sites := 0
	classes := 0
	for name, values := range query {
		switch strings.ToLower(name) {
		case "sid", "token", "csrf", "csrftoken", "password", "passwd", "logpass", "session", "sessionid":
			return nativeHeaderParseError("private public menu query")
		case "siteid":
			sites += len(values)
			if len(values) != 1 || !nativeHeaderSameSite(values[0], siteID) {
				return nativeHeaderParseError("public menu site mismatch")
			}
		case "classid":
			classes += len(values)
		case "backurl", "return":
			if len(values) != 1 {
				return nativeHeaderParseError("ambiguous public menu return")
			}
			if values[0] != "" {
				if err := nativeHeaderPublicInput(values[0], siteID, depth+1); err != nil {
					return err
				}
			}
		}
	}
	if sites > 1 || classes > 1 {
		return nativeHeaderParseError("ambiguous public menu context")
	}
	return nil
}

func nativeHeaderSameSite(source, selected string) bool {
	a, e1 := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(source))
	b, e2 := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(selected))
	return e1 == nil && e2 == nil && a > 0 && a == b
}

func nativeHeaderSearchPresentation(header *html.Node, siteID string) (*frontend.NativeHeaderSearch, error) {
	forms := nativeHeaderFind([]*html.Node{header}, func(n *html.Node) bool {
		return n.Type == html.ElementNode && n.Data == "form" && nativeLayoutAttribute(n, "id") == "search-form"
	})
	if len(forms) == 0 {
		boxes := nativeHeaderFind([]*html.Node{header}, func(n *html.Node) bool { return n.Type == html.ElementNode && nativeHeaderHasClass(n, "search-box") })
		if len(boxes) != 0 {
			return nil, nativeHeaderParseError("search box lacks its source GET form")
		}
		return nil, nil
	}
	if len(forms) != 1 || nativeHeaderRepeatedAttribute(forms[0], "method") || nativeHeaderRepeatedAttribute(forms[0], "action") ||
		!strings.EqualFold(nativeLayoutAttribute(forms[0], "method"), "get") {
		return nil, nativeHeaderParseError("search form is ambiguous or not GET")
	}
	action, err := nativeHomepageContextAttribute("action", nativeLayoutAttribute(forms[0], "action"), map[string]string{"siteid": siteID})
	if err != nil || action == "" {
		return nil, nativeHeaderParseError("missing or unresolved search action")
	}
	if err := nativeHeaderDisplayOnlyTarget(action, siteID); err != nil {
		return nil, err
	}
	target, _ := url.Parse(action)
	if target.Fragment != "" || strings.ToLower(target.Path) != "/bbs/book_search.aspx" && target.Path != frontend.SearchPath {
		return nil, nativeHeaderParseError("search form does not select native Book_Search")
	}
	inputs := nativeHeaderFind([]*html.Node{forms[0]}, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "input" })
	fields := make(map[string]string, 5)
	for _, input := range inputs {
		name := nativeLayoutAttribute(input, "name")
		if _, duplicate := fields[name]; duplicate || nativeHeaderRepeatedAttribute(input, "name") || nativeHeaderRepeatedAttribute(input, "value") || nativeHeaderRepeatedAttribute(input, "type") || nativeHeaderHasAttribute(input, "disabled") {
			return nil, nativeHeaderParseError("ambiguous source search field")
		}
		typ := strings.ToLower(nativeLayoutAttribute(input, "type"))
		if name == "key" {
			if typ != "text" && typ != "" {
				return nil, nativeHeaderParseError("invalid source search key control")
			}
		} else if name != "siteid" && name != "classid" && name != "action" && name != "type" || typ != "hidden" {
			return nil, nativeHeaderParseError("unsupported or private source search field")
		}
		value, err := nativeHomepageContextAttribute("value", nativeLayoutAttribute(input, "value"), map[string]string{"siteid": siteID})
		if err != nil || nativeHomepageUBB.MatchString(value) {
			return nil, nativeHeaderParseError("unresolved source search field")
		}
		fields[name] = value
	}
	if len(fields) != 5 || fields["action"] != "search" || fields["type"] != "title" {
		return nil, nativeHeaderParseError("incomplete or changed source search form")
	}
	hiddenSite, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(fields["siteid"]))
	if err != nil || hiddenSite <= 0 {
		return nil, nativeHeaderParseError("invalid source search site scalar")
	}
	class, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(fields["classid"]))
	if err != nil || class < 0 {
		return nil, nativeHeaderParseError("invalid source search class scalar")
	}
	// The original action's class876 conflicts with hidden class0. GET submits
	// the hidden selector; retain it, drop the entire action query and let the
	// frontend provide the selected site's canonical context exactly once.
	return &frontend.NativeHeaderSearch{SubmitURL: frontend.SearchPath, ClassID: strconv.FormatInt(class, 10)}, nil
}

// These URLs identify display fields only. Source tenant constants are NOT
// copied into search/account targets: the actual PageContext/Navigation owns
// those values. Still reject malformed, private, duplicate or nonlocal data.
func nativeHeaderDisplayOnlyTarget(value, selectedSite string) error {
	target, err := url.Parse(value)
	if err != nil {
		return nativeHeaderParseError("invalid display source target")
	}
	query, err := url.ParseQuery(target.RawQuery)
	if err != nil {
		return nativeHeaderParseError("invalid display source query")
	}
	sourceSite := selectedSite
	for name, values := range query {
		if strings.EqualFold(name, "siteid") && len(values) == 1 {
			site, parseErr := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(values[0]))
			if parseErr != nil || site <= 0 {
				return nativeHeaderParseError("invalid display source site scalar")
			}
			sourceSite = values[0]
		}
	}
	return nativeHeaderPublicInput(value, sourceSite, 0)
}

func nativeHeaderHasAttribute(node *html.Node, name string) bool {
	for _, attribute := range node.Attr {
		if attribute.Key == name {
			return true
		}
	}
	return false
}

func nativeHeaderGuestLabels(asides []*html.Node, siteID string) (*frontend.NativeHeaderGuestAccountLabels, error) {
	groups := nativeHeaderFind(asides, func(n *html.Node) bool { return n.Type == html.ElementNode && nativeHeaderHasClass(n, "xk_sver") })
	if len(groups) == 0 {
		return nil, nil
	}
	if len(groups) != 1 {
		return nil, nativeHeaderParseError("ambiguous guest account label group")
	}
	anchors := nativeHeaderFind(groups, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" })
	labels := &frontend.NativeHeaderGuestAccountLabels{}
	for _, anchor := range anchors {
		icon, label, href, err := nativeHeaderAccountAnchor(anchor, siteID)
		if err != nil {
			return nil, err
		}
		if err := nativeHeaderDisplayOnlyTarget(href, siteID); err != nil {
			return nil, err
		}
		target, _ := url.Parse(href)
		switch icon {
		case "/Template/default/img/dl.png":
			if labels.Login != "" || !strings.EqualFold(target.Path, "/waplogin.aspx") && !strings.EqualFold(target.Path, "/waplogi.aspx") && target.Path != frontend.LoginPath && target.Path != frontend.GeneralLoginPath {
				return nil, nativeHeaderParseError("ambiguous or unsupported guest login label source")
			}
			labels.Login = label
		case "/Template/default/img/zc.png":
			if labels.Registration != "" || !strings.EqualFold(target.Path, "/wapindex.aspx") && target.Path != frontend.HomepagePath && !nativeHeaderIndexPath.MatchString(target.Path) && !strings.EqualFold(target.Path, "/wapreg.aspx") && target.Path != "/wapreg.html" {
				return nil, nativeHeaderParseError("ambiguous or unsupported registration label source")
			}
			labels.Registration = label
		default:
			return nil, nativeHeaderParseError("unrecognized guest account label icon")
		}
	}
	if len(anchors) != 2 || labels.Login == "" || labels.Registration == "" {
		return nil, nativeHeaderParseError("incomplete guest account labels")
	}
	return labels, nil
}

func nativeHeaderAccountAnchor(anchor *html.Node, siteID string) (icon, label, href string, err error) {
	if nativeHeaderRepeatedAttribute(anchor, "href") {
		return "", "", "", nativeHeaderParseError("ambiguous source account anchor")
	}
	images := nativeHeaderFind([]*html.Node{anchor}, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "img" })
	if len(images) != 1 || nativeHeaderRepeatedAttribute(images[0], "src") {
		return "", "", "", nativeHeaderParseError("missing or ambiguous source account icon")
	}
	icon = nativeLayoutAttribute(images[0], "src")
	label = nativeHeaderPlainText(anchor)
	if label == "" || nativeHomepageUBB.MatchString(label) {
		return "", "", "", nativeHeaderParseError("missing or unresolved source account label")
	}
	href, err = nativeHomepageContextAttribute("href", nativeLayoutAttribute(anchor, "href"), map[string]string{"siteid": siteID})
	if err != nil || href == "" {
		return "", "", "", nativeHeaderParseError("missing or unresolved source account target")
	}
	return icon, label, href, nil
}

func nativeHeaderThirdPartyPresentation(asides []*html.Node, siteID string) ([]frontend.NativeHeaderThirdParty, error) {
	groups := nativeHeaderFind(asides, func(n *html.Node) bool { return n.Type == html.ElementNode && nativeHeaderHasClass(n, "xk_sverqq") })
	if len(groups) == 0 {
		return nil, nil
	}
	if len(groups) != 1 {
		return nil, nativeHeaderParseError("ambiguous third party group")
	}
	anchors := nativeHeaderFind(groups, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" })
	if len(anchors) == 0 || len(anchors) > 2 {
		return nil, nativeHeaderParseError("incomplete or oversized third party group")
	}
	var result []frontend.NativeHeaderThirdParty
	seen := make(map[string]bool, 2)
	for _, anchor := range anchors {
		icon, label, href, err := nativeHeaderAccountAnchor(anchor, siteID)
		if err != nil {
			return nil, err
		}
		item := frontend.NativeHeaderThirdParty{Label: label}
		switch icon {
		case "/Template/default/img/qq.png":
			item.Provider = "qq"
		case "/Template/default/img/wx.png":
			item.Provider = "weixin"
		default:
			return nil, nativeHeaderParseError("unrecognized third party icon")
		}
		if seen[item.Provider] {
			return nil, nativeHeaderParseError("duplicate third party provider")
		}
		seen[item.Provider] = true
		if !strings.HasPrefix(href, "#") {
			if err := nativeHeaderPublicInput(href, siteID, 0); err != nil {
				return nil, err
			}
			mapped, mapErr := nativeHomepageStoredNavigation(href)
			if mapErr == nil && item.Provider == "weixin" {
				target, _ := url.Parse(mapped)
				query, _ := url.ParseQuery(target.RawQuery)
				// This exact action has a bound native public-account service;
				// no QQ OAuth route exists merely because the source has an icon.
				if target.Path == frontend.GeneralLoginPath && len(query["action"]) == 1 && query.Get("action") == "weixin" {
					query.Set("siteid", siteID)
					target.RawQuery = query.Encode()
					item.URL = target.String()
				}
			}
		}
		if item.URL == "" {
			item.PendingReason = "\u539f\u7248\u7b2c\u4e09\u65b9\u767b\u5f55\u5165\u53e3\u5c1a\u672a\u63a5\u5165\u53ef\u7528\u7684\u539f\u751f\u529f\u80fd"
		}
		result = append(result, item)
	}
	return result, nil
}
