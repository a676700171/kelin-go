package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPMessageListAddPending = errors.New("original bbs/MessageList_add dependency is pending")

func wapMessageListAddPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPMessageListAddPending, name)
}

type WAPMessageListAddState struct {
	*WAPLoadBodyState
	InstanceName, Action, Page, INFO, ERROR, ToUserIDList, ToUserIDListAll legacy.Text
	Title, Content, BackURL, Types, Who, ID                                legacy.Text
	KLSendMSGCount, KLCheckIPTime, KLSendMsgNeedPW, NeedPWFlag, NeedPW     legacy.Text
	IsAdmin, ClassAdmin                                                    bool
}

type wapMessageListAddConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPMessageListAddState, string, any) error
	Base   func(*WAPMessageListAddState) (*WAPLoadBodyState, error)
}

func NewWAPMessageListAddState(config func(legacy.Text) (legacy.Text, error)) (*WAPMessageListAddState, error) {
	return newWAPMessageListAddState(&wapMessageListAddConstructorHooks{Config: config})
}

func newWAPMessageListAddState(h *wapMessageListAddConstructorHooks) (*WAPMessageListAddState, error) {
	s := &WAPMessageListAddState{}
	if h == nil || h.Config == nil {
		return s, wapMessageListAddPending("GetAppString(InstanceName)")
	}
	store := func(name string, v any) error {
		if h.Store != nil {
			return h.Store(s, name, v)
		}
		return nil
	}
	v, err := h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = v
	if err := store("a", v); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"page", &s.Page}, {"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"touseridlist", &s.ToUserIDList}, {"touseridlistall", &s.ToUserIDListAll}, {"title", &s.Title}, {"content", &s.Content}, {"backurl", &s.BackURL}, {"types", &s.Types}, {"who", &s.Who}, {"id", &s.ID}} {
		*f.out = legacy.Text{}
		if err := store(f.name, *f.out); err != nil {
			return s, err
		}
	}
	s.IsAdmin = false
	if err := store("isadmin", false); err != nil {
		return s, err
	}
	s.ClassAdmin = false
	if err := store("classadmin", false); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"KL_SendMSGCount", &s.KLSendMSGCount}, {"KL_CheckIPTime", &s.KLCheckIPTime}, {"KL_SendMsgNeedPW", &s.KLSendMsgNeedPW}} {
		v, err := h.Config(legacy.TextFromString(f.name))
		if err != nil {
			return s, err
		}
		*f.out = v
		if err := store(f.name, v); err != nil {
			return s, err
		}
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"needpwFlag", &s.NeedPWFlag}, {"needpw", &s.NeedPW}} {
		*f.out = legacy.Text{}
		if err := store(f.name, *f.out); err != nil {
			return s, err
		}
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
		return s, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

type WAPMessageListAddPageSteps struct {
	RequestValue, QueryGet, FormGet, URLDecode, URLtoWAP, ToHtm, Trim, MD5, ToLower func(legacy.Text) (legacy.Text, error)
	UserText                                                                        func(any, string) (legacy.Text, error)
	ClassText                                                                       func(*WAPClassModel, string) (legacy.Text, error)
	GetArrayString                                                                  func(legacy.Text, uint16, int) (legacy.Text, error)
	IsLogin                                                                         func(legacy.Text, legacy.Text) error
	NeedPasswordToAdmin                                                             func() error
	IsUserManager                                                                   func(legacy.Text, legacy.Text, legacy.Text) (bool, error)
	IsClassAdmin                                                                    func(legacy.Text, legacy.Text) (bool, error)
	GetAllAdmin                                                                     func(legacy.Text) (legacy.Text, error)
	GetMyAllFriend                                                                  func(legacy.Text, legacy.Text) (legacy.Text, error)
	IsNumeric                                                                       func(legacy.Text) (bool, error)
	ParseInt64                                                                      func(legacy.Text) (int64, error)
	NewMessageBLL                                                                   func(legacy.Text) (any, error)
	NewRecord                                                                       func() (*WAPMessageRecord, error)
	GetModel                                                                        func(any, int64) (*WAPMessageRecord, error)
	Model                                                                           WAPMessageModelSteps
	IsCheckIPTime                                                                   func(int64) (bool, error)
	CheckSendMSGCount                                                               func(legacy.Text, legacy.Text) (int64, error)
	IsLockUser                                                                      func(legacy.Text, legacy.Text, legacy.Text) (int64, error)
	IsExistUser                                                                     func(legacy.Text, legacy.Text) (bool, error)
	IsExistNotFriends                                                               func(legacy.Text, legacy.Text, legacy.Text) (bool, error)
	Now                                                                             func() (legacy.CLRDateTimeValue, error)
	Add, AddALL                                                                     func(any, *WAPMessageRecord) (int64, error)
	Visit                                                                           func(legacy.Text) error
	ExceptionText                                                                   func(error) (legacy.Text, error)
	ErrorToString                                                                   func(legacy.Text) (legacy.Text, error)
	IsPending                                                                       func(error) bool
}

type wapMessageAddFailure struct{ err error }

func wapMessageAddMust[T any](v T, err error) T {
	if err != nil {
		panic(wapMessageAddFailure{err})
	}
	return v
}

func wapMessageAddDo(err error) {
	if err != nil {
		panic(wapMessageAddFailure{err})
	}
}

func wapMessageAddRequire(ok bool, name string) {
	if !ok {
		panic(wapMessageAddFailure{wapMessageListAddPending(name)})
	}
}

func wapMessageAddRecover(out *error) {
	if r := recover(); r != nil {
		if failure, ok := r.(wapMessageAddFailure); ok {
			*out = failure.err
		} else {
			panic(r)
		}
	}
}

func LoadWAPMessageListAdd(s *WAPMessageListAddState, base WAPHomepageSteps, page WAPMessageListAddPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPMessageListAddPage(s, page)
}

func LoadWAPMessageListAddPage(s *WAPMessageListAddState, p WAPMessageListAddPageSteps) (err error) {
	defer wapMessageAddRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	wapMessageAddRequire(p.RequestValue != nil, "GetRequestValue")
	request := func(name string) legacy.Text { return wapMessageAddMust(p.RequestValue(legacy.TextFromString(name))) }
	s.Action = request("action")
	s.Types = request("types")
	s.Who = request("who")
	s.ToUserIDListAll = request("touseridlist")
	s.Title = request("title")
	wapMessageAddRequire(p.FormGet != nil, "Request.Form.Get(content)")
	s.Content = wapMessageAddMust(p.FormGet(legacy.TextFromString("content")))
	wapMessageAddRequire(p.ToHtm != nil, "ToHtm(content)")
	s.Content = wapMessageAddMust(p.ToHtm(s.Content))
	s.ID = request("id")
	s.NeedPW = request("needpw")
	getUser := p.UserText
	if getUser == nil {
		getUser = WAPUserModelAccessors().UserText
	}
	site := s.Site
	if wapNullModelReference(site) {
		return legacy.ErrCLRNullString
	}
	version := wapMessageAddMust(getUser(site, "Version"))
	arrayPart := p.GetArrayString
	if arrayPart == nil {
		arrayPart = func(v legacy.Text, c uint16, i int) (legacy.Text, error) { return BasePageArrayPart(v, c, i), nil }
	}
	s.NeedPWFlag = wapMessageAddMust(arrayPart(version, '|', 31))
	wapMessageAddRequire(p.QueryGet != nil, "Request.QueryString.Get(backurl)")
	s.BackURL = wapMessageAddMust(p.QueryGet(legacy.TextFromString("backurl")))
	wapMessageAddDo(wapMessageBackURL(&s.BackURL, func() legacy.Text { return s.SiteID }, p.FormGet, p.URLDecode, p.URLtoWAP, wapMessageListAddPending))
	wapMessageAddRequire(p.IsLogin != nil, "IsLogin")
	wapMessageAddDo(p.IsLogin(s.UserID, concatWAPGateText(legacy.TextFromString("bbs/messagelist.aspx?siteid="), s.SiteID, legacy.TextFromString("&amp;classid="), s.ClassID, legacy.TextFromString("&amp;types=0"))))
	password := func() {
		wapMessageAddRequire(p.NeedPasswordToAdmin != nil, "needPassWordToAdmin")
		wapMessageAddDo(p.NeedPasswordToAdmin())
	}
	if s.KLSendMsgNeedPW == nil {
		s.KLSendMsgNeedPW = legacy.TextFromString("0")
	}
	if textEqual(s.KLSendMsgNeedPW, "1") {
		password()
	}
	userID := s.UserID
	user := s.User
	if wapNullModelReference(user) {
		return legacy.ErrCLRNullString
	}
	level := wapMessageAddMust(getUser(user, "managerlvl"))
	class := s.Class
	if class == nil {
		return legacy.ErrCLRNullString
	}
	getClass := p.ClassText
	if getClass == nil {
		getClass = wapIndexClassText
	}
	admin := wapMessageAddMust(getClass(class, "adminusername"))
	wapMessageAddRequire(p.IsUserManager != nil, "IsUserManager")
	s.IsAdmin = wapMessageAddMust(p.IsUserManager(userID, level, admin))
	if !s.IsAdmin {
		wapMessageAddRequire(p.IsClassAdmin != nil, "isClassAdmin")
		s.ClassAdmin = wapMessageAddMust(p.IsClassAdmin(s.SiteID, s.UserID))
	}
	if textEqual(s.Who, "all") {
		s.ToUserIDListAll = legacy.TextFromString("all")
		password()
	} else if textEqual(s.Who, "admin") {
		wapMessageAddRequire(p.GetAllAdmin != nil, "GetALLAdmin")
		s.ToUserIDListAll = wapMessageAddMust(p.GetAllAdmin(s.SiteID))
		password()
	} else if textEqual(s.Who, "friend") {
		wapMessageAddRequire(p.GetMyAllFriend != nil, "GetMyAllFirend")
		s.ToUserIDListAll = wapMessageAddMust(p.GetMyAllFriend(s.SiteID, s.UserID))
	}
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	if wapMessageAddMust(numeric(s.ID)) {
		bll := wapMessageNewBLL(s, p)
		book := wapMessageNewRecord(p) // The original allocates before GetModel.
		id := wapMessageAddParse(p, s.ID)
		if wapNullModelReference(bll) {
			return legacy.ErrCLRNullString
		}
		wapMessageAddRequire(p.GetModel != nil, "GetModel(forward)")
		book = wapMessageAddMust(p.GetModel(bll, id))
		get := p.Model.Text
		if get == nil {
			get = WAPMessageRecordAccessors().Text
		}
		if book == nil {
			return legacy.ErrCLRNullString
		}
		s.Title = wapMessageAddMust(get(book, "title"))
		s.Content = wapMessageAddMust(get(book, "content"))
	}
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	return SendWAPMessageListAdd(s, p)
}

func wapMessageNewBLL(s *WAPMessageListAddState, p WAPMessageListAddPageSteps) any {
	wapMessageAddRequire(p.NewMessageBLL != nil, "wap_message_BLL constructor")
	return wapMessageAddMust(p.NewMessageBLL(s.InstanceName))
}

func wapMessageNewRecord(p WAPMessageListAddPageSteps) *WAPMessageRecord {
	if p.NewRecord == nil {
		return NewWAPMessageRecord()
	}
	return wapMessageAddMust(p.NewRecord())
}

func wapMessageAddParse(p WAPMessageListAddPageSteps, v legacy.Text) int64 {
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	return wapMessageAddMust(parse(v))
}

func wapMessageAddSplit(v legacy.Text) []legacy.Text {
	if v == nil {
		panic(wapMessageAddFailure{legacy.ErrCLRNullString})
	}
	var parts []legacy.Text
	start := 0
	for i, c := range v {
		if c == '.' {
			parts = append(parts, append(legacy.Text{}, v[start:i]...))
			start = i + 1
		}
	}
	return append(parts, append(legacy.Text{}, v[start:]...))
}

func SendWAPMessageListAdd(s *WAPMessageListAddState, p WAPMessageListAddPageSteps) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if failure, ok := r.(wapMessageAddFailure); ok {
				err = failure.err
			} else {
				panic(r)
			}
		}
		if err == nil || s == nil || errors.Is(err, ErrWAPMessageListAddPending) || errors.Is(err, ErrWAPRequestValuePending) || errors.Is(err, ErrWAPLoadBodyPending) || p.IsPending != nil && p.IsPending(err) {
			return
		}
		if p.ExceptionText == nil {
			err = fmt.Errorf("%w: uncaptured MessageList_add exception: %w", ErrWAPMessageListAddPending, err)
			return
		}
		text, failure := p.ExceptionText(err)
		if failure != nil {
			err = failure
			return
		}
		if p.ErrorToString == nil {
			err = wapMessageListAddPending("WapTool.ErrorToString(exception)")
			return
		}
		text, failure = p.ErrorToString(text)
		if failure != nil {
			err = failure
			return
		}
		s.ERROR, err = text, nil
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	trim := p.Trim
	if trim == nil {
		trim = wapPersonalEditTrim
	}
	if textEqual(wapMessageAddMust(trim(s.Title)), "") {
		if s.Content == nil {
			return legacy.ErrCLRNullString
		}
		if len(s.Content) > 20 {
			s.Title = concatWAPGateText(append(legacy.Text{}, s.Content[:20]...).Replace("&", "&amp;"), legacy.TextFromString("..."))
		} else {
			s.Title = s.Content
		}
	}
	parts := wapMessageAddSplit(s.ToUserIDListAll)
	if textEqual(s.NeedPWFlag, "1") {
		md5 := p.MD5
		if md5 == nil {
			md5 = legacy.MD5Text
		}
		lower := p.ToLower
		if lower == nil {
			lower = legacy.CLRLowerZhCN
		}
		hash := wapMessageAddMust(lower(wapMessageAddMust(md5(s.NeedPW))))
		user := s.User
		if wapNullModelReference(user) {
			return legacy.ErrCLRNullString
		}
		get := p.UserText
		if get == nil {
			get = WAPUserModelAccessors().UserText
		}
		password := wapMessageAddMust(lower(wapMessageAddMust(get(user, "password"))))
		if !wapPersonalEditEqual(hash, password) {
			s.INFO = legacy.TextFromString("PWERROR")
			return nil
		}
	}
	if textEqual(wapMessageAddMust(trim(s.Content)), "") || textEqual(wapMessageAddMust(trim(s.ToUserIDListAll)), "") {
		s.INFO = legacy.TextFromString("NULL")
		return nil
	}
	wapMessageAddRequire(p.IsCheckIPTime != nil, "isCheckIPTime")
	if wapMessageAddMust(p.IsCheckIPTime(wapMessageAddParse(p, s.KLCheckIPTime))) {
		s.INFO = legacy.TextFromString("WAITING")
		return nil
	}
	if !s.IsAdmin && !textEqual(s.KLSendMSGCount, "0") && int64(len(parts)) > wapMessageAddParse(p, s.KLSendMSGCount) {
		s.INFO = legacy.TextFromString("MAX1")
		return nil
	}
	if !s.IsAdmin && !s.ClassAdmin && !textEqual(s.KLSendMSGCount, "0") {
		wapMessageAddRequire(p.CheckSendMSGCount != nil, "CheckSendMSGCount")
		count := wapMessageAddMust(p.CheckSendMSGCount(s.SiteID, s.UserID))
		if count > wapMessageAddParse(p, s.KLSendMSGCount) {
			s.INFO = legacy.TextFromString("MAX")
			return nil
		}
	}
	wapMessageAddRequire(p.IsLockUser != nil, "isLockuser")
	if wapMessageAddMust(p.IsLockUser(s.SiteID, s.UserID, s.ClassID)) > -1 {
		s.INFO = legacy.TextFromString("LOCK")
		return nil
	}
	if textEqual(s.ToUserIDListAll, "all") && s.IsAdmin {
		bll := wapMessageNewBLL(s, p)
		m := wapMessageNewRecord(p)
		wapMessageFillSender(s, p, m)
		if wapNullModelReference(bll) {
			return legacy.ErrCLRNullString
		}
		wapMessageAddRequire(p.AddALL != nil, "wap_message_BLL.AddALL")
		wapMessageAddMust(p.AddALL(bll, m))
		s.INFO = legacy.TextFromString("OK")
		return nil
	}
	bll := wapMessageNewBLL(s, p)
	m := wapMessageNewRecord(p)
	exists, friend := true, true
	s.INFO = legacy.TextFromString("OK")
	for _, part := range parts {
		s.ToUserIDList = part
		wapMessageAddRequire(p.IsExistUser != nil, "isExistUser")
		if !wapMessageAddMust(p.IsExistUser(s.SiteID, s.ToUserIDList)) {
			exists = false
		}
		wapMessageAddRequire(p.IsExistNotFriends != nil, "isExistNotFriends")
		if wapMessageAddMust(p.IsExistNotFriends(s.SiteID, s.UserID, s.ToUserIDList)) && !s.IsAdmin {
			friend = false
		}
		// These original locals are deliberately sticky across all recipients.
		if !exists || !friend {
			continue
		}
		wapMessageFillSender(s, p, m)
		wapMessageSetNumber(p, m, "touserid", wapMessageAddParse(p, s.ToUserIDList))
		wapMessageFillTail(p, m, 1)
		if wapNullModelReference(bll) {
			return legacy.ErrCLRNullString
		}
		wapMessageAddRequire(p.Add != nil, "wap_message_BLL.Add(inbox)")
		wapMessageAddMust(p.Add(bll, m))
		wapMessageSetNumber(p, m, "siteid", wapMessageAddParse(p, s.SiteID))
		wapMessageSetNumber(p, m, "userid", wapMessageAddParse(p, s.ToUserIDList))
		wapMessageSetText(p, m, "nickname", s.Nickname)
		wapMessageSetText(p, m, "title", s.Title)
		wapMessageSetText(p, m, "content", s.Content)
		wapMessageSetNumber(p, m, "touserid", wapMessageAddParse(p, s.UserID))
		wapMessageFillTail(p, m, 2)
		wapMessageAddMust(p.Add(bll, m))
		s.ToUserIDList = legacy.Text{}
		wapMessageAddRequire(p.Visit != nil, "VisiteCount(message sent)")
		wapMessageAddDo(p.Visit(legacy.TextFromString("\u53d1\u4e86\u4e00\u6761\u7ad9\u5185\u4fe1\u606f\uff01")))
	}
	return nil
}

func wapMessageSetText(p WAPMessageListAddPageSteps, m *WAPMessageRecord, name string, v legacy.Text) {
	if m == nil {
		panic(wapMessageAddFailure{legacy.ErrCLRNullString})
	}
	set := p.Model.SetText
	if set == nil {
		set = WAPMessageRecordAccessors().SetText
	}
	wapMessageAddDo(set(m, name, v))
}

func wapMessageSetNumber(p WAPMessageListAddPageSteps, m *WAPMessageRecord, name string, v int64) {
	if m == nil {
		panic(wapMessageAddFailure{legacy.ErrCLRNullString})
	}
	set := p.Model.SetNumber
	if set == nil {
		set = WAPMessageRecordAccessors().SetNumber
	}
	wapMessageAddDo(set(m, name, v))
}

func wapMessageFillSender(s *WAPMessageListAddState, p WAPMessageListAddPageSteps, m *WAPMessageRecord) {
	wapMessageSetNumber(p, m, "siteid", wapMessageAddParse(p, s.SiteID))
	wapMessageSetNumber(p, m, "userid", wapMessageAddParse(p, s.UserID))
	wapMessageSetText(p, m, "nickname", s.Nickname)
	wapMessageSetText(p, m, "title", s.Title)
	wapMessageSetText(p, m, "content", s.Content)
}

func wapMessageFillTail(p WAPMessageListAddPageSteps, m *WAPMessageRecord, isnew int64) {
	wapMessageSetText(p, m, "tonickname", nil)
	wapMessageSetNumber(p, m, "isnew", isnew)
	wapMessageSetNumber(p, m, "issystem", 0)
	wapMessageAddRequire(p.Now != nil, "DateTime.Now")
	date := wapMessageAddMust(p.Now())
	if m == nil {
		panic(wapMessageAddFailure{legacy.ErrCLRNullString})
	}
	set := p.Model.SetDate
	if set == nil {
		set = WAPMessageRecordAccessors().SetDate
	}
	wapMessageAddDo(set(m, "addtime", date))
}
