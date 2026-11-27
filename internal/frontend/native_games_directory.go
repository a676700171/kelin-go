package frontend

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"
)

var nativeGamesDirectoryTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/games_directory.html"))

type nativeGamesDirectoryDefinition struct {
	key, image, rowClass, path, label, description string
	extraPaths, extraLabels                        []string
	linkSuffix, countLabel, countSuffix            string
	amountLabel, amountSuffix                      string
}

// Keep source ordering, spelling, striping, punctuation and measurement suffixes.
var nativeGamesDirectoryDefinitions = []nativeGamesDirectoryDefinition{
	{"waBao", "/games/waBao/wabao.gif", "line1", "/games/waBao/index.html", "\u6316\u5b9d\u7adf\u731c", "", []string{"/games/waBao/book_list.html"}, []string{"\u5386\u53f2\u5f00\u5956"}, "", "\u4eca\u65e5\u4e0b\u6ce8\u603b\u6570:", "\u6b21 ", "\u4eca\u65e5\u4e0b\u6ce8\u603b\u91cf:", ""},
	{"happyTen", "/games/happyTen/10.gif", "line2", "/games/happyTen/index.html", "\u5feb\u4e50\u5341\u5206", "", []string{"/games/happyTen/book_list.html"}, []string{"\u5386\u53f2\u5f00\u5956"}, "", "\u4eca\u65e5\u4e0b\u6ce8\u603b\u6570:", "\u6b21 ", "\u4eca\u65e5\u4e0b\u6ce8\u603b\u91cf:", ""},
	{"stone", "/games/stone/st.gif", "line2", "/games/stone/index.html", "\u75af\u72c2\u77f3\u5934", "", []string{"/games/stone/add.html"}, []string{"\u516c\u5f00\u53eb\u677f"}, "", "\u4eca\u65e5\u75af\u72c2\u603b\u6570:", "\u6b21 ", "\u4eca\u65e5\u77f3\u5934\u603b\u91cf:", ""},
	{"touzi", "/games/touzi/sz.gif", "line1", "/games/touzi/index.html", "\u6fc0\u60c5\u9ab0\u5b50", "", []string{"/games/touzi/book_list.html"}, []string{"\u6fc0\u60c5\u7684\u5c81\u6708"}, "", "\u4eca\u65e5\u63b7\u9ab0\u603b\u6b21\u6570:", "\u6b21 ", "\u4eca\u65e5\u63b7\u9ab0\u603b\u91d1\u989d:", " "},
	{"apple", "/games/apple/apple.gif", "line2", "/games/apple/index.html", "\u82f9\u679c\u673a", "", []string{"/games/apple/info.html"}, []string{"\u73a9\u6cd5"}, " ", "\u4eca\u65e5\u6295\u6ce8\u603b\u6b21\u6570:", "\u6b21 ", "\u4eca\u65e5\u6295\u6ce8\u603b\u91d1\u989d:", "  "},
	{"quankun", "/games/quankun/qkb.gif", "line1", "/games/quankun/index.html", "\u4e7e\u5764\u5b9d", "", []string{"/games/quankun/info.html"}, []string{"\u89c4\u5219"}, "", "\u4eca\u65e5\u538b\u6ce8\u603b\u6b21\u6570:", " \u6b21 ", "\u4eca\u65e5\u538b\u6ce8\u603b\u91d1\u989d:", "  "},
	{"chuiniu", "/games/chuiNiu/dh.gif", "line2", "/games/chuiniu/index.html", "\u75af\u72c2\u5439\u725b", "", []string{"/games/chuiniu/add.html"}, []string{"\u653e\u72e0\u8bdd"}, " ", "\u4eca\u65e5\u4f20\u64ad\u5927\u8bdd\u603b\u6570:", " \u6b21 ", "\u4eca\u65e5\u4f20\u64ad\u5927\u8bdd\u91d1\u989d:", "  "},
	{"war", "/games/war/jt.gif", "line1", "/games/war/index.html", "\u63a0\u593a\u519b\u56e2", "", []string{"/games/war/info.html", "/games/rank/book_list.html"}, []string{"\u5175\u6cd5", "\u7cbe\u82f1"}, " ", "\u4eca\u65e5\u5c06\u519b\u603b\u51fa\u5f81:", " \u6b21 ", "\u4eca\u65e5\u5c06\u519b\u603b\u7f34\u83b7:", "  "},
	{"lucky28", "/games/lucky28/luck28.gif", "line2", "/games/lucky28/index.html", "\u5e78\u8fd028\uff01", "\u770b\u770b\u4eca\u5929\u8c01\u662f\u5e78\u8fd0\u5927\u8d62\u5bb6\uff01 ", nil, nil, " ", "\u4eca\u65e5\u6295\u6ce8\u603b\u6b21\u6570:", " \u6b21 ", "\u4eca\u65e5\u6295\u6ce8\u603b\u91d1\u989d:", " "},
	{"shoot", "/games/shoot/ball.gif", "line1", "/games/shoot/index.html", "\u75af\u72c2\u5c04\u95e8", "\u8d85\u7ea7\u523a\u6fc0\u7684\u75af\u72c2\u5c04\u95e8\uff0c\u8ba9\u60a8\u4f53\u4f1a\u8db3\u7403\u7684\u4e50\u8da3\uff0c\u8d5a\u5e01\u591a\u591a\uff01 ", nil, nil, " ", "\u4eca\u65e5\u75af\u72c2\u5c04\u95e8\u603b\u6b21\u6570:", " \u6b21 ", "\u4eca\u65e5\u75af\u72c2\u5c04\u95e8\u603b\u91d1\u989d:", "  "},
	{"horse", "/games/horse/2.gif", "line2", "/games/horse/index.html", "\u8d5b\u9a6c\u573a", "\u75af\u72c2\u523a\u6fc0\uff0c\u723d\uff0c\u8d5a\u5e01\u591a\u591a\uff01 ", nil, nil, "", "\u4eca\u65e5\u6295\u6ce8\u603b\u6b21\u6570:", " \u6b21 ", "\u4eca\u65e5\u6295\u6ce8\u603b\u91d1\u989d:", " "},
	{"egg", "/games/egg/egg.gif", "line1", "/games/egg/index.html", "\u7838\u91d1\u86cb", "\u9ad8\u8d54\u7387\uff0c\u5feb\u901f\u81f4\u5bcc\u7684\u597d\u9014\u5f84\uff01", nil, nil, " ", "\u4eca\u65e5\u73a9\u5bb6\u603b\u6b21\u6570:", " \u6b21 ", "\u4eca\u65e5\u7838\u91d1\u603b\u91d1\u989d:", " "},
	{"clan", "/NetImages/jz.gif", "line2", "/clan/main.html", "\u5bb6\u65cf\u4e89\u9738", "\u4e0d\u540c\u5bb6\u65cf\u4e4b\u95f4\u4e89\u9738\uff0c\u53ef\u8ba9\u81ea\u5df1\u7684\u5bb6\u65cf\u96c4\u8d77\u6765\u3002", nil, nil, " ", "", "", "", ""},
}

type nativeGamesDirectoryDisplayLink struct {
	NativeGamesDirectoryLink
	Label string
}

type nativeGamesDirectoryDisplayRow struct {
	NativeGamesDirectoryRow
	RowClass, Description, LinkSuffix, CountLabel, CountSuffix, AmountLabel, AmountSuffix string
	PrimaryDisplay                                                                        nativeGamesDirectoryDisplayLink
	ExtraDisplay                                                                          []nativeGamesDirectoryDisplayLink
	HasMetrics, DescriptionBreak                                                          bool
}

type nativeGamesDirectoryTemplateData struct {
	NativeGamesDirectoryView
	Layout                                                       pageLayout
	Ready                                                        bool
	DisplayRows                                                  []nativeGamesDirectoryDisplayRow
	IntroduceHTML, AdTopHTML, AdDownHTML, DownTipHTML, ErrorHTML template.HTML
	ConvertedBodyHTML                                            template.HTML
	ParentDisplay, HomeDisplay                                   nativeGamesDirectoryDisplayLink
}

func nativeGamesDirectoryText(value string, required bool, limit int) bool {
	if !utf8.ValidString(value) || len(value) > limit || required && strings.TrimSpace(value) == "" {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func nativeGamesDirectoryID(value string, zero bool) bool {
	if value == "" || len(value) > 20 || len(value) > 1 && value[0] == '0' || !zero && value == "0" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func nativeGamesDirectoryMetric(value string) bool {
	// SQL/display semantics belong to the backend. Empty, negative and formatted
	// source results are text, not frontend arithmetic or a missing-data signal.
	return nativeGamesDirectoryText(value, false, 4096)
}

func nativeGamesDirectoryAsset(value, expected string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "" && u.Host == "" && u.User == nil && u.Opaque == "" &&
		u.RawPath == "" && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" &&
		strings.EqualFold(value, expected) && strings.HasPrefix(value, "/") &&
		!strings.HasPrefix(value, "//") && !strings.ContainsAny(value, "%\\\r\n\t?#")
}

func nativeGamesDirectoryLink(link NativeGamesDirectoryLink, path string, expected url.Values) error {
	if link.URL == "" {
		if link.Registered || !nativeGamesDirectoryText(link.PendingReason, true, 1024) {
			return errors.New("unavailable game control needs an explicit backend reason")
		}
		return nil
	}
	if !link.Registered || link.PendingReason != "" {
		return errors.New("game control must have a confirmed real native handler")
	}
	if _, err := NativePageURL(link.URL); err != nil {
		return err
	}
	u, err := url.Parse(link.URL)
	if err != nil || u.Path != path || u.RawPath != "" || u.Fragment != "" || !nativeGamesDirectoryText(link.URL, true, 4096) {
		return errors.New("game control has an unexpected native path")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != len(expected) {
		return errors.New("game control has invalid query fields")
	}
	for key, want := range expected {
		got, ok := query[key]
		if !ok || len(got) != 1 || len(want) != 1 || got[0] != want[0] {
			return fmt.Errorf("game control query differs from real context: %s", key)
		}
	}
	return nil
}

func nativeGamesDirectoryQuery(view NativeGamesDirectoryView) url.Values {
	return url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}}
}

func ValidateNativeGamesDirectoryView(view NativeGamesDirectoryView) error {
	if _, err := newPageLayout(view.PageContext, view.ClassName); err != nil {
		return err
	}
	if !nativeGamesDirectoryID(view.SiteID, false) || !nativeGamesDirectoryText(view.Message, false, 4096) {
		return errors.New("games directory site or message is invalid")
	}
	switch view.Outcome {
	case NativeGamesDirectoryReady:
		if view.Message != "" || (view.SourceVersion != "2" && view.SourceVersion != "3" && view.SourceVersion != "4") || !nativeGamesDirectoryText(view.ClassName, true, 1024) ||
			!nativeGamesDirectoryID(view.ClassID, true) || !nativeGamesDirectoryID(view.ParentClassID, true) ||
			!nativeGamesDirectoryID(view.UserID, true) || !nativeGamesDirectoryText(view.MoneyName, true, 256) ||
			!view.ClassConfirmed || !view.IdentityConfirmed || !view.MetricsConfirmed || !view.ResourcesConfirmed || !view.ManagerConfirmed {
			return errors.New("games directory requires confirmed original HTML context")
		}
		if view.Navigation == nil || !nativeGamesDirectoryText(view.SID, false, 256) {
			return errors.New("games directory identity is not confirmed")
		}
	case NativeGamesDirectoryDenied, NativeGamesDirectoryPending:
		if !nativeGamesDirectoryText(view.Message, true, 4096) || view.SID != "" || view.Navigation != nil && view.Navigation.State != NativeAccountGuest {
			return errors.New("games directory non-ready response has invalid admission state")
		}
		empty := view
		empty.PageContext, empty.Outcome, empty.Message, empty.OriginalError = PageContext{}, "", "", nil
		if !reflect.DeepEqual(empty, NativeGamesDirectoryView{}) {
			return errors.New("games directory non-ready response must not carry ready data")
		}
		if view.OriginalError != nil {
			_, err := renderHomepageContent(view.OriginalError, view.PageContext)
			return err
		}
		return nil
	default:
		return errors.New("games directory actual outcome is required")
	}
	if view.LogoURL != "" || view.LogoSourcePath != "" {
		expected := "/" + strings.TrimPrefix(view.LogoSourcePath, "/")
		if view.LogoSourcePath == "" || strings.EqualFold(expected, "/UploadFiles/no.gif") || strings.EqualFold(expected, "/NetImages/no.gif") ||
			strings.Contains(expected, "..") || strings.Contains(strings.ToLower(expected), ".aspx") || !myFileImageURL(view.LogoURL) ||
			!nativeGamesDirectoryAsset(view.LogoURL, expected) {
			return errors.New("games directory logo differs from original public resource")
		}
	}
	if len(view.Rows) != len(nativeGamesDirectoryDefinitions) {
		return errors.New("games directory must contain exactly the thirteen visible original modules")
	}
	for i, definition := range nativeGamesDirectoryDefinitions {
		row := view.Rows[i]
		if row.Key != definition.key || !nativeGamesDirectoryAsset(row.ImageURL, definition.image) || len(row.Extra) != len(definition.extraPaths) {
			return fmt.Errorf("games directory module identity, image or controls differ: %s", definition.key)
		}
		if definition.key == "clan" {
			if row.Count != "" || row.Amount != "" {
				return errors.New("original clan module has no TodayState fields")
			}
		} else if !nativeGamesDirectoryMetric(row.Count) || !nativeGamesDirectoryMetric(row.Amount) {
			return fmt.Errorf("games directory original TodayState string is missing or invalid: %s", row.Key)
		}
		if err := nativeGamesDirectoryLink(row.Primary, definition.path, nativeGamesDirectoryQuery(view)); err != nil {
			return err
		}
		for j, path := range definition.extraPaths {
			query := nativeGamesDirectoryQuery(view)
			if definition.key == "touzi" {
				query.Set("touserid", view.UserID)
			}
			if definition.key == "war" && j == 1 {
				query.Set("id", "war")
				query.Set("type", "0")
				query.Set("sid", view.SID)
			}
			if err := nativeGamesDirectoryLink(row.Extra[j], path, query); err != nil {
				return err
			}
		}
	}
	parent := url.Values{"siteid": {view.SiteID}, "classid": {view.ParentClassID}}
	home := url.Values{"siteid": {view.SiteID}, "classid": {"0"}}
	if err := nativeGamesDirectoryLink(view.ReturnParent, "/wapindex.html", parent); err != nil {
		return err
	}
	if err := nativeGamesDirectoryLink(view.ReturnHome, "/wapindex.html", home); err != nil {
		return err
	}
	// A whole converted body replaces its four original input slots.
	if view.ConvertedBody != nil && (view.Introduce != nil || view.AdTop != nil || view.AdDown != nil || view.DownTip != nil) {
		return errors.New("games whole converted body cannot also carry converted input slots")
	}
	for _, fragment := range []*HomepageContent{view.Introduce, view.AdTop, view.AdDown, view.DownTip, view.OriginalError, view.ConvertedBody} {
		if fragment != nil {
			if _, err := renderHomepageContent(fragment, view.PageContext); err != nil {
				return err
			}
		}
	}
	return nil
}

func RenderNativeGamesDirectory(w io.Writer, view NativeGamesDirectoryView) error {
	view.PageContext = ClonePageContext(view.PageContext)
	if err := ValidateNativeGamesDirectoryView(view); err != nil {
		return err
	}
	title := view.ClassName
	if title == "" {
		title = "\u6e38\u620f"
	}
	layout, err := newPageLayout(view.PageContext, title)
	if err != nil {
		return err
	}
	data := nativeGamesDirectoryTemplateData{NativeGamesDirectoryView: view, Layout: layout, Ready: view.Outcome == NativeGamesDirectoryReady}
	for i, fragment := range []*HomepageContent{view.Introduce, view.AdTop, view.AdDown, view.DownTip, view.OriginalError, view.ConvertedBody} {
		if fragment == nil {
			continue
		}
		html, err := renderHomepageContent(fragment, view.PageContext)
		if err != nil {
			return err
		}
		switch i {
		case 0:
			data.IntroduceHTML = html
		case 1:
			data.AdTopHTML = html
		case 2:
			data.AdDownHTML = html
		case 3:
			data.DownTipHTML = html
		case 4:
			data.ErrorHTML = html
		case 5:
			data.ConvertedBodyHTML = html
		}
	}
	if data.Ready {
		for i, definition := range nativeGamesDirectoryDefinitions {
			row := view.Rows[i]
			display := nativeGamesDirectoryDisplayRow{NativeGamesDirectoryRow: row,
				RowClass: definition.rowClass, Description: definition.description, LinkSuffix: definition.linkSuffix,
				CountLabel: definition.countLabel, CountSuffix: definition.countSuffix, AmountLabel: definition.amountLabel, AmountSuffix: definition.amountSuffix,
				PrimaryDisplay: nativeGamesDirectoryDisplayLink{row.Primary, definition.label},
				HasMetrics:     definition.key != "clan", DescriptionBreak: definition.key != "clan"}
			for j, label := range definition.extraLabels {
				display.ExtraDisplay = append(display.ExtraDisplay, nativeGamesDirectoryDisplayLink{row.Extra[j], label})
			}
			data.DisplayRows = append(data.DisplayRows, display)
		}
		data.ParentDisplay = nativeGamesDirectoryDisplayLink{view.ReturnParent, "\u8fd4\u56de\u4e0a\u7ea7"}
		data.HomeDisplay = nativeGamesDirectoryDisplayLink{view.ReturnHome, "\u8fd4\u56de\u9996\u9875"}
	}
	return renderNativeLayout(w, nativeGamesDirectoryTemplate, "games_directory.html", nil, nativeLayoutData{Layout: layout, Page: data})
}
