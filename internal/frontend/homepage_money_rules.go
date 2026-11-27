package frontend

import (
	"errors"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"strings"
)

const moneyRulesDocument = "<!doctype html>\n<html lang=\"{{.Layout.HTMLLang}}\" data-kelin-unified=\"1\"><head>{{template \"native-head\" .Layout}}</head>\n<body class=\"kl-native{{if .Ready}} kl-native-reference{{end}}\">{{template \"native-header\" .Layout}}{{template \"native-page-body\" .}}{{template \"native-footer\" .Layout}}</body></html>\n{{define \"money-rules-link\"}}{{if .URL}}<a href=\"{{.URL}}\" data-link-key=\"{{.Key}}\">{{.Label}}</a>{{else}}<span data-link-key=\"{{.Key}}\" aria-disabled=\"true\" title=\"{{.PendingReason}}\">{{.Label}} <small>{{.PendingReason}}</small></span>{{end}}{{end}}\n{{define \"money-rules-items\"}}\n1.{{template \"money-rules-link\" .Purchase}}<br/>\n2.\u7ad9\u957f\u8bbe\u7f6e\u9ed8\u8ba4\u89c4\u5219:<br/>\n\u53d1\u5e16\u5956\u52b1\u6570:{{.Rewards.Post}}\u4e2a<br/>\n\u56de\u5e16\u5956\u52b1\u6570:{{.Rewards.Reply}}\u4e2a<br/>\n\u52a0\u7cbe\u5956\u52b1\u6570:{{.Rewards.Good}}\u4e2a<br/>\n\u7f6e\u9876\u5956\u52b1\u6570:{{.Rewards.Pinned}}\u4e2a<br/>\n\u63a8\u8350\u5956\u52b1:{{.Rewards.Recommend}}\u4e2a<br/>\n3.\u7ad9\u957f\u76f4\u63a5\u589e\u52a0\u6216\u5151\u6362\u7b49<br/>\n4.\u8bba\u575b\u4e2d\u8d4f\u5e16\u3001\u8d2d\u4e70\u5e16\u3001\u7b7e\u5230\u5e16<br/>\n5.\u6e38\u620f\u8d5a\u5e01\u6216\u5176\u5b83<br/>\n6.\u680f\u76ee\u8bbe\u7f6e\u7684\u6d88\u8d39\u5e01\u7b49<br/>\n\u8bf4\u660e:\u8fd8\u6709\u6bcf\u4e2a\u680f\u76ee\u5c5e\u6027\u8bbe\u7f6e\u53c2\u6570\u53ef\u80fd\u4e0d\u540c\u3002<br/>\n{{end}}\n{{define \"money-rules-related\"}}(1)\u5145\u503c\u91d1\u5e01\u89c4\u5219<br/>{{range .RelatedDisplay}}({{.Number}}){{template \"money-rules-link\" .Link}}<br/>{{end}}{{end}}\n{{define \"native-page-body\"}}\n<main id=\"main\" class=\"kl-native-main kl-money-rules\" data-native-slot=\"body\" data-source-version=\"{{.SourceVersion}}\">\n{{if .Ready}}{{if .Text}}\n<p>{{.SourceMessage}}<b>{{.MoneyName}}\u83b7\u53d6\u6216\u6d88\u8d39:</b><br/>{{template \"money-rules-items\" .}}----------<br/>{{template \"money-rules-related\" .}}{{template \"money-rules-link\" .Return}}<br/>{{.VersionSwitchHTML}}</p>\n{{else}}\n{{template \"native-breadcrumb\" .Layout}}\n<div class=\"subtitle\"><b>{{.MoneyName}}\u83b7\u53d6\u6216\u6d88\u8d39:</b></div><div class=\"content\">{{template \"money-rules-items\" .}}</div>\n<div class=\"mylink\">{{template \"money-rules-related\" .}}</div>\n<div class=\"btBox\"><div class=\"bt1\">{{template \"money-rules-link\" .Return}}<br/></div></div>\n{{end}}{{else}}<section class=\"kl-native-card\"><div class=\"kl-native-message\" role=\"alert\">{{.Message}}</div></section>{{end}}</main>\n{{end}}\n"

var moneyRulesTemplate = template.Must(template.Must(template.ParseFS(files, "templates/layout.html")).New("money_rules.html").Parse(moneyRulesDocument))

type moneyRulesRelatedDisplay struct {
	Number int
	Link   RankRulesLink
}

type moneyRulesTemplateData struct {
	MoneyRulesView
	Layout            pageLayout
	Ready, Text       bool
	VersionSwitchHTML template.HTML
	RelatedDisplay    []moneyRulesRelatedDisplay
}

func ValidateMoneyRulesView(view MoneyRulesView) error {
	if _, err := newPageLayout(view.PageContext, "money"); err != nil {
		return err
	}
	if err := rankRulesText(view.SourceVersion, view.Message, view.MoneyName, view.SourceMessage); err != nil {
		return err
	}
	if view.Outcome == RankRulesDenied {
		if strings.TrimSpace(view.Message) == "" {
			return errors.New("denied rules page requires the real admission message")
		}
		snapshot := view
		snapshot.PageContext, snapshot.Outcome, snapshot.Message = PageContext{}, "", ""
		if !reflect.DeepEqual(snapshot, MoneyRulesView{}) {
			return errors.New("denied rules page must not carry ready-page data")
		}
		return nil
	}
	if view.Outcome != RankRulesReady || view.Message != "" || strings.TrimSpace(view.MoneyName) == "" || view.Rewards == nil || view.SourceVersion == "" {
		return errors.New("rules page requires real currency and all five actual reward results")
	}
	if view.SourceVersion == "1" {
		if view.VersionSwitch == nil || view.CustomLayout != nil {
			return errors.New("TEXT money rules require actual GetVS and cannot take the modern WEB branch")
		}
	} else if view.VersionSwitch != nil {
		return errors.New("latest modern money rules must not add TEXT-only GetVS")
	}
	if view.Purchase.Key != "purchase" || view.Purchase.Label != "\u6211\u8981\u5728\u7ebf\u8d2d\u4e70" {
		return errors.New("money purchase control differs from the latest original")
	}
	if err := rankRulesLink(view.Purchase, view.PageContext, "/chinabank_wap/RMBtoMoney.html", false); err != nil {
		return err
	}
	keys := []string{"time", "level", "medals", "group"}
	labels := []string{"\u5728\u7ebf\u65f6\u95f4\u89c4\u5219", "\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219", "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219", "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219"}
	paths := []string{"/bbs/totimeinfo.html", "/bbs/tolvlinfo.html", "/bbs/toxunzhanginfo.html", "/bbs/togroupinfo.html"}
	if len(view.Related) != len(keys) {
		return errors.New("rules page must retain all four latest related controls")
	}
	for i, link := range view.Related {
		if link.Key != keys[i] || link.Label != labels[i] {
			return errors.New("related rules identity, wording or order differs")
		}
		if err := rankRulesLink(link, view.PageContext, paths[i], false); err != nil {
			return err
		}
	}
	if view.Return.Key != "return" || view.Return.Label != "\u8fd4\u56de\u6e90\u6765\u9875" {
		return errors.New("money rules original return control is missing")
	}
	if err := rankRulesLink(view.Return, view.PageContext, "", true); err != nil {
		return err
	}
	back := ""
	for _, link := range append([]RankRulesLink{view.Purchase}, view.Related...) {
		if link.URL == "" {
			continue
		}
		u, _ := url.Parse(link.URL)
		q := u.Query()
		if len(q["backurl"]) != 1 || q.Get("backurl") == "" {
			return errors.New("money rules control lost the original backurl")
		}
		if err := rankRulesLink(RankRulesLink{Key: "backurl", Label: "backurl", URL: q.Get("backurl")}, view.PageContext, "", true); err != nil {
			return errors.New("money rules backurl is not a native qualified target")
		}
		if back != "" && back != q.Get("backurl") {
			return errors.New("money rules controls disagree about the original return target")
		}
		back = q.Get("backurl")
	}
	if back != "" && view.Return.URL != "" && back != view.Return.URL {
		return errors.New("money rules return control differs from the encoded backurl")
	}
	return nil
}

func RenderMoneyRules(w io.Writer, view MoneyRulesView) error {
	view.PageContext = ClonePageContext(view.PageContext)
	if err := ValidateMoneyRulesView(view); err != nil {
		return err
	}
	custom := view.CustomLayout
	if view.Outcome == RankRulesDenied {
		view.SID, view.ClassID = "", ""
		custom = nil
	}
	title := "\u5145\u503c\u91d1\u5e01\u89c4\u5219"
	if view.Lang != "0" && view.Lang != "1" {
		title = "money "
	}
	layout, err := newPageLayout(view.PageContext, title)
	if err != nil {
		return err
	}
	data := moneyRulesTemplateData{MoneyRulesView: view, Layout: layout, Ready: view.Outcome == RankRulesReady, Text: view.SourceVersion == "1"}
	for i, link := range view.Related {
		data.RelatedDisplay = append(data.RelatedDisplay, moneyRulesRelatedDisplay{Number: i + 2, Link: link})
	}
	if data.Text {
		data.VersionSwitchHTML, err = rankRulesInlineFragment(view.VersionSwitch, view.PageContext, true)
		if err != nil {
			return err
		}
	}
	base := moneyRulesTemplate
	if custom != nil {
		base, err = rankRulesResponseEndTemplate(base)
		if err != nil {
			return err
		}
	}
	return renderNativeLayout(w, base, "money_rules.html", custom, nativeLayoutData{Layout: layout, Page: data})
}
