package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPBootstrapPending = errors.New("PageWap bootstrap dependency is pending")

func wapBootstrapPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBootstrapPending, name)
}

type WAPBootstrapSteps struct {
	CloseTip      func() (legacy.Text, error)
	Config        func(string) (legacy.Text, error)
	NewBLL        func(legacy.Text) (any, error)
	ExceptionText func(error) (legacy.Text, error)
	FormatError   func(legacy.Text) (legacy.Text, error)
	ShowTip       func(message, url legacy.Text) error
	Request       func() (*WAPLoadInputRequest, error)
	Response      func() (*WAPPageResponse, error)
}

// Load's entry through state106, with retired vendor calls removed. Deployment
// selection remains the self-owned policy, not a replacement BLL or member.
// False means the close-page branch returned; it must not enter Source.
func LoadWAPBootstrap(s *WAPLoadBodyState, p WAPBootstrapSteps) (bool, error) {
	if s == nil || s.SIDReadState == nil {
		return false, legacy.ErrCLRNullString
	}
	if p.CloseTip == nil {
		return false, wapBootstrapPending("KL_CloseWeb_Tip")
	}
	tip, err := p.CloseTip()
	if err != nil {
		return false, err
	}
	if !textEqual(tip, "") {
		response := func() (*WAPPageResponse, error) {
			if p.Response == nil {
				return nil, wapBootstrapPending("Response")
			}
			return p.Response()
		}
		r, err := response()
		if err != nil {
			return false, err
		}
		if r == nil {
			return false, legacy.ErrCLRNullString
		}
		if r.Set == nil {
			return false, wapBootstrapPending("Response.ContentType")
		}
		if err := r.Set(WAPResponseProperty{Name: "ContentType", Text: legacy.TextFromString("text/html; charset=utf-8")}); err != nil {
			return false, err
		}
		// Retain the Write receiver, then reread the live static tip argument.
		r, err = response()
		if err != nil {
			return false, err
		}
		tip, err = p.CloseTip()
		if err != nil {
			return false, err
		}
		content := concatWAPGateText(legacy.TextFromString("<html><title>\u6e29\u99a8\u63d0\u793a</title><body>"), tip, legacy.TextFromString("</body></html>"))
		if r == nil {
			return false, legacy.ErrCLRNullString
		}
		if r.Write == nil {
			return false, wapBootstrapPending("Response.Write")
		}
		if err := r.Write(content); err != nil {
			return false, err
		}
		r, err = response()
		if err != nil {
			return false, err
		}
		if r == nil {
			return false, legacy.ErrCLRNullString
		}
		if r.End == nil {
			return false, wapBootstrapPending("Response.End")
		}
		return false, r.End()
	}
	initialize := func() error {
		if p.Config == nil {
			return wapBootstrapPending("InstanceName")
		}
		instance, err := p.Config("InstanceName")
		if err != nil {
			return err
		}
		if p.NewBLL == nil {
			return wapBootstrapPending("user_BLL constructor")
		}
		bll, err := p.NewBLL(instance)
		if err != nil {
			return err
		}
		if wapNullModelReference(bll) {
			bll = nil
		}
		s.BLL = bll
		return nil
	}
	if err := initialize(); err != nil {
		// Missing migration adapters are not an original database exception.
		if errors.Is(err, ErrWAPBootstrapPending) {
			return false, err
		}
		if p.ExceptionText == nil {
			return false, wapBootstrapPending("Exception.ToString")
		}
		message, formatErr := p.ExceptionText(err)
		if formatErr != nil {
			return false, formatErr
		}
		if p.FormatError == nil {
			return false, wapBootstrapPending("ErrorToString")
		}
		message, formatErr = p.FormatError(message)
		if formatErr != nil {
			return false, formatErr
		}
		if p.ShowTip == nil {
			return false, wapBootstrapPending("ShowTipInfo")
		}
		if err := p.ShowTip(concatWAPGateText(legacy.TextFromString("\u6570\u636e\u5e93\u8fde\u63a5\u4e0d\u4e0a:"), message), legacy.TextFromString("")); err != nil {
			return false, err
		}
	}
	variable := func(name string) (legacy.Text, error) {
		if p.Request == nil {
			return nil, wapBootstrapPending("Request")
		}
		r, err := p.Request()
		if err != nil {
			return nil, err
		}
		if r == nil {
			return nil, legacy.ErrCLRNullString
		}
		if r.ServerVariables == nil {
			return nil, wapBootstrapPending("Request.ServerVariables")
		}
		variables, err := r.ServerVariables()
		if err != nil {
			return nil, err
		}
		if variables == nil {
			return nil, legacy.ErrCLRNullString
		}
		if variables.Get == nil {
			return nil, wapBootstrapPending("ServerVariables indexer")
		}
		return variables.Get(legacy.TextFromString(name))
	}
	host, err := variable("HTTP_HOST")
	if err != nil {
		return false, err
	}
	s.HTTPStart = concatWAPGateText(legacy.TextFromString("http://"), host, legacy.TextFromString("/"))
	ua, err := variable("HTTP_USER_AGENT")
	if err != nil {
		return false, err
	}
	s.UA = ua
	if s.UA == nil {
		s.UA = legacy.TextFromString("")
	}
	ip, err := variable("REMOTE_ADDR")
	if err != nil {
		return false, err
	}
	s.IP = ip
	if s.IP == nil || textEqual(s.IP, "") {
		ip, err = variable("HTTP_X_FORWARDED_FOR")
		if err != nil {
			return false, err
		}
		s.IP = ip
	}
	if s.IP == nil {
		s.IP = legacy.TextFromString("0.0.0.0")
	}
	return true, nil
}

// Neither successful Load nor a close-page return implies a rendered homepage.
// The derived Page_Load, real response/session/cache adapters and output remain
// mandatory. Bootstrap and the remainder share the same Request/Response.
func LoadWAPLifecycle(s *WAPLoadBodyState, bootstrap WAPBootstrapSteps, input WAPLoadInputSteps, defaults WAPLoadDefaultsSteps, body WAPLoadBodySteps, class WAPLoadClassSteps, completion WAPLoadCompletionSteps) error {
	_, err := loadWAPLifecycle(s, bootstrap, input, defaults, body, class, completion)
	return err
}

func loadWAPLifecycle(s *WAPLoadBodyState, bootstrap WAPBootstrapSteps, input WAPLoadInputSteps, defaults WAPLoadDefaultsSteps, body WAPLoadBodySteps, class WAPLoadClassSteps, completion WAPLoadCompletionSteps) (bool, error) {
	bootstrap.Request, bootstrap.Response, bootstrap.ShowTip = input.Source.Request, body.Response, body.ShowTip
	continued, err := LoadWAPBootstrap(s, bootstrap)
	if err != nil || !continued {
		return false, err
	}
	input.randomRequired = true
	err = LoadWAPInputBodyClassTail(s, input, defaults, body, class, completion)
	return err == nil, err
}
