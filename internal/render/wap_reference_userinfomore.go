package render

import (
	"reflect"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceUserInfoMoreRenderSteps struct {
	WAPBookLockRenderSteps
	UserText                                func(any, string) (legacy.Text, error)
	UserNumber                              func(any, string) (int64, error)
	UserDate                                func(any, string) (legacy.CLRDateTimeValue, error)
	SetUserText                             func(any, string, legacy.Text) error
	DisplayNickname, MoneyText, AgeText     func() (legacy.Text, error)
	HTMLText, QQText, MobileText, EmailText func(legacy.Text) (legacy.Text, error)
	HeadImage, MyID, Medal, SiteMoneyName   func(legacy.Text, legacy.Text) (legacy.Text, error)
	OLTimePic                               func(legacy.Text, legacy.Text, int64) (legacy.Text, error)
	Level, Handle                           func(legacy.Text, int64, int64, legacy.Text) (legacy.Text, error)
	SiteDefault                             func(legacy.Text, int32) (legacy.Text, error)
	IsCheckManager                          func(legacy.Text, legacy.Text) (bool, error)
	IndexOf                                 auth.WAPCultureIndexOf
	Online                                  func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	DurationText                            func(int64, legacy.Text, int32) (legacy.Text, error)
	DateText                                func(legacy.CLRDateTimeValue) (legacy.Text, error)
	IDDays                                  func(int64, int64, legacy.CLRDateTimeValue) (int64, error)
	URLEncode                               func(legacy.Text) (legacy.Text, error)
	GetVS                                   func(*auth.WAPWMLContext) (legacy.Text, error)
}

// Keep each Response.Write and each repeated permission check in source order.
// The VIP visibility gate is separate from the page's sensitive-data masking.
func RenderWAPReferenceUserInfoMore(s *auth.WAPReferenceUserInfoMoreState, p WAPReferenceUserInfoMoreRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPReferenceUserInfoMorePending)
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	checkModel := func(model any) {
		if model == nil || reflect.ValueOf(model).Kind() == reflect.Pointer && reflect.ValueOf(model).IsNil() {
			personalRenderNull()
		}
	}
	text := func(model any, name string) legacy.Text {
		checkModel(model)
		read := p.UserText
		if read == nil {
			read = auth.WAPReferenceUserInfoUserText
		}
		return personalRenderMust(read(model, name))
	}
	number := func(model any, name string) int64 {
		checkModel(model)
		read := p.UserNumber
		if read == nil {
			read = auth.WAPReferenceUserInfoUserNumber
		}
		return personalRenderMust(read(model, name))
	}
	date := func(model any, name string) legacy.CLRDateTimeValue {
		checkModel(model)
		r.need(p.UserDate != nil)
		return personalRenderMust(p.UserDate(model, name))
	}
	num := func(value int64) legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(value)) }
	ut := func(name string) legacy.Text { return text(s.Target, name) }
	st := func(name string) legacy.Text { return text(s.Site, name) }
	un := func(name string) int64 { return number(s.Target, name) }
	call := func(fn func() (legacy.Text, error)) legacy.Text {
		r.need(fn != nil)
		return personalRenderMust(fn())
	}
	one := func(fn func(legacy.Text) (legacy.Text, error), value legacy.Text) legacy.Text {
		r.need(fn != nil)
		return personalRenderMust(fn(value))
	}
	pair := func(fn func(legacy.Text, legacy.Text) (legacy.Text, error), a, b legacy.Text) legacy.Text {
		r.need(fn != nil)
		return personalRenderMust(fn(a, b))
	}
	rank := func(fn func(legacy.Text, int64, int64, legacy.Text) (legacy.Text, error), levels legacy.Text, expr, money int64, typ legacy.Text) legacy.Text {
		r.need(fn != nil)
		return personalRenderMust(fn(levels, expr, money, typ))
	}
	line := func(label string, value func() legacy.Text) {
		r.write(func() legacy.Text { return cat(t(label), value(), t("<br/>")) })
	}
	encode := func(value legacy.Text) legacy.Text { return one(p.URLEncode, value) }

	r.top("\u4e2a\u4eba\u8d44\u6599|\u500b\u4eba\u8cc7\u6599|Personal Information")
	version := st("Version")
	r.need(p.SiteDefault != nil)
	seeRight := personalRenderMust(p.SiteDefault(version, 35))
	seeInfo := cat(s.HTTPStart, t("bbs/toGroupInfo.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID)
	sameID := (s.UserID == nil) == (s.ToUserID == nil) && slices.Equal(s.UserID, s.ToUserID)
	if !sameID {
		r.need(p.IsCheckManager != nil)
		sameID = personalRenderMust(p.IsCheckManager(t("|00|01|"), t("")))
	}
	if sameID {
		seeRight = cat(t("0,"), seeRight)
	}
	seeRight = cat(t(","), seeRight, t(","))
	index := func(pattern legacy.Text) int {
		r.need(p.IndexOf != nil)
		return personalRenderMust(p.IndexOf(seeRight, pattern))
	}
	canSee := func() bool {
		if index(t(",0,")) >= 0 {
			return true
		}
		if index(cat(t(","), num(number(s.User, "SessionTimeout")), t(","))) < 0 {
			return false
		}
		site := number(s.Site, "siteid")
		user := number(s.User, "userid")
		end := date(s.User, "endTime")
		r.need(p.IDDays != nil)
		return personalRenderMust(p.IDDays(site, user, end)) > 0
	}
	sensitive := func(value func() legacy.Text) {
		if canSee() {
			r.write(func() legacy.Text { return cat(value(), t("<br/>")) })
		} else {
			r.write(func() legacy.Text {
				return cat(t("<a href=\""), seeInfo, t("\">\u5347\u7ea7VIP\u4f1a\u5458\u67e5\u770b</a><br/>"))
			})
		}
	}
	wml := personalRenderEqual(s.Ver, "1")
	if wml {
		r.literal("<p>")
		r.write(func() legacy.Text {
			return cat(t("<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;touserid="), s.ToUserID, t("&amp;backurl="), encode(s.BackURL), t("\">\u8fd4\u56de\u4e0a\u7ea7</a><br/>"))
		})
	} else {
		r.write(func() legacy.Text {
			return cat(t("<div class=\"subtitle\">"), r.lang(t("\u4e2a\u4eba\u8d44\u6599|\u500b\u4eba\u8cc7\u6599|Personal Information")), t("</div>"))
		})
		r.literal("<div class=\"content\">")
	}
	r.write(func() legacy.Text { return cat(r.convert(ut("remark")), t("<br/>")) })
	r.write(func() legacy.Text { return cat(pair(p.HeadImage, s.HTTPStart, ut("headimg")), t("<br/>")) })
	line("\u3010\u7528\u6237ID\u3011:", func() legacy.Text {
		id := num(un("userid"))
		start := s.HTTPStart
		levels := st("lvlTimeImg")
		times := un("LoginTimes")
		r.need(p.OLTimePic != nil)
		return cat(id, personalRenderMust(p.OLTimePic(start, levels, times)))
	})
	line("\u3010\u6635\u79f0\u3011:", func() legacy.Text { return call(p.DisplayNickname) })
	r.write(func() legacy.Text {
		name := pair(p.SiteMoneyName, st("sitemoneyname"), s.Lang)
		return cat(t("\u3010"), name, t("\u3011:"), call(p.MoneyText), t("<br/>"))
	})
	line("\u3010\u7ecf\u9a8c\u3011:", func() legacy.Text { return num(un("expr")) })
	line("\u3010\u7b49\u7ea7\u3011:", func() legacy.Text { return rank(p.Level, st("lvlNumer"), un("expr"), un("money"), s.Type) })
	line("\u3010\u5934\u8854\u3011:", func() legacy.Text { return rank(p.Handle, st("lvlNumer"), un("expr"), un("money"), s.Type) })
	line("\u3010\u8eab\u4efd\u3011:", func() legacy.Text { return pair(p.MyID, ut("idname"), s.Lang) })
	line("\u3010\u6743\u9650\u3011:", func() legacy.Text { return s.IDType })
	line("\u3010\u52cb\u7ae0\u3011:", func() legacy.Text { return pair(p.Medal, ut("moneyname"), s.HTTPStart) })
	r.literal("\u3010\u6027\u522b\u3011:")
	if un("sex") == 1 {
		r.write(func() legacy.Text { return r.lang(t("\u7537|\u7537|Male")) })
	} else {
		r.write(func() legacy.Text { return r.lang(t("\u5973|\u5973|Female")) })
	}
	r.literal("<br/>")
	line("\u3010\u5e74\u9f84\u3011:", func() legacy.Text { return call(p.AgeText) })
	line("\u3010\u5730\u533a\u3011:", func() legacy.Text { return one(p.HTMLText, ut("city")) })
	line("\u3010\u72b6\u6001\u3011:", func() legacy.Text {
		start := s.HTTPStart
		flag := ut("isonline")
		if flag == nil {
			personalRenderNull()
		}
		sex := num(un("sex"))
		r.need(p.Online != nil)
		return personalRenderMust(p.Online(start, flag, sex))
	})
	line("\u3010\u79ef\u65f6\u3011:", func() legacy.Text {
		times := un("LoginTimes")
		r.need(p.DurationText != nil)
		return personalRenderMust(p.DurationText(times, s.Lang, 0))
	})
	line("\u3010\u6ce8\u518c\u65f6\u95f4\u3011:", func() legacy.Text {
		value := date(s.Target, "RegTime")
		r.need(p.DateText != nil)
		return personalRenderMust(p.DateText(value))
	})
	line("\u3010\u6700\u540e\u6d3b\u52a8\u65f6\u95f4\u3011:", func() legacy.Text {
		value := date(s.Target, "LastLoginTime")
		r.need(p.DateText != nil)
		return personalRenderMust(p.DateText(value))
	})

	receiver := s.Target
	aihao := cat(ut("aihao"), t("__"))
	r.need(p.SetUserText != nil)
	personalRenderMust(true, p.SetUserText(receiver, "aihao", aihao))
	aihao = ut("aihao")
	if aihao == nil {
		personalRenderNull()
	}
	parts := []legacy.Text{}
	start := 0
	for i, unit := range aihao {
		if unit == '_' {
			parts = append(parts, aihao[start:i])
			start = i + 1
		}
	}
	parts = append(parts, aihao[start:])
	r.literal("\u3010QQ\u3011:")
	sensitive(func() legacy.Text {
		if len(parts) < 2 {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.IndexOutOfRangeException"}})
		}
		return one(p.QQText, parts[1])
	})
	for _, field := range []struct{ label, property string }{
		{"\u3010\u8eab\u9ad8\u3011:", "shenggao"},
		{"\u3010\u4f53\u91cd\u3011:", "tizhong"},
		{"\u3010\u661f\u5ea7\u3011:", "xingzuo"},
	} {
		line(field.label, func() legacy.Text { return one(p.HTMLText, ut(field.property)) })
	}
	line("\u3010\u7231\u597d\u3011:", func() legacy.Text { return one(p.HTMLText, parts[0]) })
	for _, field := range []struct{ label, property string }{
		{"\u3010\u5a5a\u5426\u3011:", "fenfuo"},
		{"\u3010\u804c\u4e1a\u3011:", "zhiye"},
		{"\u3010\u57ce\u5e02\u3011:", "city"},
	} {
		line(field.label, func() legacy.Text { return one(p.HTMLText, ut(field.property)) })
	}
	r.literal("\u3010\u624b\u673a\u3011:")
	sensitive(func() legacy.Text { return one(p.MobileText, ut("mobile")) })
	line("\u3010\u578b\u53f7\u3011:", func() legacy.Text { return s.MyUA })
	r.literal("\u3010Email\u3011:")
	sensitive(func() legacy.Text { return one(p.EmailText, ut("email")) })
	r.literal("\u3010\u72b6\u6001\u3011:")
	if un("LockUser") == 1 {
		r.write(func() legacy.Text { return r.lang(t("\u9501\u5b9a|\u9396\u5b9a|Locked")) })
	} else {
		r.write(func() legacy.Text { return r.lang(t("\u6b63\u5e38|\u6b63\u5e38|normal")) })
	}
	if wml {
		r.write(func() legacy.Text {
			return cat(t("<br/><a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;touserid="), s.ToUserID, t("&amp;backurl="), encode(s.BackURL), t("&amp;sid="), s.SID, t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
		})
		r.write(func() legacy.Text {
			return cat(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u8fd4\u56de\u9996\u9875</a>\t"))
		})
		r.write(func() legacy.Text { r.need(p.GetVS != nil); return personalRenderMust(p.GetVS(s.WML)) })
		r.literal("</p>")
	} else {
		r.literal("</div>")
		r.literal("<div class=\"btBox\"><div class=\"bt2\">")
		r.literal("<a href=\"javascript:window.history.back();\">\u8fd4\u56de\u4e0a\u7ea7</a> ")
		r.write(func() legacy.Text {
			return cat(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("\">\u8fd4\u56de\u9996\u9875</a>\t"))
		})
		r.literal("</div></div>")
	}
	r.write(func() legacy.Text { r.need(p.Down != nil); return personalRenderMust(p.Down(s.WML)) })
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
