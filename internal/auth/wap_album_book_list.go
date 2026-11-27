package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPAlbumBookListPending = errors.New("original album Book_List dependency is pending")

type WAPAlbumBookListState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR legacy.Text
	List                                            []*WAPAlbumBook
	Ad                                              *WAPAdShowModel
	ClassList                                       []*WAPClassModel
	HTML                                            *legacy.Text
	KK, Index, Total, PageSize, CurrentPage         int64
}

// Page_Layout.ListItem preserves the source's setter order at the renderer.
type WAPListLayoutItem struct {
	Title, Content, ImageURL, LinkURL, Time legacy.Text
}

func NewWAPAlbumBookListState(instance legacy.Text) *WAPAlbumBookListState {
	x := legacy.TextFromString
	html := x("")
	return &WAPAlbumBookListState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: x(""), LinkURL: x(""), Condition: x(""), ERROR: x(""), Ad: NewWAPAdShowModel(),
		ClassList: []*WAPClassModel{}, HTML: &html, KK: 1, PageSize: 10, CurrentPage: 1}
}

type WAPAlbumBookListPageSteps struct {
	ReferenceTemplate             bool
	RequestValue, URLEncode       func(legacy.Text) (legacy.Text, error)
	Query                         func() (legacy.Text, error)
	IsNumeric                     func(legacy.Text) (bool, error)
	SiteNumber                    func(any, string) (int64, error)
	SiteText                      func(any, string) (legacy.Text, error)
	SiteDefault                   func(legacy.Text, int32) (legacy.Text, error)
	IsLogin                       func(legacy.Text, legacy.Text) error
	NewPhotos, NewClasses, NewAds func(legacy.Text) (any, error)
	ClassPath                     func(any, int64, legacy.Text) ([]*WAPClassModel, error)
	Count                         func(any, legacy.Text) (int32, error)
	List                          func(any, WAPMyAlbumQuery) ([]*WAPAlbumBook, error)
	AdModel                       func(any, legacy.Text) (*WAPAdShowModel, error)
	CheckCurrentPage              func(int64, int64, int64) (int64, error)
	PageLink                      func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	Rewrite                       func() (legacy.Text, error)
	LayoutPageLink                func(WAPLayoutPaginationInput) (legacy.Text, error)
	ExceptionText                 func(error) (legacy.Text, error)
	ErrorToString                 func(legacy.Text) (legacy.Text, error)
	IsPending                     func(error) bool
}

func albumBookListNeed(ok bool, stage string) {
	if !ok {
		panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPAlbumBookListPending, stage)})
	}
}

func albumBookListText(call func(legacy.Text) (legacy.Text, error), stage string, value legacy.Text) legacy.Text {
	albumBookListNeed(call != nil, stage)
	return wapBookActionMust(call(value))
}

func LoadWAPAlbumBookList(s *WAPAlbumBookListState, base WAPHomepageSteps, p WAPAlbumBookListPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPAlbumBookListPage(s, p)
}

func LoadWAPAlbumBookListPage(s *WAPAlbumBookListState, p WAPAlbumBookListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	s.Action = albumBookListText(p.RequestValue, "GetRequestValue(action)", x("action"))
	if p.ReferenceTemplate {
		albumBookListNeed(p.IsNumeric != nil, "IsNumeric(siteid/classid)")
		if !wapBookActionMust(p.IsNumeric(s.SiteID)) {
			s.SiteID = x("0")
		}
		if !wapBookActionMust(p.IsNumeric(s.ClassID)) {
			s.ClassID = x("0")
		}
	}
	if textEqual(s.ClassID, "0") {
		if s.Class == nil {
			return legacy.ErrCLRNullString
		}
		s.Class.Introduce, s.Class.DownTip, s.Class.Name = x(""), x(""), x("\u6240\u6709\u76f8\u7247")
	}
	if !p.ReferenceTemplate {
		albumBookListNeed(p.NewClasses != nil, "class_BLL constructor")
		owner := wapBookActionMust(p.NewClasses(s.InstanceName))
		id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		albumBookListNeed(p.ClassPath != nil, "GetFromPathList")
		s.ClassList = wapBookActionMust(p.ClassPath(owner, id, x("album/index.aspx")))
	}
	action := s.Action.String()
	if action != "new" && action != "hot" && action != "search" {
		action = "class"
	}
	return ShowWAPAlbumBookList(s, p, action)
}

// The caption, search gate and predicate are outside the source's catch.
// Count, pagination, list and advertising reads remain separate operations.
func ShowWAPAlbumBookList(s *WAPAlbumBookListState, p WAPAlbumBookListPageSteps, action string) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x, c := legacy.TextFromString, concatWAPGateText
	request := func(name string) legacy.Text {
		return albumBookListText(p.RequestValue, "GetRequestValue("+name+")", x(name))
	}
	key, kind := x(""), x("")
	if action == "search" {
		if p.ReferenceTemplate {
			if wapNullModelReference(s.Site) {
				return legacy.ErrCLRNullString
			}
			albumBookListNeed(p.SiteText != nil, "siteVo.Version")
			version := wapBookActionMust(p.SiteText(s.Site, "Version"))
			albumBookListNeed(p.SiteDefault != nil, "GetSiteDefault(60)")
			if textEqual(wapBookActionMust(p.SiteDefault(version, 60)), "1") {
				userID := s.UserID
				albumBookListNeed(p.Query != nil, "GetUrlQueryString")
				query := wapBookActionMust(p.Query())
				albumBookListNeed(p.IsLogin != nil, "IsLogin")
				if err := p.IsLogin(userID, query); err != nil {
					return err
				}
			}
		}
		key = request("key")
		if p.ReferenceTemplate {
			if key == nil {
				return legacy.ErrCLRNullString
			}
			key = key.Trim()
			if len(key) > 50 {
				key = key[:50]
			}
		}
		kind = request("type")
		if p.ReferenceTemplate && !textEqual(kind, "title") && !textEqual(kind, "author") && !textEqual(kind, "days") {
			kind = x("")
		}
		if key == nil {
			return legacy.ErrCLRNullString
		}
		key = key.Replace("[", "[[]").Replace("%", "[%]").Replace("_", "[_]")
		if p.ReferenceTemplate {
			key = key.Replace("'", "''")
		}
	}
	if action == "class" {
		s.Condition = c(x("ischeck=0 and ishidden=0 and userid="), s.SiteID)
		if !textEqual(s.ClassID, "0") {
			s.Condition = c(s.Condition, x(" and book_classid="), s.ClassID)
		}
	} else {
		if s.Class == nil {
			return legacy.ErrCLRNullString
		}
		suffix := x("\u6700\u65b0\u5185\u5bb9")
		if action == "hot" {
			suffix = x("\u6700\u70ed\u5185\u5bb9")
		}
		if textEqual(s.ClassID, "0") {
			s.Condition = c(x("ischeck=0 and ishidden=0 and  userid="), s.SiteID)
			s.Class.ClassID, s.Class.Position = 0, x("left")
			s.Class.Name = c(x("\u6240\u6709"), suffix)
			if action == "search" {
				s.Class.Name = c(x("\u67e5\u8be2\u5185\u5bb9:"), key)
			}
			s.Class.SiteImg = x("NetImages/no.gif")
		} else {
			if action == "search" {
				s.Class.Name = c(s.Class.Name, x(":"), key)
			} else {
				s.Class.Name = c(s.Class.Name, x("."), suffix)
			}
			quote := x("'")
			if p.ReferenceTemplate {
				quote = x("")
			}
			s.Condition = c(x("ischeck=0 and ishidden=0 and  userid="), s.SiteID,
				x(" and   book_classid in (select classid from [class] where childid="), s.ClassID,
				x(" union select "), quote, s.ClassID, quote, x(") "))
		}
	}
	if action == "search" && !textEqual(key.Trim(), "") {
		switch kind.String() {
		case "title", "author":
			s.Condition = c(s.Condition, x(" and book_"), kind, x(" like '%"), key, x("%' "))
		case "days":
			albumBookListNeed(p.IsNumeric != nil, "IsNumeric(days)")
			if !wapBookActionMust(p.IsNumeric(key)) {
				key = x("0")
			}
			s.Condition = c(s.Condition, x(" and  (DATEDIFF(dd, book_date, GETDATE()) < "), key, x(") "))
		}
	}
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		if action == "class" && s.Class == nil {
			return legacy.ErrCLRNullString
		}
		var size int64
		if action == "class" && s.Class.IsModel >= 1 {
			size = s.Class.IsModel
		} else {
			if wapNullModelReference(s.Site) {
				return legacy.ErrCLRNullString
			}
			albumBookListNeed(p.SiteNumber != nil, "siteVo.MaxPerPage_Default")
			size = wapBookActionMust(p.SiteNumber(s.Site, "MaxPerPage_Default"))
		}
		if p.ReferenceTemplate {
			size = albumBookListClamp(size, 1, 100)
		} else if size < -2147483648 || size > 2147483647 {
			return legacy.ErrCLROverflow
		}
		s.PageSize = size
		albumBookListNeed(p.NewPhotos != nil, "wap_album_BLL constructor")
		photos := wapBookActionMust(p.NewPhotos(s.InstanceName))
		requestedTotal := request("getTotal")
		useTotal := !textEqual(requestedTotal, "")
		if p.ReferenceTemplate {
			albumBookListNeed(p.IsNumeric != nil, "IsNumeric(getTotal)")
			useTotal = wapBookActionMust(p.IsNumeric(requestedTotal))
		}
		if useTotal {
			if p.ReferenceTemplate {
				s.Total = albumBookListReadLong(request("getTotal"), 0, 0, 1000000)
			} else {
				s.Total = wapBookActionMust(legacy.ParseCLRInt64ZhCN(request("getTotal")))
			}
		} else {
			if wapNullModelReference(photos) {
				return legacy.ErrCLRNullString
			}
			albumBookListNeed(p.Count != nil, "GetListCount")
			s.Total = int64(wapBookActionMust(p.Count(photos, s.Condition)))
			if p.ReferenceTemplate {
				s.Total = albumBookListClamp(s.Total, 0, 1000000)
			}
		}
		value := request("page")
		usePage := !textEqual(value, "")
		if p.ReferenceTemplate {
			usePage = wapBookActionMust(p.IsNumeric(value))
		}
		if usePage {
			if p.ReferenceTemplate {
				fallback := s.CurrentPage
				s.CurrentPage = albumBookListReadLong(request("page"), fallback, 1, 1000)
			} else {
				s.CurrentPage = int64(wapBookActionMust(wapBookViewParseInt32(request("page"))))
			}
		}
		// Only the first package's new action converts total to Int32 here.
		if !p.ReferenceTemplate && action == "new" && (s.Total < -2147483648 || s.Total > 2147483647) {
			return legacy.ErrCLROverflow
		}
		albumBookListNeed(p.CheckCurrentPage != nil, "CheckCurrpage")
		s.CurrentPage = wapBookActionMust(p.CheckCurrentPage(s.Total, s.PageSize, s.CurrentPage))
		if p.ReferenceTemplate {
			s.CurrentPage = albumBookListClamp(s.CurrentPage, 1, 1000)
		}
		s.Index = s.PageSize * (s.CurrentPage - 1)
		rawURL := c(s.HTTPStart, x("album/book_list.aspx?action="), x(action), x("&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID)
		if action == "search" {
			rawURL = c(rawURL, x("&amp;type="), kind, x("&amp;key="), albumBookListText(p.URLEncode, "UrlEncode(key)", key))
		}
		rawURL = c(rawURL, x("&amp;getTotal="), x(strconv.FormatInt(s.Total, 10)))
		if !p.ReferenceTemplate {
			rawURL = c(rawURL, x("&amp;sid="), s.SID)
		}
		s.LinkURL = rawURL
		if p.ReferenceTemplate {
			albumBookListNeed(p.Rewrite != nil, "ISAPI_Rewrite3_Open")
			rewrite := textEqual(wapBookActionMust(p.Rewrite()), "1")
			var htmlURL legacy.Text
			if rewrite {
				htmlURL = c(s.HTTPStart, x("albumlist-"), s.ClassID, x("-[lpage].html?action="), x(action), x("&amp;getTotal="), x(strconv.FormatInt(s.Total, 10)))
				if action == "search" {
					htmlURL = c(htmlURL, x("&amp;type="), kind, x("&amp;key="), albumBookListText(p.URLEncode, "UrlEncode(key)", key))
				}
			}
			albumBookListNeed(p.LayoutPageLink != nil, "GetPageLink(HTML)")
			s.LinkURL = wapBookActionMust(p.LayoutPageLink(WAPLayoutPaginationInput{Version: s.Ver, Language: s.Lang,
				Total: s.Total, PageSize: s.PageSize, CurrentPage: s.CurrentPage, URL: s.LinkURL,
				Style: x("1"), Rewrite: rewrite, HTMLURL: htmlURL}))
		} else {
			albumBookListNeed(p.PageLink != nil, "GetPageLink")
			s.LinkURL = wapBookActionMust(p.PageLink(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL))
		}
		order := x("id")
		if action == "hot" {
			order = x("book_click")
		}
		if wapNullModelReference(photos) {
			return legacy.ErrCLRNullString
		}
		albumBookListNeed(p.List != nil, "GetListVo")
		s.List = wapBookActionMust(p.List(photos, WAPMyAlbumQuery{ReferenceTemplate: p.ReferenceTemplate, PageSize: s.PageSize,
			PageIndex: s.CurrentPage, TotalCount: s.Total, OrderType: 1, Where: s.Condition, Fields: x("*"), OrderField: order}))
		albumBookListNeed(p.NewAds != nil, "sys_ad_show_BLL constructor")
		ads := wapBookActionMust(p.NewAds(s.InstanceName))
		if wapNullModelReference(ads) {
			return legacy.ErrCLRNullString
		}
		albumBookListNeed(p.AdModel != nil, "GetModelBySQL")
		s.Ad = wapBookActionMust(p.AdModel(ads, c(x(" and systype='album' and siteid="), s.SiteID)))
		return nil
	}()
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPAlbumBookListPending) || wapBookListUnfinished(inner, p.IsPending) {
		return inner
	}
	albumBookListNeed(p.ExceptionText != nil, "Exception.ToString")
	exception := wapBookActionMust(p.ExceptionText(inner))
	s.ERROR = albumBookListText(p.ErrorToString, "WapTool.ErrorToString", exception)
	return nil
}

func albumBookListClamp(value, min, max int64) int64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func albumBookListReadLong(value legacy.Text, fallback, min, max int64) int64 {
	if value == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	n, err := legacy.ParseCLRInt64ZhCN(value.Trim())
	if err != nil {
		return fallback
	}
	return albumBookListClamp(n, min, max)
}
