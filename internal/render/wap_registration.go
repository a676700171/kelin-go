package render

import (
	"errors"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPRegistrationRenderPending = errors.New("original registration presentation dependency is not bound")

type WAPRegistrationRenderSteps struct {
	WAPBookLockRenderSteps
	GetVS     func(*auth.WAPWMLContext) (legacy.Text, error)
	SendEmail func() (legacy.Text, error)
}

// RenderWAPRegistration composes the original form with an already-prepared
// page's chrome. It does not load a page, parse a request or register an account.
// The standalone Registration facade and its original blank-chrome cases stay
// unchanged until the HTTP caller can supply the complete original page frame.
func RenderWAPRegistration(frame *auth.WAPLoadBodyState, page RegistrationPage, p WAPRegistrationRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	r := newPersonalRenderRuntime(frame, p.WAPBookLockRenderSteps, ErrWAPRegistrationRenderPending)
	wml := personalRenderEqual(frame.Ver, "1")
	page.Touch = false
	page.Ver, page.Lang = frame.Ver.String(), frame.Lang.String()
	r.top("\u6ce8\u518c\u666e\u901a\u4f1a\u5458|\u6ce8\u518c\u666e\u901a\u4f1a\u5458|Reg")

	// WapReg.aspx sends the success message after showTop, before the body and
	// before ShowWEB_view. A missing binding must not fabricate a sent message.
	var emailInfo legacy.Text
	if page.Info == "OK" {
		r.need(p.SendEmail != nil)
		emailInfo = personalRenderMust(p.SendEmail())
	}

	var b strings.Builder
	if wml {
		b.WriteString("<p>")
		b.WriteString(page.Error)
	} else {
		b.WriteString(`<div class="title">` + getLang("\u6ce8\u518c\u666e\u901a\u4f1a\u5458|\u6ce8\u518c\u666e\u901a\u4f1a\u5458|Reg", page.Lang) + `</div>`)
		b.WriteString(page.Error)
	}
	body := legacy.TextFromString(b.String())
	b.Reset()
	if page.Info == "OK" {
		body = append(body, registrationSuccessText(page, emailInfo, wml)...)
	} else if wml {
		registrationStatusWML(&b, page)
	} else {
		registrationStatusHTML(&b, page)
	}
	if wml {
		registrationContentWML(&b, page)
	} else {
		registrationContentHTML(&b, page)
	}
	body = append(body, legacy.TextFromString(b.String())...)
	if page.Remark != "" {
		if !wml {
			body = append(body, legacy.TextFromString(`<div class="tip">`)...)
		}
		body = append(body, r.convert(legacy.TextFromString(page.Remark))...)
		if wml {
			body = append(body, legacy.TextFromString("<br/>")...)
		} else {
			body = append(body, legacy.TextFromString("</div>")...)
		}
	}

	web := legacy.Text{}
	if !wml {
		r.need(p.WEB != nil)
		web = personalRenderMust(p.WEB(frame.ClassID))
		body = append(body, legacy.TextFromString(`<div class="mylink">`)...)
	}
	b.Reset()
	registrationLinks(&b, page)
	body = append(body, legacy.TextFromString(b.String())...)
	if wml || personalRenderEqual(web, "") {
		r.need(p.GetVS != nil)
		body = append(body, personalRenderMust(p.GetVS(frame.WML))...)
	}
	if wml {
		body = append(body, legacy.TextFromString("</p>")...)
	} else {
		body = append(body, legacy.TextFromString("</div>")...)
	}
	if !wml && !personalRenderEqual(web, "") {
		r.clear()
		r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", body) })
		return true, r.end()
	}
	r.write(func() legacy.Text { return body })
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(frame.WML))
	})
	return false, nil
}

// Keep the mail callback in UTF-16, just like ToWML and WEB output. Passing it
// through the standalone string facade would replace unpaired code units.
func registrationSuccessText(p RegistrationPage, mail legacy.Text, wml bool) legacy.Text {
	var b strings.Builder
	if !wml {
		b.WriteString(`<div class="tip">`)
	}
	b.WriteString("<b>\u606d\u559c\u60a8\u6ce8\u518c\u4f1a\u5458\u6210\u529f\uff01</b><br/><b>\u6211\u7684\u7528\u6237\u540d\uff1a" + p.Username + "<br/>\u6211\u7684\u4f1a\u5458ID\uff1a" + strconv.FormatInt(p.UserID, 10) + "<br/>\u6211\u7684\u5bc6\u7801\uff1a" + p.Password + "<br/>\u8bf7\u4fdd\u7ba1\u597d\u4ee5\u4e0a\u5e10\u53f7\u4fe1\u606f\uff01<br/>" + p.SiteName + "\u6b22\u8fce\u60a8 " + p.HTTPStart + "<br/></b><br/>")
	b.WriteString("\u7cfb\u7edf\u5df2\u5c06\u4ee5\u4e0a\u4fe1\u606f\u53d1\u5230\u7535\u5b50\u90ae\u7bb1" + p.Email + "\uff1a")
	body := append(legacy.TextFromString(b.String()), mail...)
	b.Reset()
	b.WriteString(`<br/><a href="` + p.HTTPStart + `waplogin.aspx?siteid=` + p.SiteID + `&amp;classid=` + p.ClassID + `&amp;sid=` + p.SID + `">` + getLang("\u9a6c\u4e0a\u767b\u5f55|\u9a6c\u4e0a\u767b\u5f55|Please Login", p.Lang) + `</a><br/>`)
	if !wml {
		b.WriteString(`</div>`)
	}
	return append(body, legacy.TextFromString(b.String())...)
}
