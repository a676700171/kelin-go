package httpapp

import (
	"context"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f LegacyFlow) bindReferenceUserInfoRender(ctx context.Context, s *auth.WAPReferenceUserInfoState, h *WAPHomepageHTTP, session *ASPNETSession, base auth.WAPHomepageSteps, page auth.WAPReferenceUserInfoPageSteps) render.WAPReferenceUserInfoRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return render.WAPReferenceUserInfoRenderSteps{
		WAPBookLockRenderSteps: f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{}),
		UnifiedStyle:           f.UnifiedPageStyle,
		UserText:               auth.WAPReferenceUserInfoUserText, UserNumber: auth.WAPReferenceUserInfoUserNumber,
		DisplayNickname: func() (legacy.Text, error) { return auth.WAPReferenceUserInfoDisplayNickname(s, page) },
		MoneyText:       func() (legacy.Text, error) { return auth.WAPReferenceUserInfoMoneyText(s, page) },
		AgeText:         func() (legacy.Text, error) { return auth.WAPReferenceUserInfoAgeText(s, page) },
		MoneyActions:    func() (legacy.Text, error) { return auth.WAPReferenceUserInfoMoneyActions(s) },
		GuestbookToken: func() (legacy.Text, error) {
			return auth.WAPReferenceUserInfoGuestbookToken(s, wapReferenceActionTokenSteps(session))
		},
		HTMLText: page.ToHtm,
		Background: func(site, user legacy.Text) (legacy.Text, error) {
			c, err := f.referenceUserInfoConnection()
			if err != nil {
				return nil, err
			}
			return c.ReferenceUserInfoBackground(ctx, site, user)
		},
		HeadImage: func(start, value legacy.Text) (legacy.Text, error) {
			url, err := auth.RenderWAPReferenceHeadImage(start, value, auth.WAPReferenceHeadImageSteps{IndexOf: culture.IndexOf, StartsWith: culture.StartsWith, OrdinalIgnoreCaseStartsWith: referenceHeadOrdinalPrefix})
			if err != nil {
				return nil, err
			}
			return referenceUserInfoHeadHTML(url), nil
		},
		MyID: func(value, lang legacy.Text) (legacy.Text, error) {
			return auth.GetWAPMyID(value, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: culture.IndexOf})
		},
		OLTimePic: func(start, level legacy.Text, value int64) (legacy.Text, error) {
			return auth.GetWAPProfileOLTimePic(start, level, value, auth.WAPProfileOnlineSteps{})
		},
		Level: auth.GetWAPProfileLevel, Handle: auth.GetWAPProfileHandle,
		Medal: func(id, name, limit legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.RenderWAPReferenceMedal(id, name, limit, w, auth.WAPReferenceMedalSteps{IsNumeric: legacy.CLRIsNumericZhCN, ParseInt: referenceProfileParseInt32, IndexOf: culture.IndexOf, StartsWith: culture.StartsWith})
		},
		SiteDefault: page.SiteDefault,
		DateText: func(date legacy.CLRDateTimeValue, lang legacy.Text, mode int32) (legacy.Text, error) {
			now, err := f.referenceUserInfoNow()
			if err != nil {
				return nil, err
			}
			civil, err := legacy.CLRBusinessDateTime(now, 2)
			if err != nil {
				return nil, err
			}
			return auth.WAPReferenceDateText(date, civil, lang, mode)
		},
	}
}

// UserInfo calls GetHeadImgHTML; post authors call GetHeadImgURL. Preserve
// Framework HtmlAttributeEncode (which leaves '>') rather than HTML text escape.
func referenceUserInfoHeadHTML(url legacy.Text) legacy.Text {
	encoded := url.Replace("&", "&amp;").Replace("\"", "&quot;").Replace("'", "&#39;").Replace("<", "&lt;")
	out := legacy.TextFromString("<img src=\"")
	out = append(out, encoded...)
	return append(out, legacy.TextFromString("\" style=\"max-width:320;max-height:320;\" alt=\"\u5934\u50cf\"/>")...)
}
