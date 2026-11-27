package auth

import "kelin-go/internal/legacy"

type WAPReferenceBookReplyPageSteps struct {
	WAPBookReplyPageSteps
	Transfer                         func(legacy.Text) error
	End                              func() error
	CheckManager                     func(legacy.Text, legacy.Text) (bool, error)
	GetShowImg                       func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	ShowReferenceClass, AddReference func(*WAPReferenceBookReplyState) error
}

func LoadWAPReferenceBookReply(s *WAPReferenceBookReplyState, base WAPHomepageSteps, p WAPReferenceBookReplyPageSteps) error {
	if !wapReferenceBookReplyValid(s) {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.Page.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	p.Model = base.Body.User
	return LoadWAPReferenceBookReplyPage(s, p)
}

// Only the derived Page_Load lives here. LoadWAPReferenceBookReply calls the
// shared base once; HTTP selection can call this after that same base instead.
func LoadWAPReferenceBookReplyPage(s *WAPReferenceBookReplyState, p WAPReferenceBookReplyPageSteps) (err error) {
	defer wapReferenceBookReplyRecover(&err)
	if !wapReferenceBookReplyValid(s) {
		return legacy.ErrCLRNullString
	}
	r, t := s.Page, legacy.TextFromString
	request := func(name string) legacy.Text {
		return wapBookReplyOp(p.Observe, "request", name, nil, func() (legacy.Text, error) {
			if p.RequestValue == nil {
				return nil, wapBookReplyPending("reference GetRequestValue")
			}
			return p.RequestValue(t(name))
		})
	}
	class := func(name string) legacy.Text {
		if r.Class == nil {
			panic(wapBookReplyFailure{legacy.ErrCLRNullString})
		}
		if p.ClassText != nil {
			return wapBookReplyMust(p.ClassText(r.Class, name))
		}
		if name == "smallimg" {
			return r.Class.SmallImg
		}
		if name == "topicID" {
			return r.Class.TopicID
		}
		return wapBookReplyMust(wapIndexClassText(r.Class, name))
	}
	array := func(raw legacy.Text, i int) legacy.Text {
		if p.ArrayPart != nil {
			return wapBookReplyMust(p.ArrayPart(raw, '|', i))
		}
		return BasePageArrayPart(raw, '|', i)
	}
	tip := func(message string) error {
		if p.ShowTip == nil {
			return wapBookReplyPending("reference ShowTipInfo")
		}
		return p.ShowTip(t(message), t(""))
	}
	if !textEqual(r.ClassID, "0") {
		path := class("typePath")
		if path == nil {
			return legacy.ErrCLRNullString
		}
		lower := p.Lower
		if lower == nil {
			lower = legacy.CLRLowerZhCN
		}
		if !textEqual(wapBookReplyMust(lower(path)), "bbs/index.aspx") {
			if p.Transfer == nil {
				return wapBookReplyPending("reference Server.Transfer")
			}
			wapBookReplyMust(true, p.Transfer(concatWAPGateText(t("/wapindex.aspx?siteid="), r.SiteID, t("&classid="), r.ClassID)))
			if p.End == nil {
				return wapBookReplyPending("reference Response.End")
			}
			wapBookReplyMust(true, p.End())
		}
	}
	r.Action = request("action")
	if !textEqual(r.Action, "class") && !textEqual(r.Action, "add") {
		r.Action = t("")
	}
	r.ID = wapReferencePositiveID(request("id"))
	r.LPage = wapReferencePositiveID(request("lpage"))
	if len(r.LPage) == 0 {
		r.LPage = t("1")
	}
	ot := request("ot")
	r.OT = t("0")
	if textEqual(ot, "1") {
		r.OT = t("1")
	}
	r.SendMsg = request("sendmsg")
	s.SendMsg2 = request("sendmsg2")
	s.ToUserID = wapReferencePositiveID(request("touserid"))
	r.Reply = wapReferenceOptionalID(request("reply"))
	s.ReplyID = wapReferenceOptionalID(request("replyid"))
	if wapNullModelReference(r.Site) {
		return legacy.ErrCLRNullString
	}
	if p.Model.UserText == nil {
		return wapBookReplyPending("reference site Version")
	}
	r.NeedPasswordFlag = array(wapBookReplyMust(p.Model.UserText(r.Site, "Version")), 31)
	s.ShowHead = array(class("smallimg"), 38)
	s.OrderBy = array(class("smallimg"), 43)
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	if !wapBookReplyMust(numeric(s.OrderBy)) {
		s.OrderBy = t("0")
	}
	ajax := array(class("smallimg"), 47)
	s.ShowAjax = t("0")
	if textEqual(ajax, "1") {
		s.ShowAjax = t("1")
	}
	if !textEqual(class("topicID"), "") && !textEqual(class("topicID"), "0") {
		if p.CheckManager == nil {
			return wapBookReplyPending("reference CheckManager")
		}
		if wapBookReplyMust(p.CheckManager(t("|00|01|03|04|"), t(""))) {
			s.NeedSecret = true
		}
	}
	idText := wapReferencePositiveID(r.ID)
	if len(idText) == 0 {
		return tip("\u5e16\u5b50ID\u53c2\u6570\u4e3a\u975e\u6570\u5b57\uff01")
	}
	if p.NewBBSBLL == nil {
		return wapBookReplyPending("reference new BBS")
	}
	r.BBSBLL = wapBookReplyMust(p.NewBBSBLL(r.InstanceName))
	if wapNullModelReference(r.BBSBLL) {
		return legacy.ErrCLRNullString
	}
	if p.GetModel == nil {
		return wapBookReplyPending("reference BBS.GetModel")
	}
	r.Book = wapBookReplyMust(p.GetModel(r.BBSBLL, wapBookReplyMust(legacy.ParseCLRInt64ZhCN(idText))))
	if r.Book == nil {
		return tip("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01")
	}
	// The setter receiver is captured before evaluating GetShowImg's RHS.
	wml := r.WML
	if p.GetShowImg == nil {
		return wapBookReplyPending("reference GetShowImg")
	}
	title := wapBookReplyMust(p.GetShowImg(r.Book.BookTitle, t("200"), t("bbs")))
	if wml == nil {
		return legacy.ErrCLRNullString
	}
	wml.Title = title
	wml = r.WML
	if wml == nil || r.Book == nil {
		return legacy.ErrCLRNullString
	}
	wml.ID = r.Book.ID
	if textEqual(r.Action, "add") {
		if p.AddReference == nil {
			return wapBookReplyPending("reference add")
		}
		return p.AddReference(s)
	}
	if p.ShowReferenceClass == nil {
		return wapBookReplyPending("reference showclass")
	}
	return p.ShowReferenceClass(s)
}
