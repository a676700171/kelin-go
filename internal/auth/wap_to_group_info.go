package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPToGroupInfoPending = errors.New("original bbs/toGroupInfo dependency is pending")

func toGroupInfoPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPToGroupInfoPending, stage)
}

type WAPToGroupInfoState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, INFO, Key     legacy.Text
	FriendType, BackURL, LinkTOP, FavTypeID, SubjectName, OrderNum legacy.Text
	SmallTypes                                                     *WAPSmallTypeList
}

type wapToGroupInfoConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPToGroupInfoState, string, any) error
	Base   func(*WAPToGroupInfoState) (*WAPLoadBodyState, error)
}

func NewWAPToGroupInfoState(config func(legacy.Text) (legacy.Text, error)) (*WAPToGroupInfoState, error) {
	return newWAPToGroupInfoState(&wapToGroupInfoConstructorHooks{Config: config})
}

func newWAPToGroupInfoState(h *wapToGroupInfoConstructorHooks) (*WAPToGroupInfoState, error) {
	s := &WAPToGroupInfoState{}
	if h == nil || h.Config == nil {
		return s, toGroupInfoPending("constructor InstanceName")
	}
	var err error
	s.InstanceName, err = h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	store := func(name string, value any) error {
		if h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err := store("a", s.InstanceName); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{
		{"action", &s.Action}, {"linkURL", &s.LinkURL}, {"condition", &s.Condition},
		{"ERROR", &s.ERROR}, {"INFO", &s.INFO}, {"key", &s.Key},
		{"friendtype", &s.FriendType}, {"backurl", &s.BackURL}, {"linkTOP", &s.LinkTOP},
		{"favtypeid", &s.FavTypeID}, {"subjectname", &s.SubjectName}, {"ordernum", &s.OrderNum},
	} {
		*field.out = legacy.Text{}
		if err := store(field.name, *field.out); err != nil {
			return s, err
		}
	}
	if err := store("sublistVo", s.SmallTypes); err != nil {
		return s, err
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, err
}

type WAPToGroupInfoPageSteps struct {
	Query, Form         func(legacy.Text) (legacy.Text, error)
	URLDecode, URLToWAP func(legacy.Text) (legacy.Text, error)
	NewSmallTypeBLL     func(legacy.Text) (any, error)
	GetSmallTypes       func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPSmallTypeList, error)
	ExceptionText       func(error) (legacy.Text, error)
	ErrorToString       func(legacy.Text) (legacy.Text, error)
	IsPending           func(error) bool
}

func LoadWAPToGroupInfo(s *WAPToGroupInfoState, base WAPHomepageSteps, p WAPToGroupInfoPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPToGroupInfoPage(s, p)
}

func LoadWAPToGroupInfoPage(s *WAPToGroupInfoState, p WAPToGroupInfoPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.Query == nil {
		return toGroupInfoPending("QueryString.Get(backurl)")
	}
	s.BackURL = wapBookActionMust(p.Query(legacy.TextFromString("backurl")))
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		if p.Form == nil {
			return toGroupInfoPending("Form.Get(backurl)")
		}
		s.BackURL = wapBookActionMust(p.Form(legacy.TextFromString("backurl")))
	}
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		s.BackURL = concatWAPGateText(legacy.TextFromString("myfile.aspx?siteid="), s.SiteID)
	}
	if p.URLDecode == nil {
		return toGroupInfoPending("UrlDecode(backurl)")
	}
	s.BackURL = wapBookActionMust(p.URLDecode(s.BackURL))
	if p.URLToWAP == nil {
		return toGroupInfoPending("URLtoWAP(backurl)")
	}
	s.BackURL = wapBookActionMust(p.URLToWAP(s.BackURL))
	s.Condition = concatWAPGateText(legacy.TextFromString(" siteid = "), s.SiteID, legacy.TextFromString(" and systype='card'"))
	// Only construction and the saved list call belong to the original catch.
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		if p.NewSmallTypeBLL == nil {
			return toGroupInfoPending("new smallType BLL")
		}
		b := wapBookActionMust(p.NewSmallTypeBLL(s.InstanceName))
		if p.GetSmallTypes == nil {
			return toGroupInfoPending("saved smallType GetListVo")
		}
		s.SmallTypes = wapBookActionMust(p.GetSmallTypes(b, 100, 1, s.Condition, legacy.TextFromString("*"), legacy.TextFromString("id"), 100, 0))
		return nil
	}()
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPToGroupInfoPending) || errors.Is(inner, ErrWAPSmallTypeListPending) || p.IsPending != nil && p.IsPending(inner) {
		return inner
	}
	if p.ExceptionText == nil {
		return fmt.Errorf("%w: uncaptured Page_Load exception: %w", ErrWAPToGroupInfoPending, inner)
	}
	text := wapBookActionMust(p.ExceptionText(inner))
	if p.ErrorToString == nil {
		return toGroupInfoPending("catch ErrorToString")
	}
	s.ERROR = wapBookActionMust(p.ErrorToString(text))
	return nil
}
