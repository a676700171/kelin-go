package auth

import (
	"errors"
	"fmt"
	"kelin-go/internal/legacy"
)

var ErrWAPBookReTopPending = errors.New("original Book_re_top dependency is pending")

func wapBookReTopPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookReTopPending, name)
}

type WAPBookReTopState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, ReID, Page, LPage, OT, INFO, ERROR, Tops legacy.Text
	Reply                                                              *WAPBBSReplyModel
}

type wapBookReTopConstructorHooks struct {
	Store func(*WAPBookReTopState, string, any) error
	Base  func(*WAPBookReTopState) (*WAPLoadBodyState, error)
}

func NewWAPBookReTopState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookReTopState, error) {
	return newWAPBookReTopState(config, nil)
}
func newWAPBookReTopState(config func(legacy.Text) (legacy.Text, error), h *wapBookReTopConstructorHooks) (*WAPBookReTopState, error) {
	s := &WAPBookReTopState{}
	err := wapBookReInitialize(config, &s.InstanceName, []wapBookReConstructorField{{"action", &s.Action}, {"id", &s.ID}, {"reid", &s.ReID}, {"page", &s.Page}, {"lpage", &s.LPage}, {"ot", &s.OT}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"tops", &s.Tops}}, &s.Reply, &s.WAPLoadBodyState, wapBookReTopPending, func(n string, v any) error {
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

type WAPBookReTopPageSteps struct{ WAPBookRePageSteps }

func LoadWAPBookReTop(s *WAPBookReTopState, base WAPHomepageSteps, page WAPBookReTopPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookReTopPage(s, page)
}

func LoadWAPBookReTopPage(s *WAPBookReTopState, p WAPBookReTopPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapBookReRun{s.WAPLoadBodyState, &s.Reply, p.WAPBookRePageSteps, wapBookReTopPending}
	r.column()
	s.Action = r.request("action")
	s.ID = r.request("id")
	s.ReID = r.request("reid")
	s.Page = r.request("page")
	s.LPage = r.request("lpage")
	s.OT = r.request("ot")
	s.Tops = r.request("tops")
	r.manager(func() legacy.Text { return wapBookReBack(s.WAPLoadBodyState, s.ID, s.Page, s.LPage, s.OT) })
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	return r.mutation(ErrWAPBookReTopPending, func() {
		r.write(func() legacy.Text {
			t := legacy.TextFromString
			return concatWAPGateText(t("update wap_bbsre set book_top="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.Tops))), t(" where devid='"), s.SiteID, t("' and  id="), wapBookActionNumber(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ReID))))
		})
		s.INFO = legacy.TextFromString("OK")
		r.clear(s.ID)
	}, &s.ERROR)
}
