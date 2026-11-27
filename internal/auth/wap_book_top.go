package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPBookTopPending = errors.New("original Book_View_top dependency is pending")

func wapBookTopPending(name string) error { return fmt.Errorf("%w: %s", ErrWAPBookTopPending, name) }

type WAPBookTopState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, LPage, INFO, ERROR, Tops legacy.Text
	Book                                               *WAPBBSModel
}

type wapBookTopConstructorHooks struct {
	Store func(*WAPBookTopState, string, any) error
	Base  func(*WAPBookTopState) (*WAPLoadBodyState, error)
}

func NewWAPBookTopState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookTopState, error) {
	return newWAPBookTopState(config, nil)
}

func newWAPBookTopState(config func(legacy.Text) (legacy.Text, error), h *wapBookTopConstructorHooks) (*WAPBookTopState, error) {
	s := &WAPBookTopState{}
	if config == nil {
		return s, wapBookTopPending("GetAppString(InstanceName)")
	}
	value, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = value
	store := func(name string, value any) error {
		if h != nil && h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err := store("a", value); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{
		{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"tops", &s.Tops},
	} {
		*field.out = legacy.TextFromString("")
		if err := store(field.name, *field.out); err != nil {
			return s, err
		}
	}
	s.Book = nil
	if err := store("bookVo", s.Book); err != nil {
		return s, err
	}
	if h != nil && h.Base != nil {
		base, err := h.Base(s)
		if err != nil {
			return s, err
		}
		s.WAPLoadBodyState = base
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, nil
}

type WAPBookRewardPageSteps struct {
	WAPBookLockPageSteps
	FcountFlag                 func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	IndexOf                    WAPCultureIndexOf
	MoneyRegular, LevelRegular func(legacy.Text, int32) (int64, error)
	SiteText                   func(any, string) (legacy.Text, error)
	ClearTemp                  func(legacy.Text) error
}

type WAPBookTopPageSteps = WAPBookRewardPageSteps

func LoadWAPBookTop(s *WAPBookTopState, base WAPHomepageSteps, page WAPBookTopPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookTopPage(s, page)
}

type wapBookRewardRun struct {
	wapBookActionRun
	p WAPBookRewardPageSteps
}

func newWAPBookRewardRun(base *WAPLoadBodyState, id, lpage *legacy.Text, book **WAPBBSModel, p WAPBookRewardPageSteps, pending func(string) error) wapBookRewardRun {
	common := p.WAPBookLockPageSteps
	prior := common.IsPending
	common.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPBookTopPending) || errors.Is(err, ErrWAPBookGoodPending) || prior != nil && prior(err)
	}
	return wapBookRewardRun{wapBookActionRun{base, id, lpage, book, common, pending}, p}
}

func (r wapBookRewardRun) status(column string) int64 {
	model := *r.book
	if model == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if r.p.BookNumber != nil {
		return wapBookActionMust(r.p.BookNumber(model, column))
	}
	if column == "book_top" {
		return model.BookTop
	}
	return model.BookGood
}

func (r wapBookRewardRun) siteText(name string) legacy.Text {
	model := r.base.Site
	if wapNullModelReference(model) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if r.p.SiteText == nil {
		panic(wapBookActionFailure{r.pending("siteVo." + name)})
	}
	return wapBookActionMust(r.p.SiteText(model, name))
}

func (r wapBookRewardRun) regular(level bool, index int32) int64 {
	name, read := "moneyregular", r.p.MoneyRegular
	if level {
		name, read = "lvlRegular", r.p.LevelRegular
	}
	value := r.siteText(name)
	if read == nil {
		panic(wapBookActionFailure{r.pending("WapTool regular " + name)})
	}
	return wapBookActionMust(read(value, index))
}

func (r wapBookRewardRun) flag(prefix string) (legacy.Text, bool) {
	if r.p.FcountFlag == nil {
		panic(wapBookActionFailure{r.pending("WapTool.getFcountSubMoneyFlag")})
	}
	value := wapBookActionMust(r.p.FcountFlag(r.base.SiteID, r.base.UserID, r.base.IP))
	if value == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	needle := concatWAPGateText(legacy.TextFromString(prefix), *r.id)
	if r.p.IndexOf == nil {
		panic(wapBookActionFailure{r.pending("SubMoneyFlag.IndexOf")})
	}
	return value, wapBookActionMust(r.p.IndexOf(value, needle)) >= 0
}

func (r wapBookRewardRun) clearTop() {
	for _, edge := range []struct {
		prefix string
		temp   bool
	}{{"bbs", false}, {"bbsTop", true}, {"bbsTop", false}} {
		key := concatWAPGateText(legacy.TextFromString(edge.prefix), r.base.SiteID, r.base.ClassID)
		clear := r.p.ClearCache
		if edge.temp {
			clear = r.p.ClearTemp
		}
		if clear == nil {
			panic(wapBookActionFailure{r.pending("WapTool.ClearData cache")})
		}
		wapBookActionMust(true, clear(key))
	}
}

func (r wapBookRewardRun) normalizedTitle() legacy.Text {
	title := r.bookText("book_title")
	if title == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	return title.Replace("[", "\uff3b").Replace("]", "\uff3d")
}

func (r wapBookRewardRun) mark(column, value, operation string) {
	t, cat := legacy.TextFromString, concatWAPGateText
	text := cat(t("{"), r.userText(), t("(ID"), r.userID(), t(")"+operation), r.date(true), t("}<br/>"))
	text = cat(text, r.bookText("whylock"))
	r.write(func() legacy.Text {
		return cat(t("update wap_bbs set "+column+"="+value+",whylock='"), text, t("' where userid="), r.base.SiteID, t(" and  id="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(*r.id))))
	})
}

func (r wapBookRewardRun) rewardMessage(title, message legacy.Text) {
	t, cat := legacy.TextFromString, concatWAPGateText
	r.write(func() legacy.Text {
		return cat(t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), r.base.SiteID, t(","), r.base.UserID, t(",'"), r.base.Nickname,
			t("','"), message, t("','\u8bbe\u7f6e\u65f6\u95f4\uff1a"), r.date(false), t("[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid="), r.base.SiteID,
			t("&amp;classid="), wapBookActionNumber(r.bookNumber("book_classid")), t("&amp;id="), *r.id, t("&amp;sid=[sid]]"), title, t("[/url]',"), r.bookText("book_pub"), t(",0)"))
	})
}

func (r wapBookRewardRun) log(title legacy.Text, operation string) {
	t, cat := legacy.TextFromString, concatWAPGateText
	r.write(func() legacy.Text {
		return cat(t("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values("), r.base.SiteID, t(","), r.base.UserID, t(",'"), r.base.Nickname,
			t("',0,'\u7528\u6237ID:"), r.base.UserID, t(operation+"\u7528\u6237ID:"), r.bookText("book_pub"), t("\u53d1\u8868\u7684ID="), *r.id, t("\u4e3b\u9898:"), title, t("','"), r.base.IP, t("')"))
	})
}

// Both original pages have these identical reward edges. The page-specific
// validation, cache order, action decision and final INFO assignment stay below.
func (r wapBookRewardRun) setting(column, operation, label, prefix string, index int32, flag legacy.Text) {
	t, cat := legacy.TextFromString, concatWAPGateText
	r.mark(column, "1", operation+"\u6b64\u8d34")
	money, level := r.regular(false, index), r.regular(true, index)
	title := r.normalizedTitle()
	if money > 0 || level > 0 {
		r.write(func() legacy.Text {
			return cat(t("update [user] set money=money+"), wapBookActionNumber(money), t(",expR=expR+"), wapBookActionNumber(level), t(" where userid="), r.bookText("book_pub"))
		})
		// Keep the receiver capture before the site name and second clock read.
		r.write(func() legacy.Text {
			return cat(t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), r.base.SiteID, t(","), r.base.UserID, t(",'"), r.base.Nickname,
				t("','\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u8bbe\u4e3a"+label+"\uff0c\u5956\u52b1:"), wapBookActionNumber(money), t("\u4e2a"), r.siteText("sitemoneyname"), t("\uff0c\u5956\u52b1\u7ecf\u9a8c\uff1a"), wapBookActionNumber(level),
				t("','\u8bbe\u7f6e\u65f6\u95f4\uff1a"), r.date(false), t("[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid="), r.base.SiteID, t("&amp;classid="), wapBookActionNumber(r.bookNumber("book_classid")),
				t("&amp;id="), *r.id, t("&amp;sid=[sid]]"), title, t("[/url]',"), r.bookText("book_pub"), t(",0)"))
		})
	}
	r.log(title, operation)
	r.write(func() legacy.Text {
		return cat(t("update [fcount] set SubMoneyFlag='"), flag, t(prefix), *r.id, t(",' where fip='"), r.base.IP, t("' and fuserid="), r.base.SiteID, t(" and userid="), r.base.UserID)
	})
}

func (r wapBookRewardRun) cancel(column, operation, message string) {
	r.mark(column, "0", operation+"\u6b64\u8d34")
	title := r.normalizedTitle()
	r.rewardMessage(title, legacy.TextFromString(message))
	r.log(title, operation)
}

func LoadWAPBookTopPage(s *WAPBookTopState, p WAPBookTopPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := newWAPBookRewardRun(s.WAPLoadBodyState, &s.ID, &s.LPage, &s.Book, p, wapBookTopPending)
	t := legacy.TextFromString
	r.column()
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"tops", &s.Tops}} {
		r.request(field.name, field.out)
	}
	r.manager()
	r.model(s.InstanceName)
	if s.Book == nil {
		r.tip(t("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01"), t(""))
	} else if r.bookNumber("ischeck") == 1 {
		r.tip(t("\u6b63\u5728\u5ba1\u6838\u4e2d\uff01"), t(""))
	} else if !slices.Equal(wapBookActionNumber(r.bookNumber("book_classid")), s.ClassID) {
		r.tip(t("\u680f\u76eeID\u5bf9\u4e0d\u4e0a\uff01\u53ef\u80fd\u6ca1\u6709\u4f20classid\u503c\uff01"), t(""))
	} else if r.bookNumber("islock") == 1 {
		r.tip(t("\u6b64\u8d34\u5df2\u9501\uff01"), r.bookBack())
	} else if r.bookNumber("islock") == 2 {
		r.tip(t("\u6b64\u8d34\u5df2\u7ed3\uff01"), r.bookBack())
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	r.clearTop()
	return r.mutation(func() {
		if textEqual(s.Tops, "1") {
			if r.status("book_top") == 1 {
				s.INFO = t("ERR")
				return
			}
			flag, duplicate := r.flag("BBSTOP")
			if duplicate {
				r.tip(t("\u4eca\u5929\u60a8\u5df2\u64cd\u4f5c\u8fc7\u4e00\u6b21\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01"), r.bookBack())
				return
			}
			r.setting("book_top", "\u7f6e\u9876", "\u7f6e\u9876", "BBSTOP", 3, flag)
		} else {
			if r.status("book_top") == 0 {
				s.INFO = t("ERR")
				return
			}
			r.cancel("book_top", "\u53d6\u6d88\u7f6e\u9876", "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u7f6e\u9876!")
		}
		s.INFO = t("OK")
	}, &s.ERROR)
}
