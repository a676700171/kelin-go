package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPBookTopAllPending = errors.New("original Book_View_topall dependency is pending")

func wapBookTopAllPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookTopAllPending, name)
}

type WAPBookTopAllState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, LPage, INFO, ERROR, Tops legacy.Text
	Book                                               *WAPBBSModel
}

type wapBookTopAllConstructorHooks struct {
	Store func(*WAPBookTopAllState, string, any) error
	Base  func(*WAPBookTopAllState) (*WAPLoadBodyState, error)
}

func NewWAPBookTopAllState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookTopAllState, error) {
	return newWAPBookTopAllState(config, nil)
}

func newWAPBookTopAllState(config func(legacy.Text) (legacy.Text, error), hooks *wapBookTopAllConstructorHooks) (*WAPBookTopAllState, error) {
	s := &WAPBookTopAllState{}
	if config == nil {
		return s, wapBookTopAllPending("GetAppString(InstanceName)")
	}
	value, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = value
	store := func(name string, value any) error {
		if hooks != nil && hooks.Store != nil {
			return hooks.Store(s, name, value)
		}
		return nil
	}
	if err := store("a", value); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"tops", &s.Tops}} {
		*field.out = legacy.TextFromString("")
		if err := store(field.name, *field.out); err != nil {
			return s, err
		}
	}
	s.Book = nil
	if err := store("bookVo", s.Book); err != nil {
		return s, err
	}
	if hooks != nil && hooks.Base != nil {
		base, err := hooks.Base(s)
		if err != nil {
			return s, err
		}
		s.WAPLoadBodyState = base
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, nil
}

type WAPBookTopAllPageSteps struct {
	WAPBookRewardPageSteps
	ParseInt64       func(legacy.Text) (int64, error)
	Application      func() (any, error)
	ClearApplication func(any) error
}

func LoadWAPBookTopAll(s *WAPBookTopAllState, base WAPHomepageSteps, page WAPBookTopAllPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookTopAllPage(s, page)
}

func LoadWAPBookTopAllPage(s *WAPBookTopAllState, p WAPBookTopAllPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPBookTopAllPending) || prior != nil && prior(err)
	}
	r := newWAPBookRewardRun(s.WAPLoadBodyState, &s.ID, &s.LPage, &s.Book, p.WAPBookRewardPageSteps, wapBookTopAllPending)
	t, cat := legacy.TextFromString, concatWAPGateText
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	mark := func(value, operation string) {
		text := cat(t("{"), r.userText(), t("(ID"), r.userID(), t(")"+operation), r.date(true), t("}<br/>"))
		text = cat(text, r.bookText("whylock"))
		r.write(func() legacy.Text {
			return cat(t("update wap_bbs set book_top="+value+",whylock='"), text, t("' where userid="), s.SiteID, t(" and  id="), wapBookActionNumber(wapBookActionMust(parse(s.ID))))
		})
	}
	r.column()
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"tops", &s.Tops}} {
		r.request(field.name, field.out)
	}
	back := r.adminBack()
	if p.CheckManager == nil {
		return wapBookTopAllPending("CheckManagerLvl(string,string,string)")
	}
	wapBookActionMust(true, p.CheckManager(t("04"), t(""), back))
	if p.NewBLL == nil {
		return wapBookTopAllPending("new wap_bbs_BLL")
	}
	bll := wapBookActionMust(p.NewBLL(s.InstanceName))
	id := wapBookActionMust(parse(s.ID))
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.GetModel == nil {
		return wapBookTopAllPending("wap_bbs_BLL.GetModel")
	}
	s.Book = wapBookActionMust(p.GetModel(bll, id))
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
	// These two site-wide substring evictions are outside the page's catch.
	for _, prefix := range []string{"bbs", "bbsTop"} {
		key := cat(t(prefix), s.SiteID)
		if p.ClearCache == nil {
			return wapBookTopAllPending("WapTool.ClearDataBBS")
		}
		wapBookActionMust(true, p.ClearCache(key))
	}
	return r.mutation(func() {
		if textEqual(s.Tops, "1") {
			if r.status("book_top") == 2 {
				s.INFO = t("ERR")
				return
			}
			flag, duplicate := r.flag("BBSTOP")
			if duplicate {
				r.tip(t("\u4eca\u5929\u60a8\u5df2\u64cd\u4f5c\u8fc7\u4e00\u6b21\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01"), r.bookBack())
				return
			}
			// Whylock uses global-top wording; messages/logs still say ordinary top.
			mark("2", "\u5168\u533a\u7f6e\u9876\u6b64\u8d34")
			money, level := r.regular(false, 3), r.regular(true, 3)
			title := r.normalizedTitle()
			if money > 0 || level > 0 {
				r.write(func() legacy.Text {
					return cat(t("update [user] set money=money+"), wapBookActionNumber(money), t(",expR=expR+"), wapBookActionNumber(level), t(" where userid="), r.bookText("book_pub"))
				})
				r.write(func() legacy.Text {
					return cat(t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname,
						t("','\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u8bbe\u4e3a\u7f6e\u9876\uff0c\u5956\u52b1:"), wapBookActionNumber(money), t("\u4e2a"), r.siteText("sitemoneyname"), t("\uff0c\u5956\u52b1\u7ecf\u9a8c\uff1a"), wapBookActionNumber(level),
						t("','\u8bbe\u7f6e\u65f6\u95f4\uff1a"), r.date(false), t("[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), wapBookActionNumber(r.bookNumber("book_classid")),
						t("&amp;id="), s.ID, t("&amp;sid=[sid]]"), title, t("[/url]',"), r.bookText("book_pub"), t(",0)"))
				})
			}
			r.log(title, "\u7f6e\u9876")
			r.write(func() legacy.Text {
				return cat(t("update [fcount] set SubMoneyFlag='"), flag, t("BBSTOP"), s.ID, t(",' where fip='"), s.IP, t("' and fuserid="), s.SiteID, t(" and userid="), s.UserID)
			})
			s.INFO = t("OK")
			return
		}
		if r.status("book_top") == 0 {
			s.INFO = t("ERR")
			return
		}
		mark("0", "\u53d6\u6d88\u5168\u533a\u7f6e\u9876\u6b64\u8d34")
		title := r.normalizedTitle()
		r.rewardMessage(title, t("\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u7f6e\u9876!"))
		r.log(title, "\u53d6\u6d88\u7f6e\u9876")
		s.INFO = t("OK")
		// Preserve separate getter/callvirt boundaries after the successful writes.
		if p.Application == nil {
			panic(wapBookActionFailure{wapBookTopAllPending("Page.Application")})
		}
		application := wapBookActionMust(p.Application())
		if wapNullModelReference(application) {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		if p.ClearApplication == nil {
			panic(wapBookActionFailure{wapBookTopAllPending("Application.Clear")})
		}
		wapBookActionMust(true, p.ClearApplication(application))
	}, &s.ERROR)
}
