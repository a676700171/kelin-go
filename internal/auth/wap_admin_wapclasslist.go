package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPAdminWAPClassListPending = errors.New("original Admin/admin_wapClasslist dependency is pending")

func wapAdminWAPClassListPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPAdminWAPClassListPending, name)
}

type WAPAdminWAPClassListStaticValues struct {
	InstanceName legacy.Text
}

// The hosting runtime initializes this page's independent static value once.
// Its class_BLL still resolves a new saved DAL connection on every Page_Load.
func InitWAPAdminWAPClassListStatics(s *WAPAdminWAPClassListStaticValues, config func(legacy.Text) (legacy.Text, error)) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	if config == nil {
		return wapAdminWAPClassListPending("static GetAppString(InstanceName)")
	}
	value, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	s.InstanceName = value
	return nil
}

type WAPAdminWAPClassListState struct {
	*WAPLoadBodyState
	ClassList          *WAPClassList
	GoPathName, GoPath legacy.Text
}

type wapAdminWAPClassListConstructorHooks struct {
	NewList func() (*WAPClassList, error)
	Store   func(*WAPAdminWAPClassListState, string, any) error
	Base    func(*WAPAdminWAPClassListState) (*WAPLoadBodyState, error)
}

func NewWAPAdminWAPClassListState() (*WAPAdminWAPClassListState, error) {
	return newWAPAdminWAPClassListState(nil)
}

func newWAPAdminWAPClassListState(h *wapAdminWAPClassListConstructorHooks) (*WAPAdminWAPClassListState, error) {
	s := &WAPAdminWAPClassListState{}
	list := &WAPClassList{Rows: []*WAPClassModel{}}
	if h != nil && h.NewList != nil {
		var err error
		list, err = h.NewList()
		if err != nil {
			return s, err
		}
	}
	s.ClassList = list
	store := func(name string, value any) error {
		if h != nil && h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err := store("classList", list); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"gopathname", &s.GoPathName}, {"gopath", &s.GoPath}} {
		*field.out = legacy.Text{}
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

type WAPAdminWAPClassListPageSteps struct {
	Static          *WAPAdminWAPClassListStaticValues
	RequestValue    func(legacy.Text) (legacy.Text, error)
	NewClassBLL     func(legacy.Text) (any, error)
	GetFromPathList func(any, int64, legacy.Text) (*WAPClassList, error)
}

func LoadWAPAdminWAPClassList(s *WAPAdminWAPClassListState, base WAPHomepageSteps, page WAPAdminWAPClassListPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPAdminWAPClassListPage(s, page)
}

func LoadWAPAdminWAPClassListPage(s *WAPAdminWAPClassListState, p WAPAdminWAPClassListPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil {
		return wapAdminWAPClassListPending("GetRequestValue(gopath)")
	}
	value, err := p.RequestValue(legacy.TextFromString("gopath"))
	if err != nil {
		return err
	}
	s.GoPath = value
	value, err = p.RequestValue(legacy.TextFromString("gopathname"))
	if err != nil {
		return err
	}
	s.GoPathName = value
	if p.Static == nil {
		return wapAdminWAPClassListPending("static _InstanceName")
	}
	if p.NewClassBLL == nil {
		return wapAdminWAPClassListPending("new class_BLL")
	}
	bll, err := p.NewClassBLL(p.Static.InstanceName)
	if err != nil {
		return err
	}
	// C# saves the receiver, then evaluates Parse(siteid) and the current path;
	// even a null receiver does not bypass the argument parse failure.
	site, err := legacy.ParseCLRInt64ZhCN(s.SiteID)
	if err != nil {
		return err
	}
	path := s.GoPath
	if wapNullModelReference(bll) {
		return legacy.ErrCLRNullString
	}
	if p.GetFromPathList == nil {
		return wapAdminWAPClassListPending("class_BLL.GetFromPathList")
	}
	list, err := p.GetFromPathList(bll, site, path)
	if err != nil {
		return err
	}
	s.ClassList = list
	return nil
}
