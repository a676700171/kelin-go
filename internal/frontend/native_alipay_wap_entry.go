package frontend

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

//go:embed templates/native-alipay-wap-entry.html assets/native-alipay-wap-entry.css
var nativeAlipayWAPEntryFiles embed.FS

var nativeAlipayWAPEntryTemplate = template.Must(template.Must(template.New("native-alipay-wap-entry").ParseFS(files, "templates/layout.html")).ParseFS(nativeAlipayWAPEntryFiles, "templates/native-alipay-wap-entry.html"))
var nativeAlipayWAPRMB = regexp.MustCompile(`^-?[0-9]+\.[0-9]{2}$`)

func alipayWAPNumber(value string, zero bool) bool {
	if value == "" || !zero && value == "0" {
		return false
	}
	for _, c := range value {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func alipayWAPText(values ...string) error {
	for _, value := range values {
		if !utf8.ValidString(value) || len(value) > maxLayoutSource || strings.ContainsRune(value, 0) {
			return errors.New("native alipay display text unavailable")
		}
	}
	return nil
}

type nativeAlipayWAPEntryTemplateData struct {
	Layout                                         pageLayout
	Title, FormURL, SiteID, UserID, R, RMB         string
	AmountLabel, NextLabel, BackLabel, ParentLabel string
	BackURL, ParentURL, ERROR, Token               string
	Closed, Form, Go, ShowError, ShowPayment       bool
	Remark                                         template.HTML
	RefreshURL                                     string
	RefreshSeconds                                 int
}

func alipayWAPLabels(lang string) (string, string, string, string) {
	if lang == "2" {
		return "money", "Next", "Back ", "Back to list"
	}
	return "\u8f93\u5165\u5145\u503c\u91d1\u989d", "\u4e0b\u4e00\u6b65", "\u8fd4\u56de", "\u8fd4\u56de\u4e0a\u7ea7"
}

func buildNativeAlipayWAPEntry(source NativeAlipayWAPEntry) (nativeAlipayWAPEntryTemplateData, error) {
	var data nativeAlipayWAPEntryTemplateData
	if !alipayWAPNumber(source.SiteID, false) || !alipayWAPNumber(source.UserID, true) {
		return data, errors.New("native alipay site or user projection unavailable")
	}
	if err := alipayWAPText(source.IsClose, source.Action, source.INFO, source.ERROR, source.Token, source.R, source.RMB); err != nil {
		return data, err
	}
	data.Title = "\u652f\u4ed8\u5b9d\u7535\u8111\u7248\u652f\u4ed8"
	data.SiteID, data.UserID, data.R, data.RMB = source.SiteID, source.UserID, source.R, source.RMB
	data.FormURL = NativeAlipayWAPProcessingPath
	data.AmountLabel, data.NextLabel, data.BackLabel, data.ParentLabel = alipayWAPLabels(source.Lang)
	query := url.Values{"siteid": {source.SiteID}}.Encode()
	data.BackURL, data.ParentURL = NativeAlipayWAPReturnPath+"?"+query, NativeAlipayWAPParentPath+"?"+query
	data.Closed = source.IsClose == "0"
	data.Form = !data.Closed && source.Action == ""
	data.Go = !data.Closed && source.Action == "go"
	data.ShowError, data.ShowPayment = data.Go && source.ERROR != "", data.Go && source.INFO == "OK"
	data.ERROR, data.Token = source.ERROR, source.Token
	if data.Form && !nativeAlipayWAPRMB.MatchString(source.RMB) {
		return data, errors.New("native alipay real RMB f2 projection unavailable")
	}
	// Original INFO timer is evaluated before interface/action body branching.
	if source.INFO == "OK" {
		target := source.PaymentTarget
		if target == nil || target.siteID != source.SiteID || target.userID != source.UserID {
			return data, errors.New("native alipay original INFO timer lacks bound payment target")
		}
		policy := NativeAlipayWAPTargetPolicy{endpoint: target.endpoint, refreshSeconds: target.refreshSeconds}
		if _, err := NewNativeAlipayWAPPaymentTarget(target.url, target.siteID, target.userID, policy); err != nil {
			return data, err
		}
		data.RefreshURL, data.RefreshSeconds = target.url, target.refreshSeconds
	} else if source.PaymentTarget != nil {
		return data, errors.New("native alipay target has no original INFO=OK branch")
	}
	if source.Remark != nil {
		remark, err := renderHomepageContent(CloneHomepageContent(source.Remark), source.PageContext)
		if err != nil {
			return data, err
		}
		data.Remark = remark
	}
	page := source.PageContext
	page.Stylesheets = append(append([]string(nil), page.Stylesheets...), NativeAlipayWAPEntryStylesheetPath+"?v="+NativeAlipayWAPEntryStylesheetVersion)
	layout, err := newPageLayout(page, data.Title)
	if err != nil {
		return data, err
	}
	data.Layout = layout
	return data, nil
}

func ValidateNativeAlipayWAPEntry(view NativeAlipayWAPEntry) error {
	_, err := buildNativeAlipayWAPEntry(view)
	return err
}

func RenderNativeAlipayWAPEntry(w io.Writer, view NativeAlipayWAPEntry) error {
	data, err := buildNativeAlipayWAPEntry(view)
	if err != nil {
		return err
	}
	return renderNativeAlipayWAPEntryLayout(w, nativeAlipayWAPEntryTemplate, "native-alipay-wap-entry.html", view.CustomLayout,
		nativeLayoutData{Layout: data.Layout, Page: data, RefreshURL: data.RefreshURL})
}
