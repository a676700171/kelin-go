package render

import (
	"reflect"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceUserInfoRenderSteps struct {
	WAPBookLockRenderSteps
	UnifiedStyle                                                      bool
	UserText                                                          func(any, string) (legacy.Text, error)
	UserNumber                                                        func(any, string) (int64, error)
	DisplayNickname, MoneyText, AgeText, MoneyActions, GuestbookToken func() (legacy.Text, error)
	HTMLText                                                          func(legacy.Text) (legacy.Text, error)
	Background, HeadImage, MyID                                       func(legacy.Text, legacy.Text) (legacy.Text, error)
	OLTimePic                                                         func(legacy.Text, legacy.Text, int64) (legacy.Text, error)
	Level, Handle                                                     func(legacy.Text, int64, int64, legacy.Text) (legacy.Text, error)
	Medal                                                             func(legacy.Text, legacy.Text, legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	SiteDefault                                                       func(legacy.Text, int32) (legacy.Text, error)
	DateText                                                          func(legacy.CLRDateTimeValue, legacy.Text, int32) (legacy.Text, error)
}

// Literal indices follow the saved ASPX's inline blocks. Preserve its mixed
// CRLF/LF, redundant anchors and spacing; neither an HTML formatter nor a
// template auto-escaper can reproduce this output contract.
var wapReferenceUserInfoLiterals = [...]string{
	0:  "",
	1:  "\r\n\r\n",
	2:  "\r\n\r\n",
	3:  "\r\n\r\n\r\n<link class=\"kl-runtime-assets\" rel=\"stylesheet\" href=\"https://cdnjs.cloudflare.com/ajax/libs/font-awesome/6.5.1/css/all.min.css\" referrerpolicy=\"no-referrer\" />\n<link class=\"kl-runtime-assets\" rel=\"stylesheet\" href=\"/Template/kelink_default_2_1.0/modern/modern.css?v=20260805-2\" />\n<link class=\"kl-runtime-assets\" rel=\"stylesheet\" href=\"/Template/kelink_default_2_1.0/modern/integration.css?v=20260805-3\" />\n<header class=\"kl-runtime-topbar\">\n    <a class=\"kl-runtime-topbar__brand\" href=\"",
	4:  "\"><i class=\"fa-solid fa-feather\"></i><span>AI \u793e\u533a</span></a>\n    <div class=\"kl-runtime-topbar__actions\"><a href=\"javascript:window.history.back();\" title=\"\u8fd4\u56de\" aria-label=\"\u8fd4\u56de\"><i class=\"fa-solid fa-chevron-left\"></i></a></div>\n</header>\n<div class=\"userinfoqj kl-modern-userinfo\">\n\r\n    <div class=\"userinfotop\">\r\n        <li>",
	5:  "\r\n        </li>\r\n        ",
	6:  "\u7684\u4e2a\u4eba\u7a7a\u95f4\r\n    <y>",
	7:  "</y>\r\n    </div>\r\n    ",
	8:  "\r\n    <div class=\"userinfobg\" id=\"userinfobg\" onclick=\"window.open('",
	9:  "background/book_list.aspx?siteid=",
	10: "&classid=",
	11: "','_self')\" style =\"background-image:url(",
	12: ");\">\r\n        ",
	13: "\r\n          <div class=\"userinfobg\" id=\"userinfobg\" style =\"background-image:url(",
	14: ");\">\r\n        ",
	15: "\r\n        <y>\u7c89\u4e1d:",
	16: "<br/>\r\n\u4eba\u6c14:",
	17: "</y>\r\n\r\n        ",
	18: "\r\n        ",
	19: "\r\n    </div>\r\n    <div class=\"userinfotx\">\r\n        <li>",
	20: "</li>\r\n        <span>",
	21: "\r\n            ",
	22: "\r\n            <p>\r\n                ",
	23: "\r\n            </p>\r\n        </span>\r\n    </div>\r\n    <div class=\"userinfohxcd\">\r\n        <li>\u5e16\u5b50<br>\r\n            ",
	24: "</li>\r\n        <li>\u56de\u590d<br>\r\n            ",
	25: "</li>\r\n        <li>\u7167\u7247<br>\r\n            ",
	26: "</li>\r\n        <li>\u8bf4\u8bf4<br>\r\n            ",
	27: "</li>\r\n        <li>\u7559\u8a00<br>\r\n            ",
	28: "</a></li>\r\n    </div>\r\n    <div class=\"userinfolcd\">\r\n        <ul>\r\n            <li>\r\n                <p>ID\u3000</p>\r\n                <span>\r\n",
	29: "",
	30: "\r\n                </span>\r\n            </li>\r\n            <li>\r\n                <p>\u8363\u8a89</p>\r\n                <span>\r\n                    ",
	31: "\r\n                </span>\r\n                ",
	32: "\r\n                <y><a href=\"",
	33: "\">\u7ba1\u7406</a></y>\r\n                ",
	34: "\r\n            </li>\r\n            <li>\r\n                <p>\u7ecf\u9a8c</p>\r\n                <span>",
	35: "(",
	36: " ",
	37: "</a>)</span></li>\r\n            <li>\r\n                <p>\u91d1\u5e01</p>\r\n                <span>",
	38: "</span></li>\r\n            <li>\r\n                <p>\u8eab\u4efd</p>\r\n                <span><a href=\"#\">",
	39: "</a> ",
	40: "  ",
	41: "</span></li>\r\n            <li>\r\n                <p>\u6743\u9650</p>\r\n                <span>",
	42: "</span></li>\r\n            ",
	43: "\r\n            <li class=\"banzhu\">\r\n                <p>\u7248\u4e3b</p>\r\n                <span>",
	44: "</span></li>\r\n            ",
	45: "\r\n            <li class=\"banzhu\">\r\n                <p>\u5bb6\u65cf</p>\r\n                <span><a href=\"#\">",
	46: "</a></span></li>\r\n        </ul>\r\n    </div>\r\n    <div class=\"userinfoerjicd\">\r\n        <li>",
	47: "\r\n            <img src=\"/Template/default/useinfo/ql.png\" alt=\".\" /><br/>\u60c5\u4fa3</a></li>\r\n        <li>",
	48: "\r\n            <img src=\"/Template/default/useinfo/haoy.png\" alt=\".\" /><br/>\u597d\u53cb</a></li>\r\n \r\n        <li>",
	49: "\r\n            <img src=\"/Template/default/useinfo/guangbo.png\" alt=\".\" /><br/>\u5e7f\u64ad</a></li>\r\n        <li>",
	50: "\r\n            <img src=\"/Template/default/useinfo/ziliao.png\" alt=\".\" /><br/>\u8d44\u6599</a></li>\r\n    </div>\r\n    <div class=\"userinfoxcd\">\r\n        <ul>\r\n            <div class=\"userinfoxc\">\r\n                <div class=\"userinfoxcti\">\r\n                    <p>",
	51: "\u7684\u52a8\u6001</p>\r\n                    <y>",
	52: "</y>\r\n                </div>\r\n                <div class=\"userinfoxcimg\">\r\n                    ",
	53: "\r\n                </div>\r\n            </div>\r\n        </ul>\r\n    </div>\r\n    <div class=\"userinfoxcd\">\r\n        <ul>\r\n            <div class=\"userinfoxc\">\r\n                <div class=\"userinfoxcti\">\r\n                    <p>",
	54: "\u7684\u5fae\u535a</p>\r\n                    <y>",
	55: "</y>\r\n                </div>\r\n                <div class=\"userinfoline5\">\r\n                    ",
	56: "\r\n                </div>\r\n            </div>\r\n        </ul>\r\n    </div>\r\n    <div class=\"userinfoxcd\">\r\n        <ul>\r\n            <div class=\"userinfoxc\">\r\n                <div class=\"userinfoxcti\">\r\n                    <p>",
	57: "\u7684\u76f8\u518c</p>\r\n                    <y>",
	58: "</a></y>\r\n                </div>\r\n                <div class=\"userinfoxcimg\">\r\n                    ",
	59: "\r\n                </div>\r\n            </div>\r\n        </ul>\r\n    </div>\r\n    <div class=\"userinfoxcd\">\r\n        <ul>\r\n            <div class=\"userinfoxc\">\r\n                <div class=\"userinfoxcti\">\r\n                    <p>\u7559\u8a00\u677f</p>\r\n                    <y>",
	60: "</y>\r\n                </div>\r\n                ",
	61: "\r\n\r\n\r\n                <form name=\"f5\" action=\"",
	62: "bbs/userguessbook.aspx\" method=\"post\">\r\n                    <input type=\"text\" class=\"txt\" name=\"content\" maxlength=\"300\" style=\"width: 72%; height: 22px; margin-left: 7px;\" placeholder=\"\u6211\u6765\u8e29\u8e29\" size=\"8\" />\r\n                    <input type=\"hidden\" name=\"action\" value=\"add\" /><input type=\"hidden\" name=\"actiontoken\" value=\"",
	63: "\" /><input type=\"hidden\" name=\"touserid\" value=\"",
	64: "\" /><input type=\"hidden\" name=\"siteid\" value=\"",
	65: "\" /><input type=\"hidden\" name=\"classid\" value=\"",
	66: "\" /><input type=\"hidden\" name=\"sid\" value=\"",
	67: "\" /><input type=\"submit\" style=\"width: 20%; height: 30px;\" value=\"\u6211\u8981\u7559\u8a00\" />\r\n                </form>\r\n            </div>\r\n    </div>\r\n    </ul>\r\n</div>\r\n\r\n\r\n\r\n\r\n<script src=\"/Template/kelink_default_2_1.0/modern/modern.js?v=20260805-2\"></script>\n\n",
	68: "\r\n\r\n\r\n",
}

func RenderWAPReferenceUserInfo(s *auth.WAPReferenceUserInfoState, p WAPReferenceUserInfoRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPReferenceUserInfoPending)
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	lit := func(index int) {
		if value := wapReferenceUserInfoLiterals[index]; value != "" {
			r.literal(value)
		}
	}
	num := func(value int64) legacy.Text { return t(strconv.FormatInt(value, 10)) }
	checkModel := func(model any) {
		if model == nil || reflect.ValueOf(model).Kind() == reflect.Pointer && reflect.ValueOf(model).IsNil() {
			personalRenderNull()
		}
	}
	text := func(model any, name string) legacy.Text {
		checkModel(model)
		read := p.UserText
		if read == nil {
			read = auth.WAPUserModelAccessors().UserText
		}
		return personalRenderMust(read(model, name))
	}
	number := func(model any, name string) int64 {
		checkModel(model)
		read := p.UserNumber
		if read == nil {
			read = auth.WAPUserModelAccessors().UserNumber
		}
		return personalRenderMust(read(model, name))
	}
	ut := func(name string) legacy.Text { return text(s.Target, name) }
	st := func(name string) legacy.Text { return text(s.Site, name) }
	un := func(name string) int64 { return number(s.Target, name) }
	unum := func(name string) legacy.Text { return num(un(name)) }
	call := func(fn func() (legacy.Text, error)) legacy.Text { r.need(fn != nil); return personalRenderMust(fn()) }
	pair := func(fn func(legacy.Text, legacy.Text) (legacy.Text, error), a, b legacy.Text) legacy.Text {
		r.need(fn != nil)
		return personalRenderMust(fn(a, b))
	}
	rank := func(fn func(legacy.Text, int64, int64, legacy.Text) (legacy.Text, error), levels legacy.Text, expr, money int64, typ legacy.Text) legacy.Text {
		r.need(fn != nil)
		return personalRenderMust(fn(levels, expr, money, typ))
	}
	summary := s.Summary
	if summary == nil {
		summary = &auth.WAPReferenceUserInfoSummary{ShowClan: legacy.Text{}}
	}
	sameID := func() bool { return (s.UserID == nil) == (s.ToUserID == nil) && slices.Equal(s.UserID, s.ToUserID) }
	writeText := func(value legacy.Text) { r.write(func() legacy.Text { return value }) }
	// The saved original HTTP response starts at DOCTYPE; the parser does not
	// emit directive-only whitespace (literal indices 1/2). Do not fake Clear.
	r.write(func() legacy.Text {
		first := call(p.DisplayNickname)
		second := call(p.DisplayNickname)
		third := call(p.DisplayNickname)
		title := r.lang(cat(first, t("\u7a7a\u95f4|"), second, t("\u7a7a\u95f4|"), third, t(" Zome")))
		r.need(p.Top != nil)
		return personalRenderMust(p.Top(title, s.WML))
	})
	ta := t("TA")
	nicknameLink := cat(s.HTTPStart, t("bbs/ModifyNick.aspx?siteid="), s.SiteID)
	if sameID() {
		ta = t("\u6211")
	} else {
		nicknameLink = cat(s.HTTPStart, t("bbs/userinfomore.aspx?siteid="), s.SiteID, t("&touserid="), s.ToUserID)
		if un("sex") == 1 {
			ta = t("\u4ed6")
		} else if un("sex") == 0 {
			ta = t("\u5979")
		}
	}
	if p.UnifiedStyle {
		r.literal("\r\n\r\n\r\n<div class=\"userinfoqj\">\n\r\n    <div class=\"userinfotop\">\r\n        <li>")
	} else {
		lit(3)
		r.write(func() legacy.Text { return cat(s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID) })
		lit(4)
	}
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("\"> <img src=\"/Template/default/useinfo/home.png\" alt=\".\" /></a>"))
	})
	lit(5)
	r.write(func() legacy.Text { return call(p.DisplayNickname) })
	lit(6)
	r.literal("<a href=\"javascript:window.history.back();\"><img src=\"/Template/default/useinfo/fh.png\" alt=\".\"/></a>")
	lit(7)
	if sameID() {
		lit(8)
		r.write(func() legacy.Text { return s.HTTPStart })
		lit(9)
		r.write(func() legacy.Text { return s.SiteID })
		lit(10)
		r.write(func() legacy.Text { return s.ClassID })
		lit(11)
		r.write(func() legacy.Text { return pair(p.Background, s.SiteID, s.ToUserID) })
		lit(12)
	} else {
		lit(13)
		r.write(func() legacy.Text { return pair(p.Background, s.SiteID, s.ToUserID) })
		lit(14)
	}
	lit(15)
	r.write(func() legacy.Text { return num(summary.Fans) })
	lit(16)
	r.write(func() legacy.Text { return unum("zoneCount") })
	lit(17)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("bbs/FriendList.aspx?action=addfriend&amp;friendtype=0&amp;siteid="), s.SiteID, t("&amp;touserid="), s.ToUserID, t("&amp;backurl="), t(legacy.URLEncode(s.BackURL)), t("\" class=\"userinfozan\"></a>"))
	})
	lit(18)
	r.write(func() legacy.Text {
		return cat(t("<a href=\"/bbs/messagelist_add.aspx?action=gomod&touseridlist="), s.ToUserID, t("&siteid="), s.SiteID, t("&classid="), s.ClassID, t("\" class=\"userinfoxin\" style=\"color: #fff;\">\u53d1\u79c1\u4fe1</a>"))
	})
	lit(19)
	r.write(func() legacy.Text { start := s.HTTPStart; head := ut("headimg"); return pair(p.HeadImage, start, head) })
	lit(20)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), nicknameLink, t("\">"), call(p.DisplayNickname), t("</a>  "))
	})
	lit(21)
	icon := "miss-off.png"
	if un("sex") == 1 && personalRenderEqual(ut("isonline"), "1") {
		icon = "mr.png"
	} else if un("sex") == 1 && personalRenderEqual(ut("isonline"), "0") {
		icon = "mr-off.png"
	} else if un("sex") == 0 && personalRenderEqual(ut("isonline"), "1") {
		icon = "miss.png"
	}
	r.literal("<img src=\"/Template/default/useinfo/" + icon + "\" alt=\".\" />")
	lit(22)
	r.write(func() legacy.Text { return r.convert(ut("remark")) })
	lit(23)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("bbs/book_list.aspx?action=search&amp;siteid="), s.SiteID, t("&amp;classid=0&amp;key="), s.ToUserID, t("&amp;type=pub\">"), unum("bbsCount"), t("</a>"))
	})
	lit(24)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("bbs/book_re_my.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid=0&amp;touserid="), s.ToUserID, t("\">"), unum("bbsReCount"), t("</a>"))
	})
	lit(25)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("album/myalbum.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;touserid="), s.ToUserID, t("\">"), num(summary.AlbumCount), t("</a>"))
	})
	lit(26)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("rizhi/book_list.aspx?siteid="), s.SiteID, t("&classid=0&myfriends=0&touserid="), s.ToUserID, t("\">"), num(summary.RizhiCount), t("</a>"))
	})
	lit(27)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("bbs/userguessbook.aspx?action=search&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.ToUserID, t("\">"), num(summary.GuessBookCount), t("</a>"))
	})
	lit(28)
	r.write(func() legacy.Text { return unum("userid") })
	r.write(func() legacy.Text {
		start := s.HTTPStart
		levels := st("lvlTimeImg")
		times := un("LoginTimes")
		r.need(p.OLTimePic != nil)
		return personalRenderMust(p.OLTimePic(start, levels, times))
	})
	lit(30)
	r.write(func() legacy.Text {
		id := unum("userid")
		names := ut("moneyname")
		version := st("Version")
		r.need(p.SiteDefault != nil)
		limit := personalRenderMust(p.SiteDefault(version, 47))
		r.need(p.Medal != nil)
		return personalRenderMust(p.Medal(id, names, limit, s.WML))
	})
	lit(31)
	if s.IsAdmin {
		lit(32)
		r.write(func() legacy.Text {
			return cat(s.HTTPStart, t("xinzhang/book_view_my.aspx?siteid="), s.SiteID, t("&classid="), s.ClassID)
		})
		lit(33)
	}
	lit(34)
	r.write(func() legacy.Text { return unum("expr") })
	lit(35)
	r.write(func() legacy.Text {
		levels := st("lvlNumer")
		expr := un("expr")
		money := un("money")
		return rank(p.Level, levels, expr, money, s.Type)
	})
	lit(36)
	r.write(func() legacy.Text {
		prefix := cat(t(" <a href=\""), s.HTTPStart, t("bbs/tolvlInfo.aspx?siteid="), s.SiteID, t("&backurl=bbs%2fuserinfo.aspx%3fsiteid%3d"), s.SiteID, t("%26amp%3btouserid%3d"), s.UserID, t("\">"))
		levels := st("lvlNumer")
		expr := un("expr")
		money := un("money")
		return cat(prefix, rank(p.Handle, levels, expr, money, s.Type))
	})
	lit(37)
	r.write(func() legacy.Text { return call(p.MoneyText) })
	r.write(func() legacy.Text { return call(p.MoneyActions) })
	lit(38)
	r.write(func() legacy.Text {
		prefix := cat(t("<a href=\""), s.HTTPStart, t("bbs/toGroupInfo.aspx?siteid="), s.SiteID, t("\">"))
		id := ut("idname")
		return cat(prefix, pair(p.MyID, id, s.Lang), t("</a>"))
	})
	lit(39)
	sexLabel := "\u5973|\u5973|Female"
	if un("sex") == 1 {
		sexLabel = "\u7537|\u7537|Male"
	}
	r.write(func() legacy.Text { return r.lang(t(sexLabel)) })
	lit(40)
	r.write(func() legacy.Text { return call(p.AgeText) })
	lit(41)
	r.write(func() legacy.Text { return s.IDType })
	lit(42)
	if !personalRenderEqual(s.AdminClass, "") {
		lit(43)
		r.write(func() legacy.Text { return s.AdminClass })
		lit(44)
	}
	lit(45)
	r.write(func() legacy.Text { return summary.ShowClan })
	lit(46)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("yuehui/book_list.aspx?key="), s.UserID, t("&type=touserid&action=search&siteid="), s.SiteID, t("&classid="), s.ClassID, t("\">"))
	})
	lit(47)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("bbs/FriendList.aspx?siteid="), s.SiteID, t("&classid="), s.ClassID, t("&friendtype=0&backurl="), t(legacy.URLEncode(s.BackURL)), t("\">"))
	})
	lit(48)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("guangbo/Book_List.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;touserid="), s.ToUserID, t("\">"))
	})
	lit(49)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("bbs/userinfomore.aspx?siteid="), s.SiteID, t("&amp;touserid="), s.ToUserID, t("&amp;backurl="), t(legacy.URLEncode(s.BackURL)), t("\">"))
	})
	lit(50)
	writeText(ta)
	lit(51)
	r.write(func() legacy.Text {
		return cat(t("<a  href=\""), s.HTTPStart, t("bbs/book_list_log.aspx?action=my&amp;siteid="), s.SiteID, t("&amp;classid=0&amp;touserid="), s.ToUserID, t("\">\u66f4\u591a</a>"))
	})
	lit(52)
	for i := 0; i < len(summary.Logs); i++ {
		r.write(func() legacy.Text {
			r.need(p.DateText != nil)
			date := personalRenderMust(p.DateText(summary.Logs[i].OperTime, s.Lang, 1))
			return cat(date, t("\u524d"), personalRenderReplace(summary.Logs[i].LogInfo, "[sid]", s.SID), t("<br/>"))
		})
	}
	if summary.Logs == nil {
		r.literal("(\u6682\u65e0\u52a8\u6001)")
	}
	lit(53)
	writeText(ta)
	lit(54)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("rizhi/book_list.aspx?siteid="), s.SiteID, t("&classid=0&myfriends=0&touserid="), s.ToUserID, t("\">\u66f4\u591a</a>"))
	})
	lit(55)
	for _, item := range summary.Rizhi {
		title := item.Title
		if title == nil {
			title = legacy.Text{}
		}
		if len(title) > 20 {
			title = title[:20]
		}
		r.write(func() legacy.Text {
			r.need(p.HTMLText != nil)
			return cat(t("<a href=\""), s.HTTPStart, t("rizhi/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), num(item.ClassID), t("&amp;id="), num(item.ID), t("\">"), personalRenderMust(p.HTMLText(title)), t("</a><br/>"))
		})
	}
	if summary.Rizhi == nil {
		r.literal("(\u6682\u65e0\u5fae\u535a)")
	}
	lit(56)
	writeText(ta)
	lit(57)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("album/myalbum.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;touserid="), s.ToUserID, t("\">\u66f4\u591a</a>"))
	})
	lit(58)
	for i, item := range summary.Album {
		r.write(func() legacy.Text {
			return cat(t("<a href=\""), s.HTTPStart, t("album/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), num(item.ClassID), t("&amp;id="), num(item.ID), t("\"><img src=\""), s.HTTPStart, t("album/"), item.Image, t("\" alt=\"load...\"/></a> "))
		})
		if i == len(summary.Album)-1 {
			s.StrHTML = append(s.StrHTML, t("<br/>")...)
		}
	}
	if summary.Album == nil {
		r.literal("(\u6682\u65e0\u76f8\u7247)<br/>")
	}
	lit(59)
	r.write(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("bbs/userguessbook.aspx?action=search&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.ToUserID, t("\">\u66f4\u591a</a>"))
	})
	lit(60)
	gb := legacy.Text{}
	for _, item := range summary.Guestbook {
		gb = append(gb, cat(t("<div class=\"userinfoliuyan\">"), item.Content, t("</div>"))...)
	}
	if summary.Guestbook == nil {
		s.StrHTML = append(s.StrHTML, t("(\u6682\u65e0\u7559\u8a00)<br/>")...)
	} else {
		r.write(func() legacy.Text { return r.convert(gb) })
	}
	lit(61)
	r.write(func() legacy.Text { return s.HTTPStart })
	lit(62)
	r.write(func() legacy.Text { return call(p.GuestbookToken) })
	lit(63)
	r.write(func() legacy.Text { return s.ToUserID })
	lit(64)
	r.write(func() legacy.Text { return s.SiteID })
	lit(65)
	r.write(func() legacy.Text { return s.ClassID })
	lit(66)
	r.write(func() legacy.Text { return s.SID })
	if p.UnifiedStyle {
		r.literal(strings.Replace(wapReferenceUserInfoLiterals[67], "<script src=\"/Template/kelink_default_2_1.0/modern/modern.js?v=20260805-2\"></script>", "", 1))
	} else {
		lit(67)
	}
	r.write(func() legacy.Text { r.need(p.Down != nil); return personalRenderMust(p.Down(s.WML)) })
	lit(68)
	return false, nil
}
