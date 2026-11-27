package frontend

import (
	"bytes"
	"errors"
	"html/template"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type memberEditorDeviceTemplateData struct {
	MemberProfileDeviceData
	Hidden                          []NativeHiddenField
	Top, Bottom                     template.HTML
	CurrentDisplay, DetectedDisplay template.HTML
	HasDetected                     bool
	SearchLabel                     string
}

func memberEditorDeviceContext(link BookListLink, source MemberProfileEditorView, back string, path string) error {
	if err := memberEditorLink(link, source.PageContext, path); err != nil {
		return err
	}
	if link.URL != "" {
		u, _ := url.Parse(link.URL)
		if u.Query().Get("classid") != source.ClassID || len(u.Query()["backurl"]) != 1 || u.Query().Get("backurl") != back {
			return errors.New("device capability changes actual return context")
		}
	}
	return nil
}

func memberEditorDevicePager(source MemberProfileEditorView, content *BookViewContent, placement string) (template.HTML, error) {
	if content == nil || len(content.HTML) > 64<<10 {
		return "", errors.New("device pager source is missing or oversized")
	}
	fragments, err := html.ParseFragment(strings.NewReader(content.HTML), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", errors.New("device pager markup is malformed")
	}
	data := source.Device
	if data == nil || data.Search.ActionURL != memberEditorPaths[MemberEditorDevice] {
		return "", errors.New("device pager source route is invalid")
	}
	expectedQuery := make(url.Values, len(data.Search.PagerFields))
	for _, field := range data.Search.PagerFields {
		if field.Name == "" {
			return "", errors.New("device pager expected context is incomplete")
		}
		if _, exists := expectedQuery[field.Name]; exists {
			return "", errors.New("device pager expected context repeats a field")
		}
		expectedQuery.Set(field.Name, field.Value)
	}
	if len(expectedQuery) != 12 || !reflect.DeepEqual(expectedQuery, url.Values{
		"action": {expectedQuery.Get("action")}, "totype": {expectedQuery.Get("totype")}, "siteid": {expectedQuery.Get("siteid")}, "classid": {expectedQuery.Get("classid")},
		"key": {expectedQuery.Get("key")}, "backurl": {expectedQuery.Get("backurl")}, "getTotal": {expectedQuery.Get("getTotal")}, "tonamecn": {expectedQuery.Get("tonamecn")},
		"tonameen": {expectedQuery.Get("tonameen")}, "towidthpx": {expectedQuery.Get("towidthpx")}, "toheightpx": {expectedQuery.Get("toheightpx")}, "toosystem": {expectedQuery.Get("toosystem")},
	}) {
		return "", errors.New("device pager expected context is incomplete")
	}
	if placement != "top" && placement != "bottom" {
		return "", errors.New("device pager placement is invalid")
	}
	if data.Search.PagerVersion == "1" {
		return "", errors.New("device WAP1 pager is outside the requested scope")
	}
	total, err := strconv.ParseInt(expectedQuery.Get("getTotal"), 10, 64)
	if err != nil || total < 0 || data.Search.PagerPageSize <= 0 {
		return "", errors.New("device pager numeric context is invalid")
	}
	pageCount := total / data.Search.PagerPageSize
	if total%data.Search.PagerPageSize != 0 {
		pageCount++
	}
	currentPage := data.Search.PagerCurrentPage
	if pageCount == 0 && currentPage != 0 || pageCount > 0 && (currentPage < 1 || currentPage > pageCount) {
		return "", errors.New("device pager current page differs from the reached list")
	}
	var navigationQuery url.Values
	var forms int
	var formQuery url.Values
	var formPage string
	formPages, formSubmits := 0, 0
	desktopJumps := 0
	desktopSpans, desktopLabels, showPages, pgsContainers, pgContainers, btBoxes, bt2Containers := 0, 0, 0, 0, 0, 0, 0
	strongPages := []int64{}
	type pagerAnchor struct {
		page  int64
		kind  string
		class string
		label string
	}
	anchors := []pagerAnchor{}
	checkURL := func(raw string) error {
		u, parseErr := url.Parse(raw)
		if parseErr != nil || u == nil || u.IsAbs() || u.Host != "" || u.Fragment != "" || u.Path != memberEditorPaths[MemberEditorDevice] {
			return errors.New("device pager link leaves the native list")
		}
		q, queryErr := url.ParseQuery(u.RawQuery)
		if queryErr != nil {
			return errors.New("device pager query is malformed")
		}
		if len(q["action"]) != 1 || q.Get("action") != "class" || len(q["totype"]) != 1 || q.Get("totype") != "0" ||
			len(q["siteid"]) != 1 || q.Get("siteid") != source.SiteID || len(q["classid"]) != 1 || q.Get("classid") != source.ClassID ||
			len(q["backurl"]) != 1 || q.Get("backurl") != data.Search.BackURL || len(q["key"]) != 1 {
			return errors.New("device pager link changes original list context")
		}
		// The reference emits page=0 and negative links for an empty WEB list.
		// The service clamps these on the next request; preserve those controls.
		page, pageErr := strconv.ParseInt(q.Get("page"), 10, 64)
		if pageErr != nil || len(q["page"]) != 1 || page < -7 || page > 2147483648 || strconv.FormatInt(page, 10) != q.Get("page") {
			return errors.New("device pager link lacks a valid page")
		}
		q.Del("page")
		if !reflect.DeepEqual(q, expectedQuery) {
			return errors.New("device pager link differs from current filter snapshot")
		}
		navigationQuery = q
		return nil
	}
	var walk func(*html.Node) error
	walk = func(node *html.Node) error {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			switch child.Type {
			case html.TextNode:
				for _, r := range child.Data {
					if !(r >= '0' && r <= '9') && !strings.ContainsRune("-/ ,\u00a0\uff0c\u7b2c\u9875\u5171\u6761\u4e0b\u4e00\u4e0a\u7ffb", r) {
						return errors.New("device pager contains unexpected text")
					}
				}
			case html.ElementNode:
				attrs := make(map[string]string, len(child.Attr))
				for _, attr := range child.Attr {
					if attr.Namespace != "" {
						return errors.New("device pager namespaced attributes are not admitted")
					}
					if _, duplicate := attrs[attr.Key]; duplicate {
						return errors.New("device pager duplicates an attribute")
					}
					attrs[attr.Key] = attr.Val
				}
				switch child.Data {
				case "div":
					parentClass := ""
					for _, attr := range child.Parent.Attr {
						if attr.Key == "class" {
							parentClass = attr.Val
						}
					}
					class := attrs["class"]
					if len(attrs) != 1 || !((class == "showpage" || class == "btBox" || class == "pgs cl") && child.Parent.Parent == nil || class == "bt2" && parentClass == "btBox" || class == "pg" && parentClass == "pgs cl") {
						return errors.New("device pager container differs from source")
					}
					switch class {
					case "showpage":
						showPages++
					case "pgs cl":
						pgsContainers++
					case "pg":
						pgContainers++
					case "btBox":
						btBoxes++
					case "bt2":
						bt2Containers++
					}
				case "br":
					return errors.New("device pager break is not part of the reference versions")
				case "a":
					if (len(attrs) != 1 && !(len(attrs) == 2 && (attrs["class"] == "prev" || attrs["class"] == "nxt"))) || attrs["href"] == "" {
						return errors.New("device pager link is incomplete")
					}
					if err := checkURL(attrs["href"]); err != nil {
						return err
					}
					u, _ := url.Parse(attrs["href"])
					query, _ := url.ParseQuery(u.RawQuery)
					page, _ := strconv.ParseInt(query.Get("page"), 10, 64)
					parentClass := ""
					if child.Parent.Data == "div" && len(child.Parent.Attr) == 1 {
						parentClass = child.Parent.Attr[0].Val
					}
					isDesktop := data.Search.PagerVersion != "1" && data.Search.PagerVersion != "2"
					if placement == "top" || data.Search.PagerVersion == "2" {
						if parentClass != "bt2" || len(attrs) != 1 {
							return errors.New("device WAP2 pager link is outside the original container")
						}
					} else if !isDesktop || parentClass != "pg" {
						return errors.New("device WEB pager link is outside the original container")
					}
					label := ""
					for text := child.FirstChild; text != nil; text = text.NextSibling {
						if text.Type != html.TextNode {
							return errors.New("device pager link label is not plain text")
						}
						label += text.Data
					}
					anchors = append(anchors, pagerAnchor{page: page, kind: "a", class: attrs["class"], label: label})
				case "strong", "label":
					if len(attrs) != 0 || child.Parent.Data != "div" || len(child.Parent.Attr) != 1 || child.Parent.Attr[0].Val != "pg" {
						return errors.New("device desktop pager structure differs from source")
					}
					if child.Data == "strong" {
						page, parseErr := strconv.ParseInt(memberEditorDevicePagerText(child), 10, 64)
						if parseErr != nil {
							return errors.New("device pager current page is invalid")
						}
						strongPages = append(strongPages, page)
						anchors = append(anchors, pagerAnchor{page: page, kind: "strong", label: strconv.FormatInt(page, 10)})
					} else {
						desktopLabels++
					}
				case "span":
					if len(attrs) != 1 || child.Parent.Data != "label" || !strings.HasPrefix(attrs["title"], "\u5171 ") || !strings.HasSuffix(attrs["title"], " \u9875") {
						return errors.New("device pager total label differs from source")
					}
					count := strings.TrimSuffix(strings.TrimPrefix(attrs["title"], "\u5171 "), " \u9875")
					if !memberUserInfoID(count, true) {
						return errors.New("device pager total is invalid")
					}
					if count != strconv.FormatInt(pageCount, 10) || strings.TrimSpace(memberEditorDevicePagerText(child)) != "/ "+count+" 页" {
						return errors.New("device pager count differs from current list")
					}
					desktopSpans++
				case "form":
					forms++
					parentClass := ""
					if child.Parent.Data == "div" && len(child.Parent.Attr) == 1 {
						parentClass = child.Parent.Attr[0].Val
					}
					if forms != 1 || placement != "bottom" || data.Search.PagerVersion != "2" || parentClass != "showpage" || len(attrs) != 3 || attrs["name"] != "go" || attrs["method"] != "get" || attrs["action"] != data.Search.ActionURL {
						return errors.New("device pager form differs from source")
					}
					formQuery = url.Values{}
				case "input":
					if child.FirstChild != nil {
						return errors.New("device pager input has children")
					}
					switch attrs["type"] {
					case "text":
						if attrs["name"] == "custompage" {
							const prefix = "if(event.keyCode==13) {window.location='"
							const suffix = "&page=' + this.value;; doane(event);}"
							handler := attrs["onkeydown"]
							if len(attrs) != 7 || attrs["class"] != "px" || attrs["size"] != "2" || attrs["title"] != "\u8f93\u5165\u9875\u7801\uff0c\u6309\u56de\u8f66\u5feb\u901f\u8df3\u8f6c" || attrs["value"] != strconv.FormatInt(currentPage+1, 10) || child.Parent.Data != "label" || !strings.HasPrefix(handler, prefix) || !strings.HasSuffix(handler, suffix) {
								return errors.New("device pager jump input differs from source")
							}
							jumpURL := strings.TrimSuffix(strings.TrimPrefix(handler, prefix), suffix)
							if err := checkURL(jumpURL + "&page=1"); err != nil {
								return err
							}
							// Rebuild the fixed action from validated fields. Native Enter
							// handling does not depend on the old page's doane global.
							for i := range child.Attr {
								if child.Attr[i].Key == "onkeydown" {
									child.Attr[i].Val = "if(event.keyCode==13){window.location='" + data.Search.ActionURL + "?" + navigationQuery.Encode() + "&page='+encodeURIComponent(this.value);event.preventDefault();return false;}"
								}
							}
							desktopJumps++
							break
						}
						original := len(attrs) == 5 && attrs["style"] == "width:30px" && attrs["data-role"] == "none"
						if (!original && !(len(attrs) == 4 && attrs["size"] == "3")) || attrs["name"] != "page" || attrs["value"] != strconv.FormatInt(currentPage, 10) || child.Parent.Data != "form" {
							return errors.New("device pager page input differs from source")
						}
						formPages++
						formPage = attrs["value"]
					case "hidden":
						if len(attrs) != 3 || attrs["type"] != "hidden" || attrs["name"] == "" || child.Parent.Data != "form" {
							return errors.New("device pager hidden field is incomplete")
						}
						if _, exists := attrs["value"]; !exists {
							return errors.New("device pager hidden field has an unknown attribute")
						}
						value, decodeErr := url.QueryUnescape(attrs["value"])
						if decodeErr != nil {
							return errors.New("device pager hidden field encoding is malformed")
						}
						formQuery.Add(attrs["name"], value)
						for i := range child.Attr {
							if child.Attr[i].Key == "value" {
								child.Attr[i].Val = value
							}
						}
					case "submit":
						original := len(attrs) == 5 && attrs["class"] == "urlbtn" && attrs["data-role"] == "none"
						if (!original && len(attrs) != 3) || attrs["name"] != "go" || attrs["value"] != "\u7ffb\u9875" || child.Parent.Data != "form" {
							return errors.New("device pager submit differs from source")
						}
						formSubmits++
					default:
						return errors.New("device pager input type is not admitted")
					}
				default:
					return errors.New("device pager element is not admitted")
				}
				if err := walk(child); err != nil {
					return err
				}
			case html.CommentNode:
				return errors.New("device pager comments are not admitted")
			default:
				return errors.New("device pager node is not admitted")
			}
		}
		return nil
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	for _, fragment := range fragments {
		root.AppendChild(fragment)
	}
	if err := walk(root); err != nil {
		return "", err
	}
	var expected []pagerAnchor
	if placement == "top" || data.Search.PagerVersion == "2" {
		if pageCount > 1 || placement == "bottom" && pageCount > 0 {
			expected = []pagerAnchor{{page: currentPage + 1, kind: "a", label: "下一页"}, {page: currentPage - 1, kind: "a", label: "上一页"}}
		}
	} else {
		if currentPage > 1 {
			expected = append(expected, pagerAnchor{page: currentPage - 1, kind: "a", class: "prev", label: "  "})
		}
		group := (currentPage+7)/8 - 1
		start := group*8 + 1
		for page := start; page < start+8 && page <= pageCount; page++ {
			if page == currentPage {
				expected = append(expected, pagerAnchor{page: page, kind: "strong", label: strconv.FormatInt(page, 10)})
			} else {
				expected = append(expected, pagerAnchor{page: page, kind: "a", label: strconv.FormatInt(page, 10)})
			}
		}
		expected = append(expected, pagerAnchor{page: currentPage + 1, kind: "a", class: "nxt", label: "下一页"})
	}
	if !slices.Equal(anchors, expected) || len(strongPages) > 1 || len(fragments) == 0 && placement == "bottom" && data.Search.PagerVersion != "2" {
		return "", errors.New("device pager controls differ from the reference page window")
	}
	if placement == "top" && pageCount <= 1 || placement == "bottom" && data.Search.PagerVersion == "2" && pageCount == 0 {
		if len(fragments) != 0 {
			return "", errors.New("device pager should be empty at the reference boundary")
		}
		return "", nil
	}
	if placement == "top" || data.Search.PagerVersion == "2" {
		if showPages != boolInt(placement == "bottom" && pageCount > 0) || btBoxes != 1 || bt2Containers != 1 || pgsContainers != 0 || pgContainers != 0 || desktopJumps != 0 || desktopSpans != 0 || desktopLabels != 0 || forms != boolInt(placement == "bottom" && pageCount > 0) {
			return "", errors.New("device WAP2 pager controls differ from the reference layout")
		}
		if placement == "bottom" && pageCount > 0 {
			want := "第 " + strconv.FormatInt(currentPage, 10) + "/" + strconv.FormatInt(pageCount, 10) + " 页，共 " + strconv.FormatInt(total, 10) + " 条"
			for _, fragment := range fragments {
				if fragment.Type == html.ElementNode && fragment.Data == "div" && len(fragment.Attr) == 1 && fragment.Attr[0].Val == "showpage" && strings.TrimSpace(memberEditorDevicePagerText(fragment)) == want {
					want = ""
					break
				}
			}
			if want != "" {
				return "", errors.New("device WAP2 summary differs from the reached page")
			}
		}
	} else if pgsContainers != 1 || pgContainers != 1 || showPages != 0 || btBoxes != 0 || bt2Containers != 0 || desktopJumps != 1 || desktopSpans != 1 || desktopLabels != 1 || forms != 0 || len(strongPages) != 1 || strongPages[0] != currentPage {
		return "", errors.New("device WEB pager controls differ from the reference layout")
	}
	if placement == "bottom" && data.Search.PagerVersion == "2" && pageCount > 0 {
		if formPages != 1 || formSubmits != 1 || navigationQuery == nil || !reflect.DeepEqual(formQuery, expectedQuery) || formPage != strconv.FormatInt(currentPage, 10) {
			return "", errors.New("device pager form fields differ from original list context")
		}
	} else if forms != 0 || formPages != 0 || formSubmits != 0 || desktopJumps != boolInt(placement == "bottom" && data.Search.PagerVersion != "2") {
		return "", errors.New("device pager contains an unexpected jump control")
	}
	var output bytes.Buffer
	for child := root.FirstChild; child != nil; child = child.NextSibling {
		if err := html.Render(&output, child); err != nil {
			return "", err
		}
	}
	return template.HTML(output.String()), nil
}

func memberEditorDevicePagerText(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Data
	}
	var out strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		out.WriteString(memberEditorDevicePagerText(child))
	}
	return out.String()
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func memberEditorPrepareDevice(source MemberProfileEditorView) (*memberEditorDeviceTemplateData, error) {
	if source.Device == nil {
		return nil, errors.New("device listing lacks actual data")
	}
	v := *source.Device
	if err := profileViewText(v.Current, v.Detected, v.Search.Key, v.ErrorText); err != nil {
		return nil, err
	}
	if v.Type != "0" && v.Type != "1" && v.Type != "2" && v.Type != "3" && v.Type != "4" {
		return nil, errors.New("device grouping is unknown")
	}
	back := v.Search.BackURL
	if err := profileViewBackURL(back, source.PageContext, 0); err != nil {
		return nil, err
	}
	if v.Search.ActionURL != memberEditorPaths[MemberEditorDevice] {
		return nil, errors.New("device search submits outside native page")
	}
	hidden, err := memberEditorHidden(v.Search.HiddenFields, source.PageContext, map[string]string{"action": "class", "totype": "0", "backurl": back}, []string{"action", "siteid", "classid", "totype", "backurl", "sid"}, false)
	if err != nil {
		return nil, err
	}
	if v.Unset.Key != "unset" || v.Add.Key != "add" || v.Return.Key != "source" || v.Home.Key != "home" {
		return nil, errors.New("device original operation purposes differ")
	}
	if v.Unset.URL == "" || v.Add.URL == "" {
		return nil, errors.New("device original unset or add operation is not routed")
	}
	if err := memberEditorDeviceContext(v.Unset, source, back, "/wapstyle/mobileua_view.html"); err != nil {
		return nil, err
	}
	u, _ := url.Parse(v.Unset.URL)
	if u.Query().Get("id") != "0" || u.Query().Get("action") != "OK" {
		return nil, errors.New("device unset capability selects a different operation")
	}
	if err := memberEditorDeviceContext(v.Add, source, back, "/wapstyle/mobileua_add.html"); err != nil {
		return nil, err
	}
	if v.Return.URL == "" || v.Return.URL != back || v.Home.URL == "" {
		return nil, errors.New("device original return capabilities are missing")
	}
	returnURL, _ := url.Parse(back)
	if err := memberEditorLink(v.Return, source.PageContext, returnURL.Path); err != nil {
		return nil, err
	}
	if err := memberEditorLink(v.Home, source.PageContext, "/wapindex.html"); err != nil {
		return nil, err
	}
	if len(v.Tabs) != 5 {
		return nil, errors.New("device listing omits original tab")
	}
	labels := []string{"\u5feb\u901f", "\u5e73\u53f0", "\u54c1\u724c", "\u5c4f\u5e55", "\u5217\u8868"}
	types := []string{"4", "3", "1", "2", "0"}
	v.Tabs = append([]MemberProfileDeviceTab(nil), v.Tabs...)
	for i := range v.Tabs {
		tab := &v.Tabs[i]
		if tab.Type != types[i] || tab.Link.Key != "type-"+types[i] || tab.Link.URL == "" {
			return nil, errors.New("device original tab order or capability differs")
		}
		if err := memberEditorDeviceContext(tab.Link, source, back, memberEditorPaths[MemberEditorDevice]); err != nil {
			return nil, err
		}
		u, _ := url.Parse(tab.Link.URL)
		if u.Query().Get("totype") != tab.Type {
			return nil, errors.New("device tab changes actual grouping")
		}
		tab.Link.Label = labels[i]
	}
	v.Unset.Label = "\u4e0d\u8bbe\u7f6e\u673a\u578b"
	v.Add.Label = "\u6ca1\u6709\u641c\u7d22?\u6211\u6765\u6dfb\u52a0"
	v.Return.Label = "\u8fd4\u56de\u6e90\u6765\u9875"
	v.Home.Label = "\u8fd4\u56de\u9996\u9875"
	data := &memberEditorDeviceTemplateData{MemberProfileDeviceData: v, Hidden: hidden, SearchLabel: "\u641c\u7d22"}
	data.CurrentDisplay, err = profileViewValue(MemberProfileViewValue{Text: v.Current, Content: v.CurrentContent})
	if err != nil {
		return nil, err
	}
	data.DetectedDisplay, err = profileViewValue(MemberProfileViewValue{Text: v.Detected, Content: v.DetectedContent})
	if err != nil {
		return nil, err
	}
	data.HasDetected = v.Detected != "" || v.DetectedContent != nil
	if source.Lang != "0" && source.Lang != "1" {
		data.SearchLabel = "Search"
	}
	if source.Variant == MemberProfileViewText {
		data.Add.Label = "\u6211\u6765\u6dfb\u52a0\u5427"
	}
	if v.Type == "0" {
		if v.TopPager == nil || v.BottomPager == nil {
			return nil, errors.New("device list lacks actual pager projections")
		}
		data.Top, err = memberEditorDevicePager(source, v.TopPager, "top")
		if err != nil {
			return nil, err
		}
		data.Bottom, err = memberEditorDevicePager(source, v.BottomPager, "bottom")
		if err != nil {
			return nil, err
		}
	} else if v.TopPager != nil || v.BottomPager != nil {
		return nil, errors.New("device non-list variant carries a pager")
	}
	if v.Type == "4" {
		if len(v.Rows) != 0 || v.NoRecords {
			return nil, errors.New("device quick mode mixes listing projection")
		}
		if len(v.FastGroups) != 5 || len(v.OtherBrands) != 2 || len(v.OtherBrands[0]) != 4 || len(v.OtherBrands[1]) != 4 || v.MoreBrands == nil {
			return nil, errors.New("device quick mode omits original brand blocks")
		}
		main := []string{"\u8bfa\u57fa\u4e9a", "\u7d22\u7231", "\u6469\u6258\u7f57\u62c9", "\u591a\u666e\u8fbe", "\u4e09\u661f"}
		for i, group := range v.FastGroups {
			if group.Brand.Label != main[i] || group.Brand.URL == "" {
				return nil, errors.New("device quick brands differ from original order")
			}
			if err := memberEditorDeviceContext(group.Brand, source, back, memberEditorPaths[MemberEditorDevice]); err != nil {
				return nil, err
			}
			for _, model := range group.Models {
				if model.URL == "" {
					return nil, errors.New("device quick model capability is missing")
				}
				if err := memberEditorDeviceContext(model, source, back, "/wapstyle/mobileua_view.html"); err != nil {
					return nil, err
				}
			}
		}
		other := [][]string{{"OPPO", "HTC", "\u897f\u95e8\u5b50", "\u91d1\u7acb"}, {"\u5929\u8bed", "\u590f\u65b0", "\u590f\u666e", "\u8054\u60f3"}}
		for i, row := range v.OtherBrands {
			for j, brand := range row {
				if brand.Label != other[i][j] || brand.URL == "" {
					return nil, errors.New("device other brands differ from original order")
				}
				if err := memberEditorDeviceContext(brand, source, back, memberEditorPaths[MemberEditorDevice]); err != nil {
					return nil, err
				}
			}
		}
		if v.MoreBrands.URL == "" {
			return nil, errors.New("device more-brands capability missing")
		}
		if err := memberEditorDeviceContext(*v.MoreBrands, source, back, memberEditorPaths[MemberEditorDevice]); err != nil {
			return nil, err
		}
	} else {
		if len(v.FastGroups) != 0 || len(v.OtherBrands) != 0 || v.MoreBrands != nil || v.NoRecords && len(v.Rows) != 0 {
			return nil, errors.New("device grouping mixes quick/empty projection")
		}
		seen := map[string]bool{}
		for _, row := range v.Rows {
			if row.Link.URL == "" || seen[row.Link.Key] {
				return nil, errors.New("device row capability missing or duplicated")
			}
			seen[row.Link.Key] = true
			path := memberEditorPaths[MemberEditorDevice]
			if v.Type == "0" {
				path = "/wapstyle/mobileua_view.html"
			}
			if err := memberEditorDeviceContext(row.Link, source, back, path); err != nil {
				return nil, err
			}
			if row.Heading != "" && (v.Type != "2" || row.Heading != "\u3010\u7ad6\u5c4f\u5206\u8fa8\u7387\u9009\u62e9\u3011" && row.Heading != "\u3010\u6a2a\u5c4f\u5206\u8fa8\u7387\u9009\u62e9\u3011") {
				return nil, errors.New("device grouping heading differs from original")
			}
			if v.Type == "0" {
				u, _ := url.Parse(row.Link.URL)
				id, err := strconv.ParseInt(u.Query().Get("id"), 10, 64)
				if err != nil || id < 1 || row.Index < 1 {
					return nil, errors.New("device list identity or numbering invalid")
				}
			}
		}
	}
	return data, nil
}
