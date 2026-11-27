package auth

import (
	"errors"
	"fmt"
)

var ErrLinkClassicGoURLPending = errors.New("Classic ASP link/gourl.asp adapter pending")

// Values are opaque Classic ASP results, not CLR strings. The default-member
// and Variant adapters must be qualified independently before HTTP integration.
type LinkClassicGoURLState struct {
	HTTPStart any
	ID        any
}

type LinkClassicGoURLSteps struct {
	ContentType           func(string) error
	Expires               func(int32) error
	Buffer                func(bool) error
	CacheControl          func(string) error
	ServerVariableDefault func(string) (any, error)
	Concat                func(any, any) (any, error)
	QueryStringDefault    func(string) (any, error)
}

func LoadLinkClassicGoURL(s *LinkClassicGoURLState, p LinkClassicGoURLSteps) error {
	if s == nil {
		return linkClassicGoURLPending("state")
	}
	if p.ContentType == nil {
		return linkClassicGoURLPending("Response.ContentType")
	}
	if err := p.ContentType("text/vnd.wap.wml; charset=utf-8"); err != nil {
		return err
	}
	if p.Expires == nil {
		return linkClassicGoURLPending("Response.Expires")
	}
	if err := p.Expires(-1); err != nil {
		return err
	}
	if p.Buffer == nil {
		return linkClassicGoURLPending("Response.Buffer")
	}
	if err := p.Buffer(true); err != nil {
		return err
	}
	if p.CacheControl == nil {
		return linkClassicGoURLPending("Response.CacheControl")
	}
	if err := p.CacheControl("Private"); err != nil {
		return err
	}
	if p.ServerVariableDefault == nil {
		return linkClassicGoURLPending("Request.ServerVariables default member")
	}
	host, err := p.ServerVariableDefault("HTTP_HOST")
	if err != nil {
		return err
	}
	if p.Concat == nil {
		return linkClassicGoURLPending("VBScript &")
	}
	prefix, err := p.Concat("http://", host)
	if err != nil {
		return err
	}
	start, err := p.Concat(prefix, "/")
	if err != nil {
		return err
	}
	s.HTTPStart = start
	if p.QueryStringDefault == nil {
		return linkClassicGoURLPending("Request.QueryString default member")
	}
	id, err := p.QueryStringDefault("id")
	if err != nil {
		return err
	}
	s.ID = id
	return nil
}

func linkClassicGoURLPending(step string) error {
	return fmt.Errorf("%w: %s", ErrLinkClassicGoURLPending, step)
}
