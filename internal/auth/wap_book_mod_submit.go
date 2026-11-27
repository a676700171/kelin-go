package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

func (r wapBookModRun) array(value legacy.Text, index int) legacy.Text {
	if r.p.ArrayPart != nil {
		return wapBookActionMust(r.p.ArrayPart(value, '|', index))
	}
	return BasePageArrayPart(value, '|', index)
}
func (r wapBookModRun) numeric(value legacy.Text) bool {
	fn := r.p.IsNumeric
	if fn == nil {
		fn = legacy.CLRIsNumericZhCN
	}
	return wapBookActionMust(fn(value))
}
func (r wapBookModRun) index(value, search legacy.Text) int {
	r.text(value)
	r.need(r.p.IndexOf != nil, "culture String.IndexOf")
	return wapBookActionMust(r.p.IndexOf(value, search))
}
func (r wapBookModRun) userText(name string) legacy.Text {
	model := r.s.User
	r.reference(model)
	fn := r.p.UserText
	if fn == nil {
		fn = WAPUserModelAccessors().UserText
	}
	return wapBookActionMust(fn(model, name))
}
func (r wapBookModRun) userNumber(name string) int64 {
	model := r.s.User
	r.reference(model)
	fn := r.p.UserNumber
	if fn == nil {
		fn = WAPUserModelAccessors().UserNumber
	}
	return wapBookActionMust(fn(model, name))
}
func wapBookModNormalizeTitle(value legacy.Text) legacy.Text {
	return value.Replace("/", "\uff0f").Replace("[", "\uff3b").Replace("]", "\uff3d")
}

// Only this block belongs to the original catch. Earlier gates and any
// completed setters/Update survive failures; adapter-pending is not ERROR.
func (r wapBookModRun) submit(bll any) error {
	err := func() (err error) {
		defer wapBookActionRecover(&err)
		r.submitBody(bll)
		return nil
	}()
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrWAPBookModPending) || errors.Is(err, legacy.ErrCLRVisitFormatPending) || wapBookListUnfinished(err, r.p.IsPending) {
		return err
	}
	r.need(r.p.ExceptionText != nil, "Exception.ToString")
	r.s.ERROR = wapBookActionMust(r.p.ExceptionText(err))
	return nil
}

func (r wapBookModRun) submitBody(bll any) {
	s, p, t, cat := r.s, r.p, legacy.TextFromString, concatWAPGateText
	// Capture each setter receiver before evaluating its right-hand side.
	model := s.Book
	r.set(model, "book_title", r.request("book_title"))
	if len(r.text(r.bookText("book_title"))) > 200 {
		model = s.Book
		r.set(model, "book_title", wapBookActionMust(wapBookViewContentSubstring(r.bookText("book_title"), 0, 200)))
	}
	model = s.Book
	r.set(model, "book_content", r.request("book_content"))
	model = s.Book
	url := p.URLtoWAP
	if url == nil {
		url = AdminLayoutURLtoWAP
	}
	r.set(model, "book_content", wapBookActionMust(url(r.bookText("book_content"))))
	index := r.index(r.bookText("book_title"), t("[/img]"))
	if index <= 0 {
		model = s.Book
		r.set(model, "book_title", wapBookModNormalizeTitle(r.text(r.bookText("book_title"))))
	} else {
		prefix := wapBookActionMust(wapBookViewContentSubstring(r.bookText("book_title"), 0, int32(index+6)))
		if r.index(prefix, t("[img]face")) != 0 {
			model = s.Book
			r.set(model, "book_title", wapBookModNormalizeTitle(r.text(r.bookText("book_title"))))
		} else {
			title := r.bookText("book_title")
			length := len(r.text(r.bookText("book_title")))
			suffix := wapBookActionMust(wapBookViewContentSubstring(title, int32(index+6), int32(length-index-6)))
			model = s.Book
			r.set(model, "book_title", cat(prefix, wapBookModNormalizeTitle(suffix)))
		}
	}
	s.TitleMax = r.array(r.class("smallimg"), 24)
	s.ContentMax = r.array(r.class("smallimg"), 25)
	if !r.numeric(s.TitleMax) || textEqual(s.TitleMax, "0") {
		s.TitleMax = t("2")
	}
	if !r.numeric(s.ContentMax) || textEqual(s.ContentMax, "0") {
		s.ContentMax = t("2")
	}
	viewtype := r.request("viewtype")
	viewmoney := r.request("viewmoney")
	if !r.numeric(viewtype) {
		viewtype = t("0")
	}
	if !r.numeric(viewmoney) {
		viewmoney = t("0")
	}
	model = s.Book
	r.set(model, "viewtype", r.parse(viewtype))
	model = s.Book
	r.set(model, "viewmoney", r.parse(viewmoney))
	levels := r.array(r.class("smallimg"), 21)
	if !textEqual(levels, "") {
		levels = cat(t("_"), levels, t("_"))
		parse32 := p.ParseInt32
		if parse32 == nil {
			parse32 = wapBookViewParseInt32
		}
		special := wapBookActionMust(parse32(viewtype)) > 2
		for _, tag := range []string{"[/reply]", "[/buy]", "[/coin]", "[/grade]"} {
			if special {
				break
			}
			special = r.index(r.bookText("book_content"), t(tag)) > 0
		}
		if special {
			admin := r.class("adminusername")
			r.need(p.IsCheckManager != nil, "IsCheckManagerLvl")
			allowed := wapBookActionMust(p.IsCheckManager(t("|00|01|03|04|"), admin))
			if !allowed && r.index(levels, cat(t("_"), wapBookActionNumber(r.userNumber("SessionTimeout")), t("_"))) < 0 {
				r.tip(t("\u60a8\u5f53\u524d\u7684\u8eab\u4efd\u4e0d\u5141\u8bb8\u53d1\u7279\u6b8a\u8d34\u3002"), cat(t("bbs/book_view_mod.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID))
			}
		}
	}
	if int64(len(r.text(r.bookText("book_title")).Trim())) < r.parse(s.TitleMax) || int64(len(r.text(r.bookText("book_content")).Trim())) < r.parse(s.ContentMax) {
		s.INFO = t("NULL")
		return
	}
	nickname := r.userText("nickname")
	userid := wapBookActionNumber(r.userNumber("userid"))
	r.need(p.Now != nil, "DateTime.Now")
	now := wapBookActionMust(p.Now())
	r.need(p.FormatShort != nil, "DateTime MM-dd HH:mm")
	date := wapBookActionMust(p.FormatShort(now))
	reason := cat(t("{"), nickname, t("(ID"), userid, t(")\u4fee\u6539\u6b64\u8d34"), date, t("}<br/>"))
	model = s.Book
	r.set(model, "whylock", cat(reason, r.bookText("whylock")))
	model = s.Book
	r.reference(bll)
	r.need(p.Update != nil, "saved wap_bbs_BLL.Update")
	wapBookActionMust(true, p.Update(bll, model))
	key := cat(t("bbs"), s.SiteID, s.ClassID)
	r.need(p.ClearCache != nil, "WapTool.ClearDataBBS")
	wapBookActionMust(true, p.ClearCache(key))
	s.INFO = t("OK")
}
