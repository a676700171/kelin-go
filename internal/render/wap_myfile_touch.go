package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Presentation values come from the existing MyFile helpers and loaded models.
// No newer authentication, counters, membership or payment rules are imported.
type wapMyFileTouchData struct {
	Nickname, Username, Remark, Avatar, ID, Online    legacy.Text
	MoneyName, Money, Bank, Experience, Level, Handle legacy.Text
	Identity, EndTime, Role, Medal, RMB               legacy.Text
	Sex                                               int64
}

func wapMyFileTouchBody(s *auth.WAPMyFileState, d wapMyFileTouchData) legacy.Text {
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	body := legacy.Text{}
	put := func(values ...legacy.Text) { body = append(body, cat(values...)...) }
	url := func(path string, args ...legacy.Text) legacy.Text {
		return cat(s.HTTPStart, t(path), cat(args...), t("&amp;sid="), s.SID)
	}
	link := func(path, label string, args ...legacy.Text) legacy.Text {
		return cat(t(`<a href="`), url(path, args...), t(`">`+label+`</a>`))
	}
	row := func(label string, value legacy.Text) {
		put(t(`<div class="list"><li>`+label+`</li><p class="Output">`), value, t(`</p></div>`))
	}
	menu := func(icon, path, label string, args ...legacy.Text) {
		put(t(`<div class="list"><a href="`), url(path, args...), t(`"><i><img alt="" src="/Template/default/img/`+icon+`"></i><span>`+label+`</span></a></div>`))
	}
	put(WAPTouchAssets())
	// The restored default theme positions r-item absolutely for its older
	// avatar size. This card uses flex layout at both modern breakpoints.
	put(t(`<style class="kl-runtime-assets">.kl-modern-myfile .fileuser .r-item{position:static;inset:auto}.kl-modern-myfile .fileuser .Head{float:none}</style>`))
	put(t(`<header class="kl-runtime-topbar"><a class="kl-runtime-topbar__brand" href="`), url("wapindex.aspx?siteid=", s.SiteID), t(`"><span>AI 社区</span></a><div class="kl-runtime-topbar__actions">`),
		link("bbs/messagelist.aspx?siteid=", "消息", s.SiteID, t("&amp;classid=0&amp;types=0")),
		link("waplogout.aspx?siteid=", "退出", s.SiteID), t(`</div></header>`))
	put(t(`<div class="myfile kl-modern-myfile"><div class="fileuser"><div class="Head">`), d.Avatar,
		t(`</div><div class="r-item"><div class="name">`), d.Nickname, t(` <span class="Sex"><img alt="" src="/Template/default/useinfo/`))
	if d.Sex == 1 {
		put(t(`Mr.png`))
	} else {
		put(t(`miss.png`))
	}
	put(t(`"></span></div><p>`), d.Remark, t(`</p></div></div><div class="type mb">`))
	put(t(`<a href="`), url("bbs/messagelist.aspx?siteid=", s.SiteID, t("&amp;classid=0&amp;types=0")), t(`">信箱`))
	if personalRenderMust(legacy.ParseInt64(s.MessageCount.String())) > 0 {
		put(t(`<span class="Mail">`), s.MessageCount, t(`</span>`))
	}
	put(t(`</a>`))
	put(link("bbs/FriendList.aspx?siteid=", "好友", s.SiteID, t("&amp;classid=0&amp;friendtype=0")),
		link("bbs/myfav.aspx?siteid=", "收藏", s.SiteID, t("&amp;classid=0")),
		link("bbs/userinfo.aspx?siteid=", "空间", s.SiteID, t("&amp;touserid="), s.UserID), t(`</div>`))
	row("ID", cat(d.ID, d.Online))
	row("用户名", d.Username)
	row("身份", cat(d.Identity, t(` <a href="`), url("bbs/toGroupInfo.aspx?siteid=", s.SiteID), t(`">`), d.EndTime, t(`</a>`)))
	row("权限", d.Role)
	put(t(`<div id="myfilejb" role="button" tabindex="0" aria-controls="Money" aria-expanded="false"><div class="list"><li>`), d.MoneyName, t(`</li><div class="filezk"></div><p class="Output">`), d.Money, t(`</p></div></div><div class="listcd" id="Money">`))
	put(link("bbs/banklist.aspx?siteid=", "明细", s.SiteID, t("&amp;classid=0&amp;key="), s.UserID),
		link("chinabank_wap/RMBtoMoney.aspx?siteid=", "购买", s.SiteID),
		link("bbs/tomoney.aspx?siteid=", "转账", s.SiteID), link("bbs/tomybankmoney.aspx?siteid=", "银行", s.SiteID), t(`</div>`))
	row("银行存款", d.Bank)
	put(t(`<div id="myfilermb" role="button" tabindex="0" aria-controls="rmb" aria-expanded="false"><div class="list"><li>RMB</li><div class="filezk"></div><p class="Output">`), d.RMB, t(`</p></div></div><div class="listrmb" id="rmb">`))
	put(link("chinabank_wap/banklist.aspx?siteid=", "明细", s.SiteID, t("&amp;tositeid="), s.SiteID, t("&amp;touserid="), s.UserID),
		link("chinabank_wap/selbank_wap.aspx?siteid=", "充值", s.SiteID), t(`</div>`))
	row("经验", d.Experience)
	row("等级", d.Level)
	row("头衔", d.Handle)
	put(t(`<div class="list mb"><li>勋章</li><p class="Output">`), d.Medal,
		link("xinzhang/book_list.aspx?siteid=", "购买", s.SiteID, t("&amp;classid=0")),
		link("xinzhang/book_view_my.aspx?siteid=", "管理", s.SiteID, t("&amp;classid=0")), t(`</p></div>`))
	menu("tiezi.png", "bbs/book_list.aspx?action=search&amp;siteid=", "我的帖子", s.SiteID, t("&amp;classid=0&amp;key="), s.UserID, t("&amp;type=pub"))
	menu("huitie.png", "bbs/book_re_my.aspx?action=class&amp;siteid=", "我的回帖", s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.UserID, t("&amp;"))
	menu("img.png", "album/myalbum.aspx?siteid=", "我的相册", s.SiteID, t("&amp;touserid="), s.UserID)
	menu("weibo.png", "rizhi/myrizhi.aspx?siteid=", "微博日志", s.SiteID, t("&amp;touserid="), s.UserID)
	menu("jiazu.png", "clan/main.asp?siteid=", "我的家族", s.SiteID, t("&amp;classid=0"))
	menu("icon_friendsnews.png", "bbs/userguessbook.aspx?action=search&amp;siteid=", "留言管理", s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.UserID)
	menu("icon_qiandao.png", "bbs/modifyuserinfo.aspx?siteid=", "修改资料", s.SiteID)
	put(t(`<div id="myfilemore" role="button" tabindex="0" aria-controls="more" aria-expanded="false"><div class="list mb"><i><img alt="" src="/Template/default/img/shezhi.png"></i><span>其他功能</span><div class="filezk"></div></div></div><div class="listmore" id="more">`))
	put(link("bbs/FriendList.aspx?siteid=", "我的追求", s.SiteID, t("&amp;classid=0&amp;friendtype=2")),
		link("bbs/FriendList.aspx?siteid=", "追求我的", s.SiteID, t("&amp;classid=0&amp;friendtype=4")),
		link("yuehui/book_list.aspx?key=", "我的约会", s.UserID, t("&amp;type=touserid&amp;action=search&amp;siteid="), s.SiteID, t("&amp;classid=0")),
		link("bbs/FriendList.aspx?siteid=", "我的黑名单", s.SiteID, t("&amp;classid=0&amp;friendtype=1")),
		link("fun/marry.asp?siteid=", "婚姻家汽车", s.SiteID, t("&amp;classid=0")),
		link("bbs/shareSite.aspx?siteid=", "推荐奖励", s.SiteID),
		link("bbs/tomoneyinfo.aspx?siteid=", "获取消费规则", s.SiteID),
		link("bbs/tolvlinfo.aspx?siteid=", "经验头衔等级", s.SiteID),
		link("bbs/toGroupInfo.aspx?siteid=", "购买身份级别", s.SiteID),
		link("bbs/toDefine.aspx?siteid=", "浏览定制", s.SiteID), t(`</div></div>`))
	// Event handlers only expand the original menus; they never submit requests.
	put(t(`<script>(function(){document.querySelectorAll('.kl-modern-myfile [aria-controls]').forEach(function(el){if(el.hasAttribute('data-kl-myfile-bound'))return;el.setAttribute('data-kl-myfile-bound','1');function toggle(){var panel=el.closest('.kl-modern-myfile').querySelector('#'+el.getAttribute('aria-controls'));if(panel){var open=panel.classList.toggle('show');el.setAttribute('aria-expanded',String(open));}}el.addEventListener('click',toggle);el.addEventListener('keydown',function(e){if(e.key==='Enter'||e.key===' '){e.preventDefault();toggle();}});});})();</script>`))
	return body
}

func wapMyFileTouchFooter(s *auth.WAPMyFileState, encode func(legacy.Text) legacy.Text) legacy.Text {
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	link := func(path, label string, extra ...legacy.Text) legacy.Text {
		query := cat(s.SiteID, cat(extra...), t("&amp;sid="), s.SID)
		if path == "wapstyle/lang.html" {
			query = cat(s.SiteID, t("&amp;sid="), s.SID, cat(extra...))
		}
		return cat(t(`<div class="list"><a href="`), s.HTTPStart, t(path+"?siteid="), query, t(`">`+label+`</a></div>`))
	}
	return cat(link("wapstyle/lang.html", "选择语言", t("&amp;backurl="), encode(cat(t("myfile.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID))),
		link("waplogout.aspx", "安全退出"), link("wapindex.aspx", "返回上级", t("&amp;classid="), s.ClassID), link("wapindex.aspx", "返回首页", t("&amp;classid=0")))
}
