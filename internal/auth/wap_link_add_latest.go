package auth

import (
	"errors"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPLinkAddLatestState struct {
	*WAPLinkAddState
	Layout, WeChat, Width, Height, Scheme, Image, Files legacy.Text
	UploadReceipts                                      []WAPLinkAddUploadReceipt
	UploadErrors                                        []error
}

func NewWAPLinkAddLatestState(instance, delay legacy.Text) *WAPLinkAddLatestState {
	x := legacy.TextFromString
	return &WAPLinkAddLatestState{WAPLinkAddState: NewWAPLinkAddState(instance, delay), Layout: x(""), WeChat: x(""), Width: x(""), Height: x(""), Scheme: x(""), Image: x(""), Files: x("")}
}

type WAPLinkAddLatestSteps struct {
	WAPLinkAddSteps
	HTTPS        func() (legacy.Text, error)
	ArrayPart    func(legacy.Text, uint16, int) (legacy.Text, error)
	Trim         func(legacy.Text) (legacy.Text, error)
	Uploads      *WAPLinkAddUploadSteps
	InsertLatest func(any, *WAPLinkModel) (int32, error)
}

func LoadWAPLinkAddLatest(s *WAPLinkAddLatestState, base WAPHomepageSteps, p WAPLinkAddLatestSteps) error {
	if s == nil || s.WAPLinkAddState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkAddLatestPage(s, p)
}

// The latest Page_Load returns on GET and after its submission catch. It has
// no derived Visit call; retaining the old Go tail would add a business effect.
func LoadWAPLinkAddLatestPage(s *WAPLinkAddLatestState, p WAPLinkAddLatestSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLinkAddState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.Class == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	read := func(name string) legacy.Text {
		wapLinkNeed(p.RequestValue != nil, "latest Add request")
		return wapBookActionMust(p.RequestValue(x(name)))
	}
	wapLinkNeed(p.HTTPS != nil, "latest Add HTTPS")
	s.Scheme = x("https://")
	if textEqual(wapBookActionMust(p.HTTPS()), "off") {
		s.Scheme = x("http://")
	}
	s.Action, s.Page, s.ToClassID = read("action"), read("page"), read("toclassid")
	if textEqual(s.ToClassID, "") {
		s.ToClassID = s.ClassID
	}
	wapLinkNeed(p.ArrayPart != nil, "latest Add smallimg slot11")
	s.Layout = wapBookActionMust(p.ArrayPart(s.Class.SmallImg, '|', 11))
	if textEqual(s.Layout, "") {
		s.Layout = x("0")
	}
	if textEqual(s.Layout, "1") {
		s.Num = 2
	}
	if value := read("num"); !textEqual(value, "") {
		s.Num = wapBookActionMust(ParseWAPLinkListInt32(read("num")))
	}
	wapLinkNeed(p.NewClasses != nil && p.Classes != nil, "latest Add class list")
	owner := wapBookActionMust(p.NewClasses(s.InstanceName))
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	s.Classes = wapBookActionMust(p.Classes(owner, wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID)), x("link/index.aspx")))
	s.Model, s.AddedID = &WAPLinkModel{}, 0
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	return submitWAPLinkAddLatest(s, p, read)
}

func submitWAPLinkAddLatest(s *WAPLinkAddLatestState, p WAPLinkAddLatestSteps, read func(string) legacy.Text) (err error) {
	defer func() {
		if value := recover(); value != nil {
			if failure, ok := value.(wapBookActionFailure); ok {
				err = failure.err
			} else {
				panic(value)
			}
		}
		if err != nil && !errors.Is(err, ErrWAPLinkPending) && (p.IsPending == nil || !p.IsPending(err)) {
			wapLinkNeed(p.ExceptionText != nil, "latest Add exception formatter")
			s.ERROR, err = p.ExceptionText(err)
		}
	}()
	x := legacy.TextFromString
	parts := wapPaginationSplit(concatWAPGateText(s.Class.SmallImg, x("||||||")), '|')
	s.ShowPage, s.AutoCheck, s.ShowLink = parts[0], parts[1], parts[2]
	if textEqual(s.AutoCheck, "") {
		s.AutoCheck = x("1")
	}
	wapLinkNeed(p.NewLink != nil, "latest Add BLL")
	owner := wapBookActionMust(p.NewLink(s.InstanceName))
	s.Title, s.Content, s.Pub = read("book_title"), read("book_content"), read("book_pub")
	s.Width, s.Height, s.WeChat = read("swidth"), read("sheight"), read("book_weixin")
	wapLinkNeed(p.Uploads != nil, "latest Add actual upload owner")
	uploads, e := RunWAPLinkAddLatestUploads(s, *p.Uploads)
	s.Image, s.Files = uploads.Image, uploads.Files
	s.UploadReceipts = append(s.UploadReceipts, uploads.Receipts...)
	s.UploadErrors = append(s.UploadErrors, uploads.Suppressed...)
	if uploads.Info != "" {
		s.INFO = x(uploads.Info)
	}
	wapBookActionMustError(e)
	// Upload INFO is not an admission gate in the supplied latest DLL. It can
	// be overwritten by the later text/duplicate/rate/lock checks or final OK.
	wapLinkNeed(p.Trim != nil, "latest Add CLR Trim")
	if len(wapBookActionMust(p.Trim(s.Title))) < 2 || len(wapBookActionMust(p.Trim(s.Content))) < 2 {
		s.INFO = x("NULL")
		return nil
	}
	wapLinkNeed(p.SessionGet != nil, "latest Add content Session")
	prior := wapBookActionMust(p.SessionGet(x("content")))
	if old, ok := prior.(legacy.Text); ok && old != nil && slices.Equal(old, s.Title) {
		s.INFO = x("REPEAT")
		return nil
	}
	if old, ok := prior.(string); ok && slices.Equal(x(old), s.Title) {
		s.INFO = x("REPEAT")
		return nil
	}
	wapLinkNeed(p.CheckIPTime != nil, "latest Add interval")
	if wapBookActionMust(p.CheckIPTime(wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.CheckIPTime)))) {
		s.INFO = x("WAITING")
		return nil
	}
	wapLinkNeed(p.IsLockUser != nil, "latest Add lock")
	if wapBookActionMust(p.IsLockUser(s.SiteID, s.UserID, s.ClassID)) > -1 {
		s.INFO = x("LOCK")
		return nil
	}
	wapLinkNeed(p.SessionSet != nil, "latest Add content Session write")
	wapBookActionMustError(p.SessionSet(x("content"), s.Title))
	m := s.Model
	m.ClassID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ToClassID))
	m.Title = s.Title
	if wapNullModelReference(s.User) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.ModelText != nil, "latest Add nickname")
	m.Author = wapBookActionMust(p.ModelText(s.User, "nickname"))
	wapLinkNeed(p.StartsWith != nil, "latest Add pub.StartsWith")
	if !wapBookActionMust(p.StartsWith(s.Pub, x("http"))) {
		s.Pub = concatWAPGateText(s.Scheme, s.Pub)
	}
	m.Pub = s.Pub
	m.Content = s.Content.Replace("\u2192", "---")
	if textEqual(s.Layout, "1") {
		m.Content = concatWAPGateText(m.Content, x("\u2192"), s.WeChat)
	}
	m.MakerID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.UserID))
	m.UserID = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID))
	wapLinkNeed(p.Now != nil, "latest Add date")
	m.BookDate = wapBookActionMust(p.Now())
	m.Hidden = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.AutoCheck))
	m.Image, m.File = s.Image, s.Files
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(s.LinkPaths.Return != "", "latest Add native return path")
	wapLinkNeed(p.InsertLatest != nil, "latest Add full18 INSERT owner")
	s.AddedID = int64(wapBookActionMust(p.InsertLatest(owner, m)))
	s.INFO = x("OK")
	wapLinkNeed(p.Host != nil, "latest Add host")
	host := wapBookActionMust(p.Host())
	path := s.LinkPaths.ReturnPagePath()
	if len(path) > 0 && path[0] == '/' {
		path = path[1:]
	}
	s.ToMyLink = concatWAPGateText(s.Scheme, host, x("/"), path, x("?id="), s.SiteID, x("_"), x(strconv.FormatInt(s.AddedID, 10)))
	return nil
}
