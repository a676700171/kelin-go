package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPAlbumListPending = errors.New("original AlbumList dependency is pending")

type WAPAlbumListSubject struct {
	Name                                                              legacy.Text
	ID, SiteID, UserID, SubjectLogNum, OrderNum, IsCheck, HangBiaoShi int64
}

type WAPAlbumListState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, Key legacy.Text
	FriendType, BackURL, LinkTOP, SmallTypeID, ToUserID  legacy.Text
	KK, Index, Total, PageSize, CurrentPage              int64
	List                                                 []*WAPMyAlbumPhoto
	Book                                                 *WAPAlbumListSubject
}

func NewWAPAlbumListState(instance legacy.Text) *WAPAlbumListState {
	x := legacy.TextFromString
	return &WAPAlbumListState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: x(""), LinkURL: x(""), Condition: x(""), ERROR: x(""), Key: x(""), FriendType: x(""),
		BackURL: x(""), LinkTOP: x(""), SmallTypeID: x(""), ToUserID: x(""), KK: 1, PageSize: 10, CurrentPage: 1}
}

type WAPAlbumListPageSteps struct {
	ReferenceTemplate       bool
	RequestValue, URLEncode func(legacy.Text) (legacy.Text, error)
	IsNumeric               func(legacy.Text) (bool, error)
	SiteNumber              func(any, string) (int64, error)
	NewPhotos, NewSubjects  func(legacy.Text) (any, error)
	Count                   func(any, legacy.Text) (int32, error)
	List                    func(any, WAPMyAlbumQuery) ([]*WAPMyAlbumPhoto, error)
	Subject                 func(any, int64) (*WAPAlbumListSubject, error)
	CheckCurrentPage        func(int64, int64, int64) (int64, error)
	PageLinkTOP, PageLink   func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	ExceptionText           func(error) (legacy.Text, error)
	IsPending               func(error) bool
}

func albumListNeed(ok bool, stage string) {
	if !ok {
		panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPAlbumListPending, stage)})
	}
}

func albumListText(call func(legacy.Text) (legacy.Text, error), stage string, value legacy.Text) legacy.Text {
	albumListNeed(call != nil, stage)
	return wapBookActionMust(call(value))
}

func LoadWAPAlbumList(s *WAPAlbumListState, base WAPHomepageSteps, p WAPAlbumListPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPAlbumListPage(s, p)
}

func LoadWAPAlbumListPage(s *WAPAlbumListState, p WAPAlbumListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	s.Action = albumListText(p.RequestValue, "GetRequestValue(action)", x("action"))
	s.SmallTypeID = albumListText(p.RequestValue, "GetRequestValue(smalltypeid)", x("smalltypeid"))
	if p.ReferenceTemplate {
		albumListNeed(p.IsNumeric != nil, "WapTool.IsNumeric")
		if !wapBookActionMust(p.IsNumeric(s.SmallTypeID)) {
			s.SmallTypeID = x("0")
		}
	} else if textEqual(s.SmallTypeID, "") {
		s.SmallTypeID = x("0")
	}
	s.ToUserID = albumListText(p.RequestValue, "GetRequestValue(touserid)", x("touserid"))
	if textEqual(s.ToUserID, "") {
		s.ToUserID = s.UserID
	}
	// Neither source assigns backurl or adds a page-level login/delete action.
	if textEqual(s.Action, "godel") {
		return nil
	}
	return ShowWAPAlbumList(s, p)
}

func ShowWAPAlbumList(s *WAPAlbumListState, p WAPAlbumListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	s.Key = albumListText(p.RequestValue, "GetRequestValue(key)", x("key"))
	s.Condition = concatWAPGateText(x(" userid = "), s.SiteID, x(" and makerid="), s.ToUserID)
	if textEqual(s.UserID, "0") || !slices.Equal(s.UserID, s.ToUserID) || (s.UserID == nil) != (s.ToUserID == nil) {
		s.Condition = concatWAPGateText(s.Condition, x(" and ishidden =0 "))
	}
	if !textEqual(s.SmallTypeID, "") && !textEqual(s.SmallTypeID, "0") {
		s.Condition = concatWAPGateText(s.Condition, x(" and smalltype = "), s.SmallTypeID)
	}
	if s.Key == nil {
		return legacy.ErrCLRNullString
	}
	if !textEqual(s.Key.Trim(), "") {
		s.Condition = concatWAPGateText(s.Condition, x(" and book_title like '%"), s.Key, x("%'"))
	}
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		if wapNullModelReference(s.Site) {
			return legacy.ErrCLRNullString
		}
		albumListNeed(p.SiteNumber != nil, "siteVo.MaxPerPage_Default")
		size := wapBookActionMust(p.SiteNumber(s.Site, "MaxPerPage_Default"))
		if size < -2147483648 || size > 2147483647 {
			return legacy.ErrCLROverflow
		}
		s.PageSize = size
		albumListNeed(p.NewPhotos != nil, "wap_album_BLL constructor")
		photos := wapBookActionMust(p.NewPhotos(s.InstanceName))
		if !textEqual(albumListText(p.RequestValue, "getTotal", x("getTotal")), "") {
			s.Total = wapBookActionMust(legacy.ParseCLRInt64ZhCN(albumListText(p.RequestValue, "getTotal", x("getTotal"))))
		} else {
			if wapNullModelReference(photos) {
				return legacy.ErrCLRNullString
			}
			albumListNeed(p.Count != nil, "wap_album_BLL.GetListCount")
			s.Total = int64(wapBookActionMust(p.Count(photos, s.Condition)))
		}
		if !textEqual(albumListText(p.RequestValue, "page", x("page")), "") {
			s.CurrentPage = wapBookActionMust(legacy.ParseCLRInt64ZhCN(albumListText(p.RequestValue, "page", x("page"))))
		}
		albumListNeed(p.CheckCurrentPage != nil, "CheckCurrpage")
		s.CurrentPage = wapBookActionMust(p.CheckCurrentPage(s.Total, s.PageSize, s.CurrentPage))
		s.Index = s.PageSize * (s.CurrentPage - 1)
		s.LinkURL = concatWAPGateText(s.HTTPStart, x("album/albumlist.aspx?action=class&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID,
			x("&amp;touserid="), s.ToUserID, x("&amp;smalltypeid="), s.SmallTypeID, x("&amp;key="), albumListText(p.URLEncode, "UrlEncode(key)", s.Key), x("&amp;getTotal="), x(strconv.FormatInt(s.Total, 10)))
		if !p.ReferenceTemplate {
			s.LinkURL = concatWAPGateText(s.LinkURL, x("&amp;sid="), s.SID)
		}
		albumListNeed(p.PageLinkTOP != nil, "GetPageLinkShowTOP")
		s.LinkTOP = wapBookActionMust(p.PageLinkTOP(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		if s.Total < -2147483648 || s.Total > 2147483647 {
			return legacy.ErrCLROverflow
		}
		albumListNeed(p.PageLink != nil, "GetPageLink")
		s.LinkURL = wapBookActionMust(p.PageLink(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		if wapNullModelReference(photos) {
			return legacy.ErrCLRNullString
		}
		albumListNeed(p.List != nil, "wap_album_BLL.GetListVo")
		s.List = wapBookActionMust(p.List(photos, WAPMyAlbumQuery{ReferenceTemplate: p.ReferenceTemplate, PageSize: s.PageSize, PageIndex: s.CurrentPage, TotalCount: s.Total, OrderType: 1, Fields: x("*"), OrderField: x("id"), Where: s.Condition}))
		if !textEqual(s.SmallTypeID, "0") {
			albumListNeed(p.NewSubjects != nil, "wap_albumSubject_BLL constructor")
			subjects := wapBookActionMust(p.NewSubjects(s.InstanceName))
			id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SmallTypeID))
			if wapNullModelReference(subjects) {
				return legacy.ErrCLRNullString
			}
			albumListNeed(p.Subject != nil, "wap_albumSubject_BLL.GetModel")
			s.Book = wapBookActionMust(p.Subject(subjects, id))
		}
		return nil
	}()
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPAlbumListPending) || wapBookListUnfinished(inner, p.IsPending) {
		return inner
	}
	if p.ReferenceTemplate {
		s.ERROR = x("Operation failed.")
		return nil
	}
	albumListNeed(p.ExceptionText != nil, "Exception.ToString")
	s.ERROR = wapBookActionMust(p.ExceptionText(inner))
	return nil
}
