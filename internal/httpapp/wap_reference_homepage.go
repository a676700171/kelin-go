package httpapp

import (
	"context"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Only WapIndex opts into this profile. Shared account-page binding and the
// original default index renderer stay unchanged when the profile is disabled.
func (f LegacyFlow) bindReferenceHomepage(ctx context.Context, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPHomepageSteps {
	if !f.ReferencePostTemplate {
		return base
	}
	original := base.Page
	lookupCSS := base.Body.LookupCSS
	if lookupCSS != nil {
		base.Body.LookupCSS = func(site, css legacy.Text) (*auth.WAPCSSBuffer, error) {
			buffer, err := lookupCSS(site, css)
			if err != nil || buffer == nil || site.String() != "1000" {
				return buffer, err
			}
			return referenceHomepageCSS(buffer), nil
		}
	}
	base, frame := f.bindReferenceLayout(ctx, s, h, base)
	base = f.bindReferencePageChrome(ctx, s, base, true, frame)
	page := base.Page
	wml := func() bool { return s != nil && slices.Equal(s.Ver, legacy.TextFromString("1")) }
	base.Page.Top = func(title legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		if wml() {
			if original.Top == nil {
				return nil, auth.ErrWAPIndexPending
			}
			return original.Top(title, w)
		}
		return page.Top(title, w)
	}
	base.Page.Down = func(w *auth.WAPWMLContext) (legacy.Text, error) {
		if wml() {
			if original.Down == nil {
				return nil, auth.ErrWAPIndexPending
			}
			return original.Down(w)
		}
		return page.Down(w)
	}
	base.Page.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		if wml() {
			if original.Convert == nil {
				return nil, auth.ErrWAPIndexPending
			}
			return original.Convert(v, w)
		}
		return page.Convert(v, w)
	}
	base.Page.ReferenceCenter = func() (bool, error) {
		if wml() {
			return false, nil
		}
		if !frame.prepared || !frame.completed || frame.Mode == nil || frame.Mode.WML != s.WML {
			return false, auth.ErrWAPReferencePageModePending
		}
		return auth.RenderWAPReferenceIndexCenter(s, frame.Mode.Center, page)
	}
	convert := base.Page.Convert
	base.Page.ReferenceOutput = func() (bool, error) {
		return writeReferenceHomepageJSON(h, s, convert)
	}
	return base
}

func writeReferenceHomepageJSON(h *WAPHomepageHTTP, s *auth.WAPLoadBodyState, convert func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)) (bool, error) {
	if h == nil {
		return false, wapHomepageHTTPPending("reference output Response")
	}
	return auth.WriteWAPReferenceIndexJSON(s, auth.WAPReferenceIndexJSONSteps{
		RequestValue: h.RequestValue, Convert: convert, Clear: h.Clear,
		Serialize: auth.SerializeWAPReferenceClassListJSON,
		Write: func(value legacy.Text) error {
			// Original JSON keeps text/html MIME, and its strings can contain a
			// complete HTML document. Never run page decoration on this output.
			h.options.UnifiedPageStyle = false
			return h.Write(value)
		},
		End: h.End,
	})
}

// The first style-recovery pass prepended these exact three tags to style 266.
// Reference chrome now owns them. Remove only that known prefix in this request,
// preserving the editable database style and old account-page rendering.
func referenceHomepageCSS(buffer *auth.WAPCSSBuffer) *auth.WAPCSSBuffer {
	const restoredPrefix = "<link rel=\"stylesheet\" href=\"/Template/default/default.css\" type=\"text/css\">\r\n" +
		"<script src=\"/Template/default/js/TouchSlide.1.1.js\"></script>\r\n" +
		"<script src=\"/Template/default/js/common.js\" defer></script>\r\n"
	prefix := legacy.TextFromString(restoredPrefix)
	if buffer == nil || len(buffer.Text) < len(prefix) || !slices.Equal(buffer.Text[:len(prefix)], prefix) {
		return buffer
	}
	return &auth.WAPCSSBuffer{Text: slices.Clone(buffer.Text[len(prefix):])}
}
