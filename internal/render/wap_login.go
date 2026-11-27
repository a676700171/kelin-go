package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLoginRenderSteps struct {
	Touch       bool
	GetLang     func(legacy.Text) (legacy.Text, error)
	Top         func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	Down, GetVS func(*auth.WAPWMLContext) (legacy.Text, error)
	WEB         func(legacy.Text) (legacy.Text, error)
	Convert     func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	Response    func() (func(legacy.Text) error, error)
	Write       func(legacy.Text) error
	Clear, End  func() error
}

type WAPLoginRenderError struct{ Kind string }

func (e *WAPLoginRenderError) Error() string   { return e.Kind }
func (e *WAPLoginRenderError) CLRType() string { return e.Kind }

type wapLoginRenderFailure struct{ err error }

func loginRenderMust[T any](value T, err error) T {
	if err != nil {
		panic(wapLoginRenderFailure{err})
	}
	return value
}
func loginRenderConcat(parts ...legacy.Text) legacy.Text {
	result := legacy.Text{}
	for _, part := range parts {
		result = append(result, part...)
	}
	return result
}

// WapLogin.aspx owns this independent builder. Response text remains UTF16;
// no HTML escaping, template expansion or authentication happens here.
func RenderWAPLogin(s *auth.WAPLoginState, p WAPLoginRenderSteps) (ended bool, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapLoginRenderFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	null := func() { panic(wapLoginRenderFailure{&WAPLoginRenderError{"System.NullReferenceException"}}) }
	pending := func() { panic(wapLoginRenderFailure{auth.ErrWAPLoginPending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, loginRenderConcat
	eq := func(value legacy.Text, want string) bool { return value != nil && slices.Equal(value, t(want)) }
	lang := func(value legacy.Text) legacy.Text {
		if p.GetLang != nil {
			return loginRenderMust(p.GetLang(value))
		}
		return loginRenderMust(auth.GetWAPLang(value, s.Lang))
	}
	response := func() func(legacy.Text) error {
		var receiver func(legacy.Text) error
		if p.Response != nil {
			receiver = loginRenderMust(p.Response())
		} else {
			receiver = p.Write
			if receiver == nil {
				pending()
			}
		}
		return receiver
	}
	write := func(expr func() legacy.Text) {
		receiver := response()
		value := expr()
		if receiver == nil {
			null()
		}
		loginRenderMust(true, receiver(value))
	}
	if eq(s.INFO, "OK") {
		if s.WML == nil {
			null()
		}
		s.WML.Timer = t("2")
		s.WML.URL = s.BackURL
	}
	write(func() legacy.Text {
		title := lang(t("\u767b\u5f55\u7f51\u7ad9|\u767b\u9304\u7db2\u7ad9|LogIn"))
		if p.Top == nil {
			pending()
		}
		return loginRenderMust(p.Top(title, s.WML))
	})
	body := legacy.Text{}
	put := func(parts ...legacy.Text) { body = append(body, cat(parts...)...) }
	wml := eq(s.Ver, "1")
	touch := p.Touch && !wml
	if wml {
		put(t("<p>"))
	} else if touch {
		put(wapLoginTouchStart(s.HTTPStart, s.SiteID, s.SID), t(`<div class="subtitle">`), lang(t("\u767b\u5f55\u7f51\u7ad9|\u767b\u5f55\u7f51\u7ad9|Login")), t("</div>"))
	} else {
		put(t(`<div class="title">`), lang(t("\u767b\u5f55\u7f51\u7ad9|\u767b\u5f55\u7f51\u7ad9|Login")), t("</div>"))
	}
	putMessage := func(message legacy.Text, translated bool) {
		if !wml {
			put(t(`<div class="tip">`))
		}
		put(t("<b>"))
		if translated {
			put(lang(message))
		} else {
			put(message)
		}
		if wml {
			put(t("</b><br/>"))
		} else {
			put(t("</b></div>"))
		}
	}
	success := eq(s.INFO, "OK")
	if success {
		putMessage(t("\u767b\u5f55\u6210\u529f\uff01|\u767b\u5f55\u6210\u529f\uff01\uff01|Login Sucess!"), true)
		if touch {
			put(t(`<div class="bt1">`))
		} else if !wml {
			put(t(`<div class="content">`))
		}
		put(t(`<a href="`), s.HTTPStart, s.BackURL, t("&amp;sid="), s.SID, t(`">`), t("\u7b49\u4e0d\u53ca\u4e86\uff0c\u9a6c\u4e0a\u8fdb\u5165"))
		if wml {
			put(t("</a><br/>"))
		} else {
			put(t("!</a></div>"))
		}
	}
	var message legacy.Text
	if !wml || !success {
		switch {
		case eq(s.INFO, "IDNULL"):
			message = t("*\u7528\u6237ID/\u7528\u6237\u540d/\u624b\u673a\u53f7\u7801\u4e0d\u80fd\u4e3a\u7a7a\uff01|*\u7528\u6237ID/\u7528\u6237\u540d/\u624b\u673a\u53f7\u7801\u4e0d\u80fd\u4e3a\u7a7a\uff01|username not null!")
		case eq(s.INFO, "PASSNULL"):
			message = t("*\u5bc6\u7801\u4e0d\u80fd\u4e3a\u7a7a\uff01|*\u5bc6\u7801\u4e0d\u80fd\u4e3a\u7a7a\uff01|password not null!")
		case eq(s.INFO, "NOTEXIST"):
			message = t("*\u7528\u6237ID/\u7528\u6237\u540d/\u624b\u673a\u53f7\u7801\u4e0d\u5b58\uff01|*\u7528\u6237ID/\u7528\u6237\u540d/\u624b\u673a\u53f7\u7801\u4e0d\u5b58\uff01|username not exist ")
		case eq(s.INFO, "PASSERR"):
			message = t("*\u5bc6\u7801\u9519\u8bef\uff01|*\u5bc6\u7801\u9519\u8bef\uff01|Password error!")
		case eq(s.INFO, "USERLOCK"):
			message = t("*\u7528\u6237\u88ab\u9501\u5b9a\uff01|*\u7528\u6237\u88ab\u9501\u5b9a\uff01|user locked!")
		case eq(s.INFO, "MAXLOGIN"):
			message = cat(t("*\u767b\u5f55\u5931\u8d25\u6b21\u6570\u8d85\u8fc7"), s.LoginTime, t("\u6b21\u4e86\uff0c\u8bf7\u660e\u5929\u518d\u6765!"))
		}
	}
	if message != nil {
		putMessage(message, wml || !eq(s.INFO, "MAXLOGIN"))
	}
	custom := t("")
	if !wml {
		if p.WEB == nil {
			pending()
		}
		custom = loginRenderMust(p.WEB(s.ClassID))
	}
	if !eq(s.INFO, "OK") {
		if !wml {
			put(t(`<form name="f" action="`), s.HTTPStart, t(`waplogin.aspx" method="post">`))
			if touch {
				put(t(`<div class="content">`))
			}
		}
		for _, field := range []struct{ label, kind, name string }{
			{"\u7528\u6237ID/\u7528\u6237\u540d/\u624b\u673a\u53f7\u7801|\u7528\u6237ID/\u7528\u6237\u540d/\u624b\u673a\u53f7\u7801|userid/username/mobile", "text", "logname"},
			{"\u5bc6\u7801|\u5bc6\u7801|password", "password", "logpass"},
		} {
			if !wml && !touch {
				put(t(`<div class="line1">`))
			}
			put(lang(t(field.label)), t("*:<br/>"))
			if !wml && !touch {
				put(t(`</div><div class="line2">`))
			}
			value := s.LoginName
			if field.name == "logpass" {
				value = s.LoginPass
			}
			if touch {
				put(t(`<input type="`+field.kind+`" name="`+field.name+`" class="txt" value="`), value, t(`"/><br/>`))
			} else {
				put(t(`<input type="`+field.kind+`" name="`+field.name+`" value="`), value, t(`"/><br/>`))
			}
			if !wml && !touch {
				put(t("</div>"))
			}
		}
		if wml {
			put(t(`<select name="savesid" value="0">`))
		} else if touch {
			put(t(`<select name="savesid" class="txt">`))
		} else {
			put(t(`<div class="line1"><select name="savesid">`))
		}
		automatic := t("<option value=\"0\">[1]\u4e0b\u6b21\u81ea\u52a8\u767b\u5f55(\u79fb\u52a8\u7f51\u7edc)</option>")
		session := t("<option value=\"1\">[2]\u5b89\u5168\u767b\u5f55(WLan;\u7f51\u7ebf\u4e0a\u7f51)</option>")
		if eq(s.Ver, "3") || eq(s.Ver, "4") {
			put(session, automatic)
		} else {
			put(automatic, session)
		}
		put(t("</select><br/>"))
		if wml {
			put(t(`<anchor><go href="`), s.HTTPStart, t(`waplogin.aspx" method="post" accept-charset="utf-8"><postfield name="action" value="login"/><postfield name="logname" value="$(logname)"/><postfield name="logpass" value="$(logpass)"/><postfield name="savesid" value="$(savesid)"/>`))
		} else if touch {
			put(t(`<input type="hidden" name="action" value="login"/>`))
		} else {
			put(t(`</div><div class="line2"><input type="hidden" name="action" value="login"/>`))
		}
		for _, field := range []struct {
			name  string
			value legacy.Text
		}{{"classid", s.ClassID}, {"siteid", s.SiteID}, {"sid", s.SID}, {"backurl", s.BackURL}} {
			if wml {
				put(t(`<postfield name="`))
			} else {
				put(t(`<input type="hidden" name="`))
			}
			put(t(field.name+`" value="`), field.value, t(`"/>`))
		}
		if wml {
			put(t("</go>"), lang(t("\u767b \u5f55|\u767b \u5f55|Login")), t("</anchor><br/>"))
		} else if touch {
			put(t(`<input type="submit" name="g" class="btn" value="`), lang(t("\u767b \u5f55|\u767b \u5f55|Login")), t(`"/><br/></div></form>`))
		} else {
			put(t(`<input type="submit" name="g" value="`), lang(t("\u767b \u5f55|\u767b \u5f55|Login")), t(`"/><br/></div></form>`))
		}
		if touch {
			put(t(`<div class="btBox"><div class="bt1">`))
		} else if !wml {
			put(t(`<div class="mylink">`))
		}
		put(t(`<a href="`), s.HTTPStart, t("wapreg.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;sid="), s.SID, t("\">\u514d\u8d39\u6ce8\u518c\u4f1a\u5458</a>"))
		if touch {
			put(t(`</div></div><div class="btBox"><div class="bt1">`))
		} else {
			put(t("<br/>"))
		}
		put(t(`<a href="`), s.HTTPStart, t("wapgetpw.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u53d6\u56de\u5fd8\u8bb0\u5bc6\u7801</a>"))
		if touch {
			put(t("</div></div>"))
		} else {
			put(t("<br/>"))
		}
		if !s.PD && (wml || eq(custom, "")) {
			if touch {
				put(t(`<div class="btBox"><div class="bt1">`))
			}
			put(t(`<a href="`), s.HTTPStart, t("WapRegSite.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u7533\u8bf7\u81ea\u52a9\u5efa\u7ad9</a><br/>"))
			if touch {
				put(t("</div></div>"))
			}
		}
		if touch {
			put(t(`<div class="btBox"><div class="bt1">`))
		}
		put(t(`<a href="`), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u8fd4\u56de\u4e0a\u7ea7\u9875\u9762</a><br/>"))
		if touch {
			put(t(`</div></div><div class="tip">`))
		}
		put(t("\u8bf4\u660e:\u5982\u679c\u7b2c\u4e00\u6b21\u767b\u5f55\u672c\u7f51\u7ad9\uff0c\u8bf7\u9009\u62e9\"\u514d\u8d39\u6ce8\u518c\u4f1a\u5458\"\uff0c\u767b\u5f55\u65b9\u5f0f[1]\u540e\u4f60\u7684\u4fe1\u606f\u653e\u5728URL\u5730\u5740\u4e2d\u7684sid=xxxxx\uff0c\u767b\u5f55\u540e\u8bf7\u52a0\u5165\u4e66\u7b7e\uff0c\u4e0b\u6b21\u4ece\u4e66\u7b7e\u4e2d\u8bbf\u95ee\u53ef\u81ea\u52a8\u767b\u5f55\u3002\u4e0d\u8981\u5c06\u5e26\u6709sid\u7684\u5730\u5740\u544a\u8bc9\u4ed6\u4eba\uff01\u7535\u8111\u7248\u767b\u5f55\u8bf7\u9009\u62e9\u5b89\u5168\u767b\u5f55,sid\u4e0d\u4f1a\u663e\u793a\uff01"))
		if touch {
			put(t("</div>"))
		}
		if wml || eq(custom, "") {
			if p.GetVS == nil {
				pending()
			}
			put(loginRenderMust(p.GetVS(s.WML)))
		}
	}
	if wml {
		put(t("</p>"))
	} else if touch {
		put(t("</div>"), WAPTouchScript())
	} else {
		put(t("</div>"))
	}
	if !wml && !eq(custom, "") {
		if response() == nil {
			null()
		}
		if p.Clear == nil {
			pending()
		}
		loginRenderMust(true, p.Clear())
		write(func() legacy.Text {
			if p.Convert == nil {
				pending()
			}
			value := loginRenderMust(p.Convert(custom, s.WML))
			if value == nil {
				null()
			}
			replaced, old := legacy.Text{}, t("[view]")
			for i := 0; i < len(value); {
				if i+len(old) <= len(value) && slices.Equal(value[i:i+len(old)], old) {
					replaced = append(replaced, body...)
					i += len(old)
				} else {
					replaced = append(replaced, value[i])
					i++
				}
			}
			return replaced
		})
		if response() == nil {
			null()
		}
		if p.End == nil {
			pending()
		}
		loginRenderMust(true, p.End())
		return true, nil
	}
	write(func() legacy.Text { return body })
	write(func() legacy.Text {
		if p.Down == nil {
			pending()
		}
		return loginRenderMust(p.Down(s.WML))
	})
	return false, nil
}
