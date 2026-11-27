package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

var (
	ErrWAPLoadTailPending      = errors.New("PageWap Load tail dependency is pending")
	ErrWAPLoadTailRange        = errors.New("original Load tail array index out of range")
	ErrWAPLoadTailArgumentNull = errors.New("original Load tail IndexOf argument was null")
)

type WAPLoadTailCookie struct{ Value func() (legacy.Text, error) }
type WAPLoadTailCookies struct {
	Get func(legacy.Text) (*WAPLoadTailCookie, error)
}
type WAPLoadTailRequest struct {
	Cookies func() (*WAPLoadTailCookies, error)
}
type WAPLoadTailObject struct{ ToString func() (legacy.Text, error) }
type WAPLoadTailSession struct {
	Get func(legacy.Text) (*WAPLoadTailObject, error)
	Set func(legacy.Text, legacy.Text) error
}
type WAPLoadTailBLL struct {
	DelOnline func(site, interval legacy.Text) error
	UpdateSQL func(sql legacy.Text) (int64, error)
}

type WAPLoadTailState struct {
	WAPMessageState
	VersionValues                 []legacy.Text
	NonVIPTop, NonVIPDown, InOpen legacy.Text
	DeleteOnlineInterval          legacy.Text
	BLL                           *WAPLoadTailBLL
	Random                        WAPChromeRandom
}

type WAPLoadTailSteps struct {
	ReferenceLayout *WAPReferenceTailLayout
	UserText        func(model any, property string) (legacy.Text, error)
	UserNumber      func(model any, property string) (int64, error)
	ClassParent     func(model any) (int64, error)
	URL             func() (legacy.Text, error)
	Request         func() (*WAPLoadTailRequest, error)
	Session         func() (*WAPLoadTailSession, error)
	Response        func() (*WAPIndexRedirect, error)
	RequestValue    func(legacy.Text) (legacy.Text, error)
	KillNone        func() (legacy.Text, error)
	CheckSQL        func() error
	ClassCount      func() error
	Now             func() (time.Time, error)
	Config          func(legacy.Text) (legacy.Text, error)
	ExceptionText   func(error) (legacy.Text, error)
	IndexOf         WAPCultureIndexOf
	StartsWith      WAPCultureStartsWith
	CheckView       func() error
	DelOnline       func(bll any, site, interval legacy.Text) error
	UpdateSQL       func(bll any, sql legacy.Text) (int64, error)
	// Optional failure/argument observation before an otherwise plain WML
	// setter. It must not replace the original property assignment.
	ObserveContext func(property string, value any) error
}

func wapLoadTailPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPLoadTailPending, name)
}

func wapLoadTailTextField(w *WAPWMLContext, name string) *legacy.Text {
	switch name {
	case "ver":
		return &w.Ver
	case "lang":
		return &w.Lang
	case "cs":
		return &w.CS
	case "myua":
		return &w.MyUA
	case "width":
		return &w.Width
	case "defaultLang":
		return &w.DefaultLang
	case "siteid":
		return &w.SiteID
	case "siteUserName":
		return &w.SiteUsername
	case "nickname":
		return &w.Nickname
	case "userid":
		return &w.UserID
	case "classid":
		return &w.ClassID
	case "parentid":
		return &w.ParentID
	case "sid":
		return &w.SID
	case "http_start":
		return &w.HTTPStart
	case "IP":
		return &w.IP
	case "UA":
		return &w.UA
	case "mycss":
		return &w.CSS
	case "strUrl":
		return &w.URL
	case "sid1":
		return &w.SID1
	case "sid2":
		return &w.SID2
	case "showlink":
		return &w.ShowLink
	case "cityCode":
		return &w.CityCode
	case "KL_PAGE_TOP":
		return &w.GlobalTop
	case "KL_PAGE_DOWN":
		return &w.GlobalDown
	case "managerlvl":
		return &w.ManagerLevel
	default:
		panic("unknown original Load tail text setter")
	}
}

// LoadWAPTail executes the original state119-to-return interval. The caller
// supplies the same page objects and Random created earlier in Base_Load.
// This is not the tip-page initializer, which uses different default fields.
func LoadWAPTail(s *WAPLoadTailState, p WAPLoadTailSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	p.DelOnline = func(bll any, site, interval legacy.Text) error {
		model := bll.(*WAPLoadTailBLL)
		if model.DelOnline == nil {
			return wapLoadTailPending("DelOnline")
		}
		return model.DelOnline(site, interval)
	}
	p.UpdateSQL = func(bll any, sql legacy.Text) (int64, error) {
		model := bll.(*WAPLoadTailBLL)
		if model.UpdateSQL == nil {
			return 0, wapLoadTailPending("SQL Server maintenance adaptation")
		}
		return model.UpdateSQL(sql)
	}
	return loadWAPTail(wapStandaloneTailFrame(s), p)
}

func loadWAPTail(s *wapLoadTailFrame, p WAPLoadTailSteps) error {
	text := legacy.TextFromString
	observe := func(w *WAPWMLContext, name string, value any) error {
		if w == nil {
			return legacy.ErrCLRNullString
		}
		if p.ObserveContext != nil {
			return p.ObserveContext(name, value)
		}
		return nil
	}
	setText := func(name string, source func() (legacy.Text, error)) error {
		// CLR loads the setter receiver before evaluating its argument. Keep
		// that identity even if a getter/query callback changes page.wmlVo.
		w := *s.WML
		value, err := source()
		if err != nil {
			return err
		}
		if err = observe(w, name, value); err == nil {
			*wapLoadTailTextField(w, name) = value
		}
		return err
	}
	put := func(name string, field *legacy.Text) error {
		return setText(name, func() (legacy.Text, error) { return *field, nil })
	}
	putValue := func(name string, value legacy.Text) error {
		return setText(name, func() (legacy.Text, error) { return value, nil })
	}
	appendChrome := func(name string, parts ...legacy.Text) error {
		return setText(name, func() (legacy.Text, error) {
			w := *s.WML
			if w == nil {
				return nil, legacy.ErrCLRNullString
			}
			return concatWAPGateText(append([]legacy.Text{*wapLoadTailTextField(w, name)}, parts...)...), nil
		})
	}
	version := func(index int) (legacy.Text, error) {
		if *s.VersionValues == nil {
			return nil, legacy.ErrCLRNullString
		}
		if index >= len(*s.VersionValues) {
			return nil, ErrWAPLoadTailRange
		}
		return (*s.VersionValues)[index], nil
	}
	userText := func(model any, property string) (legacy.Text, error) {
		if wapNullModelReference(model) {
			return nil, legacy.ErrCLRNullString
		}
		if p.UserText == nil {
			return nil, wapLoadTailPending("user_Model." + property)
		}
		return p.UserText(model, property)
	}
	if p.ReferenceLayout != nil {
		if p.ReferenceLayout.Prefix == nil {
			return wapLoadTailPending("reference layout prefix")
		}
		if err := p.ReferenceLayout.Prefix(); err != nil {
			return err
		}
	} else {
		for _, ref := range []struct {
			name string
			read func() any
		}{{"siteVo", s.Site}, {"classVo", s.Class}, {"userVo", s.User}} {
			w := *s.WML
			value := ref.read()
			if wapNullModelReference(value) {
				value = nil
			}
			if err := observe(w, ref.name, value); err != nil {
				return err
			}
			switch ref.name {
			case "siteVo":
				w.Site = value
			case "classVo":
				w.Class = value
			case "userVo":
				w.User = value
			}
		}
	}
	for _, field := range []struct {
		name  string
		value *legacy.Text
	}{{"ver", s.Ver}, {"lang", s.Lang}, {"cs", s.CS}, {"myua", s.MyUA}, {"width", s.Width}} {
		if err := put(field.name, field.value); err != nil {
			return err
		}
	}
	if err := setText("defaultLang", func() (legacy.Text, error) { return version(1) }); err != nil {
		return err
	}
	if err := put("siteid", s.SiteID); err != nil {
		return err
	}
	if err := setText("siteUserName", func() (legacy.Text, error) { return userText(s.Site(), "username") }); err != nil {
		return err
	}
	if err := put("nickname", s.Nickname); err != nil {
		return err
	}
	if err := put("userid", s.UserID); err != nil {
		return err
	}
	for _, property := range []struct{ source, target string }{{"money", "money"}, {"expr", "expR"}} {
		w := *s.WML
		user := s.User()
		if wapNullModelReference(user) {
			return legacy.ErrCLRNullString
		}
		if p.UserNumber == nil {
			return wapLoadTailPending("user_Model." + property.source)
		}
		value, err := p.UserNumber(user, property.source)
		if err != nil {
			return err
		}
		if err = observe(w, property.target, value); err != nil {
			return err
		}
		if property.target == "money" {
			w.Money = value
		} else {
			w.Experience = value
		}
	}
	if err := put("classid", s.ClassID); err != nil {
		return err
	}
	if err := setText("parentid", func() (legacy.Text, error) {
		class := s.Class()
		if wapNullModelReference(class) {
			return nil, legacy.ErrCLRNullString
		}
		if p.ClassParent == nil {
			return nil, wapLoadTailPending("class_Model.childid")
		}
		parent, err := p.ClassParent(class)
		return text(strconv.FormatInt(parent, 10)), err
	}); err != nil {
		return err
	}
	for _, field := range []struct {
		name  string
		value *legacy.Text
	}{{"sid", s.SID}, {"http_start", s.HTTPStart}, {"IP", s.IP}, {"UA", s.UA}} {
		if err := put(field.name, field.value); err != nil {
			return err
		}
	}
	if err := setText("mycss", func() (legacy.Text, error) {
		if *s.CSS == nil {
			return nil, legacy.ErrCLRNullString
		}
		return concatWAPGateText((*s.CSS).Text).Trim(), nil
	}); err != nil {
		return err
	}
	if err := setText("strUrl", func() (legacy.Text, error) {
		if p.URL == nil {
			return nil, wapLoadTailPending("GetUrlQueryString")
		}
		return p.URL()
	}); err != nil {
		return err
	}
	if err := put("sid1", s.SID1); err != nil {
		return err
	}
	if err := put("sid2", s.SID2); err != nil {
		return err
	}
	if err := setText("showlink", func() (legacy.Text, error) { return version(6) }); err != nil {
		return err
	}
	if err := putValue("cityCode", text("")); err != nil {
		return err
	}
	cookie := func() (*WAPLoadTailCookie, error) {
		if p.Request == nil {
			return nil, wapLoadTailPending("Request")
		}
		r, err := p.Request()
		if err != nil {
			return nil, err
		}
		if r == nil {
			return nil, legacy.ErrCLRNullString
		}
		if r.Cookies == nil {
			return nil, wapLoadTailPending("Request.Cookies")
		}
		cookies, err := r.Cookies()
		if err != nil {
			return nil, err
		}
		if cookies == nil {
			return nil, legacy.ErrCLRNullString
		}
		if cookies.Get == nil {
			return nil, wapLoadTailPending("Cookies indexer")
		}
		return cookies.Get(text("TQ"))
	}
	weather, err := cookie()
	if err != nil {
		return err
	}
	if weather != nil {
		if err = setText("cityCode", func() (legacy.Text, error) {
			weather, err := cookie()
			if err != nil {
				return nil, err
			}
			if weather == nil {
				return nil, legacy.ErrCLRNullString
			}
			if weather.Value == nil {
				return nil, wapLoadTailPending("HttpCookie.Value")
			}
			return weather.Value()
		}); err != nil {
			return err
		}
	}
	if p.KillNone == nil {
		return wapLoadTailPending("KL_Kill_None")
	}
	kill, err := p.KillNone()
	if err != nil {
		return err
	}
	suffix := text("")
	if textEqual(kill, "1") {
		if wapNullModelReference(*s.Random) {
			return legacy.ErrCLRNullString
		}
		value, err := (*s.Random).NextRange(6000, 99999)
		if err != nil {
			return err
		}
		suffix = text(strconv.Itoa(value))
	}
	if p.ReferenceLayout != nil {
		if p.ReferenceLayout.Chrome == nil {
			return wapLoadTailPending("reference layout chrome")
		}
		if err = p.ReferenceLayout.Chrome(suffix); err != nil {
			return err
		}
	} else {
		if err = putValue("KL_PAGE_TOP", text("")); err != nil {
			return err
		}
		if *s.GlobalTop == nil {
			return legacy.ErrCLRNullString
		}
		if len((*s.GlobalTop).Trim()) != 0 {
			if err = setText("KL_PAGE_TOP", func() (legacy.Text, error) {
				return concatWAPGateText(text("[div=sysad"), suffix, text("]"), *s.GlobalTop, text("[/div]")), nil
			}); err != nil {
				return err
			}
		}
		top, err := version(10)
		if err != nil {
			return err
		}
		if top == nil {
			return legacy.ErrCLRNullString
		}
		if len(top.Trim()) != 0 {
			if err = appendChrome("KL_PAGE_TOP", text("[div=sysad]"), top.Trim(), text("[/div]")); err != nil {
				return err
			}
		}
		if err = putValue("KL_PAGE_DOWN", text("")); err != nil {
			return err
		}
		if *s.GlobalDown == nil {
			return legacy.ErrCLRNullString
		}
		if len((*s.GlobalDown).Trim()) != 0 {
			if err = setText("KL_PAGE_DOWN", func() (legacy.Text, error) {
				return concatWAPGateText(text("[div=sysad"), suffix, text("]"), *s.GlobalDown, text("[/div]")), nil
			}); err != nil {
				return err
			}
		}
		down, err := version(11)
		if err != nil {
			return err
		}
		if down == nil {
			return legacy.ErrCLRNullString
		}
		if len(down.Trim()) != 0 {
			if err = appendChrome("KL_PAGE_DOWN", text("[div=sysad]"), down.Trim(), text("[/div]")); err != nil {
				return err
			}
		}
		if err = setText("managerlvl", func() (legacy.Text, error) { return userText(s.User(), "managerlvl") }); err != nil {
			return err
		}
		vip, err := userText(s.Site(), "siteVIP")
		if err != nil {
			return err
		}
		if textEqual(vip, "0") {
			if !textEqual(*s.NonVIPTop, "") {
				if err = appendChrome("KL_PAGE_TOP", text("[div=sysad"), suffix, text("]"), *s.NonVIPTop, text("[/div]")); err != nil {
					return err
				}
			}
			if !textEqual(*s.NonVIPDown, "") {
				if err = appendChrome("KL_PAGE_DOWN", text("[div=sysad"), suffix, text("]"), *s.NonVIPDown, text("[/div]")); err != nil {
					return err
				}
			}
		}
	}
	if textEqual(*s.InOpen, "0") {
		if p.CheckSQL == nil {
			return wapLoadTailPending("KL_CheckSql")
		}
		if err = p.CheckSQL(); err != nil {
			return err
		}
	}
	count := func() error {
		if p.ClassCount == nil {
			return wapLoadTailPending("ClassCount")
		}
		if err := p.ClassCount(); err != nil {
			return err
		}
		if !textEqual(*s.ClassID, "0") {
			return nil
		}
		if p.ReferenceLayout != nil && p.ReferenceLayout.DelOnlineIfDue != nil {
			return p.ReferenceLayout.DelOnlineIfDue()
		}
		if p.Now == nil {
			return wapLoadTailPending("DateTime.Now")
		}
		now, err := p.Now()
		if err != nil || now.In(legacy.Shanghai()).Minute()%15 != 0 {
			return err
		}
		bll := s.BLL()
		if wapNullModelReference(bll) {
			return legacy.ErrCLRNullString
		}
		if p.DelOnline == nil {
			return wapLoadTailPending("DelOnline")
		}
		return p.DelOnline(bll, *s.SiteID, *s.DeleteOnlineInterval)
	}
	if caught := count(); caught != nil {
		if errors.Is(caught, ErrWAPLoadTailPending) || errors.Is(caught, ErrWAPReferenceDelOnlinePending) {
			return caught
		}
		if p.Config == nil {
			return wapLoadTailPending("KL_DatabaseName")
		}
		database, err := p.Config(text("KL_DatabaseName"))
		if err != nil {
			return err
		}
		if p.ExceptionText == nil {
			return wapLoadTailPending("Exception.ToString")
		}
		message, err := p.ExceptionText(caught)
		if err != nil {
			return err
		}
		if message == nil {
			return legacy.ErrCLRNullString
		}
		if p.IndexOf == nil {
			return wapLoadTailPending("IndexOf")
		}
		index, err := p.IndexOf(message, database)
		if err != nil {
			return err
		}
		if index > 0 {
			// Preserve the actual SQL Server recovery request as an explicit
			// boundary. Never silently run different MySQL maintenance here.
			bll := s.BLL()
			sql := concatWAPGateText(text("DUMP TRANSACTION ["), database, text("] WITH NO_LOG;BACKUP LOG ["), database, text("] WITH NO_LOG;DBCC SHRINKDATABASE(["), database, text("])"))
			if wapNullModelReference(bll) {
				return legacy.ErrCLRNullString
			}
			if p.UpdateSQL == nil {
				return wapLoadTailPending("SQL Server maintenance adaptation")
			}
			if _, err = p.UpdateSQL(bll, sql); err != nil {
				return err
			}
		}
	}
	if p.CheckView == nil {
		return wapLoadTailPending("CheckUserView")
	}
	if err = p.CheckView(); err != nil {
		return err
	}
	if p.ReferenceLayout != nil {
		// The reference prefix already executed siteurl in its source position.
		return nil
	}
	if p.RequestValue == nil {
		return wapLoadTailPending("GetRequestValue")
	}
	requested, err := p.RequestValue(text("siteurl"))
	if err != nil {
		return err
	}
	session := func() (*WAPLoadTailSession, error) {
		if p.Session == nil {
			return nil, wapLoadTailPending("Session")
		}
		return p.Session()
	}
	if !textEqual(requested, "") {
		store, err := session()
		if err != nil {
			return err
		}
		value, err := p.RequestValue(text("siteurl"))
		if err != nil {
			return err
		}
		if store == nil {
			return legacy.ErrCLRNullString
		}
		if store.Set == nil {
			return wapLoadTailPending("Session indexer setter")
		}
		if err = store.Set(text("siteurl"), value); err != nil {
			return err
		}
	}
	if !textEqual(*s.ClassID, "0") {
		return nil
	}
	sessionObject := func() (*WAPLoadTailObject, error) {
		store, err := session()
		if err != nil {
			return nil, err
		}
		if store == nil {
			return nil, legacy.ErrCLRNullString
		}
		if store.Get == nil {
			return nil, wapLoadTailPending("Session indexer getter")
		}
		return store.Get(text("siteurl"))
	}
	value, err := sessionObject()
	if err != nil || value == nil {
		return err
	}
	value, err = sessionObject()
	if err != nil {
		return err
	}
	if value == nil {
		return legacy.ErrCLRNullString
	}
	if value.ToString == nil {
		return wapLoadTailPending("Session object ToString")
	}
	target, err := value.ToString()
	if err != nil {
		return err
	}
	if target == nil {
		return legacy.ErrCLRNullString
	}
	if len(target.Trim()) == 0 {
		return nil
	}
	target = replaceWAPTextUnits(target, text("&amp;"), text("&"))
	if p.StartsWith == nil {
		return wapLoadTailPending("StartsWith")
	}
	absolute, err := p.StartsWith(target, text("http://"))
	if err != nil {
		return err
	}
	if !absolute {
		target = concatWAPGateText(text("http://"), target)
	}
	if p.Response == nil {
		return wapLoadTailPending("Response")
	}
	r, err := p.Response()
	if err != nil {
		return err
	}
	if r == nil {
		return legacy.ErrCLRNullString
	}
	if r.Redirect == nil {
		return wapLoadTailPending("Redirect")
	}
	return r.Redirect(target)
}
