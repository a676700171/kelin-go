package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPBookListRankPending = errors.New("original member ranking dependency is pending")

type WAPBookListRankState struct {
	*WAPLoadBodyState
	InstanceName, Action, Condition, SType, ERROR legacy.Text
	LinkURL, CurrentLinkURL, LinkTOP, DownLink    legacy.Text
	List                                          []*WAPLayoutUserModel
	KK, Index, Total, PageSize, CurrentPage       int64
}

func NewWAPBookListRankState(instance legacy.Text) *WAPBookListRankState {
	x := legacy.TextFromString
	return &WAPBookListRankState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: x(""), Condition: x(""), SType: x(""), ERROR: x(""), LinkURL: x(""),
		CurrentLinkURL: x(""), LinkTOP: x(""), DownLink: x(""), KK: 1, PageSize: 10, CurrentPage: 1}
}

type WAPBookListRankSteps struct {
	RequestValue     func(legacy.Text) (legacy.Text, error)
	IsNumeric        func(legacy.Text) (bool, error)
	NewUser          func(legacy.Text) (any, error)
	Count            func(any, legacy.Text) (int64, error)
	GetList          func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int64) ([]*WAPLayoutUserModel, error)
	CheckCurrentPage func(int64, int64, int64) (int64, error)
	LinkTOP, Link    func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	IsPending        func(error) bool
}

func LoadWAPBookListRank(s *WAPBookListRankState, base WAPHomepageSteps, p WAPBookListRankSteps) error {
	if s == nil || s.WAPLoadBodyState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPBookListRankBody(s, p)
}

// DownLink replacement precedes the stype request in the original Page_Load.
// Numeric spellings such as 00 are not normalized into a selected ranking.
func LoadWAPBookListRankBody(s *WAPBookListRankState, p WAPBookListRankSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.Class == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil || p.IsNumeric == nil {
		return ErrWAPBookListRankPending
	}
	x := legacy.TextFromString
	var err error
	if s.Action, err = p.RequestValue(x("action")); err != nil {
		return err
	}
	down, err := wapChromeTrim(BasePageArrayPart(s.Class.SmallImg, '|', 19))
	if err != nil {
		return err
	}
	if down == nil {
		return legacy.ErrCLRNullString
	}
	s.DownLink = down.Replace("[stype]", s.SType.String())
	s.Condition = concatWAPGateText(x(" siteid="), s.SiteID)
	if s.SType, err = p.RequestValue(x("stype")); err != nil {
		return err
	}
	ok, err := p.IsNumeric(s.SType)
	if err != nil {
		return err
	}
	if !ok {
		s.SType = x("0")
	}
	err = loadWAPBookListRankQuery(s, p)
	if err != nil {
		if errors.Is(err, ErrWAPBookListRankPending) || wapBookListUnfinished(err, p.IsPending) || errors.Is(err, ErrWAPLayoutUserPending) {
			return err
		}
		s.ERROR = x("Operation failed.")
	}
	return nil
}

func loadWAPBookListRankQuery(s *WAPBookListRankState, p WAPBookListRankSteps) error {
	if s.Class.IsModel < 1 {
		site, ok := s.Site.(*WAPUserModel)
		if !ok || site == nil {
			return legacy.ErrCLRNullString
		}
		s.PageSize = site.MaxPerPageDefault
	} else {
		s.PageSize = s.Class.IsModel
	}
	if p.NewUser == nil {
		return ErrWAPBookListRankPending
	}
	b, err := p.NewUser(s.InstanceName)
	if err != nil {
		return err
	}
	get := func(name string, target *int64) error {
		value, err := p.RequestValue(legacy.TextFromString(name))
		if err != nil {
			return err
		}
		if !textEqual(value, "") {
			value, err = p.RequestValue(legacy.TextFromString(name))
			if err != nil {
				return err
			}
			*target, err = legacy.ParseCLRInt64ZhCN(value)
			return err
		}
		if name == "getTotal" {
			if p.Count == nil {
				return ErrWAPBookListRankPending
			}
			*target, err = p.Count(b, s.Condition)
		}
		return err
	}
	if err := get("getTotal", &s.Total); err != nil {
		return err
	}
	if err := get("page", &s.CurrentPage); err != nil {
		return err
	}
	if p.CheckCurrentPage == nil {
		return ErrWAPBookListRankPending
	}
	s.CurrentPage, err = p.CheckCurrentPage(s.Total, s.PageSize, s.CurrentPage)
	if err != nil {
		return err
	}
	s.Index = s.PageSize * (s.CurrentPage - 1)
	s.LinkURL = concatWAPGateText(s.HTTPStart, legacy.TextFromString("bbs/Book_List_Rank.aspx?action=class&amp;siteid="), s.SiteID,
		legacy.TextFromString("&amp;classid="), s.ClassID, legacy.TextFromString(fmt.Sprintf("&amp;getTotal=%d&amp;stype=", s.Total)), s.SType)
	s.CurrentLinkURL = s.LinkURL
	if p.LinkTOP == nil {
		return ErrWAPBookListRankPending
	}
	s.LinkTOP, err = p.LinkTOP(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL)
	if err != nil {
		return err
	}
	if p.Link == nil {
		return ErrWAPBookListRankPending
	}
	s.LinkURL, err = p.Link(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL)
	if err != nil {
		return err
	}
	for i, field := range []string{"bbsCount", "bbsreCount", "money", "expr", "zoneCount", "TJCount"} {
		if textEqual(s.SType, fmt.Sprint(i)) {
			if p.GetList == nil {
				return ErrWAPBookListRankPending
			}
			s.List, err = p.GetList(b, s.PageSize, s.CurrentPage, s.Condition, legacy.TextFromString("*"), legacy.TextFromString(field), s.Total, 1)
			return err
		}
	}
	return nil
}
