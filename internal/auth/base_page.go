package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrBasePagePending = errors.New("original BasePage dependency is pending")

func basePagePending(name string) error { return fmt.Errorf("%w: %s", ErrBasePagePending, name) }

type BasePageStaticValues struct {
	RegistrationCache, FunctionCache legacy.Text
	InOpen, OpenWeb, CloseTip        legacy.Text
}

func InitBasePageStatics(s *BasePageStaticValues, config func(legacy.Text) (legacy.Text, error)) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	s.RegistrationCache, s.FunctionCache = legacy.Text{}, legacy.Text{}
	if config == nil {
		return basePagePending("static GetAppString")
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"KL_In_Open", &s.InOpen}, {"KL_Open_Web", &s.OpenWeb}, {"KL_CloseWeb_Tip", &s.CloseTip}} {
		value, err := config(legacy.TextFromString(field.name))
		if err != nil {
			return err
		}
		*field.out = value
	}
	return nil
}

type BasePageState struct {
	Registration, Version, SiteID, Connection, HTTPStart legacy.Text
	// The caller owns the original complete wml model. Load writes only its
	// eleven reached properties; it does not replace it with a reduced model.
	WML *WAPWMLContext
}

type BasePageInitSteps struct {
	Config          func(legacy.Text) (legacy.Text, error)
	Connection      func(legacy.Text) (legacy.Text, error)
	NewWML          func() (*WAPWMLContext, error)
	PageConstructor func() error
	SubscribeLoad   func() error
}

func InitBasePage(s *BasePageState, p BasePageInitSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	s.Registration, s.Version, s.SiteID = legacy.TextFromString("0"), legacy.Text{}, legacy.Text{}
	if p.Config == nil {
		return basePagePending("instance GetAppString")
	}
	instance, err := p.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	if p.Connection == nil {
		return basePagePending("GetConnectionString")
	}
	connection, err := p.Connection(instance)
	if err != nil {
		return err
	}
	s.Connection, s.HTTPStart = connection, legacy.Text{}
	if p.NewWML == nil {
		return basePagePending("original wml constructor")
	}
	wml, err := p.NewWML()
	if err != nil {
		return err
	}
	s.WML = wml
	if p.PageConstructor == nil {
		return basePagePending("Page constructor")
	}
	if err := p.PageConstructor(); err != nil {
		return err
	}
	if p.SubscribeLoad == nil {
		return basePagePending("Control.add_Load")
	}
	return p.SubscribeLoad()
}

type BasePageResponse struct {
	ContentType func(legacy.Text) error
	Write       func(legacy.Text) error
	End         func() error
}

type BasePageLoadSteps struct {
	Statics          *BasePageStaticValues
	RegistrationInfo func() (legacy.Text, error)
	FunctionInfo     func() (legacy.Text, error)
	ExceptionText    func(error) (legacy.Text, error)
	ErrorToString    func(legacy.Text) (legacy.Text, error)
	ShowMessage      func(legacy.Text) error
	Response         func() (*BasePageResponse, error)
	HTTPHost         func() (legacy.Text, error)
	SetSiteID        func(legacy.Text) error
	ReadSiteID       func() (legacy.Text, error)
	CheckSQL         func() error
	SetWML           func(*WAPWMLContext, string, legacy.Text) error
}

// BasePageArrayPart is WapTool.getArryString's Split/index/catch leaf.
func BasePageArrayPart(value legacy.Text, delimiter uint16, index int) legacy.Text {
	if value == nil || index < 0 {
		return legacy.Text{}
	}
	start, part := 0, 0
	for i := 0; i <= len(value); i++ {
		if i == len(value) || value[i] == delimiter {
			if part == index {
				return append(legacy.Text{}, value[start:i]...)
			}
			part++
			start = i + 1
		}
	}
	return legacy.Text{}
}

// BasePageErrorToString runs the original leaf, not exception serialization.
func BasePageErrorToString(value legacy.Text, config func(legacy.Text) (legacy.Text, error)) (legacy.Text, error) {
	if value == nil {
		return legacy.Text{}, nil
	}
	if config == nil {
		return nil, basePagePending("ErrorToString GetAppString")
	}
	all, err := config(legacy.TextFromString("KL_ShowAllError"))
	if err != nil {
		return nil, err
	}
	if textEqual(all, "0") {
		value = concatWAPGateText(BasePageArrayPart(append(append(legacy.Text{}, value...), '\n'), '\n', 0), legacy.TextFromString("<br/>"))
	}
	return value.Replace("&", "&amp;").Replace("\r\n", "<br/>"), nil
}

func LoadBasePage(s *BasePageState, p BasePageLoadSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	if p.Statics == nil {
		return basePagePending("static values")
	}
	response := func() (*BasePageResponse, error) {
		if p.Response == nil {
			return nil, basePagePending("Page.Response")
		}
		r, err := p.Response()
		if err == nil && r == nil {
			err = legacy.ErrCLRNullString
		}
		return r, err
	}
	if !textEqual(p.Statics.CloseTip, "") {
		r, err := response()
		if err != nil {
			return err
		}
		if r.ContentType == nil {
			return basePagePending("Response.ContentType")
		}
		if err := r.ContentType(legacy.TextFromString("text/html; charset=utf-8")); err != nil {
			return err
		}
		r, err = response()
		if err != nil {
			return err
		}
		if r.Write == nil {
			return basePagePending("Response.Write")
		}
		if err := r.Write(concatWAPGateText(legacy.TextFromString("<html><title>\u6e29\u99a8\u63d0\u793a</title><body>"), p.Statics.CloseTip, legacy.TextFromString("</body></html>"))); err != nil {
			return err
		}
		r, err = response()
		if err != nil {
			return err
		}
		if r.End == nil {
			return basePagePending("Response.End")
		}
		// A returning test End also returns from Load; a real terminal End
		// propagates its sentinel and cannot continue into the derived page.
		return r.End()
	}
	registration := func() error {
		if p.RegistrationInfo == nil {
			return basePagePending("b() registration information")
		}
		value, err := p.RegistrationInfo()
		if err != nil {
			return err
		}
		s.Registration = value
		if p.FunctionInfo == nil {
			return basePagePending("a() function information")
		}
		value, err = p.FunctionInfo()
		if err != nil {
			return err
		}
		s.Version = BasePageArrayPart(value, '|', 1)
		value, err = p.FunctionInfo()
		if err != nil {
			return err
		}
		s.SiteID = BasePageArrayPart(value, '|', 2)
		if textEqual(s.Version, "2") || textEqual(s.Version, "3") {
			if p.SetSiteID == nil {
				return basePagePending("SiteId setter")
			}
			return p.SetSiteID(s.SiteID)
		}
		return nil
	}
	if err := registration(); err != nil {
		if errors.Is(err, ErrBasePagePending) {
			return err
		}
		if p.ExceptionText == nil {
			return basePagePending("Exception.ToString")
		}
		message, textErr := p.ExceptionText(err)
		if textErr != nil {
			return textErr
		}
		if p.ErrorToString == nil {
			return basePagePending("WapTool.ErrorToString")
		}
		message, textErr = p.ErrorToString(message)
		if textErr != nil {
			return textErr
		}
		if p.ShowMessage == nil {
			return basePagePending("MessageBox.Show")
		}
		if textErr := p.ShowMessage(message); textErr != nil {
			return textErr
		}
	}
	if p.HTTPHost == nil {
		return basePagePending("Request.ServerVariables[HTTP_HOST]")
	}
	host, err := p.HTTPHost()
	if err != nil {
		return err
	}
	s.HTTPStart = concatWAPGateText(legacy.TextFromString("http://"), host, legacy.TextFromString("/"))
	if textEqual(p.Statics.InOpen, "0") {
		if p.CheckSQL == nil {
			return basePagePending("KL_CheckSql")
		}
		if err := p.CheckSQL(); err != nil {
			return err
		}
	}
	set := func(owner *WAPWMLContext, name string, value legacy.Text) error {
		if owner == nil {
			return legacy.ErrCLRNullString
		}
		if p.SetWML == nil {
			return basePagePending("wml." + name)
		}
		return p.SetWML(owner, name, value)
	}
	if err := set(s.WML, "ver", legacy.TextFromString("2")); err != nil {
		return err
	}
	owner := s.WML
	if p.ReadSiteID == nil {
		return basePagePending("SiteId getter")
	}
	siteID, err := p.ReadSiteID()
	if err != nil {
		return err
	}
	if err := set(owner, "siteid", siteID); err != nil {
		return err
	}
	for _, field := range []struct{ name, value string }{{"siteUserName", ""}, {"nickname", ""}, {"userid", ""}, {"classid", "0"}, {"parentid", "0"}, {"sid", "-0-0-0-0-0"}} {
		if err := set(s.WML, field.name, legacy.TextFromString(field.value)); err != nil {
			return err
		}
	}
	if err := set(s.WML, "http_start", s.HTTPStart); err != nil {
		return err
	}
	for _, name := range []string{"mycss", "strUrl"} {
		if err := set(s.WML, name, legacy.Text{}); err != nil {
			return err
		}
	}
	return nil
}
