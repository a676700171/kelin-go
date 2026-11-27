package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPAlbumBookViewPending = errors.New("original album Book_View dependency is pending")

// GetModel differs from GetListVo: all numeric/date columns are optional and
// strings have CLR null defaults until the corresponding DAL assignment.
type WAPAlbumBook struct {
	ID, UserID, ClassID, Replies, Clicks               int64
	IsCheck, IsHidden, SmallType, MakerID, HangBiaoShi int64
	Title, Author, Ext, Size, Image, File, Content     legacy.Text
	ClassName                                          legacy.Text
	Date                                               legacy.CLRDateTimeValue
}

type WAPAlbumReply struct {
	ID, UserID, ClassID, BookID int64
	IsCheck                     int64
	HangBiaoShi                 int32
	DeviceID, Nickname, Content legacy.Text
	Date                        legacy.CLRDateTimeValue
}

type WAPAlbumBookViewState struct {
	*WAPLoadBodyState
	InstanceName, ID, LPage, Content, View, ViewLeave legacy.Text
	ERROR, INFO, FileURL, LinkURL, HTTPStartURL       legacy.Text
	Ad                                                *WAPAdShowModel
	Book                                              *WAPAlbumBook
	Replies                                           []*WAPAlbumReply
	Files                                             []*WAPAlbumBook
	HTML, PreNextTitle                                *legacy.Text
	K, TotalPage, PageSize, CurrentPage               int32
}

func NewWAPAlbumBookViewState(instance legacy.Text) *WAPAlbumBookViewState {
	x := legacy.TextFromString
	html, pre := x(""), x("")
	return &WAPAlbumBookViewState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance, ID: x("0"),
		LPage: x(""), Content: x(""), View: x(""), ViewLeave: x(""), ERROR: x(""), INFO: x(""), FileURL: x(""), LinkURL: x(""), HTTPStartURL: x(""),
		Ad: NewWAPAdShowModel(), Book: &WAPAlbumBook{}, HTML: &html, PreNextTitle: &pre, PageSize: 1000, CurrentPage: 1}
}

type WAPAlbumBookViewPageSteps struct {
	ReferenceTemplate             bool
	RequestValue                  func(legacy.Text) (legacy.Text, error)
	Query                         func() (legacy.Text, error)
	SiteNumber                    func(any, string) (int64, error)
	RewriteOpen                   func() (legacy.Text, error)
	CheckViewSubMoney             func(legacy.Text, legacy.Text, legacy.Text) error
	NewPhotos, NewAds, NewReplies func(legacy.Text) (any, error)
	Click                         func(any, legacy.Text, legacy.Text, legacy.Text) error
	Book                          func(any, int64) (*WAPAlbumBook, error)
	ShowTip                       func(legacy.Text, legacy.Text) error
	UpdateSQL                     func(legacy.Text) error
	SetReferenceHead              func(legacy.Text, int64) error
	Ad                            func(any, legacy.Text) (*WAPAdShowModel, error)
	PreNext                       func(any, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (*legacy.Text, error)
	Replies                       func(any, WAPMyAlbumQuery) ([]*WAPAlbumReply, error)
	IndexOf                       WAPCultureIndexOf
	PageLink                      func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	Visit                         func(legacy.Text) error
	ExceptionText                 func(error) (legacy.Text, error)
	IsPending                     func(error) bool
}

func albumViewNeed(ok bool, stage string) {
	if !ok {
		panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPAlbumBookViewPending, stage)})
	}
}
func albumViewInt(v int64) int32 {
	if v < -2147483648 || v > 2147483647 {
		panic(wapBookActionFailure{legacy.ErrCLROverflow})
	}
	return int32(v)
}
func albumViewSame(a, b legacy.Text) bool { return (a == nil) == (b == nil) && slices.Equal(a, b) }

func LoadWAPAlbumBookView(s *WAPAlbumBookViewState, base WAPHomepageSteps, p WAPAlbumBookViewPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPAlbumBookViewPage(s, p)
}

func LoadWAPAlbumBookViewPage(s *WAPAlbumBookViewState, p WAPAlbumBookViewPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x, cat := legacy.TextFromString, concatWAPGateText
	request := func(key string) legacy.Text {
		albumViewNeed(p.RequestValue != nil, "GetRequestValue")
		return wapBookActionMust(p.RequestValue(x(key)))
	}
	number := func(v int64) legacy.Text { return x(strconv.FormatInt(v, 10)) }
	rewrite := func() bool {
		if !p.ReferenceTemplate {
			return false
		}
		albumViewNeed(p.RewriteOpen != nil, "ISAPI_Rewrite3_Open")
		return textEqual(wapBookActionMust(p.RewriteOpen()), "1")
	}
	s.ID = request("id")
	s.LPage = request("lpage")
	if p.ReferenceTemplate && textEqual(s.LPage, "") {
		s.LPage = x("1")
	}
	s.View = request("view")
	s.ViewLeave = request("viewleave")
	if wapNullModelReference(s.Site) {
		return legacy.ErrCLRNullString
	}
	albumViewNeed(p.SiteNumber != nil, "siteVo.MaxPerPage_Content")
	s.PageSize = albumViewInt(wapBookActionMust(p.SiteNumber(s.Site, "MaxPerPage_Content")))
	if !textEqual(request("vpage"), "") {
		s.CurrentPage = wapBookActionMust(wapBookViewParseInt32(request("vpage")))
		if s.CurrentPage < 1 {
			s.CurrentPage = 1
		}
	}
	// Charging is outside the page catch, before any photo DAL or permission tip.
	key := cat(x("ALB"), s.ID)
	albumViewNeed(p.Query != nil, "GetUrlQueryString")
	url := wapBookActionMust(p.Query())
	back := cat(x("album/book_list.aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID)
	albumViewNeed(p.CheckViewSubMoney != nil, "CheckUserViewSubMoney")
	if err := p.CheckViewSubMoney(key, url, back); err != nil {
		return err
	}
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		albumViewNeed(p.NewPhotos != nil, "album BLL constructor")
		photos := wapBookActionMust(p.NewPhotos(s.InstanceName))
		if s.CurrentPage == 1 {
			if wapNullModelReference(photos) {
				return legacy.ErrCLRNullString
			}
			albumViewNeed(p.Click != nil, "UpdateXiNuHan")
			wapBookActionMust(true, p.Click(photos, s.SiteID, s.ID, x("0")))
		}
		back := cat(x("album/book_list.aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;page="), s.LPage)
		if rewrite() {
			s.HTTPStartURL = cat(s.HTTPStart, x("album-[id].html?lpage="), s.LPage)
		}
		id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
		if wapNullModelReference(photos) {
			return legacy.ErrCLRNullString
		}
		albumViewNeed(p.Book != nil, "album.GetModel")
		s.Book = wapBookActionMust(p.Book(photos, id))
		tip := ""
		if s.Book == nil {
			tip = "\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01"
			if p.ReferenceTemplate {
				tip = "???!????!"
			}
		} else if s.Book.IsCheck == 1 {
			tip = "\u6b63\u5728\u5ba1\u6838\u4e2d\uff01"
			if p.ReferenceTemplate {
				tip = "?????!"
			}
		} else if s.Book.IsHidden == 1 && !albumViewSame(s.UserID, number(s.Book.MakerID)) {
			tip = "\u9690\u79c1\u76f8\u7247\uff01"
			if p.ReferenceTemplate {
				tip = "????!"
			}
		}
		if tip != "" {
			albumViewNeed(p.ShowTip != nil, "ShowTipInfo")
			wapBookActionMust(true, p.ShowTip(x(tip), back))
		}
		if s.WML == nil || s.Book == nil {
			return legacy.ErrCLRNullString
		}
		s.WML.Title = s.Book.Title
		s.WML.ID = s.Book.ID
		if albumViewSame(s.UserID, number(s.Book.MakerID)) && textEqual(request("action"), "addhead") {
			files := wapPaginationSplit(cat(s.Book.File, x("|")), '|')
			if p.ReferenceTemplate {
				image := cat(x("album/"), s.Book.Image)
				user := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.UserID))
				albumViewNeed(p.SetReferenceHead != nil, "parameterized headimg update")
				wapBookActionMust(true, p.SetReferenceHead(image, user))
			} else {
				albumViewNeed(p.UpdateSQL != nil, "MainBll.UpdateSQL")
				wapBookActionMust(true, p.UpdateSQL(cat(x("update [user] set headimg='album/"), files[0], x("' where userid="), s.UserID)))
			}
			s.INFO = x("OK")
		}
		s.HTTPStartURL = cat(s.HTTPStart, x("album/book_view.aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;lpage="), s.LPage)
		if p.ReferenceTemplate {
			if rewrite() {
				s.HTTPStartURL = cat(s.HTTPStart, x("album-[id].html?lpage="), s.LPage)
			}
		} else {
			s.HTTPStartURL = cat(s.HTTPStartURL, x("&amp;sid="), s.SID)
		}
		albumViewNeed(p.NewAds != nil, "ad BLL constructor")
		ads := wapBookActionMust(p.NewAds(s.InstanceName))
		where := cat(x(" and systype='album' and siteid="), s.SiteID)
		if wapNullModelReference(ads) {
			return legacy.ErrCLRNullString
		}
		albumViewNeed(p.Ad != nil, "ad.GetModelBySQL")
		s.Ad = wapBookActionMust(p.Ad(ads, where))
		if s.Book.File == nil {
			return legacy.ErrCLRNullString
		}
		parts := wapPaginationSplit(s.Book.File, '|')
		s.Files = make([]*WAPAlbumBook, 0)
		for _, file := range parts {
			if len(file.Trim()) != 0 {
				ext := wapPaginationSplit(file, '.')
				s.Files = append(s.Files, &WAPAlbumBook{File: file, Ext: ext[len(ext)-1], Size: s.Book.Size})
			}
		}
		if err := LoadWAPAlbumBookViewContent(s, p); err != nil {
			return err
		}
		albumViewNeed(p.PreNext != nil, "album.GetPreNextTitle")
		s.PreNextTitle = wapBookActionMust(p.PreNext(photos, s.HTTPStartURL, s.SiteID, s.ClassID, s.ID, x("desc")))
		albumViewNeed(p.NewReplies != nil, "albumre BLL constructor")
		replies := wapBookActionMust(p.NewReplies(s.InstanceName))
		replyWhere := cat(x(" devid='"), s.SiteID, x("' and ischeck=0 and bookid="), s.ID)
		if p.ReferenceTemplate {
			if wapNullModelReference(s.Site) {
				return legacy.ErrCLRNullString
			}
			albumViewNeed(p.SiteNumber != nil, "siteVo.siteid")
			site := wapBookActionMust(p.SiteNumber(s.Site, "siteid"))
			id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
			replyWhere = cat(x(" devid='"), number(site), x("' and ischeck=0 and bookid="), number(id))
		}
		if wapNullModelReference(replies) {
			return legacy.ErrCLRNullString
		}
		albumViewNeed(p.Replies != nil, "albumre.GetListVo(int,int)")
		s.Replies = wapBookActionMust(p.Replies(replies, WAPMyAlbumQuery{ReferenceTemplate: p.ReferenceTemplate, PageSize: 5, PageIndex: 1, TotalCount: 10, Fields: x("*"), OrderField: x("id"), OrderType: 1, Where: replyWhere}))
		visit := cat(x("\u6b63\u5728\u6d4f\u89c8:<a href=\""), s.HTTPStart, x("album/book_view.aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;id="), s.ID, x("&amp;sid=[sid]\">"), s.Book.Title, x("</a>"))
		if p.ReferenceTemplate {
			if rewrite() {
				visit = cat(x("??:<a href=\""), s.HTTPStart, x("album-"), s.ID, x(".html\">"), s.Book.Title, x("</a>"))
			} else {
				visit = cat(x("??:<a href=\""), s.HTTPStart, x("album/book_view.aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;id="), s.ID, x("\">"), s.Book.Title, x("</a>"))
			}
		}
		albumViewNeed(p.Visit != nil, "VisiteCount")
		return p.Visit(visit)
	}()
	if inner == nil {
		return nil
	}
	if errors.Is(inner, ErrWAPAlbumBookViewPending) || wapBookListUnfinished(inner, p.IsPending) {
		return inner
	}
	if p.ReferenceTemplate {
		s.ERROR = x("Operation failed.")
		return nil
	}
	albumViewNeed(p.ExceptionText != nil, "Exception.ToString")
	s.ERROR = wapBookActionMust(p.ExceptionText(inner))
	return nil
}

// Album has no BBS [id] replacement or local pagination catch. Its UTF16
// slicing and unchecked Int32 arithmetic still match the original page.
func LoadWAPAlbumBookViewContent(s *WAPAlbumBookViewState, p WAPAlbumBookViewPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.Book == nil {
		return legacy.ErrCLRNullString
	}
	x, cat := legacy.TextFromString, concatWAPGateText
	s.Content = s.Book.Content
	if s.Content == nil {
		return legacy.ErrCLRNullString
	}
	if !textEqual(s.View, "all") {
		albumViewNeed(p.IndexOf != nil, "String.IndexOf culture")
		index := wapBookActionMust(p.IndexOf(s.Content, x("[next]")))
		if index > 0 {
			s.Content = replaceWAPMessageText(s.Content, "[next]", x("\uff3e"))
			parts := wapPaginationSplit(s.Content, 0xff3e)
			s.TotalPage = int32(len(parts))
			if textEqual(parts[s.TotalPage-1], "") {
				s.TotalPage--
			}
			if !textEqual(s.ViewLeave, "") {
				if wapBookActionMust(wapBookViewParseInt32(s.ViewLeave)) < s.TotalPage {
					text := x("")
					for i := wapBookActionMust(wapBookViewParseInt32(s.ViewLeave)); i < s.TotalPage; i++ {
						if i < 0 || int(i) >= len(parts) {
							return &WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}
						}
						text = cat(text, parts[i])
					}
					s.Content = text
				}
			} else {
				i := s.CurrentPage - 1
				if i < 0 || int(i) >= len(parts) {
					return &WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}
				}
				s.Content = parts[i]
			}
		} else {
			if s.PageSize == 0 {
				return &WAPBookViewContentError{Kind: "System.DivideByZeroException"}
			}
			n := albumViewInt(int64(len(s.Content)))
			s.TotalPage = n / s.PageSize
			if n > s.TotalPage*s.PageSize {
				s.TotalPage++
			}
			if !textEqual(s.ViewLeave, "") {
				convert := func() int32 {
					if s.ViewLeave == nil {
						return 0
					}
					return wapBookActionMust(wapBookViewParseInt32(s.ViewLeave))
				}
				if convert()*s.PageSize < n {
					start := convert() * s.PageSize
					length := n - convert()*s.PageSize
					s.Content = wapBookActionMust(wapBookViewContentSubstring(s.Content, start, length))
				}
			} else if s.TotalPage > 1 && s.CurrentPage >= s.TotalPage {
				s.CurrentPage = s.TotalPage
				start := (s.CurrentPage - 1) * s.PageSize
				s.Content = wapBookActionMust(wapBookViewContentSubstring(s.Content, start, n-(s.CurrentPage-1)*s.PageSize))
			} else if s.TotalPage > 1 && s.CurrentPage < s.TotalPage {
				s.Content = wapBookActionMust(wapBookViewContentSubstring(s.Content, (s.CurrentPage-1)*s.PageSize, s.PageSize))
			}
		}
		url := cat(s.HTTPStartURL, x("&amp;id="), s.ID)
		if p.ReferenceTemplate {
			if !textEqual(s.Content, "") {
				s.Content = cat(x("<!--listS-->"), s.Content, x("<!--listE-->"))
			}
			s.Content = cat(s.Content, x("<span id=\"KL_show_next_list\"></span>"))
			albumViewNeed(p.RewriteOpen != nil, "ISAPI_Rewrite3_Open")
			if textEqual(wapBookActionMust(p.RewriteOpen()), "1") {
				url = replaceWAPMessageText(s.HTTPStartURL, "[id]", s.ID)
			}
		}
		albumViewNeed(p.PageLink != nil, "GetPageContentLink")
		s.LinkURL = wapBookActionMust(p.PageLink(s.Ver, s.Lang, int64(s.TotalPage), int64(s.PageSize), int64(s.CurrentPage), url))
	}
	s.Content = replaceWAPMessageText(s.Content, "[next]", x(""))
	return nil
}
