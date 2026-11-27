package frontend

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed templates/native_selbank_wap.html assets/native-selbank-wap.css
var nativeSelBankWAPFiles embed.FS
var nativeSelBankWAPTemplate = template.Must(template.Must(template.New("native_selbank_wap.html").ParseFS(files, "templates/layout.html")).ParseFS(nativeSelBankWAPFiles, "templates/native_selbank_wap.html"))

// The twelve active source GetLang calls, including the traditional header
// typo and the different compact second English label.
var nativeSelBankWAPLanguageSources = [12]string{
	"\u9009\u62e9\u652f\u4ed8\u65b9\u5f0f|\u8ad6\u58c7\u56de\u8907|select bank",
	"\u652f\u4ed8\u5b9d\u201c\u7535\u8111\u7248\u201d\u652f\u4ed8|\u652f\u4ed8\u5b9d\u201c\u7535\u8111\u7248\u201d\u652f\u4ed8|alipay web",
	"WAP\u652f\u4ed8\u5b9d|WAP\u652f\u4ed8\u4ed8\u5b9d|Back to list",
	"\u6613\u5b9d\u652f\u4ed8\uff08\u5404\u7c7b\u5361\u5145\u503c\uff09|\u6613\u5b9d\u652f\u4ed8\uff08\u5404\u7c7b\u5361\u5145\u503c\uff09|Back to list",
	"\u624b\u5de5\u8f6c\u5e10\u6c47\u6b3e\u652f\u4ed8|\u624b\u5de5\u8f6c\u5e10\u6c47\u6b3e\u652f\u4ed8|Back to list",
	"\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to list",
	"\u9009\u62e9\u652f\u4ed8\u65b9\u5f0f|\u9009\u62e9\u652f\u4ed8\u65b9\u5f0f|select bank",
	"\u652f\u4ed8\u5b9d\u201c\u7535\u8111\u7248\u201d\u652f\u4ed8|\u652f\u4ed8\u5b9d\u201c\u7535\u8111\u7248\u201d\u652f\u4ed8|alipay web",
	"\u652f\u4ed8\u5b9d\u201c\u624b\u673a\u7248\u201d\u652f\u4ed8|\u652f\u4ed8\u5b9d\u201c\u624b\u673a\u7248\u201d\u652f\u4ed8|alipay wap",
	"\u6613\u5b9d\u652f\u4ed8\uff08\u5404\u7c7b\u5361\u5145\u503c\uff09|\u6613\u5b9d\u652f\u4ed8\uff08\u5404\u7c7b\u5361\u5145\u503c\uff09|Back to list",
	"\u624b\u5de5\u8f6c\u5e10\u6c47\u6b3e\u652f\u4ed8|\u624b\u5de5\u8f6c\u5e10\u6c47\u6b3e\u652f\u4ed8|Back to list",
	"\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to list",
}
var nativeSelBankWAPKeys = [4]string{"alipay-web", "alipay-wap", "yeepay", "selfpay"}
var nativeSelBankWAPPaths = [4]string{"/chinabank_wap/alipay_wap_web.html", "/chinabank_wap/alipay_wap.html", "/chinabank_wap/myinfo.html", "/chinabank_wap/selfpay_wap.html"}

func nativeSelBankWAPLang(lang, source string) string {
	parts := strings.Split(source, "|")
	index := 2
	if lang == "0" {
		index = 0
	} else if lang == "1" {
		index = 1
	}
	return parts[index]
}

func nativeSelBankWAPText(values ...string) bool {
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

func nativeSelBankWAPRMB(value string) bool {
	if len(value) < 4 || len(value) > 128 || value[len(value)-3] != '.' {
		return false
	}
	whole := value[:len(value)-3]
	if strings.HasPrefix(whole, "-") {
		whole = whole[1:]
	}
	if whole == "" {
		return false
	}
	digits := whole + value[len(value)-2:]
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func nativeSelBankWAPURL(raw, wantPath string, want url.Values) error {
	if !nativeSelBankWAPText(raw) || layoutURLHasLegacyTarget(raw) {
		return errors.New("selbank requires native navigation")
	}
	if _, err := NativePageURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || u.Path != wantPath || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || path.Clean(u.Path) != u.Path {
		return errors.New("selbank navigation changed its original role")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != len(want) {
		return errors.New("selbank navigation changed original query keys")
	}
	for key, values := range want {
		if len(values) != 1 || len(query[key]) != 1 || query[key][0] != values[0] {
			return fmt.Errorf("selbank navigation changed original key: %s", key)
		}
	}
	return nil
}

func ValidateNativeSelBankWAPView(v NativeSelBankWAPView) error {
	if _, err := newPageLayout(v.PageContext, nativeSelBankWAPLang(v.Lang, nativeSelBankWAPLanguageSources[0])); err != nil {
		return err
	}
	site, err := strconv.ParseInt(v.SiteID, 10, 64)
	if err != nil || site <= 0 || strconv.FormatInt(site, 10) != v.SiteID || !v.OriginalDisplayConfirmed ||
		v.Ver == "" || len(v.Ver) > 128 || strings.IndexFunc(v.Ver, unicode.IsControl) >= 0 || !nativeSelBankWAPText(v.Ver, v.MoneyName, v.SID) || !nativeSelBankWAPRMB(v.RMB) {
		return errors.New("selbank original display context is unresolved")
	}
	// Original checks exact ver=1. Every other confirmed safe Ver, including
	// current common Ver=3, uses the modern branch without rewriting Ver.
	if v.Ver == "1" {
		if v.CustomLayout != nil || !v.VersionSwitchConfirmed {
			return errors.New("selbank compact branch requires actual GetVS and no custom layout")
		}
	} else if v.VersionSwitch != nil || v.VersionSwitchConfirmed {
		return errors.New("selbank noncompact branch has no source GetVS")
	}
	for i, target := range v.Targets {
		if target.Key != nativeSelBankWAPKeys[i] {
			return errors.New("selbank must preserve the four original keys and order")
		}
		if !target.Available {
			if target.URL != "" || target.PendingReason != NativeSelBankWAPChildNotRegistered {
				return errors.New("selbank missing child must remain an explicit dependency")
			}
			continue
		}
		if target.PendingReason != "" {
			return errors.New("selbank admitted child cannot remain pending")
		}
		query := url.Values{"siteid": {v.SiteID}}
		if i == 2 {
			query["sid"] = []string{v.SID}
		}
		if err := nativeSelBankWAPURL(target.URL, nativeSelBankWAPPaths[i], query); err != nil {
			return err
		}
	}
	if err := nativeSelBankWAPURL(v.ReturnURL, "/myfile.html", url.Values{"siteid": {v.SiteID}}); err != nil {
		return err
	}
	for _, content := range []*HomepageContent{v.ERROR, v.VersionSwitch} {
		if _, err := nativeSelBankWAPContent(content, v.PageContext); err != nil {
			return err
		}
	}
	return nil
}

// Nil represents actual empty ERROR/GetVS; nonempty definitions still pass
// through the existing strict fragment renderer without weakening it.
func nativeSelBankWAPContent(content *HomepageContent, page PageContext) (template.HTML, error) {
	if content == nil {
		return "", nil
	}
	return renderHomepageContent(content, page)
}

type nativeSelBankWAPRenderedTarget struct {
	NativeSelBankWAPTarget
	Number, Label, Target string
}
type nativeSelBankWAPRenderData struct {
	NativeSelBankWAPView
	Layout                                                                    pageLayout
	Compact                                                                   bool
	Subtitle, ReturnLabel, BalanceLabel, ExplanationPrefix, ExplanationSuffix string
	Options                                                                   [4]nativeSelBankWAPRenderedTarget
	ErrorHTML, VersionSwitchHTML                                              template.HTML
}

func nativeSelBankWAPResponseEndTemplate(base *template.Template) (*template.Template, error) {
	clone, err := base.Clone()
	if err != nil {
		return nil, err
	}
	return clone.Parse("{{define \"native-footer\"}}<div class=\"kl-native-footer kl-native-footer--reference\" data-native-slot=\"footer\" data-original-response-end=\"true\"></div>{{end}}")
}

func RenderNativeSelBankWAPPage(w io.Writer, source NativeSelBankWAPView) error {
	v := source
	v.PageContext = ClonePageContext(source.PageContext)
	v.ERROR, v.VersionSwitch = CloneHomepageContent(source.ERROR), CloneHomepageContent(source.VersionSwitch)
	if source.CustomLayout != nil {
		clone := *source.CustomLayout
		v.CustomLayout = &clone
	}
	if err := ValidateNativeSelBankWAPView(v); err != nil {
		return err
	}
	v.Stylesheets = append(v.Stylesheets, NativeSelBankWAPStylesheetPath+"?v="+NativeSelBankWAPVersion)
	layout, err := newPageLayout(v.PageContext, nativeSelBankWAPLang(v.Lang, nativeSelBankWAPLanguageSources[0]))
	if err != nil {
		return err
	}
	d := nativeSelBankWAPRenderData{NativeSelBankWAPView: v, Layout: layout, Compact: v.Ver == "1",
		Subtitle:          nativeSelBankWAPLang(v.Lang, nativeSelBankWAPLanguageSources[6]),
		BalanceLabel:      "\u6211\u5f53\u524d\u7684RMB:\uffe5",
		ExplanationPrefix: "\u8bf4\u660e:\u76f4\u63a5\u5c06\u6b3e\u5145\u503c\u5230\u6211\u7684RMB\u5e10\u6237\uff0c\u5982\u9700\u8981\u8f6c\u6210\u672c\u7ad9\u865a\u62df\u8d27\u5e01\uff0c\u8bf7\u5728\u4e0a\u4e00\u7ea7\u70b9\u51fb\u201c\u8d2d\u4e70",
		ExplanationSuffix: "\u201d"}
	first, ret := 7, 11
	if d.Compact {
		first, ret = 1, 5
	}
	d.ReturnLabel = nativeSelBankWAPLang(v.Lang, nativeSelBankWAPLanguageSources[ret])
	for i, target := range v.Targets {
		d.Options[i] = nativeSelBankWAPRenderedTarget{NativeSelBankWAPTarget: target, Number: strconv.Itoa(i + 1), Label: nativeSelBankWAPLang(v.Lang, nativeSelBankWAPLanguageSources[first+i])}
		if i == 0 {
			d.Options[i].Target = "_blank"
		}
	}
	d.ErrorHTML, err = nativeSelBankWAPContent(v.ERROR, v.PageContext)
	if err != nil {
		return err
	}
	d.VersionSwitchHTML, err = nativeSelBankWAPContent(v.VersionSwitch, v.PageContext)
	if err != nil {
		return err
	}
	base := nativeSelBankWAPTemplate
	if v.CustomLayout != nil {
		base, err = nativeSelBankWAPResponseEndTemplate(base)
		if err != nil {
			return err
		}
	}
	return renderNativeLayout(w, base, "native_selbank_wap.html", v.CustomLayout, nativeLayoutData{Layout: layout, Page: d})
}

func RenderNativeSelBankWAPHTML(ctx context.Context, view NativeSelBankWAPView) ([]byte, error) {
	if ctx == nil {
		return nil, errors.New("selbank render context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var body bytes.Buffer
	if err := RenderNativeSelBankWAPPage(&body, view); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return body.Bytes(), nil
}
