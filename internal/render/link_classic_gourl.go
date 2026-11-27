package render

import (
	"fmt"

	"kelin-go/internal/auth"
)

type LinkClassicGoURLRenderSteps struct {
	WriteLiteral func(string) error
	WriteValue   func(any) error
}

// These are five logical SOURCE segments, not proven IIS compiler write sites.
// WriteValue owns Classic ASP coercion; literals are not routed through CLR
// text, localization, HTML escaping, a PageWap frame, or an immediate redirect.
func RenderLinkClassicGoURL(s *auth.LinkClassicGoURLState, p LinkClassicGoURLRenderSteps) error {
	pending := func(step string) error {
		return fmt.Errorf("%w: %s", auth.ErrLinkClassicGoURLPending, step)
	}
	if s == nil {
		return pending("render state")
	}
	if p.WriteLiteral == nil {
		return pending("literal output")
	}
	if err := p.WriteLiteral("<?xml version=\"1.0\" encoding=\"utf-8\"?><!DOCTYPE wml PUBLIC \"-//WAPFORUM//DTD WML 1.1//EN\" \"http://www.wapforum.org/DTD/wml_1.1.xml\">\r\n<wml>\r\n<head>\r\n<meta http-equiv=\"Cache-Control\" content=\"max-age=0\"/>\r\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\r\n</head>\r\n<card id=\"main\" title=\"\u8bf7\u7a0d\u540e\" ontimer=\""); err != nil {
		return err
	}
	if p.WriteValue == nil {
		return pending("expression output")
	}
	if err := p.WriteValue(s.HTTPStart); err != nil {
		return err
	}
	if err := p.WriteLiteral("link/gourl.aspx?id="); err != nil {
		return err
	}
	if err := p.WriteValue(s.ID); err != nil {
		return err
	}
	return p.WriteLiteral("\">\r\n<timer value=\"10\"/>  \r\n<p align=\"left\">\r\n\u8bf7\u7a0d\u540e\uff0c\u6b63\u5728\u8f6c\u5411\u4e2d...\r\n</p>\r\n</card>\r\n</wml>")
}
