package frontend

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"math"
	"net/url"
	"reflect"
	"strconv"
	"strings"
)

const bookRankDocument = "<!doctype html>\n<html lang=\"{{.Layout.HTMLLang}}\" data-kelin-unified=\"1\"><head>{{template \"native-head\" .Layout}}</head>\n<body class=\"kl-native{{if .Ready}} kl-native-reference{{end}}\">{{template \"native-header\" .Layout}}{{template \"native-page-body\" .}}{{template \"native-footer\" .Layout}}</body></html>\n{{define \"rank-rules-link\"}}{{if .URL}}<a href=\"{{.URL}}\" data-link-key=\"{{.Key}}\">{{.Label}}</a>{{else}}<span data-link-key=\"{{.Key}}\" aria-disabled=\"true\" title=\"{{.PendingReason}}\">{{.Label}} <small>{{.PendingReason}}</small></span>{{end}}{{end}}\n{{define \"book-rank-row\"}}TOP{{.Rank}}.{{if .Profile.URL}}<a href=\"{{.Profile.URL}}\" data-link-key=\"profile\">{{if .NicknameHTML}}{{.NicknameHTML}}{{else}}{{.Profile.Label}}{{end}}</a>{{else}}<span aria-disabled=\"true\" title=\"{{.Profile.PendingReason}}\">{{if .NicknameHTML}}{{.NicknameHTML}}{{else}}{{.Profile.Label}}{{end}} <small>{{.Profile.PendingReason}}</small></span>{{end}}(ID{{.UserID}}){{if .Recommendation}}\uff0c\u5df2\u63a8\u8350{{.Value}}\u4e2a\u4f1a\u5458{{else}}\uff0c{{.MetricLabel}}({{if .Count}}{{template \"rank-rules-link\" .Count}}{{else}}{{.Value}}{{end}}){{end}}{{end}}\n{{define \"book-rank-jump-fields\"}}{{range .PageJump.Fields}}<input type=\"hidden\" name=\"{{.Name}}\" value=\"{{.Value}}\"/>{{end}}{{end}}\n{{define \"native-page-body\"}}\n<main id=\"main\" class=\"kl-native-main kl-book-rank\" data-native-slot=\"body\" data-source-version=\"{{.SourceVersion}}\">\n{{if .Ready}}{{if .Text}}\n<p align=\"{{.TextAlignment}}\">{{if .MasterRanking}}{{template \"rank-rules-link\" .MasterRanking}}|{{end}}\u4f1a\u5458\u6392\u884c\u699c<br/>\u6309{{range .FilterDisplay}}{{if .Dot}}.{{end}}{{if .Selected}}{{.Label}}{{else}}{{template \"rank-rules-link\" .Link}}{{end}}{{end}}<br/>------------<br/>\n{{range .TextTopLinks}}{{template \"rank-rules-link\" .}} {{end}}{{if .TextTopLinks}}<br/>{{end}}\n{{range .RowDisplay}}{{template \"book-rank-row\" .}}<br/>{{end}}\n{{if .NullList}}\u6682\u65e0\u8bb0\u5f55\uff01<br/>{{end}}------------<br/>\n{{if .PageSummary}}{{.PageSummary}}<br/>{{end}}{{range .PageLinks}}{{template \"rank-rules-link\" .}} {{end}}\n{{if .PageJump}}<input title=\"\u8f93\u5165\u9875\u7801\" name=\"page\" data-original-format=\"*N\" inputmode=\"numeric\" size=\"3\" style=\"width:auto\" maxlength=\"8\" value=\"{{.CurrentPage}}\" form=\"book-rank-text-go\"/><input type=\"submit\" form=\"book-rank-text-go\" value=\"\u7ffb\u9875\"/><br/>{{end}}\n{{if .HasDown}}{{.DownHTML}}{{else}}{{template \"rank-rules-link\" (index .ReturnLinks 0)}}-{{template \"rank-rules-link\" (index .ReturnLinks 1)}}{{end}}{{.VersionSwitchHTML}}</p>\n{{if .PageJump}}<form id=\"book-rank-text-go\" name=\"go\" method=\"get\" action=\"{{.PageJump.ActionURL}}\">{{template \"book-rank-jump-fields\" .}}</form>{{end}}\n{{if .SourceMessage}}<span data-source-message=\"true\">{{.SourceMessage}}</span>{{end}}\n{{else}}\n{{template \"native-breadcrumb\" .Layout}}\n<div class=\"subtitle\">{{if .MasterRanking}}{{template \"rank-rules-link\" .MasterRanking}}|{{end}}\u4f1a\u5458\u6392\u884c\u699c</div>\n<div class=\"content\"><div class=\"linkbtn\">{{range .FilterDisplay}}{{if .Selected}}<span data-stype=\"{{.SType}}\" aria-current=\"true\">{{.Label}}</span>{{else}}{{template \"rank-rules-link\" .Link}}{{end}}{{end}}</div></div>\n{{bookRankListStart}}{{range .RowDisplay}}<div class=\"{{.RowClass}}\" data-user-id=\"{{.UserID}}\">{{template \"book-rank-row\" .}}</div>{{end}}\n{{if .NullList}}<div class=\"tip\" data-query-state=\"null-list\">\u6682\u65e0\u8bb0\u5f55\uff01</div>{{end}}{{bookRankListEnd}}\n<div class=\"showpage\">{{if .PageSummary}}{{.PageSummary}}<br/>{{end}}{{range .PageLinks}}{{template \"rank-rules-link\" .}} {{end}}{{if .PageJump}}<form name=\"go\" method=\"get\" action=\"{{.PageJump.ActionURL}}\"><input type=\"text\" name=\"page\" value=\"{{.CurrentPage}}\" size=\"3\" style=\"width:auto\"/>{{template \"book-rank-jump-fields\" .}}<input type=\"submit\" name=\"go\" value=\"\u7ffb\u9875\"/></form>{{end}}</div>\n{{if .ShowReturn}}{{if .HasDown}}{{.DownHTML}}{{else}}<div class=\"btBox\"><div class=\"bt2\">{{range .ReturnLinks}}{{template \"rank-rules-link\" .}} {{end}}</div></div>{{end}}{{if .SourceMessage}}<span data-source-message=\"true\">{{.SourceMessage}}</span>{{end}}{{end}}\n{{end}}{{else}}<section class=\"kl-native-card\"><div class=\"kl-native-message\" role=\"alert\">{{.Message}}</div></section>{{end}}</main>\n{{end}}\n"

// html/template strips literal comments. Only these fixed source markers are trusted HTML.
var bookRankTemplate = template.Must(template.Must(template.ParseFS(files, "templates/layout.html")).Funcs(template.FuncMap{
	"bookRankListStart": func() template.HTML { return "<!--listS-->" },
	"bookRankListEnd":   func() template.HTML { return "<!--listE-->" },
}).New("book_rank.html").Parse(bookRankDocument))

type bookRankFilterDisplay struct {
	SType, Label  string
	Selected, Dot bool
	Link          RankRulesLink
}

type bookRankRowDisplay struct {
	UserID, Rank, Value   int64
	RowClass, MetricLabel string
	Recommendation        bool
	Profile               RankRulesLink
	Count                 *RankRulesLink
	NicknameHTML          template.HTML
}

type bookRankTemplateData struct {
	BookRankView
	Layout                                     pageLayout
	Ready, NullList, ShowReturn, Text, HasDown bool
	FilterDisplay                              []bookRankFilterDisplay
	RowDisplay                                 []bookRankRowDisplay
	DownHTML, VersionSwitchHTML                template.HTML
}

func ValidateBookRankView(view BookRankView) error {
	if _, err := newPageLayout(view.PageContext, view.ClassName); err != nil {
		return err
	}
	if err := rankRulesText(view.SourceVersion, view.TextAlignment, view.Message, view.ClassName, view.MoneyName, view.SType, view.SourceMessage, view.PageSummary); err != nil {
		return err
	}
	if view.Outcome == RankRulesDenied {
		if strings.TrimSpace(view.Message) == "" {
			return errors.New("denied ranking requires the real admission message")
		}
		snapshot := view
		snapshot.PageContext, snapshot.Outcome, snapshot.Message = PageContext{}, "", ""
		if !reflect.DeepEqual(snapshot, BookRankView{}) {
			return errors.New("denied ranking must not carry ready-page data")
		}
		return nil
	}
	if view.Outcome != RankRulesReady || view.Message != "" || strings.TrimSpace(view.MoneyName) == "" ||
		view.ClassID == "" || view.SType == "" || view.SourceVersion == "" {
		return errors.New("ranking requires real outcome, class, currency and resolved sort")
	}
	if view.SourceVersion == "1" {
		if view.TextAlignment != "left" && view.TextAlignment != "center" && view.TextAlignment != "right" {
			return errors.New("TEXT ranking requires actual safe class alignment")
		}
		if view.VersionSwitch == nil || view.CustomLayout != nil || len(view.TextTopLinks) != len(view.PageLinks) {
			return errors.New("TEXT ranking requires actual GetVS/top pager and cannot take the modern WEB branch")
		}
		for i, link := range view.TextTopLinks {
			if link != view.PageLinks[i] {
				return errors.New("TEXT ranking top pager differs from original current-page controls")
			}
		}
	} else if view.VersionSwitch != nil || len(view.TextTopLinks) != 0 {
		return errors.New("modern ranking must not add TEXT-only GetVS or top pager")
	}
	if view.State != BookRankRows && view.State != BookRankNullList ||
		view.State == BookRankNullList && len(view.Rows) != 0 {
		return errors.New("ranking list state differs from source rows")
	}
	if len(view.Filters) != 6 || view.PageSize <= 0 ||
		int64(len(view.Rows)) > view.PageSize || view.KK == 0 {
		return errors.New("ranking filters or actual query pagination are incomplete")
	}
	for i, filter := range view.Filters {
		kind := strconv.Itoa(i)
		if filter.SType != kind {
			return errors.New("ranking must retain all six original filters in source order")
		}
		if err := rankRulesText(filter.SType, filter.URL, filter.PendingReason); err != nil {
			return err
		}
		if view.SType == kind {
			if filter.URL != "" || filter.PendingReason != "" {
				return errors.New("selected ranking filter must remain plain text")
			}
			continue
		}
		link := RankRulesLink{Key: kind, Label: kind, URL: filter.URL, PendingReason: filter.PendingReason}
		if err := rankRulesLink(link, view.PageContext, BookRankPath, false); err != nil {
			return err
		}
		if filter.URL != "" {
			u, _ := url.Parse(filter.URL)
			q, _ := url.ParseQuery(u.RawQuery)
			if len(q) != 3 || len(q["classid"]) != 1 || q.Get("classid") != view.ClassID ||
				len(q["stype"]) != 1 || q.Get("stype") != kind {
				return errors.New("ranking filter changed original class/sort/reset semantics")
			}
		}
	}
	knownSort := view.SType == "0" || view.SType == "1" || view.SType == "2" || view.SType == "3" || view.SType == "4" || view.SType == "5"
	if !knownSort && (view.State != BookRankNullList || len(view.Rows) != 0) {
		return errors.New("unsupported original numeric sort must not acquire fabricated rows")
	}
	if view.MasterRanking != nil {
		if view.MasterRanking.Key != "master" || view.MasterRanking.Label != "\u9ad8\u624b\u6392\u884c\u699c" {
			return errors.New("master ranking control differs from the original slot")
		}
		if err := rankRulesLink(*view.MasterRanking, view.PageContext, "/bbs/marksix/rank.html", false); err != nil {
			return err
		}
		if view.MasterRanking.URL != "" {
			u, _ := url.Parse(view.MasterRanking.URL)
			if q := u.Query(); len(q["classid"]) != 1 || q.Get("classid") != view.ClassID {
				return errors.New("master ranking changed selected class")
			}
		}
	}
	index := view.Index
	seenUsers := map[int64]bool{}
	for _, row := range view.Rows {
		if row.UserID <= 0 || seenUsers[row.UserID] || strings.TrimSpace(row.Nickname) == "" {
			return errors.New("ranking row identity is missing or repeated")
		}
		seenUsers[row.UserID] = true
		if err := rankRulesText(row.Nickname); err != nil {
			return err
		}
		if view.KK > 0 && index > math.MaxInt64-view.KK || view.KK < 0 && index < math.MinInt64-view.KK {
			return errors.New("ranking source index overflows int64")
		}
		index += view.KK
		profile := RankRulesLink{Key: "profile", Label: row.Nickname, URL: row.ProfileURL, PendingReason: row.ProfilePendingReason}
		if err := rankRulesLink(profile, view.PageContext, "/bbs/userinfo.html", false); err != nil {
			return err
		}
		if row.ProfileURL != "" {
			u, _ := url.Parse(row.ProfileURL)
			q := u.Query()
			if len(q["classid"]) != 1 || q.Get("classid") != view.ClassID ||
				len(q["touserid"]) != 1 || q.Get("touserid") != strconv.FormatInt(row.UserID, 10) || len(q["backurl"]) != 1 {
				return errors.New("ranking profile identity or original return query differs")
			}
			if err := rankRulesLink(RankRulesLink{Key: "backurl", Label: "backurl", URL: q.Get("backurl")}, view.PageContext, BookRankPath, true); err != nil {
				return errors.New("ranking profile lost the qualified original page return target")
			}
		}
		if view.SType == "0" || view.SType == "1" {
			path := "/bbs/book_list.html"
			if view.SType == "1" {
				path = "/bbs/book_re_my.html"
			}
			count := RankRulesLink{Key: "count", Label: "count", URL: row.CountURL, PendingReason: row.CountPendingReason}
			if err := rankRulesLink(count, view.PageContext, path, true); err != nil {
				return err
			}
			if row.CountURL != "" {
				u, _ := url.Parse(row.CountURL)
				q := u.Query()
				if len(q["classid"]) != 1 || q.Get("classid") != "0" {
					return errors.New("ranking member count must retain all-class scope")
				}
				key, action := "key", "search"
				if view.SType == "1" {
					key, action = "touserid", "class"
				} else if len(q["type"]) != 1 || q.Get("type") != "pub" {
					return errors.New("ranking posts count must retain publisher filter")
				}
				if len(q[key]) != 1 || q.Get(key) != strconv.FormatInt(row.UserID, 10) ||
					len(q["action"]) != 1 || q.Get("action") != action {
					return errors.New("ranking member count target differs from source purpose")
				}
			}
		} else if row.CountURL != "" || row.CountPendingReason != "" {
			return errors.New("non-link ranking metric must remain plain text")
		}
	}
	seenLinks := map[string]bool{}
	for _, link := range view.PageLinks {
		if seenLinks[link.Key] {
			return errors.New("ranking pagination control identity is repeated")
		}
		seenLinks[link.Key] = true
		if err := rankRulesLink(link, view.PageContext, BookRankPath, false); err != nil {
			return err
		}
		if link.URL != "" {
			u, _ := url.Parse(link.URL)
			q := u.Query()
			if len(q["classid"]) != 1 || q.Get("classid") != view.ClassID ||
				len(q["stype"]) != 1 || q.Get("stype") != view.SType ||
				len(q["getTotal"]) != 1 || q.Get("getTotal") != strconv.FormatInt(view.Total, 10) ||
				len(q["action"]) != 1 || q.Get("action") != "class" {
				return errors.New("ranking pagination changed source total/class/sort")
			}
		}
	}
	count := view.Total / view.PageSize
	if view.Total%view.PageSize != 0 {
		count++
	}
	if view.PageCount != count || view.PageCount > 0 && strings.TrimSpace(view.PageSummary) == "" ||
		view.PageCount <= 0 && view.PageSummary != "" {
		return errors.New("ranking page count or summary differs from actual source arithmetic")
	}
	var pageKeys []string
	var pageValues []int64
	if view.CurrentPage != view.PageCount && view.PageCount > 1 {
		if view.CurrentPage == math.MaxInt64 {
			return errors.New("ranking next page overflows int64")
		}
		pageKeys, pageValues = append(pageKeys, "next"), append(pageValues, view.CurrentPage+1)
	}
	if view.CurrentPage > 1 {
		pageKeys, pageValues = append(pageKeys, "previous"), append(pageValues, view.CurrentPage-1)
	}
	if len(view.PageLinks) != len(pageKeys) {
		return errors.New("ranking omitted an original pagination control")
	}
	for i, link := range view.PageLinks {
		label := "\u4e0b\u4e00\u9875"
		if pageKeys[i] == "previous" {
			label = "\u4e0a\u4e00\u9875"
		}
		if link.Key != pageKeys[i] || link.Label != label {
			return errors.New("ranking pagination changed original next/previous order or wording")
		}
		if link.URL != "" {
			u, _ := url.Parse(link.URL)
			q := u.Query()
			if len(q["page"]) != 1 || q.Get("page") != strconv.FormatInt(pageValues[i], 10) {
				return errors.New("ranking pagination points at a different source page")
			}
		}
	}
	if (view.PageCount > 1) != (view.PageJump != nil) {
		return errors.New("ranking page jump presence differs from original page count")
	}
	if jump := view.PageJump; jump != nil {
		if jump.ActionURL != BookRankPath || len(jump.Fields) != 5 {
			return errors.New("ranking jump requires the original GET action and five fields")
		}
		names := []string{"action", "siteid", "classid", "getTotal", "stype"}
		values := []string{"class", view.SiteID, view.ClassID, strconv.FormatInt(view.Total, 10), view.SType}
		for i, field := range jump.Fields {
			if field.Name != names[i] || field.Value != values[i] {
				return errors.New("ranking jump changed original hidden field order or values")
			}
		}
	}
	if view.DownNavigation == nil && view.CustomLayout == nil {
		if len(view.ReturnLinks) != 2 || view.ReturnLinks[0].Key != "parent" || view.ReturnLinks[1].Key != "home" ||
			view.ReturnLinks[0].Label != "\u8fd4\u56de\u4e0a\u7ea7" || view.ReturnLinks[1].Label != "\u8fd4\u56de\u9996\u9875" {
			return errors.New("ranking original return controls are incomplete")
		}
	}
	for _, link := range view.ReturnLinks {
		if err := rankRulesLink(link, view.PageContext, "/wapindex.html", false); err != nil {
			return err
		}
		if link.URL != "" {
			u, _ := url.Parse(link.URL)
			class := view.ClassID
			if link.Key == "home" {
				class = "0"
			}
			if q := u.Query(); len(q["classid"]) != 1 || q.Get("classid") != class {
				return errors.New("ranking return control changed original class")
			}
		}
	}
	return nil
}

func RenderBookRank(w io.Writer, view BookRankView) error {
	view.PageContext = ClonePageContext(view.PageContext)
	if err := ValidateBookRankView(view); err != nil {
		return err
	}
	custom := view.CustomLayout
	title := view.ClassName
	if len(view.SType) == 1 && view.SType[0] >= '0' && view.SType[0] <= '5' {
		title = []string{"\u5e16\u5b50\u6392\u884c", "\u56de\u5e16\u6392\u884c", "\u91d1\u5e01\u6392\u884c", "\u7ecf\u9a8c\u6392\u884c", "\u4eba\u6c14\u6392\u884c", "\u63a8\u8350\u6392\u884c"}[int(view.SType[0]-'0')]
	}
	if view.Outcome == RankRulesDenied {
		view.SID, view.ClassID = "", ""
		custom = nil
		title = "\u4f1a\u5458\u6392\u884c\u699c"
	}
	layout, err := newPageLayout(view.PageContext, title)
	if err != nil {
		return err
	}
	data := bookRankTemplateData{BookRankView: view, Layout: layout, Ready: view.Outcome == RankRulesReady, NullList: view.State == BookRankNullList, ShowReturn: custom == nil, Text: view.SourceVersion == "1", HasDown: view.DownNavigation != nil}
	labels := []string{"\u5e16\u5b50", "\u56de\u5e16", view.MoneyName, "\u7ecf\u9a8c", "\u4eba\u6c14", "\u63a8\u8350"}
	for i, filter := range view.Filters {
		data.FilterDisplay = append(data.FilterDisplay, bookRankFilterDisplay{SType: filter.SType, Label: labels[i], Selected: view.SType == filter.SType, Dot: i != 0, Link: RankRulesLink{Key: filter.SType, Label: labels[i], URL: filter.URL, PendingReason: filter.PendingReason}})
	}
	index := view.Index
	for i, row := range view.Rows {
		index += view.KK
		display := bookRankRowDisplay{UserID: row.UserID, Rank: index, RowClass: fmt.Sprintf("line%d", i%2+1), Profile: RankRulesLink{Key: "profile", Label: row.Nickname, URL: row.ProfileURL, PendingReason: row.ProfilePendingReason}}
		if row.NicknamePresentation != nil {
			display.NicknameHTML, err = rankRulesInlineFragment(row.NicknamePresentation, view.PageContext, false)
			if err != nil {
				return fmt.Errorf("ranking nickname presentation: %w", err)
			}
		}
		switch view.SType {
		case "0":
			display.MetricLabel, display.Value = labels[0], row.BBSCount
		case "1":
			display.MetricLabel, display.Value = labels[1], row.BBSReCount
		case "2":
			display.MetricLabel, display.Value = view.MoneyName, row.Money
		case "3":
			display.MetricLabel, display.Value = labels[3], row.Expr
		case "4":
			display.MetricLabel, display.Value = "\u7a7a\u95f4\u4eba\u6c14", row.ZoneCount
		case "5":
			display.Recommendation, display.Value = true, row.TJCount
		}
		if view.SType == "0" || view.SType == "1" {
			display.Count = &RankRulesLink{Key: "count", Label: strconv.FormatInt(display.Value, 10), URL: row.CountURL, PendingReason: row.CountPendingReason}
		}
		data.RowDisplay = append(data.RowDisplay, display)
	}
	if custom == nil {
		if data.Text {
			data.DownHTML, err = rankRulesInlineFragment(view.DownNavigation, view.PageContext, true)
		} else {
			data.DownHTML, err = renderBookListFragment(view.DownNavigation, view.PageContext)
		}
		if err != nil {
			return err
		}
	}
	if data.Text {
		data.VersionSwitchHTML, err = rankRulesInlineFragment(view.VersionSwitch, view.PageContext, true)
		if err != nil {
			return err
		}
	}
	base := bookRankTemplate
	if custom != nil {
		base, err = rankRulesResponseEndTemplate(base)
		if err != nil {
			return err
		}
	}
	return renderNativeLayout(w, base, "book_rank.html", custom, nativeLayoutData{Layout: layout, Page: data})
}
