package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Reuse the actual page renderer/transport, but select the base view entry.
// Constructing dependencies performs no context preparation, lookup or output.
func (f LegacyFlow) homepageNeedPasswordSteps(p auth.WAPHomepageSteps, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP) auth.WAPMessageSteps {
	message := f.homepageMessageSteps(p, s, h)
	message.URLtoWAP = func(value legacy.Text) (legacy.Text, error) {
		if value == nil {
			return nil, legacy.ErrCLRNullString
		}
		return value.Replace("&amp;", "\uff3e").Replace("&", "\uff3e").Replace("\uff3e", "&amp;"), nil
	}
	message.View = func(column legacy.Text) (legacy.Text, error) {
		if s == nil || s.SIDReadState == nil || p.Page.WebTemplate == nil {
			return nil, auth.ErrWAPMessagePending
		}
		web := *p.Page.WebTemplate
		culture := auth.NewWAPCultureSteps(f.Culture)
		web.Template.IndexOf, web.Template.StartsWith = culture.IndexOf, culture.StartsWith
		return auth.ShowWAPLiveWEBView(s, column, web)
	}
	return message
}
