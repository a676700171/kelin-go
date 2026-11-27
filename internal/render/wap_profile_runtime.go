package render

import (
	"kelin-go/internal/legacy"
)

type WAPModifyUserInfoRenderSteps struct {
	WAPMobileAdminRenderSteps
	LatestLayoutOnly bool
	URLEncode        func(legacy.Text) (legacy.Text, error)
	UA               func(legacy.Text, legacy.Text, legacy.Text, legacy.Text, int) (legacy.Text, error)
}

type WAPModifyPWRenderSteps = WAPMobileAdminRenderSteps

type WAPModifyInfoRenderSteps struct {
	WAPMobileAdminRenderSteps
	UserText   func(any, string) (legacy.Text, error)
	UserNumber func(any, string) (int64, error)
	Int64Text  func(int64) (legacy.Text, error)
}

type WAPBaseSiteModifyWMLRenderSteps struct {
	WAPMobileAdminRenderSteps
	URLEncode func(legacy.Text) (legacy.Text, error)
}

type WAPBaseSiteModifyWML00RenderSteps = WAPBaseSiteModifyWMLRenderSteps

type wapProfileRenderHelpers struct {
	r      wapPersonalRenderRuntime
	p      WAPMobileAdminRenderSteps
	encode func(legacy.Text) (legacy.Text, error)
	ua     func(legacy.Text, legacy.Text, legacy.Text, legacy.Text, int) (legacy.Text, error)
}

func (h wapProfileRenderHelpers) top(title legacy.Text) legacy.Text {
	h.r.need(h.p.Top != nil)
	return personalRenderMust(h.p.Top(title, h.r.s.WML))
}

func (h wapProfileRenderHelpers) down() legacy.Text {
	h.r.need(h.p.Down != nil)
	return personalRenderMust(h.p.Down(h.r.s.WML))
}

func (h wapProfileRenderHelpers) vs() legacy.Text {
	h.r.need(h.p.VS != nil)
	return personalRenderMust(h.p.VS(h.r.s.WML))
}

func (h wapProfileRenderHelpers) web(column legacy.Text) legacy.Text {
	h.r.need(h.p.WEB != nil)
	return personalRenderMust(h.p.WEB(column))
}

func (h wapProfileRenderHelpers) url(value legacy.Text) legacy.Text {
	if h.encode != nil {
		return personalRenderMust(h.encode(value))
	}
	return legacy.TextFromString(legacy.URLEncode(value))
}

func (h wapProfileRenderHelpers) userAgent(myua, ver, lang, sid legacy.Text, kind int) legacy.Text {
	h.r.need(h.ua != nil)
	return personalRenderMust(h.ua(myua, ver, lang, sid, kind))
}
