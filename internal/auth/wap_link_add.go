package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPLinkPending = errors.New("original friend-link dependency is pending")

type WAPLinkModel struct {
	ID, UserID, ClassID, Re, Click, Good, Top, Hidden, SmallType, MakerID, HangBiaoShi int64
	Title, Author, Pub, Content, ClassName                                             legacy.Text
	Image, File, RedirectURL                                                           legacy.Text
	BookDate, LastTime                                                                 legacy.CLRDateTimeValue
}

type WAPLinkAddState struct {
	*WAPLoadBodyState
	InstanceName, CheckIPTime                          legacy.Text
	Action, ID, Page, INFO, ERROR                      legacy.Text
	Title, Content, Pub, ToClassID, IsHidden, ToMyLink legacy.Text
	ShowPage, AutoCheck, ShowLink                      legacy.Text
	Num                                                int32
	Classes                                            *WAPClassList
	Model                                              *WAPLinkModel
	AddedID                                            int64
}

func NewWAPLinkAddState(instance, delay legacy.Text) *WAPLinkAddState {
	x := legacy.TextFromString
	return &WAPLinkAddState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance, CheckIPTime: delay,
		Action: x(""), ID: x(""), Page: x(""), INFO: x(""), ERROR: x(""), Title: x(""), Content: x(""), Pub: x("http://"),
		ToClassID: x(""), IsHidden: x("0"), ToMyLink: x(""), ShowPage: x(""), AutoCheck: x(""), ShowLink: x(""),
		Num: 1, Classes: WAPClassListFromRows([]*WAPClassModel{})}
}

type WAPLinkAddSteps struct {
	RequestValue  func(legacy.Text) (legacy.Text, error)
	NewClasses    func(legacy.Text) (any, error)
	Classes       func(any, int64, legacy.Text) (*WAPClassList, error)
	NewLink       func(legacy.Text) (any, error)
	ModelText     func(any, string) (legacy.Text, error)
	SessionGet    func(legacy.Text) (any, error)
	SessionSet    func(legacy.Text, legacy.Text) error
	CheckIPTime   func(int64) (bool, error)
	IsLockUser    func(legacy.Text, legacy.Text, legacy.Text) (int64, error)
	StartsWith    WAPCultureStartsWith
	Now           func() (legacy.CLRDateTimeValue, error)
	Insert        func(any, *WAPLinkModel) (int32, error)
	Host          func() (legacy.Text, error)
	ExceptionText func(error) (legacy.Text, error)
	Visit         func(legacy.Text) error
	IsPending     func(error) bool
}

func wapLinkNeed(ok bool, stage string) {
	if !ok {
		panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPLinkPending, stage)})
	}
}

func LoadWAPLinkAdd(s *WAPLinkAddState, base WAPHomepageSteps, p WAPLinkAddSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkAddPage(s, p)
}

// Original admin_WAPadd has no derived IsLogin/manager/POST-only gate.
func LoadWAPLinkAddPage(s *WAPLinkAddState, p WAPLinkAddSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x, cat := legacy.TextFromString, concatWAPGateText
	request := func(key string) legacy.Text {
		wapLinkNeed(p.RequestValue != nil, "GetRequestValue("+key+")")
		return wapBookActionMust(p.RequestValue(x(key)))
	}
	s.Action = request("action")
	s.Page = request("page")
	s.ToClassID = request("toclassid")
	if textEqual(s.ToClassID, "") {
		s.ToClassID = s.ClassID
	}
	if !textEqual(request("num"), "") {
		s.Num = wapBookActionMust(wapBookViewParseInt32(request("num")))
	}
	wapLinkNeed(p.NewClasses != nil, "new class BLL")
	classes := wapBookActionMust(p.NewClasses(s.InstanceName))
	site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	if wapNullModelReference(classes) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.Classes != nil, "GetFromPathList")
	s.Classes = wapBookActionMust(p.Classes(classes, site, x("link/index.aspx")))
	s.Model, s.AddedID = &WAPLinkModel{}, 0
	if textEqual(s.Action, "gomod") {
		if err := submitWAPLinkAdd(s, p, request); err != nil {
			return err
		}
	}
	// This call is outside the submission catch, even for GET and rejections.
	wapLinkNeed(p.Visit != nil, "VisiteCount")
	return p.Visit(cat(x("\u52a0\u5165\u4e86\u7f51\u7ad9:<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath()), x("?siteid="), s.SiteID,
		x("&amp;classid="), s.ToClassID, x("&amp;id="), x(strconv.FormatInt(s.AddedID, 10)), x("&amp;sid=[sid]\">"), s.Model.Title, x("</a>")))
}

func submitWAPLinkAdd(s *WAPLinkAddState, p WAPLinkAddSteps, request func(string) legacy.Text) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if f, ok := v.(wapBookActionFailure); ok {
				err = f.err
			} else {
				panic(v)
			}
		}
		if err == nil || errors.Is(err, ErrWAPLinkPending) || (p.IsPending != nil && p.IsPending(err)) {
			return
		}
		if p.ExceptionText == nil {
			err = fmt.Errorf("%w: Exception.ToString/ErrorToString", ErrWAPLinkPending)
			return
		}
		s.ERROR, err = p.ExceptionText(err)
	}()
	x, cat := legacy.TextFromString, concatWAPGateText
	if s.Class == nil {
		return legacy.ErrCLRNullString
	}
	parts := wapPaginationSplit(cat(s.Class.SmallImg, x("||||||")), '|')
	s.ShowPage, s.AutoCheck, s.ShowLink = parts[0], parts[1], parts[2]
	if textEqual(s.AutoCheck, "") {
		s.AutoCheck = x("1")
	}
	wapLinkNeed(p.NewLink != nil, "new link BLL")
	owner := wapBookActionMust(p.NewLink(s.InstanceName))
	s.Title = request("book_title")
	s.Content = request("book_content")
	s.Pub = request("book_pub")
	if s.Title == nil {
		return legacy.ErrCLRNullString
	}
	valid := len(s.Title.Trim()) >= 2
	if valid {
		if s.Content == nil {
			return legacy.ErrCLRNullString
		}
		valid = len(s.Content.Trim()) >= 2
	}
	if !valid {
		s.INFO = x("NULL")
		return nil
	}
	wapLinkNeed(p.SessionGet != nil, "Session content")
	prior := wapBookActionMust(p.SessionGet(x("content")))
	repeat := false
	switch v := prior.(type) {
	case legacy.Text:
		repeat = v != nil && slices.Equal(s.Title, v)
	case string:
		repeat = slices.Equal(s.Title, x(v))
	}
	if repeat {
		s.INFO = x("REPEAT")
		return nil
	}
	delay := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.CheckIPTime))
	wapLinkNeed(p.CheckIPTime != nil, "isCheckIPTime")
	if wapBookActionMust(p.CheckIPTime(delay)) {
		s.INFO = x("WAITING")
		return nil
	}
	wapLinkNeed(p.IsLockUser != nil, "isLockuser")
	if wapBookActionMust(p.IsLockUser(s.SiteID, s.UserID, s.ClassID)) > -1 {
		s.INFO = x("LOCK")
		return nil
	}
	wapLinkNeed(p.SessionSet != nil, "Session content assignment")
	wapBookActionMustError(p.SessionSet(x("content"), s.Title))
	s.Model.ClassID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ToClassID))
	s.Model.Title = s.Title
	if wapNullModelReference(s.User) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.ModelText != nil, "userVo.nickname")
	s.Model.Author = wapBookActionMust(p.ModelText(s.User, "nickname"))
	wapLinkNeed(p.StartsWith != nil, "String.StartsWith")
	if !wapBookActionMust(p.StartsWith(s.Pub, x("http"))) {
		s.Pub = cat(x("http://"), s.Pub)
	}
	s.Model.Pub, s.Model.Content = s.Pub, s.Content
	s.Model.MakerID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.UserID))
	s.Model.UserID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	wapLinkNeed(p.Now != nil, "DateTime.Now")
	s.Model.BookDate = wapBookActionMust(p.Now())
	s.Model.Hidden = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.AutoCheck))
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.Insert != nil, "link BLL.Add")
	s.AddedID = int64(wapBookActionMust(p.Insert(owner, s.Model)))
	s.INFO = x("OK")
	wapLinkNeed(p.Host != nil, "HTTP_HOST")
	host := wapBookActionMust(p.Host())
	returnBase := cat(x("http://"), host, x("/"))
	returnPath := s.LinkPaths.ReturnPagePath()
	if len(returnPath) > 0 && returnPath[0] == '/' {
		returnPath = returnPath[1:]
	}
	s.ToMyLink = cat(returnBase, returnPath, x("?id="), s.SiteID, x("_"), x(strconv.FormatInt(s.AddedID, 10)))
	return nil
}
