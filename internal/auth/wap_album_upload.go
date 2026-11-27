package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPAlbumUploadPending = errors.New("original album admin_WAPadd dependency is pending")

type WAPAlbumUploadState struct {
	*WAPLoadBodyState
	InstanceName, NotDownAndUpload                          legacy.Text
	Action, ID, Page, INFO, ERROR, WhichOK                  legacy.Text
	ToClassID, SmallTypeID, Title, Content, IsHidden, Image legacy.Text
	Width, Height, FileImages                               legacy.Text
	Num                                                     int32
	Classes                                                 []*WAPClassModel
	Subjects                                                []*WAPMyAlbumSubject
	HTML                                                    *legacy.Text
}

func NewWAPAlbumUploadState(instance, denied legacy.Text) *WAPAlbumUploadState {
	x := legacy.TextFromString
	html := x("")
	return &WAPAlbumUploadState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance, NotDownAndUpload: denied,
		Action: x(""), ID: x(""), Page: x(""), INFO: x(""), ERROR: x(""), WhichOK: x(""),
		ToClassID: x(""), SmallTypeID: x(""), Title: x(""), Content: x(""), IsHidden: x("0"), Image: x(""),
		Width: x(""), Height: x(""), FileImages: x(""), Num: 1, Classes: []*WAPClassModel{}, HTML: &html}
}

type WAPAlbumUploadLog struct {
	SiteID, UserID, ClassID, Title, Extension, Size, Path, IsCheck legacy.Text
}

type WAPAlbumUploadPageSteps struct {
	ReferenceTemplate                 bool
	RequestValue, Query               func(legacy.Text) (legacy.Text, error)
	IsLogin                           func(legacy.Text, legacy.Text) error
	NewClasses, NewSubjects, NewAlbum func(legacy.Text) (any, error)
	Classes                           func(any, int64, legacy.Text) ([]*WAPClassModel, error)
	Subjects                          func(any, WAPMyAlbumQuery) ([]*WAPMyAlbumSubject, error)
	MapPath                           func(legacy.Text) (legacy.Text, error)
	DirectoryExists                   func(legacy.Text) (bool, error)
	CreateDirectory                   func(legacy.Text) error
	Files                             func() (any, error)
	FileCount                         func(any) (int32, error)
	FileAt                            func(any, int32) (any, error)
	FileName                          func(any) (legacy.Text, error)
	FileExtension                     func(legacy.Text) (legacy.Text, error)
	ContentLength, StreamLength       func(any) (int64, error)
	Lower                             func(legacy.Text) (legacy.Text, error)
	IndexOf                           WAPCultureIndexOf
	StartsWith                        func(legacy.Text, legacy.Text) (bool, error)
	IsNotChinese, IsNumeric           func(legacy.Text) (bool, error)
	DangerousExtension                func(legacy.Text) (bool, error)
	ExtensionListed                   func(legacy.Text, legacy.Text) (bool, error)
	SafeUploadPath                    func(legacy.Text, legacy.Text) (legacy.Text, error)
	DatePath, ClockText               func() (legacy.Text, error)
	NewRandom                         func() (WAPChromeRandom, error)
	ModelText                         func(any, string) (legacy.Text, error)
	ModelNumber                       func(any, string) (int64, error)
	UpdateSpace                       func(legacy.Text, int64) error
	Log                               func(WAPAlbumUploadLog) error
	SaveAs                            func(any, legacy.Text) error
	Thumbnail                         func(legacy.Text, legacy.Text, int32, int32, legacy.Text) error
	SiteDefault                       func(any, int64) (legacy.Text, error)
	Host                              func() (legacy.Text, error)
	Watermark                         func(legacy.Text, legacy.Text, legacy.Text, legacy.Text, int64, legacy.Text) error
	IsLockUser                        func(legacy.Text, legacy.Text, legacy.Text) (int64, error)
	Now                               func() (legacy.CLRDateTimeValue, error)
	Insert                            func(any, *WAPAlbumBook) (int32, error)
	ActionUserDo                      func(int32) error
	ExceptionText                     func(error) (legacy.Text, error)
	IsPending                         func(error) bool
}

func albumUploadNeed(ok bool, stage string) {
	if !ok {
		panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPAlbumUploadPending, stage)})
	}
}

func wapBookActionMustError(err error) {
	if err != nil {
		panic(wapBookActionFailure{err})
	}
}

func albumUploadRequest(p WAPAlbumUploadPageSteps, key string) legacy.Text {
	albumUploadNeed(p.RequestValue != nil, "GetRequestValue("+key+")")
	return wapBookActionMust(p.RequestValue(legacy.TextFromString(key)))
}

func LoadWAPAlbumUpload(s *WAPAlbumUploadState, base WAPHomepageSteps, p WAPAlbumUploadPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPAlbumUploadPage(s, p)
}

func LoadWAPAlbumUploadPage(s *WAPAlbumUploadState, p WAPAlbumUploadPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	x, cat := legacy.TextFromString, concatWAPGateText
	s.Action = albumUploadRequest(p, "action")
	s.Page = albumUploadRequest(p, "page")
	s.ToClassID = albumUploadRequest(p, "toclassid")
	albumUploadNeed(p.Query != nil && p.IsLogin != nil, "IsLogin/GetUrlQueryString")
	back := wapBookActionMust(p.Query(s.SiteID))
	if err := p.IsLogin(s.UserID, back); err != nil {
		return err
	}
	if !textEqual(albumUploadRequest(p, "num"), "") {
		s.Num = wapBookActionMust(wapBookViewParseInt32(albumUploadRequest(p, "num")))
	}
	s.SmallTypeID = albumUploadRequest(p, "smalltypeid")
	if textEqual(s.SmallTypeID, "") {
		s.SmallTypeID = x("0")
	}
	albumUploadNeed(p.NewClasses != nil && p.Classes != nil, "class BLL/GetFromPathList")
	classes := wapBookActionMust(p.NewClasses(s.InstanceName))
	site := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	s.Classes = wapBookActionMust(p.Classes(classes, site, x("album/index.aspx")))
	where := cat(x(" siteid = "), s.SiteID, x(" and userid="), s.UserID)
	albumUploadNeed(p.NewSubjects != nil && p.Subjects != nil, "subject BLL/GetListVo")
	subjects := wapBookActionMust(p.NewSubjects(s.InstanceName))
	s.Subjects = wapBookActionMust(p.Subjects(subjects, WAPMyAlbumQuery{ReferenceTemplate: p.ReferenceTemplate,
		PageSize: 100, PageIndex: 1, TotalCount: 100, Where: where, Fields: x("*"), OrderField: x("ordernum")}))
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	return SubmitWAPAlbumUpload(s, p)
}
