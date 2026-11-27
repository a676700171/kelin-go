package render

import (
	"errors"
	"strings"
)

var ErrMobilePasswordBackURL = errors.New("original password form requires a query separator")

type MobileAdminPasswordPage struct {
	Ver, Lang, HTTPStart, SiteID, SID, SID1, SID2 string
	Tip, BackURL, Top, Down                       string
}

func MobileAdminPasswordTitle(lang string) string {
	if lang == "2" {
		return "show my password"
	}
	return "请输入密码"
}

// MobileAdminPasswordBody is ShowNeedPassword without ShowWEB_view overrides.
// Top/Down must come from the verified chrome for the already prepared context.
func MobileAdminPasswordBody(p MobileAdminPasswordPage) (string, error) {
	back := strings.ReplaceAll(p.BackURL, "needpassword=", "n=")
	back = strings.NewReplacer("&amp;", "\uff3e").Replace(back)
	back = strings.ReplaceAll(back, "&", "\uff3e")
	back = strings.ReplaceAll(back, "\uff3e", "&amp;")
	home := "返回首页"
	if p.Lang == "1" {
		home = "返回首頁"
	} else if p.Lang == "2" {
		home = "back Index"
	}
	homeLink := `<a href="` + p.HTTPStart + "wapindex.aspx?siteid=" + p.SiteID + "&amp;sid=" + p.SID1 + p.SID2 + `">` + home + "</a>"
	var b strings.Builder
	b.WriteString(p.Top)
	if p.Ver == "1" {
		goLabel := "确定"
		if p.Lang == "2" {
			goLabel = "GO"
		}
		b.WriteString(`<p>` + p.Tip + `输入密码:<br/><input type="password" name="needpassword"/><br/>`)
		b.WriteString(`<anchor><go href="` + p.HTTPStart + back + `" method="post" accept-charset="utf-8">`)
		b.WriteString(`<postfield name="needpassword" value="$(needpassword)" /><postfield name="sid" value="` + p.SID + `" />`)
		b.WriteString(`</go>` + goLabel + `</anchor><br/>` + homeLink + `</p>`)
	} else {
		parts := strings.Split(strings.ReplaceAll(back, "&amp;", "&"), "?")
		if len(parts) < 2 {
			return "", ErrMobilePasswordBackURL
		}
		tips := "温馨提示："
		if p.Lang == "2" {
			tips = "Tips:"
		}
		b.WriteString(`<div class="title">` + tips + `</div><div class="tip">` + p.Tip + `</div><div class="subtitle">`)
		b.WriteString(`<form name="go" action="` + p.HTTPStart + parts[0] + `" method="post">`)
		b.WriteString(`输入密码:<br/><input type="password" name="needpassword" value=""/><br/>`)
		for _, item := range strings.Split(parts[1], "&") {
			pair := strings.Split(item, "=")
			if len(pair) < 2 {
				break // Original catch ends the hidden-field loop, not the form.
			}
			b.WriteString(`<input type="hidden" name="` + pair[0] + `" value="` + pair[1] + `" />`)
		}
		b.WriteString(`<input type="hidden" name="sid" value="` + p.SID + `" /><input type="submit" name="go" value="确定"/></form></div><div class="mylink">` + homeLink + `</div>`)
	}
	b.WriteString(p.Down)
	return b.String(), nil
}
