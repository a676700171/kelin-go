package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPBookAdminPending = errors.New("original Book_View_admin dependency is pending")

func wapBookAdminPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookAdminPending, name)
}

type WAPBookAdminState struct {
	*WAPLoadBodyState
	InstanceName, ID, LPage legacy.Text
	Book                    *WAPBBSModel
}

type wapBookAdminConstructorHooks struct {
	Store func(*WAPBookAdminState, string, any) error
	Base  func(*WAPBookAdminState) (*WAPLoadBodyState, error)
}

func NewWAPBookAdminState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookAdminState, error) {
	return newWAPBookAdminState(config, nil)
}

func newWAPBookAdminState(config func(legacy.Text) (legacy.Text, error), h *wapBookAdminConstructorHooks) (*WAPBookAdminState, error) {
	s := &WAPBookAdminState{}
	if config == nil {
		return s, wapBookAdminPending("GetAppString(InstanceName)")
	}
	instance, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = instance
	store := func(name string, value any) error {
		if h != nil && h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err := store("a", instance); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"id", &s.ID}, {"lpage", &s.LPage}} {
		*field.out = legacy.TextFromString("")
		if err := store(field.name, *field.out); err != nil {
			return s, err
		}
	}
	s.Book = nil
	if err := store("bookVo", s.Book); err != nil {
		return s, err
	}
	// The derived field initializers precede the original PageWap constructor.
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

type WAPBookAdminPageSteps struct {
	RequestValue func(legacy.Text) (legacy.Text, error)
	NewBLL       func(legacy.Text) (any, error)
	GetModel     func(any, int64) (*WAPBBSModel, error)
	Lower        func(legacy.Text) (legacy.Text, error)
	ShowTip      func(legacy.Text, legacy.Text) error
	ShowImg      func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	ClassText    func(*WAPClassModel, string) (legacy.Text, error)
	BookText     func(*WAPBBSModel, string) (legacy.Text, error)
	BookSetText  func(*WAPBBSModel, string, legacy.Text) error
}

func LoadWAPBookAdmin(s *WAPBookAdminState, base WAPHomepageSteps, page WAPBookAdminPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookAdminPage(s, page)
}

// This page has no catch or derived login/function/manager/Visit calls. A
// returning ShowTipInfo continues; an End/error keeps the completed stores.
func LoadWAPBookAdminPage(s *WAPBookAdminState, p WAPBookAdminPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	tip := func(message, back legacy.Text) error {
		if p.ShowTip == nil {
			return wapBookAdminPending("ShowTipInfo")
		}
		return p.ShowTip(message, back)
	}
	if !textEqual(s.ClassID, "0") {
		model := s.Class
		if model == nil {
			return legacy.ErrCLRNullString
		}
		path := model.TypePath
		if p.ClassText != nil {
			var err error
			path, err = p.ClassText(model, "typePath")
			if err != nil {
				return err
			}
		}
		if path == nil {
			return legacy.ErrCLRNullString
		}
		lower := p.Lower
		if lower == nil {
			lower = legacy.CLRLowerZhCN
		}
		path, err := lower(path)
		if err != nil {
			return err
		}
		if !textEqual(path, "bbs/index.aspx") {
			if err := tip(t("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002"), t("")); err != nil {
				return err
			}
		}
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"id", &s.ID}, {"lpage", &s.LPage}} {
		if p.RequestValue == nil {
			return wapBookAdminPending("GetRequestValue")
		}
		value, err := p.RequestValue(t(field.name))
		if err != nil {
			return err
		}
		*field.out = value
	}
	if p.NewBLL == nil {
		return wapBookAdminPending("new wap_bbs_BLL")
	}
	bll, err := p.NewBLL(s.InstanceName)
	if err != nil {
		return err
	}
	id, err := legacy.ParseCLRInt64ZhCN(s.ID)
	if err != nil {
		return err
	}
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.GetModel == nil {
		return wapBookAdminPending("wap_bbs_BLL.GetModel")
	}
	book, err := p.GetModel(bll, id)
	if err != nil {
		return err
	}
	s.Book = book
	if s.Book == nil {
		back := concatWAPGateText(t("bbs/book_list.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), s.LPage)
		if err := tip(t("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01"), back); err != nil {
			return err
		}
	}
	// CLR evaluates the setter receiver before the RHS getter/helper. Keep it
	// even if a callback changes the live bookVo reference while evaluating RHS.
	receiver, getter := s.Book, s.Book
	if getter == nil {
		return legacy.ErrCLRNullString
	}
	title := getter.BookTitle
	if p.BookText != nil {
		title, err = p.BookText(getter, "book_title")
		if err != nil {
			return err
		}
	}
	if p.ShowImg == nil {
		return wapBookAdminPending("WapTool.GetShowImg")
	}
	title, err = p.ShowImg(title, t("200"), t("bbs"))
	if err != nil {
		return err
	}
	if receiver == nil {
		return legacy.ErrCLRNullString
	}
	if p.BookSetText != nil {
		return p.BookSetText(receiver, "book_title", title)
	}
	receiver.BookTitle = title
	return nil
}
