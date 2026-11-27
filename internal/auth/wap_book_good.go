package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPBookGoodPending = errors.New("original Book_View_good dependency is pending")

func wapBookGoodPending(name string) error { return fmt.Errorf("%w: %s", ErrWAPBookGoodPending, name) }

type WAPBookGoodState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, LPage, INFO, ERROR, Tops legacy.Text
	Book                                               *WAPBBSModel
}

type wapBookGoodConstructorHooks struct {
	Store func(*WAPBookGoodState, string, any) error
	Base  func(*WAPBookGoodState) (*WAPLoadBodyState, error)
}

func NewWAPBookGoodState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookGoodState, error) {
	return newWAPBookGoodState(config, nil)
}

func newWAPBookGoodState(config func(legacy.Text) (legacy.Text, error), h *wapBookGoodConstructorHooks) (*WAPBookGoodState, error) {
	s := &WAPBookGoodState{}
	if config == nil {
		return s, wapBookGoodPending("GetAppString(InstanceName)")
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

type WAPBookGoodPageSteps = WAPBookRewardPageSteps

func LoadWAPBookGood(s *WAPBookGoodState, base WAPHomepageSteps, page WAPBookGoodPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookGoodPage(s, page)
}

func LoadWAPBookGoodPage(s *WAPBookGoodState, p WAPBookGoodPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := newWAPBookRewardRun(s.WAPLoadBodyState, &s.ID, &s.LPage, &s.Book, p, wapBookGoodPending)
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
	r.clear()
	return r.mutation(func() {
		if textEqual(s.Tops, "1") {
			if r.status("book_good") == 1 {
				s.INFO = t("ERR")
				return
			}
			flag, duplicate := r.flag("BBSGOOD")
			if duplicate {
				r.tip(t("\u4eca\u5929\u60a8\u5df2\u64cd\u4f5c\u8fc7\u4e00\u6b21\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01"), r.bookBack())
				return
			}
			r.setting("book_good", "\u52a0\u7cbe", "\u7cbe\u534e", "BBSGOOD", 2, flag)
		} else {
			if r.status("book_good") == 0 {
				s.INFO = t("ERR")
				return
			}
			r.cancel("book_good", "\u53d6\u6d88\u52a0\u7cbe", "\u60a8\u7684\u4e00\u4e2a\u4e3b\u9898\u53d6\u6d88\u7cbe\u534e!")
		}
		s.INFO = t("OK")
	}, &s.ERROR)
}
