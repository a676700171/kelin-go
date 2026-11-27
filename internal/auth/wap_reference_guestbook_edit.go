package auth

import (
	"errors"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPReferenceGuestbookEditState struct {
	*WAPReferenceGuestbookState
	ReID, Page legacy.Text
	Item       *WAPReferenceGuestbookItem
}

func NewWAPReferenceGuestbookEditState(instance, ipTime legacy.Text) *WAPReferenceGuestbookEditState {
	t := legacy.TextFromString
	return &WAPReferenceGuestbookEditState{WAPReferenceGuestbookState: NewWAPReferenceGuestbookState(instance, ipTime, t("")), ReID: t(""), Page: t("")}
}

type WAPReferenceGuestbookEditSteps struct {
	WAPReferenceGuestbookAddSteps
	GetModel     func(any, int64) (*WAPReferenceGuestbookItem, error)
	ClassText    func(any, string) (legacy.Text, error)
	CheckManager func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
	Update       func(any, *WAPReferenceGuestbookItem) error
	Delete       func(site, id, user int64) error
}

func WAPReferenceGuestbookEditActionObject(s *WAPReferenceGuestbookEditState) legacy.Text {
	t := legacy.TextFromString(":")
	return concatWAPGateText(s.ReID, t, s.ToUserID, t, s.SiteID, t, s.ClassID)
}

func referenceGuestbookSafePage(v legacy.Text) legacy.Text {
	return referenceGuestbookRawPage(v.Trim())
}

// Delete's NormalizePage omits String.Trim, unlike reply/face GetSafePageText.
func referenceGuestbookRawPage(v legacy.Text) legacy.Text {
	n, err := legacy.ParseCLRInt64ZhCN(v)
	if err != nil || n < 1 {
		n = 1
	}
	return legacy.TextFromString(strconv.FormatInt(min(n, 100), 10))
}

func referenceGuestbookEditStateValid(s *WAPReferenceGuestbookEditState) bool {
	return s != nil && s.WAPReferenceGuestbookState != nil && s.WAPLoadBodyState != nil && s.SIDReadState != nil
}

func LoadWAPReferenceGuestbookReply(s *WAPReferenceGuestbookEditState, base WAPHomepageSteps, p WAPReferenceGuestbookEditSteps) error {
	if !referenceGuestbookEditStateValid(s) {
		return legacy.ErrCLRNullString
	}
	ok, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !ok {
		return err
	}
	return LoadWAPReferenceGuestbookReplyPage(s, p)
}

func LoadWAPReferenceGuestbookDelete(s *WAPReferenceGuestbookEditState, base WAPHomepageSteps, p WAPReferenceGuestbookEditSteps) error {
	if !referenceGuestbookEditStateValid(s) {
		return legacy.ErrCLRNullString
	}
	ok, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !ok {
		return err
	}
	return LoadWAPReferenceGuestbookDeletePage(s, p)
}

func LoadWAPReferenceGuestbookFace(s *WAPReferenceGuestbookEditState, base WAPHomepageSteps, p WAPReferenceGuestbookPageSteps) error {
	if !referenceGuestbookEditStateValid(s) {
		return legacy.ErrCLRNullString
	}
	ok, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !ok {
		return err
	}
	return LoadWAPReferenceGuestbookFacePage(s, p)
}

func LoadWAPReferenceGuestbookFacePage(s *WAPReferenceGuestbookEditState, p WAPReferenceGuestbookPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if !referenceGuestbookEditStateValid(s) {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	referenceGuestbookNeed(p.RequestValue != nil, "face request")
	get := func(key string) legacy.Text { return wapBookActionMust(p.RequestValue(t(key))) }
	s.Action = get("action")
	if !textEqual(s.Action, "class") {
		s.Action = t("class")
	}
	s.ToUserID = referenceGuestbookPositive(get("touserid"))
	if textEqual(s.ToUserID, "") {
		s.ERROR = t("Invalid parameter.")
	}
	s.ReID = referenceGuestbookPositive(get("reid"))
	s.Page = referenceGuestbookSafePage(get("page"))
	s.LPage = referenceGuestbookSafePage(get("lpage"))
	s.OT = t("0")
	if textEqual(get("ot"), "1") {
		s.OT = t("1")
	}
	return nil
}

func LoadWAPReferenceGuestbookReplyPage(s *WAPReferenceGuestbookEditState, p WAPReferenceGuestbookEditSteps) (err error) {
	defer wapBookActionRecover(&err)
	if !referenceGuestbookEditStateValid(s) {
		return legacy.ErrCLRNullString
	}
	t, cat, q := legacy.TextFromString, concatWAPGateText, p.Request
	referenceGuestbookNeed(q.IsPost != nil, "reply HttpMethod")
	s.Action = t("")
	if wapBookActionMust(q.IsPost()) {
		referenceGuestbookNeed(q.FormValue != nil, "reply Form.action")
		if textEqual(wapBookActionMust(q.FormValue(t("action"))), "gomod") {
			s.Action = t("gomod")
		}
	}
	referenceGuestbookNeed(q.RequestValue != nil, "reply request")
	get := func(key string) legacy.Text { return wapBookActionMust(q.RequestValue(t(key))) }
	s.ToUserID = referenceGuestbookPositive(get("touserid"))
	s.ReID = referenceGuestbookPositive(get("reid"))
	s.Page = referenceGuestbookSafePage(get("page"))
	s.OT = t("0")
	if textEqual(get("ot"), "1") {
		s.OT = t("1")
	}
	s.Face = WAPReferenceGuestbookFace(get("face"))
	s.Item = &WAPReferenceGuestbookItem{Content: t("")}
	if textEqual(s.ToUserID, "") || textEqual(s.ReID, "") {
		s.ERROR = t("Invalid request.")
		return nil
	}
	back := cat(t("bbs/userguessbook_re.aspx?action=go&siteid="), s.SiteID, t("&classid="), s.ClassID,
		t("&touserid="), s.ToUserID, t("&page="), s.Page, t("&reid="), s.ReID, t("&ot="), s.OT)
	referenceGuestbookNeed(p.IsLogin != nil, "reply IsLogin")
	if err = p.IsLogin(s.UserID, back); err != nil {
		return err
	}
	referenceGuestbookNeed(p.NewBLL != nil, "reply BLL")
	bll := wapBookActionMust(p.NewBLL(s.InstanceName))
	idText := referenceGuestbookPositive(s.ReID)
	if textEqual(idText, "") {
		s.ERROR = t("Invalid request.")
		return nil
	}
	id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(idText))
	referenceGuestbookNeed(p.GetModel != nil, "reply GetModel")
	s.Item = wapBookActionMust(p.GetModel(bll, id))
	if s.Item == nil || !textEqual(s.SiteID, strconv.FormatInt(s.Item.SiteID, 10)) || !textEqual(s.ToUserID, strconv.FormatInt(s.Item.UserID, 10)) {
		s.Item = &WAPReferenceGuestbookItem{Content: t("")}
		s.ERROR = t("Invalid request.")
		return nil
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	object := WAPReferenceGuestbookEditActionObject(s)
	valid := wapBookActionMust(q.IsPost())
	if valid {
		referenceGuestbookNeed(p.ValidToken != nil, "reply token")
		valid = wapBookActionMust(p.ValidToken(t("bbs_guestbook_reply"), object))
	}
	if !valid {
		s.ERROR = t("Invalid action request.")
		return nil
	}
	return referenceGuestbookEditTry(s, p, "bbs_guestbook_reply", object, func() error {
		return writeWAPReferenceGuestbookReply(s, p, bll)
	})
}

// Reply/delete use catch followed by finally, unlike main Add's later reset.
func referenceGuestbookEditTry(s *WAPReferenceGuestbookEditState, p WAPReferenceGuestbookEditSteps, action string, object legacy.Text, run func() error) (err error) {
	t := legacy.TextFromString
	defer func() {
		if v := recover(); v != nil {
			f, ok := v.(wapBookActionFailure)
			if !ok {
				panic(v)
			}
			err = f.err
		}
		if err != nil && !errors.Is(err, ErrWAPReferenceGuestbookPending) && (p.Request.IsPending == nil || !p.Request.IsPending(err)) {
			s.ERROR, err = t("Operation failed."), nil
		}
		if p.ResetToken == nil {
			err = ErrWAPReferenceGuestbookPending
		} else if resetErr := p.ResetToken(t(action), object); resetErr != nil {
			err = resetErr
		}
	}()
	return run()
}

func writeWAPReferenceGuestbookReply(s *WAPReferenceGuestbookEditState, p WAPReferenceGuestbookEditSteps, bll any) error {
	t, cat := legacy.TextFromString, concatWAPGateText
	content := wapBookActionMust(p.Request.RequestValue(t("content")))
	if content == nil {
		content = t("")
	}
	if len(content) > 1000 {
		content = slices.Clone(content[:1000])
	}
	if len(content.Trim()) < 2 {
		s.INFO = t("NULL")
		return nil
	}
	referenceGuestbookNeed(p.SessionGet != nil, "reply Session content")
	prior := wapBookActionMust(p.SessionGet(t("content")))
	repeat := false
	switch prior := prior.(type) {
	case legacy.Text:
		repeat = prior != nil && slices.Equal(prior, content)
	case string:
		repeat = slices.Equal(t(prior), content)
	}
	if repeat {
		s.INFO = t("REPEAT")
		return nil
	}
	delay, err := legacy.ParseCLRInt64ZhCN(s.CheckIPTime)
	if err != nil || delay < 0 {
		delay = 0
	}
	referenceGuestbookNeed(p.CheckIPTime != nil, "reply IP interval")
	if wapBookActionMust(p.CheckIPTime(delay)) {
		s.INFO = t("WAITING")
		return nil
	}
	referenceGuestbookNeed(p.IsLockUser != nil, "reply lock")
	if wapBookActionMust(p.IsLockUser(s.SiteID, s.UserID, s.ClassID)) > -1 {
		s.INFO = t("LOCK")
		return nil
	}
	referenceGuestbookNeed(p.SessionSet != nil && p.Lower != nil && p.IndexOf != nil, "reply text helpers")
	if err := p.SessionSet(t("content"), content); err != nil {
		return err
	}
	if wapBookActionMust(p.IndexOf(wapBookActionMust(p.Lower(content)), t("[sid]"))) > 0 {
		referenceGuestbookNeed(p.ModelText != nil && p.IsUserManager != nil, "reply manager")
		user := s.UserID
		level := wapBookActionMust(p.ModelText(s.User, "managerlvl"))
		if !wapBookActionMust(p.IsUserManager(user, level, t(""))) {
			content = wapBookActionMust(p.Lower(content)).Replace("[sid]", "[sid2]")
			content = wapBookActionMust(p.Lower(content)).Replace("[sid1]", "[sid2]")
		}
	}
	if !textEqual(s.Face.Trim(), "face") {
		content = cat(t("[img]face/"), s.Face, t(".gif[/img]"), content)
	}
	if s.Item == nil {
		return legacy.ErrCLRNullString
	}
	if s.Item.Content == nil {
		s.Item.Content = t("")
	}
	// Literal question marks are present in the second package's source bytes.
	s.Item.Content = s.Item.Content.Replace("?", "?")
	var prefix legacy.Text
	if textEqual(s.UserID, strconv.FormatInt(s.Item.UserID, 10)) {
		prefix = cat(s.Item.Content, t("<br/>?????:"), content, t(" <span class=\"right\">"))
	} else {
		prefix = cat(s.Item.Content, t("<br/>?<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID,
			t("&amp;touserid="), s.UserID, t("\">"), s.Nickname, t("</a>??:"), content, t(" <span class=\"right\">"))
	}
	referenceGuestbookNeed(p.Now != nil && p.DateText != nil, "reply time")
	content = cat(prefix, wapBookActionMust(p.DateText(wapBookActionMust(p.Now()))), t("</span>"))
	if len(content) > 8000 {
		content = slices.Clone(content[len(content)-8000:])
	}
	s.Item.Content = content
	referenceGuestbookNeed(p.Update != nil, "reply Update")
	if err := p.Update(bll, s.Item); err != nil {
		return err
	}
	s.INFO = t("OK")
	referenceGuestbookNeed(p.Visit != nil, "reply Visit")
	return p.Visit(cat(t("?<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID,
		t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.ToUserID, t("\">????</a>????")))
}

func LoadWAPReferenceGuestbookDeletePage(s *WAPReferenceGuestbookEditState, p WAPReferenceGuestbookEditSteps) (err error) {
	defer wapBookActionRecover(&err)
	if !referenceGuestbookEditStateValid(s) {
		return legacy.ErrCLRNullString
	}
	t, cat, q := legacy.TextFromString, concatWAPGateText, p.Request
	referenceGuestbookNeed(q.RequestValue != nil, "delete request")
	get := func(key string) legacy.Text { return wapBookActionMust(q.RequestValue(t(key))) }
	s.Action = get("action")
	if !textEqual(s.Action, "go") && !textEqual(s.Action, "godel") {
		s.Action = t("go")
	}
	s.ToUserID = referenceGuestbookPositive(get("touserid"))
	s.ReID = referenceGuestbookPositive(get("reid"))
	s.Page = referenceGuestbookRawPage(get("page"))
	s.LPage = referenceGuestbookRawPage(get("lpage"))
	s.OT = t("0")
	if textEqual(get("ot"), "1") {
		s.OT = t("1")
	}
	if textEqual(s.ReID, "") {
		s.ERROR = t("Invalid request.")
		return nil
	}
	id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ReID))
	referenceGuestbookNeed(p.NewBLL != nil && p.GetModel != nil, "delete GetModel")
	bll := wapBookActionMust(p.NewBLL(s.InstanceName))
	s.Item = wapBookActionMust(p.GetModel(bll, id))
	if s.Item == nil || !textEqual(s.SiteID, strconv.FormatInt(s.Item.SiteID, 10)) {
		s.ERROR = t("Invalid request.")
		return nil
	}
	if textEqual(s.ToUserID, "") {
		s.ToUserID = t(strconv.FormatInt(s.Item.UserID, 10))
	}
	targetText := referenceGuestbookPositive(s.ToUserID)
	if textEqual(targetText, "") || !textEqual(targetText, strconv.FormatInt(s.Item.UserID, 10)) {
		s.ERROR = t("Invalid request.")
		return nil
	}
	target := wapBookActionMust(legacy.ParseCLRInt64ZhCN(targetText))
	if !textEqual(s.UserID, strconv.FormatInt(s.Item.UserID, 10)) {
		referenceGuestbookNeed(p.ModelText != nil && p.ClassText != nil && p.CheckManager != nil, "delete IsCheckUserManager")
		user := s.UserID
		level := wapBookActionMust(p.ModelText(s.User, "managerlvl"))
		admins := wapBookActionMust(p.ClassText(s.Class, "adminusername"))
		back := cat(t("bbs/userguessbook.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID,
			t("&amp;page="), s.Page, t("&amp;ot="), s.OT, t("&amp;touserid="), s.ToUserID)
		if err := p.CheckManager(user, level, admins, back); err != nil {
			return err
		}
	}
	if !textEqual(s.Action, "godel") {
		return nil
	}
	object := WAPReferenceGuestbookEditActionObject(s)
	referenceGuestbookNeed(q.IsPost != nil, "delete HttpMethod")
	valid := wapBookActionMust(q.IsPost())
	if valid {
		referenceGuestbookNeed(p.ValidToken != nil, "delete token")
		valid = wapBookActionMust(p.ValidToken(t("bbs_guestbook_delete"), object))
	}
	if !valid {
		s.ERROR = t("Invalid action request.")
		return nil
	}
	return referenceGuestbookEditTry(s, p, "bbs_guestbook_delete", object, func() error {
		site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
		referenceGuestbookNeed(p.Delete != nil, "delete statement")
		if err := p.Delete(site, id, target); err != nil {
			return err
		}
		s.INFO = t("OK")
		return nil
	})
}
