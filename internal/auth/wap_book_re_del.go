package auth

import (
	"errors"
	"fmt"
	"kelin-go/internal/legacy"
	"slices"
)

var ErrWAPBookReDelPending = errors.New("original Book_re_del dependency is pending")

func wapBookReDelPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookReDelPending, name)
}

type WAPBookReDelState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, ReID, Page, LPage, OT, INFO, ERROR, Sub legacy.Text
	Reply                                                             *WAPBBSReplyModel
}

type wapBookReDelConstructorHooks struct {
	Store func(*WAPBookReDelState, string, any) error
	Base  func(*WAPBookReDelState) (*WAPLoadBodyState, error)
}

func NewWAPBookReDelState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookReDelState, error) {
	return newWAPBookReDelState(config, nil)
}
func newWAPBookReDelState(config func(legacy.Text) (legacy.Text, error), h *wapBookReDelConstructorHooks) (*WAPBookReDelState, error) {
	s := &WAPBookReDelState{}
	err := wapBookReInitialize(config, &s.InstanceName, []wapBookReConstructorField{{"action", &s.Action}, {"id", &s.ID}, {"reid", &s.ReID}, {"page", &s.Page}, {"lpage", &s.LPage}, {"ot", &s.OT}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"sub", &s.Sub}}, &s.Reply, &s.WAPLoadBodyState, wapBookReDelPending, func(n string, v any) error {
		if h != nil && h.Store != nil {
			return h.Store(s, n, v)
		}
		return nil
	}, func() (*WAPLoadBodyState, error) {
		if h != nil && h.Base != nil {
			return h.Base(s)
		}
		return newWAPBaseState(), nil
	})
	return s, err
}

type WAPBookReDelPageSteps struct {
	WAPBookRePageSteps
	SiteText                   func(any, string) (legacy.Text, error)
	SiteDefault                func(legacy.Text, int32) (legacy.Text, error)
	MoneyRegular, LevelRegular func(legacy.Text, int32) (int64, error)
	ManagerAllowed             func(legacy.Text, legacy.Text) (bool, error)
	IsCheckManager             func(legacy.Text, legacy.Text) (bool, error)
	NewAttachmentBLL           func(legacy.Text) (any, error)
	GetAttachmentList          func(any, legacy.Text) (*WAPAttachmentList, error)
	DeleteFile                 func(legacy.Text, legacy.Text, legacy.Text) error
	DeleteReply                func(any, int64, int64) error
}

func LoadWAPBookReDel(s *WAPBookReDelState, base WAPHomepageSteps, page WAPBookReDelPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookReDelPage(s, page)
}

type wapBookReDelRun struct {
	wapBookReRun
	p WAPBookReDelPageSteps
	s *WAPBookReDelState
}

func (r wapBookReDelRun) site(name string) legacy.Text {
	m := r.base.Site
	r.reference(m)
	r.need(r.p.SiteText != nil, "siteVo."+name)
	return wapBookActionMust(r.p.SiteText(m, name))
}
func (r wapBookReDelRun) author() bool {
	return slices.Equal(r.base.UserID, wapBookActionNumber(r.replyNumber("userid")))
}
func (r wapBookReDelRun) regular(level bool) int64 {
	name, get := "moneyregular", r.p.MoneyRegular
	if level {
		name, get = "lvlRegular", r.p.LevelRegular
	}
	v := r.site(name)
	r.need(get != nil, "WapTool regular "+name)
	return wapBookActionMust(get(v, 1))
}

func LoadWAPBookReDelPage(s *WAPBookReDelState, p WAPBookReDelPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapBookReDelRun{wapBookReRun{s.WAPLoadBodyState, &s.Reply, p.WAPBookRePageSteps, wapBookReDelPending}, p, s}
	t := legacy.TextFromString
	r.column()
	s.Action = r.request("action")
	s.ID = r.request("id")
	s.ReID = r.request("reid")
	s.Page = r.request("page")
	s.LPage = r.request("lpage")
	s.OT = r.request("ot")
	s.Sub = r.request("sub")
	user := s.UserID
	r.need(p.QueryURL != nil, "GetUrlQueryString")
	back := wapBookActionMust(p.QueryURL())
	r.need(p.IsLogin != nil, "IsLogin")
	wapBookActionMust(true, p.IsLogin(user, back))
	r.need(p.NewBLL != nil, "new wap_bbs_BLL")
	bbs := wapBookActionMust(p.NewBLL(s.InstanceName))
	id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
	r.reference(bbs)
	r.need(p.GetModel != nil, "wap_bbs_BLL.GetModel")
	topic := wapBookActionMust(p.GetModel(bbs, id))
	if topic == nil {
		r.tip(t("\u4e0d\u5b58\u5728\u4e3b\u9898\u8d34\uff01"), t(""))
	} else {
		reShow := topic.ReShow
		if p.BookNumber != nil {
			reShow = wapBookActionMust(p.BookNumber(topic, "reShow"))
		}
		if reShow > 0 {
			r.need(p.IsCheckManager != nil, "IsCheckManagerLvl(string,string)")
			if !wapBookActionMust(p.IsCheckManager(t("|00|01|"), t(""))) {
				r.tip(t("\u62b1\u6b49\uff0c\u6bcf\u65e5\u7b7e\u5230\u9001\u5e01\u8d34\u7684\u56de\u590d\u53ea\u80fd\u7531\u7ad9\u957f\u6743\u9650\u5220\u9664\u3002"), wapBookReBack(s.WAPLoadBodyState, s.ID, s.Page, s.LPage, s.OT))
			}
		}
	}
	replyBLL := r.loadReply(s.InstanceName, &s.ReID)
	if s.Reply == nil {
		r.tip(t("\u4e0d\u5b58\u5728\u6b64\u8bb0\u5f55\uff01"), wapBookReBack(s.WAPLoadBodyState, s.ID, s.Page, s.LPage, s.OT))
	}
	if r.author() {
		level := r.userText("managerlvl")
		admin := r.class("adminusername")
		r.need(p.ManagerAllowed != nil, "CheckManagerLvl(string,string)")
		if !wapBookActionMust(p.ManagerAllowed(level, admin)) {
			version := r.site("Version")
			r.need(p.SiteDefault != nil, "GetSiteDefault(26)")
			if textEqual(wapBookActionMust(p.SiteDefault(version, 26)), "1") {
				r.tip(t("\u7ad9\u957f\u5df2\u5173\u95ed\u6b64\u529f\u80fd\uff01"), wapBookReBack(s.WAPLoadBodyState, s.ID, s.Page, s.LPage, s.OT))
			}
		}
	} else {
		r.manager(func() legacy.Text { return wapBookReBack(s.WAPLoadBodyState, s.ID, s.Page, s.LPage, s.OT) })
	}
	if !textEqual(s.Action, "godel") {
		return nil
	}
	return r.mutation(ErrWAPBookReDelPending, func() { r.remove(replyBLL) }, &s.ERROR)
}

func (r wapBookReDelRun) remove(replyBLL any) {
	s, p, t, cat := r.s, r.p, legacy.TextFromString, concatWAPGateText
	r.clear(s.ID)
	r.need(p.NewAttachmentBLL != nil, "new wap2_attachment_BLL")
	attachment := wapBookActionMust(p.NewAttachmentBLL(s.InstanceName))
	where := cat(t(" siteid="), s.SiteID, t(" and book_type ='bbsre' and book_id="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ReID))))
	r.reference(attachment)
	r.need(p.GetAttachmentList != nil, "wap2_attachment_BLL.GetListVo")
	list := wapBookActionMust(p.GetAttachmentList(attachment, where))
	files := legacy.Text{}
	for i := 0; list != nil && i < len(list.Rows); i++ {
		m := list.Rows[i]
		r.reference(m)
		files = cat(files, m.BookFile, t("|"))
	}
	r.need(p.QueryURL != nil, "GetUrlQueryString")
	url := r.text(wapBookActionMust(p.QueryURL())).Replace("godel", "go")
	r.need(p.DeleteFile != nil, "DeleteFile")
	wapBookActionMust(true, p.DeleteFile(t("bbs"), files, url))
	r.write(func() legacy.Text {
		return cat(t("delete from wap2_attachment where siteid="), s.SiteID, t(" and book_type ='bbsre' and book_id="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ReID))))
	})
	site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	reid := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ReID))
	r.reference(replyBLL)
	r.need(p.DeleteReply != nil, "saved wap_bbsre_BLL.Delete")
	wapBookActionMust(true, p.DeleteReply(replyBLL, site, reid))
	r.write(func() legacy.Text {
		return cat(t("update wap_bbs set book_re=book_re-1 where id="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))))
	})
	money, exp := r.regular(false), r.regular(true)
	if r.author() || textEqual(s.Sub, "2") {
		money *= 2
		exp *= 2
	} else if textEqual(s.Sub, "0") {
		money = 0
		exp = 0
	}
	r.write(func() legacy.Text {
		return cat(t("update [user] set money=money -"), wapBookActionNumber(money), t(",expR=expR-"), wapBookActionNumber(exp), t("  where siteid="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))), t(" and userid="), wapBookActionNumber(r.replyNumber("userid")))
	})
	reason := t("")
	if r.author() {
		reason = t("\u81ea\u5df1\u5220\u9664\u81ea\u5df1\u56de\u590d\u5185\u5bb9\uff01")
	}
	r.write(func() legacy.Text {
		prefix := cat(t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname, t("','\u60a8\u7684\u4e00\u6761\u56de\u590d\u5220\u9664\uff0c\u6263\u9664:"), wapBookActionNumber(money), t("\u4e2a\u5e01\uff0c\u6263\u9664:"), wapBookActionNumber(exp), t("\u4e2a\u7ecf\u9a8c','"), reason, t("[br]\u5220\u9664\u65f6\u95f4\uff1a"))
		r.need(p.Now != nil, "DateTime.Now")
		now := wapBookActionMust(p.Now())
		suffix := cat(t("[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;sid=[sid]]\u70b9\u51fb\u6b64\u67e5\u770b[/url]',"), wapBookActionNumber(r.replyNumber("userid")), t(",0)"))
		r.need(p.FormatGeneral != nil, "DateTime.ToString")
		date := wapBookActionMust(p.FormatGeneral(now))
		return cat(prefix, date, suffix)
	})
	r.write(func() legacy.Text {
		return cat(t("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname, t("',0,'\u7528\u6237ID:"), s.UserID, t("\u5220\u9664\u7528\u6237ID:"), wapBookActionNumber(r.replyNumber("userid")), t("\u53d1\u8868\u7684ID="), s.ReID, t("\u56de\u590d:"), r.replyText("content"), t("','"), s.IP, t("')"))
	})
	s.INFO = t("OK")
}
