package httpapp

import (
	_ "embed"
	"errors"
	"html/template"
	"net/url"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var ErrNativeAdminForumReplyEditDisplay = errors.New("invalid native admin forum reply edit display input")

//go:embed assets/native_admin_forum_reply_edit.html
var nativeAdminForumReplyEditDisplayHTML string

//go:embed assets/native-admin-forum-reply-edit.js
var nativeAdminForumReplyEditDisplayJS string

var nativeAdminForumReplyEditDisplayTemplate = template.Must(template.New("native-admin-forum-reply-edit").Funcs(template.FuncMap{
	"text": nativeAdminForumReplyEditDisplayLabel,
}).Parse(nativeAdminForumReplyEditDisplayHTML))

func nativeAdminForumReplyEditDisplayLabel(key string) string {
	return map[string]string{
		"title":        "\u4fee\u6539\u56de\u590d\u5185\u5bb9",
		"heading":      "\u7f51\u7ad9\u7ba1\u7406>>\u8bba\u575b\u5185\u5bb9>>\u7f16\u8f91\u56de\u590d\u5185\u5bb9",
		"edit":         "\u7f16\u8f91\u56de\u590d\u5185\u5bb9 ",
		"content":      "\u5185\u5bb9\uff1a ",
		"save":         "\u4fdd \u5b58",
		"return":       " \u8fd4 \u56de ",
		"runtime":      "\u9875\u9762\u6267\u884c\u65f6\u95f4\uff1a",
		"milliseconds": "\u6beb\u79d2\uff01",
		"font":         "\u5b8b\u4f53",
	}[key]
}

type nativeAdminForumReplyEditDisplayView struct {
	NativeAdminForumReplyEditPresentation
	Action string
	Script template.JS
}

func nativeAdminForumReplyEditDisplayViewOf(p NativeAdminForumReplyEditPresentation) (nativeAdminForumReplyEditDisplayView, error) {
	fail := func() (nativeAdminForumReplyEditDisplayView, error) {
		return nativeAdminForumReplyEditDisplayView{}, ErrNativeAdminForumReplyEditDisplay
	}
	if p.SiteID <= 0 || p.ActorID <= 0 || p.Token == "" || p.Found && p.BookID == "" || p.Saved && !p.Found {
		return fail()
	}
	for _, value := range []string{p.BookID, p.ClassID, p.Content, p.Token, p.ReturnURL, p.LoadTime, p.Message, p.ScopeWarning} {
		if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
			return fail()
		}
	}
	for _, value := range []string{p.BookID, p.ClassID} {
		if value != "" {
			if _, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value)); err != nil {
				return fail()
			}
		}
	}
	if p.ReturnURL != "/bbs/guestlist.html?classid="+url.QueryEscape(p.ClassID) {
		return fail()
	}
	success := "\u6210\u529f\u4fdd\u5b58\u6570\u636e\uff01"
	if p.Saved && p.Message != success || !p.Saved && p.Message == success || p.ScopeWarning != "" && p.ScopeWarning != "\u4f60\u6ca1\u6709\u6743\u9650\uff01" {
		return fail()
	}
	query := url.Values{"bookid": {p.BookID}, "classid": {p.ClassID}}
	return nativeAdminForumReplyEditDisplayView{NativeAdminForumReplyEditPresentation: p, Action: "/bbs/admin_modifyUser.html?" + query.Encode(), Script: template.JS(nativeAdminForumReplyEditDisplayJS)}, nil
}

// This is the original plain reply textarea, not a post/rich-editor adapter.
// Admission, filtering, writes, return events and confirmed readback stay in
// the dedicated backend service; presentation never interprets Found as a grant.
func NewNativeAdminForumReplyEditDisplayPresenter() NativeAdminForumReplyEditPresenter {
	return func(p NativeAdminForumReplyEditPresentation) (string, error) {
		v, err := nativeAdminForumReplyEditDisplayViewOf(p)
		if err != nil {
			return "", err
		}
		var body strings.Builder
		if err := nativeAdminForumReplyEditDisplayTemplate.Execute(&body, v); err != nil {
			return "", err
		}
		return body.String(), nil
	}
}
