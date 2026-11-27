package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPBookDownPending = errors.New("original Book_View_down dependency is pending")

func wapBookDownPending(name string) error { return fmt.Errorf("%w: %s", ErrWAPBookDownPending, name) }

type WAPBookDownState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, LPage, INFO, ERROR, Tops legacy.Text
	Book                                               *WAPBBSModel
}

type wapBookDownConstructorHooks struct {
	Store func(*WAPBookDownState, string, any) error
	Base  func(*WAPBookDownState) (*WAPLoadBodyState, error)
}

func NewWAPBookDownState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookDownState, error) {
	return newWAPBookDownState(config, nil)
}

func newWAPBookDownState(config func(legacy.Text) (legacy.Text, error), h *wapBookDownConstructorHooks) (*WAPBookDownState, error) {
	s := &WAPBookDownState{}
	if config == nil {
		return s, wapBookDownPending("GetAppString(InstanceName)")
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

type WAPBookDownPageSteps WAPBookLockPageSteps

func LoadWAPBookDown(s *WAPBookDownState, base WAPHomepageSteps, page WAPBookDownPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookDownPage(s, page)
}

func LoadWAPBookDownPage(s *WAPBookDownState, p WAPBookDownPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapBookActionRun{s.WAPLoadBodyState, &s.ID, &s.LPage, &s.Book, WAPBookLockPageSteps(p), wapBookDownPending}
	t, cat := legacy.TextFromString, concatWAPGateText
	r.column()
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"tops", &s.Tops}} {
		r.request(field.name, field.out)
	}
	r.manager()
	r.model(s.InstanceName)
	// Each returning tip skips all later validations and goes to action.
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
	} else if r.bookNumber("isdown") == 1 {
		s.INFO = t("NOTDOWN")
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	r.clear()
	return r.mutation(func() {
		setting := textEqual(s.Tops, "1")
		if setting {
			if r.bookNumber("isdown") == 2 {
				s.INFO = t("ERR")
				return
			}
		} else if r.bookNumber("isdown") == 0 {
			s.INFO = t("ERR")
			return
		}
		if r.bookNumber("isdown") == 1 {
			s.INFO = t("NOTDOWN")
			return
		}
		operation, value := "\u89e3\u9664\u6c89\u8d34", "0"
		if setting {
			operation, value = "\u8bbe\u6c89\u8d34\u5b50", "2"
		}
		text := cat(t("{"), r.userText(), t("(ID"), r.userID(), t(")"+operation), r.date(true), t("}<br/>"))
		text = cat(text, r.bookText("whylock"))
		r.write(func() legacy.Text {
			return cat(t("update wap_bbs set isdown="+value+",whylock='"), text, t("' where userid="), s.SiteID, t(" and  id="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))))
		})
		if setting {
			// Setting uses the raw title in its log and sends no notification.
			r.write(func() legacy.Text {
				return cat(t("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname,
					t("',0,'\u7528\u6237ID:"), s.UserID, t("\u8bbe\u6c89\u7528\u6237ID:"), r.bookText("book_pub"), t("\u53d1\u8868\u7684ID="), s.ID, t("\u4e3b\u9898:"), r.bookText("book_title"), t("','"), s.IP, t("')"))
			})
		} else {
			title := r.bookText("book_title")
			if title == nil {
				panic(wapBookActionFailure{legacy.ErrCLRNullString})
			}
			title = title.Replace("[", "\uff3b").Replace("]", "\uff3d")
			r.write(func() legacy.Text {
				return cat(t("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname,
					t("','\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u6c89\u8d34!','\u8bbe\u7f6e\u65f6\u95f4\uff1a"), r.date(false), t("[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid="), s.SiteID,
					t("&amp;classid="), wapBookActionNumber(r.bookNumber("book_classid")), t("&amp;id="), s.ID, t("&amp;sid=[sid]]"), title, t("[/url]',"), r.bookText("book_pub"), t(",0)"))
			})
			r.write(func() legacy.Text {
				return cat(t("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values("), s.SiteID, t(","), s.UserID, t(",'"), s.Nickname,
					t("',0,'\u7528\u6237ID:"), s.UserID, t("\u53d6\u6d88\u8bbe\u6c89\u7528\u6237ID:"), r.bookText("book_pub"), t("\u53d1\u8868\u7684ID="), s.ID, t("\u4e3b\u9898:"), title, t("','"), s.IP, t("')"))
			})
		}
		s.INFO = t("OK")
	}, &s.ERROR)
}
