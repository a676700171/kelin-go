package auth

import (
	"errors"
	"fmt"
	"kelin-go/internal/legacy"
)

var ErrWAPBookReModPending = errors.New("original Book_re_mod dependency is pending")

func wapBookReModPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookReModPending, name)
}

type WAPBookReModState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, ReID, Page, LPage, OT, INFO, ERROR legacy.Text
	Reply                                                        *WAPBBSReplyModel
}

type wapBookReModConstructorHooks struct {
	Store func(*WAPBookReModState, string, any) error
	Base  func(*WAPBookReModState) (*WAPLoadBodyState, error)
}

func NewWAPBookReModState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookReModState, error) {
	return newWAPBookReModState(config, nil)
}

func newWAPBookReModState(config func(legacy.Text) (legacy.Text, error), h *wapBookReModConstructorHooks) (*WAPBookReModState, error) {
	s := &WAPBookReModState{}
	err := wapBookReInitialize(config, &s.InstanceName, []wapBookReConstructorField{{"action", &s.Action}, {"id", &s.ID}, {"reid", &s.ReID}, {"page", &s.Page}, {"lpage", &s.LPage}, {"ot", &s.OT}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}}, &s.Reply, &s.WAPLoadBodyState, wapBookReModPending, func(n string, v any) error {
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

type WAPBookReModPageSteps struct {
	WAPBookRePageSteps
	Update         func(any, *WAPBBSReplyModel) error
	ReplySet       func(*WAPBBSReplyModel, string, any) error
	ApplicationSet func(legacy.Text, any) error
}

func LoadWAPBookReMod(s *WAPBookReModState, base WAPHomepageSteps, page WAPBookReModPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookReModPage(s, page)
}

func LoadWAPBookReModPage(s *WAPBookReModState, p WAPBookReModPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapBookReRun{s.WAPLoadBodyState, &s.Reply, p.WAPBookRePageSteps, wapBookReModPending}
	s.Action = r.request("action")
	s.ID = r.request("id")
	s.ReID = r.request("reid")
	s.Page = r.request("page")
	s.LPage = r.request("lpage")
	s.OT = r.request("ot")
	r.manager(func() legacy.Text { return wapBookReBack(s.WAPLoadBodyState, s.ID, s.Page, s.LPage, s.OT) })
	bll := r.loadReply(s.InstanceName, &s.ReID)
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	// Original cache invalidation is outside the content/update try block.
	r.clear(s.ID)
	return r.mutation(ErrWAPBookReModPending, func() {
		content := r.request("content")
		if len(r.text(content).Trim()) < 2 {
			s.INFO = legacy.TextFromString("NULL")
			return
		}
		model := s.Reply
		r.reference(model)
		if p.ReplySet != nil {
			wapBookActionMust(true, p.ReplySet(model, "content", content))
		} else {
			model.Content = content
		}
		model = s.Reply
		r.reference(bll)
		r.need(p.Update != nil, "saved wap_bbsre_BLL.Update")
		wapBookActionMust(true, p.Update(bll, model))
		s.INFO = legacy.TextFromString("OK")
		key := concatWAPGateText(legacy.TextFromString("bbsRe"), s.SiteID, s.ID)
		r.need(p.ApplicationSet != nil, "Application.Set")
		wapBookActionMust(true, p.ApplicationSet(key, nil))
	}, &s.ERROR)
}
