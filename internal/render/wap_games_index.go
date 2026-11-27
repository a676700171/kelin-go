package render

import (
	"fmt"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPGamesIndexRenderSteps struct {
	WAPMobileAdminRenderSteps
	ReferenceTemplate bool
	TodayState        func(string, string) (legacy.Text, error)
	IsCheckManager    func(legacy.Text, legacy.Text) (bool, error)
}

type wapGamesIndexItem struct {
	game, image, title, path, extraTitle, extraPath string
	description, countLabel, moneyLabel             string
	line, moneySpaces                               int
}

var wapGamesIndexItems = []wapGamesIndexItem{
	{"waBao", "wabao/wabao.gif", "\u6316\u5b9d\u7adf\u731c", "games/waBao/index.aspx", "\u5386\u53f2\u5f00\u5956", "games/wabao/book_list.aspx", "", "\u4eca\u65e5\u4e0b\u6ce8\u603b\u6570:", "\u4eca\u65e5\u4e0b\u6ce8\u603b\u91cf:", 1, 0},
	{"happyTen", "happyten/10.gif", "\u5feb\u4e50\u5341\u5206", "games/happyTen/index.aspx", "\u5386\u53f2\u5f00\u5956", "games/happyTen/book_list.aspx", "", "\u4eca\u65e5\u4e0b\u6ce8\u603b\u6570:", "\u4eca\u65e5\u4e0b\u6ce8\u603b\u91cf:", 2, 0},
	{"stone", "stone/st.gif", "\u75af\u72c2\u77f3\u5934", "games/stone/index.aspx", "\u516c\u5f00\u53eb\u677f", "games/stone/add.aspx", "", "\u4eca\u65e5\u75af\u72c2\u603b\u6570:", "\u4eca\u65e5\u77f3\u5934\u603b\u91cf:", 2, 0},
	{"touzi", "touzi/sz.gif", "\u6fc0\u60c5\u9ab0\u5b50", "games/touzi/index.aspx", "\u6fc0\u60c5\u7684\u5c81\u6708", "games/touzi/book_list.aspx", "", "\u4eca\u65e5\u63b7\u9ab0\u603b\u6b21\u6570:", "\u4eca\u65e5\u63b7\u9ab0\u603b\u91d1\u989d:", 1, 1},
	{"apple", "apple/apple.gif", "\u82f9\u679c\u673a", "games/apple/index.aspx", "\u73a9\u6cd5", "games/apple/info.aspx", "", "\u4eca\u65e5\u6295\u6ce8\u603b\u6b21\u6570:", "\u4eca\u65e5\u6295\u6ce8\u603b\u91d1\u989d:", 2, 2},
	{"quankun", "quankun/qkb.gif", "\u4e7e\u5764\u5b9d", "games/quankun/index.aspx", "\u89c4\u5219", "games/quankun/info.aspx", "", "\u4eca\u65e5\u538b\u6ce8\u603b\u6b21\u6570:", "\u4eca\u65e5\u538b\u6ce8\u603b\u91d1\u989d:", 1, 2},
	{"chuiniu", "chuiniu/dh.gif", "\u75af\u72c2\u5439\u725b", "games/chuiniu/index.aspx", "\u653e\u72e0\u8bdd", "games/chuiniu/add.aspx", "", "\u4eca\u65e5\u4f20\u64ad\u5927\u8bdd\u603b\u6570:", "\u4eca\u65e5\u4f20\u64ad\u5927\u8bdd\u91d1\u989d:", 2, 2},
	{"war", "war/jt.gif", "\u63a0\u593a\u519b\u56e2", "games/war/index.aspx", "\u5175\u6cd5", "games/war/info.aspx", "", "\u4eca\u65e5\u5c06\u519b\u603b\u51fa\u5f81:", "\u4eca\u65e5\u5c06\u519b\u603b\u7f34\u83b7:", 1, 2},
	{"lucky28", "lucky28/luck28.gif", "\u5e78\u8fd028\uff01", "games/lucky28/index.aspx", "", "", "\u770b\u770b\u4eca\u5929\u8c01\u662f\u5e78\u8fd0\u5927\u8d62\u5bb6\uff01 <br/>", "\u4eca\u65e5\u6295\u6ce8\u603b\u6b21\u6570:", "\u4eca\u65e5\u6295\u6ce8\u603b\u91d1\u989d:", 2, 1},
	{"shoot", "shoot/ball.gif", "\u75af\u72c2\u5c04\u95e8", "games/shoot/index.aspx", "", "", "\u8d85\u7ea7\u523a\u6fc0\u7684\u75af\u72c2\u5c04\u95e8\uff0c\u8ba9\u60a8\u4f53\u4f1a\u8db3\u7403\u7684\u4e50\u8da3\uff0c\u8d5a\u5e01\u591a\u591a\uff01 <br/>", "\u4eca\u65e5\u75af\u72c2\u5c04\u95e8\u603b\u6b21\u6570:", "\u4eca\u65e5\u75af\u72c2\u5c04\u95e8\u603b\u91d1\u989d:", 1, 2},
	{"horse", "horse/2.gif", "\u8d5b\u9a6c\u573a", "games/horse/index.aspx", "", "", "\u75af\u72c2\u523a\u6fc0\uff0c\u723d\uff0c\u8d5a\u5e01\u591a\u591a\uff01 <br/>", "\u4eca\u65e5\u6295\u6ce8\u603b\u6b21\u6570:", "\u4eca\u65e5\u6295\u6ce8\u603b\u91d1\u989d:", 2, 1},
	{"egg", "egg/egg.gif", "\u7838\u91d1\u86cb", "games/egg/index.aspx", "", "", "\u9ad8\u8d54\u7387\uff0c\u5feb\u901f\u81f4\u5bcc\u7684\u597d\u9014\u5f84\uff01<br/>", "\u4eca\u65e5\u73a9\u5bb6\u603b\u6b21\u6570:", "\u4eca\u65e5\u7838\u91d1\u603b\u91d1\u989d:", 1, 1},
	{"", "/netImages/jz.gif", "\u5bb6\u65cf\u4e89\u9738", "clan/main.aspx", "", "", "\u4e0d\u540c\u5bb6\u65cf\u4e4b\u95f4\u4e89\u9738\uff0c\u53ef\u8ba9\u81ea\u5df1\u7684\u5bb6\u65cf\u96c4\u8d77\u6765\u3002", "", "", 2, 0},
}

func RenderWAPGamesIndex(s *auth.WAPGamesIndexState, p WAPGamesIndexRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.Class == nil {
		personalRenderNull()
	}
	if !p.ReferenceTemplate {
		return false, auth.ErrWAPGamesIndexPending
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPGamesIndexPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}
	x := legacy.TextFromString
	r.write(func() legacy.Text { return h.top(s.Class.Name) })
	wml := personalRenderEqual(s.Ver, "1")
	body := legacy.Text{}
	add := func(v ...legacy.Text) { body = append(body, bookReplyRenderConcat(v...)...) }
	literal := func(v string) { add(x(v)) }
	if wml {
		add(x("<p align=\""), s.Class.Position, x("\">"))
	}
	if !personalRenderEqual(s.Class.SiteImg, "UploadFiles/no.gif") && !personalRenderEqual(s.Class.SiteImg, "NetImages/no.gif") {
		if !wml {
			literal("<div class=\"logo\">")
		}
		add(x("<img src=\""), s.HTTPStart, s.Class.SiteImg, x("\" alt=\"LOGO\"/>"))
		if wml {
			literal("<br/>")
		} else {
			literal("</div>")
		}
	}
	appendOptional := func(value legacy.Text) {
		if !personalRenderEqual(value, "") {
			add(value)
			if wml {
				literal("<br/>")
			}
		}
	}
	appendOptional(s.Class.Introduce)
	if s.Ad == nil {
		personalRenderNull()
	}
	appendOptional(s.Ad.SecondShowTop)
	anchor := func(path, title string, extra legacy.Text) {
		add(x("<a href=\""), s.HTTPStart, x(path+"?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, extra, x("\">"+title+"</a>"))
	}
	today := p.TodayState
	if today == nil {
		today = s.GetTodayState
	}
	for i, item := range wapGamesIndexItems {
		if wml && i > 0 {
			literal("--------<br/>")
		} else if !wml {
			literal(fmt.Sprintf("<div class=\"line%d\">", item.line))
		}
		literal("<img src=\"" + item.image + "\" alt=\"PIC\"/>")
		anchor(item.path, item.title, x(""))
		if item.extraPath != "" {
			literal(".")
			extra := x("")
			if item.game == "touzi" {
				extra = bookReplyRenderConcat(x("&amp;touserid="), s.UserID)
			}
			anchor(item.extraPath, item.extraTitle, extra)
		}
		if item.game == "war" {
			add(x(".<a href=\""), s.HTTPStart, x("games/rank/book_list.aspx?id=war&amp;type=0&amp;classid="), s.ClassID, x("&amp;siteid="), s.SiteID)
			if !wml {
				add(x("&amp;sid="), s.SID)
			}
			literal("\">\u7cbe\u82f1</a>")
		}
		if i == 4 || i == 6 || i == 7 || i == 8 || i == 9 || i == 11 || i == 12 {
			literal(" <br/>")
		} else {
			literal("<br/>")
		}
		literal(item.description)
		if item.game == "" {
			if wml {
				literal("<br/>")
			}
		} else {
			literal(item.countLabel)
			add(personalRenderMust(today(item.game, "1")))
			if i >= 5 {
				literal(" ")
			}
			literal("\u6b21 <br/>")
			literal(item.moneyLabel)
			add(personalRenderMust(today(item.game, "2")))
			site, ok := s.Site.(*auth.WAPUserModel)
			if !ok || site == nil {
				personalRenderNull()
			}
			add(site.SiteMoneyName, x(strings.Repeat(" ", item.moneySpaces)+"<br/>"))
		}
		if !wml {
			literal("</div>")
		}
	}
	appendOptional(s.Ad.SecondShowDown)
	if !wml {
		literal("<div class=\"btBox\"><div class=\"bt2\">")
	}
	add(x("<a href=\""), s.HTTPStart, x("wapindex.aspx?siteid="), s.SiteID, x(fmt.Sprintf("&amp;classid=%d\">\u8fd4\u56de\u4e0a\u7ea7</a> ", s.Class.ParentID)))
	add(x("<a href=\""), s.HTTPStart, x("wapindex.aspx?siteid="), s.SiteID, x("&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a>"))
	if wml {
		add(h.vs())
		if !personalRenderEqual(s.Class.DownTip, "") {
			add(x("<br/>"), s.Class.DownTip)
		}
		literal("</p>")
	} else {
		literal("</div></div>")
		add(s.Class.DownTip)
		r.need(p.IsCheckManager != nil)
		if personalRenderMust(p.IsCheckManager(x("|00|01|"), x(""))) {
			literal("<div class=\"tip\">\u63d0\u793a:\u5728WEB/WAP\u3010\u9875\u9762\u7efc\u5408\u6392\u7248\u3011\uff0c\u70b9\u51fb\u6b64\u680f\u76ee\u8fdb\u53bb\uff0c\u70b9\u51fb\u3010\u9876\u3011\u3010\u5e95\u3011\u53ef\u5f55\u5165UBB\u5185\u5bb9\uff01\u3010\u63d2\u5165\u5e7f\u544a\u3011\u4e5f\u53ef\u4ee5\u3002\u6709\u4e13\u95e8\u7684\u6e38\u620fUBB\u8c03\u7528\u3002</div>")
		}
	}
	r.write(func() legacy.Text { return r.convert(body) })
	r.write(func() legacy.Text { return s.ERROR })
	r.write(h.down)
	return false, nil
}
