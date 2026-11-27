package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceActivityPending = errors.New("original activity page dependency is pending")

type WAPReferenceActivityItem struct {
	ID, SiteID, OperUserID, OperType, HangBiaoShi int64
	OperNickname, LogInfo, OperIP                 legacy.Text
	OperTime                                      legacy.CLRDateTimeValue
}

type WAPReferenceActivityState struct {
	*WAPLoadBodyState
	InstanceName, Action, ToUserID, BackURL, Whos legacy.Text
	Condition, LinkURL, ERROR, StrHTML            legacy.Text
	KK, Index, Total, PageSize, CurrentPage       int64
	List                                          []*WAPReferenceActivityItem
}

func NewWAPReferenceActivityState(instance legacy.Text) *WAPReferenceActivityState {
	t := legacy.TextFromString
	return &WAPReferenceActivityState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: t(""), ToUserID: t(""), BackURL: t(""), Whos: t("TA"), Condition: t(""),
		LinkURL: t(""), ERROR: t(""), StrHTML: t(""), KK: 1, PageSize: 10, CurrentPage: 1}
}

type WAPReferenceActivityPageSteps struct {
	RequestValue               func(legacy.Text) (legacy.Text, error)
	IsNumeric                  func(legacy.Text) (bool, error)
	ToHtm, URLDecode, URLtoWAP func(legacy.Text) (legacy.Text, error)
	IsLogin, ShowTip           func(legacy.Text, legacy.Text) error
	ClassNumber                func(*WAPClassModel, string) (int64, error)
	SiteNumber                 func(any, string) (int64, error)
	ParseInt32                 func(legacy.Text) (int32, error)
	ParseInt64                 func(legacy.Text) (int64, error)
	NewLog                     func(legacy.Text) (any, error)
	Count                      func(any, legacy.Text) (int32, error)
	List                       func(any, WAPReferenceUserInfoListQuery) ([]*WAPReferenceActivityItem, error)
	CheckCurrentPage           func(int64, int64, int64) (int64, error)
	PageLink                   func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	ExceptionText              func(error) (legacy.Text, error)
	ErrorToString              func(legacy.Text) (legacy.Text, error)
	IsPending                  func(error) bool
}

func referenceActivityNeed(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPReferenceActivityPending, stage)
}

func LoadWAPReferenceActivity(s *WAPReferenceActivityState, base WAPHomepageSteps, p WAPReferenceActivityPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPReferenceActivityPage(s, p)
}

// Only the paging/query block is inside the source catch. Authentication and
// target privacy failures must not be converted into a successful empty list.
func LoadWAPReferenceActivityPage(s *WAPReferenceActivityState, p WAPReferenceActivityPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil {
		return referenceActivityNeed("GetRequestValue")
	}
	t := legacy.TextFromString
	var err error
	value, err := p.RequestValue(t("action"))
	if err != nil {
		return err
	}
	s.Action = value
	value, err = p.RequestValue(t("touserid"))
	if err != nil {
		return err
	}
	s.ToUserID = value
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	ok, err := numeric(s.ToUserID)
	if err != nil {
		return err
	}
	if !ok {
		s.ToUserID = t("0")
	}
	s.BackURL = concatWAPGateText(t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;touserid="), s.ToUserID)
	for _, step := range []struct {
		name string
		run  func(legacy.Text) (legacy.Text, error)
	}{
		{"ToHtm", p.ToHtm}, {"UrlDecode", p.URLDecode}, {"URLtoWAP", p.URLtoWAP},
	} {
		if step.run == nil {
			return referenceActivityNeed(step.name)
		}
		value, err = step.run(s.BackURL)
		if err != nil {
			return err
		}
		s.BackURL = value
	}
	if p.IsLogin == nil {
		return referenceActivityNeed("IsLogin")
	}
	if err = p.IsLogin(s.UserID, s.BackURL); err != nil {
		return err
	}
	self := (s.ToUserID == nil) == (s.UserID == nil) && slices.Equal(s.ToUserID, s.UserID)
	if self {
		s.Whos = t("\u6211\u7684")
	}
	if textEqual(s.Action, "friends") {
		if !self {
			if p.ShowTip == nil {
				return referenceActivityNeed("friends ShowTipInfo")
			}
			err = p.ShowTip(concatWAPGateText(t("\u5f53\u524d\u4e3aTA\uff08ID:"), s.ToUserID,
				t("\uff09\u7684\u7a7a\u95f4\uff0c\u8bf7\u8fdb\u5165<a href=\""), s.HTTPStart,
				t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;touserid="), s.UserID,
				t("\">\u6211\u7684\u7a7a\u95f4</a>\u67e5\u770b\u3002")), s.BackURL)
			if err != nil {
				return err
			}
		}
		s.Condition = concatWAPGateText(t("siteid="), s.SiteID,
			t(" and oper_type=1 and oper_userid in(select frienduserid from wap_friends where siteid="), s.SiteID,
			t(" and friendtype=0 and userid="), s.ToUserID, t(") "))
	} else {
		s.Action = t("my")
		s.Condition = concatWAPGateText(t(" siteid="), s.SiteID, t(" and oper_type=1 and oper_userid="), s.ToUserID)
	}
	err = loadReferenceActivityQuery(s, p)
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrWAPReferenceActivityPending) || p.IsPending != nil && p.IsPending(err) {
		return err
	}
	if p.ExceptionText == nil || p.ErrorToString == nil {
		return referenceActivityNeed("book_list_log native exception text: " + err.Error())
	}
	value, err = p.ExceptionText(err)
	if err != nil {
		return err
	}
	value, err = p.ErrorToString(value)
	if err == nil {
		s.ERROR = value
	}
	return err
}

func loadReferenceActivityQuery(s *WAPReferenceActivityState, p WAPReferenceActivityPageSteps) error {
	if s.Class == nil {
		return legacy.ErrCLRNullString
	}
	size := s.Class.IsModel
	var err error
	if p.ClassNumber != nil {
		size, err = p.ClassNumber(s.Class, "ismodel")
		if err != nil {
			return err
		}
	}
	if size < 1 {
		reader := p.SiteNumber
		if reader == nil {
			reader = WAPUserModelAccessors().UserNumber
		}
		size, err = reader(s.Site, "MaxPerPage_Default")
		if err != nil {
			return err
		}
	} else if p.ClassNumber != nil {
		// The source reads classVo.ismodel again for Convert.ToInt32.
		size, err = p.ClassNumber(s.Class, "ismodel")
		if err != nil {
			return err
		}
	}
	if size < -2147483648 || size > 2147483647 {
		return legacy.ErrCLROverflow
	}
	s.PageSize = size
	if p.NewLog == nil {
		return referenceActivityNeed("new wap_log_BLL")
	}
	owner, err := p.NewLog(s.InstanceName)
	if err != nil {
		return err
	}
	t := legacy.TextFromString
	value, err := p.RequestValue(t("getTotal"))
	if err != nil {
		return err
	}
	if !textEqual(value, "") {
		value, err = p.RequestValue(t("getTotal"))
		if err != nil {
			return err
		}
		parse := p.ParseInt64
		if parse == nil {
			parse = legacy.ParseCLRInt64ZhCN
		}
		n, err := parse(value)
		if err != nil {
			return err
		}
		s.Total = n
	} else {
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		if p.Count == nil {
			return referenceActivityNeed("saved GetListCount")
		}
		n, err := p.Count(owner, s.Condition)
		if err != nil {
			return err
		}
		s.Total = int64(n)
	}
	value, err = p.RequestValue(t("page"))
	if err != nil {
		return err
	}
	if !textEqual(value, "") {
		value, err = p.RequestValue(t("page"))
		if err != nil {
			return err
		}
		parse := p.ParseInt32
		if parse == nil {
			parse = wapBookViewParseInt32
		}
		n, err := parse(value)
		if err != nil {
			return err
		}
		s.CurrentPage = int64(n)
	}
	check := p.CheckCurrentPage
	if check == nil {
		check = WAPCheckCurrentPage
	}
	page, err := check(s.Total, s.PageSize, s.CurrentPage)
	if err != nil {
		return err
	}
	s.CurrentPage = page
	s.Index = s.PageSize * (s.CurrentPage - 1)
	s.LinkURL = concatWAPGateText(s.HTTPStart, t("bbs/book_list_log.aspx?action="), s.Action,
		t("&amp;touserid="), s.ToUserID, t("&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID,
		t("&amp;getTotal="), t(strconv.FormatInt(s.Total, 10)))
	link := p.PageLink
	if link == nil {
		link = WAPReferenceGetPageLink
	}
	value, err = link(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL)
	if err != nil {
		return err
	}
	s.LinkURL = value
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	if p.List == nil {
		return referenceActivityNeed("saved GetListVo")
	}
	list, err := p.List(owner, WAPReferenceUserInfoListQuery{Size: s.PageSize, Page: s.CurrentPage, Total: s.Total,
		Where: s.Condition, Fields: t("*"), Order: t("id"), Direction: 1})
	if err == nil {
		s.List = list
	}
	return err
}
