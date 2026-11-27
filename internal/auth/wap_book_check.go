package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPBookCheckPending = errors.New("original Book_View_check dependency is pending")

func wapBookCheckPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookCheckPending, name)
}

type WAPBookCheckState struct {
	*WAPLoadBodyState
	InstanceName, Action, ID, LPage, INFO, ERROR legacy.Text
	Book                                         *WAPBBSModel
}

type wapBookCheckConstructorHooks struct {
	NewModel func() (*WAPBBSModel, error)
	Store    func(*WAPBookCheckState, string, any) error
	Base     func(*WAPBookCheckState) (*WAPLoadBodyState, error)
}

func NewWAPBookCheckState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookCheckState, error) {
	return newWAPBookCheckState(config, nil)
}

func newWAPBookCheckState(config func(legacy.Text) (legacy.Text, error), h *wapBookCheckConstructorHooks) (*WAPBookCheckState, error) {
	s := &WAPBookCheckState{}
	if config == nil {
		return s, wapBookCheckPending("GetAppString(InstanceName)")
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
	model := NewWAPBBSModel()
	if h != nil && h.NewModel != nil {
		model, err = h.NewModel()
		if err != nil {
			return s, err
		}
	}
	s.Book = model
	if err := store("bbsVo", model); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}} {
		*field.out = legacy.TextFromString("")
		if err := store(field.name, *field.out); err != nil {
			return s, err
		}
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

type WAPBookCheckPageSteps struct {
	WAPBookEndPageSteps
	Update   func(any, *WAPBBSModel) error
	ModelSet func(*WAPBBSModel, string, any) error
}

func LoadWAPBookCheck(s *WAPBookCheckState, base WAPHomepageSteps, page WAPBookCheckPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookCheckPage(s, page)
}

func wapBookCheckContent(s *WAPBookCheckState, p WAPBookCheckPageSteps) legacy.Text {
	model := s.Book
	if model == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if p.BookText != nil {
		return wapBookActionMust(p.BookText(model, "book_content"))
	}
	return model.BookContent
}

func wapBookCheckSetContent(model *WAPBBSModel, p WAPBookCheckPageSteps, value legacy.Text) {
	if model == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	if p.ModelSet != nil {
		wapBookActionMust(true, p.ModelSet(model, "book_content", value))
	} else {
		model.BookContent = value
	}
}

func LoadWAPBookCheckPage(s *WAPBookCheckState, p WAPBookCheckPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	// Share dependency mechanics, not another page's lifecycle or rules.
	r := wapBookActionRun{s.WAPLoadBodyState, &s.ID, &s.LPage, &s.Book, WAPBookLockPageSteps{
		RequestValue: p.RequestValue, Lower: p.Lower, ShowTip: p.ShowTip,
		ClassText: p.ClassText, BookNumber: p.BookNumber,
	}, wapBookCheckPending}
	t := legacy.TextFromString
	r.column()
	r.request("action", &s.Action)
	r.request("id", &s.ID)
	r.request("lpage", &s.LPage)
	if p.NewBLL == nil {
		return wapBookCheckPending("new wap_bbs_BLL")
	}
	bll := wapBookActionMust(p.NewBLL(s.InstanceName))
	id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.GetModel == nil {
		return wapBookCheckPending("wap_bbs_BLL.GetModel")
	}
	s.Book = wapBookActionMust(p.GetModel(bll, id))
	// Returning tips skip all later validation and rejoin manager checking.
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
	admin := r.classText("adminusername")
	back := r.bookBack()
	if p.CheckManager == nil {
		return wapBookCheckPending("CheckManagerLvl(string,string,string)")
	}
	wapBookActionMust(true, p.CheckManager(t("04"), admin, back))
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	mutationErr := func() (err error) {
		defer wapBookActionRecover(&err)
		for _, old := range []string{"=[sid2]", "=[sid1]"} {
			model := s.Book // Setter receiver precedes the live RHS getter.
			value := wapBookCheckContent(s, p)
			if value == nil {
				return legacy.ErrCLRNullString
			}
			wapBookCheckSetContent(model, p, value.Replace(old, "=[sid]"))
		}
		model := s.Book
		if wapNullModelReference(bll) {
			return legacy.ErrCLRNullString
		}
		if p.Update == nil {
			return wapBookCheckPending("saved wap_bbs_BLL.Update")
		}
		wapBookActionMust(true, p.Update(bll, model))
		s.INFO = t("OK")
		return nil
	}()
	if mutationErr == nil {
		return nil
	}
	if errors.Is(mutationErr, ErrWAPBookCheckPending) || errors.Is(mutationErr, legacy.ErrCLRVisitFormatPending) || wapBookListUnfinished(mutationErr, p.IsPending) {
		return mutationErr
	}
	if p.ExceptionText == nil {
		return wapBookCheckPending("Exception.ToString")
	}
	s.ERROR = wapBookActionMust(p.ExceptionText(mutationErr))
	return nil
}
