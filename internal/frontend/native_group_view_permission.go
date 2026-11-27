package frontend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func groupViewPermissionText(values ...string) bool {
	for _, value := range values {
		if !utf8.ValidString(value) || len(value) > 16384 {
			return false
		}
		for _, r := range value {
			if unicode.IsControl(r) && r != '\n' && r != '\t' {
				return false
			}
		}
	}
	return true
}

func groupViewPermissionNumber(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	if value[0] == '-' {
		value = value[1:]
	}
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func groupViewPermissionPrivateQuery(name string) bool {
	switch strings.ToLower(name) {
	case "sid", "csrf", "csrftoken", "token", "password", "passwd", "changepw", "logpass", "session", "sessionid":
		return true
	}
	return false
}

func groupViewPermissionURL(raw, wantPath, siteID string, want url.Values) error {
	if !groupViewPermissionText(raw) || layoutURLHasLegacyTarget(raw) {
		return errors.New("group view requires a native URL")
	}
	if _, err := NativePageURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || path.Clean(u.Path) != u.Path || wantPath != "" && u.Path != wantPath {
		return errors.New("group view URL has a different native role")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	for key, values := range q {
		if groupViewPermissionPrivateQuery(key) {
			return errors.New("group view native navigation contains credentials")
		}
		if strings.EqualFold(key, "siteid") {
			for _, value := range values {
				if key != "siteid" || value != siteID {
					return errors.New("group view navigation changed site")
				}
			}
		}
	}
	// The effective modern current URL can retain query multiplicity. Only
	// source-defined row/return roles require an exact scalar query shape.
	if want == nil {
		return nil
	}
	if len(q) != len(want) {
		return errors.New("group view navigation changed original query fields")
	}
	for key, values := range want {
		actual := q[key]
		if len(values) != 1 || len(actual) != 1 || actual[0] != values[0] {
			return fmt.Errorf("group view navigation changed original field: %s", key)
		}
	}
	return nil
}

func groupViewPermissionOrdered(content *MyFileDisplayContent) error {
	if content == nil || len(content.Parts) > 128 {
		return errors.New("group view original formatted content is unresolved")
	}
	for _, part := range content.Parts {
		if part.Image == nil {
			if !groupViewPermissionText(part.Text) {
				return errors.New("invalid group view text")
			}
			continue
		}
		image := part.Image
		if part.Text != "" || !groupViewPermissionText(image.URL, image.Alt) || !myFileImageURL(image.URL) || layoutURLHasLegacyTarget(image.URL) {
			return errors.New("invalid group view formatted image")
		}
		u, err := url.Parse(image.URL)
		if err != nil || u.RawPath != "" || u.Fragment != "" || path.Clean(u.Path) != u.Path {
			return errors.New("invalid group view image path")
		}
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			return err
		}
		for name, values := range q {
			if len(values) != 1 || groupViewPermissionPrivateQuery(name) || strings.EqualFold(name, "backurl") || strings.EqualFold(name, "return") {
				return errors.New("group view image contains private navigation")
			}
		}
	}
	return nil
}

func groupViewPermissionFragment(content *HomepageContent, page PageContext) (template.HTML, error) {
	if content == nil {
		return "", nil
	}
	for _, items := range content.Lists {
		for _, item := range items {
			if item.PendingReason != "" || item.ExternalURL != "" {
				return "", errors.New("group view original controls cannot be placeholders or external links")
			}
		}
	}
	body, err := renderHomepageContent(content, page)
	if err != nil {
		return "", err
	}
	nodes, err := html.ParseFragment(strings.NewReader(string(body)), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", err
	}
	var visit func(*html.Node) error
	visit = func(n *html.Node) error {
		if n.Type == html.ElementNode {
			if nodeAttr(n, "aria-disabled") == "true" {
				return errors.New("group view original content contains a pending control")
			}
			for _, attr := range n.Attr {
				if attr.Key == "href" || attr.Key == "action" {
					if err := groupViewPermissionURL(attr.Val, "", page.SiteID, nil); err != nil {
						return err
					}
				}
				if attr.Key == "name" && groupViewPermissionPrivateQuery(attr.Val) {
					return errors.New("group view content contains a private field")
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	for _, node := range nodes {
		if err := visit(node); err != nil {
			return "", err
		}
	}
	return body, nil
}

func ValidateGroupViewPermissionView(v GroupViewPermissionView) error {
	if _, err := newPageLayout(v.PageContext, groupViewPermissionTitle(v.Lang)); err != nil {
		return err
	}
	if (v.SourceVersion != "1" && v.SourceVersion != "2" && v.SourceVersion != "3") || !v.OriginalDisplayConfirmed || !groupViewPermissionNumber(v.SiteID) || !groupViewPermissionText(v.Message) {
		return errors.New("group view original context is unconfirmed")
	}
	if v.Outcome == GroupViewPermissionDenied {
		if strings.TrimSpace(v.Message) == "" || v.List != nil || v.Error != nil || v.CustomLayout != nil {
			return errors.New("group view denial requires only its real public message")
		}
		return nil
	}
	if v.Outcome != GroupViewPermissionReady || v.Message != "" || v.List == nil {
		return errors.New("group view display outcome is inconsistent")
	}
	list := v.List
	if !groupViewPermissionText(list.CurrentToID, list.CurrentToIDNameRaw, v.ClassID) || !groupViewPermissionNumber(v.ClassID) || len(list.Definitions) > 100000 || len(list.Rows) > 100000 {
		return errors.New("invalid group view original list shape")
	}
	if (list.Definitions == nil) != list.DefinitionsNull || (list.Rows == nil) != list.RowsNull {
		return errors.New("group view null and empty lists were conflated")
	}
	if v.SourceVersion == "1" {
		if v.CustomLayout != nil || list.Search.Method != http.MethodGet || !list.VersionSwitchConfirmed {
			return errors.New("group view TEXT requires its original GET and resolved GetVS")
		}
	} else {
		if list.Search.Method != http.MethodPost || list.VersionSwitch != nil || list.VersionSwitchConfirmed {
			return errors.New("group view modern search must remain POST without TEXT GetVS")
		}
		if err := groupViewPermissionOrdered(list.Subtitle); err != nil {
			return err
		}
	}
	if list.CurrentToID != "0" {
		if err := groupViewPermissionOrdered(list.CurrentIdentity); err != nil {
			return err
		}
	}
	for _, definition := range list.Definitions {
		if !groupViewPermissionNumber(definition.ID) || !groupViewPermissionText(definition.RawName) {
			return errors.New("invalid group view original definition")
		}
	}
	if err := groupViewPermissionURL(list.Search.ActionURL, GroupViewPermissionPath, v.SiteID, nil); err != nil {
		return err
	}
	action, count := "class", 3
	if v.SourceVersion == "2" || v.SourceVersion == "3" {
		action, count = "search", 4
	}
	fields := list.Search.HiddenFields
	if len(fields) != count {
		return errors.New("group view search original hidden fields are missing or expanded")
	}
	want := []NativeHiddenField{{Name: "action", Value: action}, {Name: "siteid", Value: v.SiteID}, {Name: "classid", Value: v.ClassID}}
	for i := range want {
		if fields[i] != want[i] {
			return errors.New("group view hidden field value or original order changed")
		}
	}
	if count == 4 && (fields[3].Name != "csrf" || strings.TrimSpace(fields[3].Value) == "" || !groupViewPermissionText(fields[3].Value)) {
		return errors.New("group view POST requires producer-owned native CSRF")
	}
	for _, row := range list.Rows {
		if !groupViewPermissionNumber(row.IndexText) || !groupViewPermissionNumber(row.ClassID) {
			return errors.New("group view original row number is unresolved")
		}
		if err := groupViewPermissionOrdered(row.Name); err != nil {
			return err
		}
		if err := groupViewPermissionURL(row.URL, "/wapindex.html", v.SiteID, url.Values{"siteid": {v.SiteID}, "classid": {row.ClassID}}); err != nil {
			return err
		}
	}
	if err := groupViewPermissionURL(list.UpURL, "/bbs/togroupinfo.html", v.SiteID, url.Values{"siteid": {v.SiteID}}); err != nil {
		return err
	}
	if err := groupViewPermissionURL(list.HomeURL, "/wapindex.html", v.SiteID, url.Values{"siteid": {v.SiteID}, "classid": {"0"}}); err != nil {
		return err
	}
	for _, content := range []*HomepageContent{list.LinkTOP, list.LinkURL, list.VersionSwitch} {
		if _, err := groupViewPermissionFragment(content, v.PageContext); err != nil {
			return err
		}
	}
	// Custom source Response.End occurs before ERROR is even evaluated.
	if v.CustomLayout == nil {
		if _, err := groupViewPermissionFragment(v.Error, v.PageContext); err != nil {
			return err
		}
	}
	return nil
}

func groupViewPermissionTitle(lang string) string {
	switch lang {
	case "0":
		return "\u5141\u8bb8\u8bbf\u95ee\u680f\u76ee"
	case "1":
		return "\u6587\u7ae0\u5167\u5bb9\u5ba1\u6838"
	}
	return "Check Content of the bbs"
}

type groupViewPermissionOption struct {
	ID, Label string
	Selected  bool
}
type groupViewPermissionRenderedRow struct {
	GroupViewPermissionRow
	Class string
}
type groupViewPermissionRenderData struct {
	GroupViewPermissionView
	Layout                                                 pageLayout
	Options                                                []groupViewPermissionOption
	RenderedRows                                           []groupViewPermissionRenderedRow
	LinkTOPHTML, LinkURLHTML, VersionSwitchHTML, ErrorHTML template.HTML
	SearchLabel                                            string
}

func groupViewPermissionOptionLabel(id, raw string) string {
	parts := strings.Split("/"+raw, "/")
	return id + "_" + parts[len(parts)-1]
}

var groupViewPermissionTemplate = template.Must(template.New("group_view_permission.html").ParseFS(files, "templates/layout.html", "templates/group_view_permission.html"))

func groupViewPermissionResponseEndTemplate(base *template.Template) (*template.Template, error) {
	clone, err := base.Clone()
	if err != nil {
		return nil, err
	}
	// Preserve the native validator's footer slot without executing the
	// source showDown that is unreachable after custom Response.End.
	return clone.Parse(`{{define "native-footer"}}<div class="kl-native-footer kl-native-footer--reference" data-native-slot="footer" data-original-response-end="true"></div>{{end}}`)
}

func RenderGroupViewPermissionPage(w io.Writer, view GroupViewPermissionView) error {
	v := view
	v.PageContext = ClonePageContext(view.PageContext)
	v.Error = CloneHomepageContent(view.Error)
	if view.CustomLayout != nil {
		copy := *view.CustomLayout
		v.CustomLayout = &copy
	}
	if view.List != nil {
		copy := *view.List
		copy.Subtitle = CloneMyFileDisplayContent(copy.Subtitle)
		copy.CurrentIdentity = CloneMyFileDisplayContent(copy.CurrentIdentity)
		if view.List.Definitions != nil {
			copy.Definitions = append([]GroupViewPermissionDefinition{}, view.List.Definitions...)
		}
		if view.List.Rows != nil {
			copy.Rows = append([]GroupViewPermissionRow{}, view.List.Rows...)
		}
		for i := range copy.Rows {
			copy.Rows[i].Name = CloneMyFileDisplayContent(copy.Rows[i].Name)
		}
		copy.Search.HiddenFields = append([]NativeHiddenField(nil), view.List.Search.HiddenFields...)
		copy.LinkTOP, copy.LinkURL, copy.VersionSwitch = CloneHomepageContent(copy.LinkTOP), CloneHomepageContent(copy.LinkURL), CloneHomepageContent(copy.VersionSwitch)
		v.List = &copy
	}
	if err := ValidateGroupViewPermissionView(v); err != nil {
		return err
	}
	layout, err := newPageLayout(v.PageContext, groupViewPermissionTitle(v.Lang))
	if err != nil {
		return err
	}
	d := groupViewPermissionRenderData{GroupViewPermissionView: v, Layout: layout, SearchLabel: "Search"}
	if v.Lang == "0" || v.Lang == "1" {
		d.SearchLabel = "\u641c\u7d22"
	}
	if list := v.List; list != nil {
		selected := false
		if v.SourceVersion == "2" || v.SourceVersion == "3" {
			d.Options = append(d.Options, groupViewPermissionOption{ID: list.CurrentToID, Label: groupViewPermissionOptionLabel(list.CurrentToID, list.CurrentToIDNameRaw)})
		}
		for _, definition := range list.Definitions {
			choose := v.SourceVersion == "1" && !selected && definition.ID == list.CurrentToID
			if choose {
				selected = true
			}
			d.Options = append(d.Options, groupViewPermissionOption{ID: definition.ID, Label: groupViewPermissionOptionLabel(definition.ID, definition.RawName), Selected: choose})
		}
		if list.DefinitionsNull {
			d.Options = append(d.Options, groupViewPermissionOption{Label: "\u8fd8\u6ca1\u6709\u5efa\u5206\u7c7b", Selected: v.SourceVersion == "1" && list.CurrentToID == ""})
		}
		d.Options = append(d.Options, groupViewPermissionOption{ID: "0", Label: "0_\u6240\u6709\u8eab\u4efd(\u9664\u666e\u901a)", Selected: v.SourceVersion == "1" && !selected && list.CurrentToID == "0"})
		for i, row := range list.Rows {
			class := "line1"
			if i%2 != 0 {
				class = "line2"
			}
			d.RenderedRows = append(d.RenderedRows, groupViewPermissionRenderedRow{GroupViewPermissionRow: row, Class: class})
		}
		d.LinkTOPHTML, err = groupViewPermissionFragment(list.LinkTOP, v.PageContext)
		if err != nil {
			return err
		}
		d.LinkURLHTML, err = groupViewPermissionFragment(list.LinkURL, v.PageContext)
		if err != nil {
			return err
		}
		d.VersionSwitchHTML, err = groupViewPermissionFragment(list.VersionSwitch, v.PageContext)
		if err != nil {
			return err
		}
	}
	if v.CustomLayout == nil {
		d.ErrorHTML, err = groupViewPermissionFragment(v.Error, v.PageContext)
		if err != nil {
			return err
		}
	}
	base := groupViewPermissionTemplate
	if v.CustomLayout != nil {
		base, err = groupViewPermissionResponseEndTemplate(base)
		if err != nil {
			return err
		}
	}
	return renderNativeLayout(w, base, "group_view_permission.html", v.CustomLayout, nativeLayoutData{Layout: layout, Page: d})
}

func RenderGroupViewPermissionHTML(ctx context.Context, view GroupViewPermissionView) ([]byte, error) {
	if ctx == nil {
		return nil, errors.New("group view render context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var body bytes.Buffer
	if err := RenderGroupViewPermissionPage(&body, view); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return body.Bytes(), nil
}
