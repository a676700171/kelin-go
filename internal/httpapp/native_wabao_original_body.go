package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

type nativeWaBaoOriginalBody struct {
	Page                frontend.WaBaoPage
	Request             *http.Request
	Index               *NativeWaBaoIndexRead
	ErrorSource         string
	ConversionAttempted bool
}

// This is the actual admitted service's final-engine route table. It is not a
// suffix mapper or a capability based on an asset/file or planned route name.
type NativeGamesOriginalControlSource interface{ OriginalGamesControlInstalled(string, string) bool }
type nativeWaBaoOriginalControls struct{ Bindings NativeWaBaoBindings }

func (s nativeWaBaoOriginalControls) OriginalGamesControlInstalled(method, path string) bool {
	if method != http.MethodGet && method != http.MethodPost || s.Bindings.Engine == nil {
		return false
	}
	return s.Bindings.Control(method, path, nil, "").Bound
}

func (s NativeWaBaoService) originalIndexSlots(ctx context.Context, p NativeWaBaoRequest, raw NativeWaBaoIndexRead) (NativeWaBaoIndexSlots, error) {
	var slots NativeWaBaoIndexSlots
	if ctx == nil || p.originalBody == nil || p.originalBody.Page != frontend.WaBaoIndex || p.originalBody.Index != nil || raw.Ads == nil || raw.Ads != p.indexAds {
		return slots, auth.ErrNativeWaBaoDependency
	}
	copy := raw
	p.originalBody.Index = &copy
	slots.ChatNull = raw.Show > 0 && raw.Chat == nil
	for _, row := range raw.Chat {
		path, err := nativeWaBaoGamePath(row.GameID)
		if err != nil {
			return slots, err
		}
		game := s.control(http.MethodGet, path, nativeWaBaoQ(frontend.WaBaoView{PageContext: p.Context}), "")
		user := s.control(http.MethodGet, "/bbs/userinfo.html", url.Values{"siteid": {p.Context.SiteID}, "classid": {p.Context.ClassID}, "touserid": {nativeWaBaoNumber(row.UserID)}}, "")
		// Literal typed values document the actual raw row for validation;
		// the conversion-source builder consumes the same row's raw slots.
		// They do not call fragment/UBB/ToWML or invent an empty formatter.
		slots.ChatRows = append(slots.ChatRows, frontend.WaBaoChatRow{GameID: row.GameID, GameName: row.GameName, UserID: nativeWaBaoNumber(row.UserID), Time: row.At.Format("01-02 15:04"), Game: game, User: user,
			Nickname: nativeWaBaoOriginalLiteral(row.Nickname), Content: nativeWaBaoOriginalLiteral(row.Content)})
	}
	return slots, nil
}

func nativeWaBaoOriginalLiteral(value string) *frontend.HomepageContent {
	return &frontend.HomepageContent{Template: `{{index .Values "original"}}`, Values: map[string]string{"original": value}}
}

func nativeWaBaoOriginalError(ctx context.Context, p NativeWaBaoRequest, cause error) error {
	if ctx == nil || cause == nil || p.originalBody == nil || p.originalBody.Page != frontend.WaBaoHistory || p.originalBody.ConversionAttempted {
		return auth.ErrNativeWaBaoDependency
	}
	source, err := nativeMessageSourceErrorHTML(cause, "", true)
	if err != nil {
		return err
	}
	p.originalBody.ErrorSource = source
	return nil
}

func nativeWaBaoOriginalIndexSource(raw NativeWaBaoIndexRead, errorSource string) frontend.WaBaoOriginalBodySource {
	source := frontend.WaBaoOriginalBodySource{Error: errorSource, FinalError: errorSource, AdTop: raw.Ads.ThreeShowTop.String(), AdDown: raw.Ads.ThreeShowDown.String()}
	for _, row := range raw.Chat {
		source.Chat = append(source.Chat, frontend.WaBaoOriginalChatSource{Nickname: row.Nickname, Content: row.Content})
	}
	return source
}

func (s *NativeGamesPagePresentation) ConvertWaBaoOriginalBody(ctx context.Context, r *http.Request, p NativeWaBaoRequest, v frontend.WaBaoView, modules NativeHomepageModuleTargetSource, bindings NativeWaBaoBindings) (*frontend.HomepageContent, error) {
	state := p.originalBody
	if s == nil || state == nil || p.resolved == nil || r == nil || r.URL == nil || state.Request != r || state.Page != v.Page || p.page != v.Page || state.ConversionAttempted || r.URL.Path != nativeWaBaoPath(v.Page) ||
		v.Page != frontend.WaBaoIndex && v.Page != frontend.WaBaoHistory || v.SiteID != p.Context.SiteID || v.ClassID != p.Context.ClassID || v.SID != p.Context.SID || bindings.Engine == nil {
		return nil, auth.ErrNativeWaBaoDependency
	}
	source := frontend.WaBaoOriginalBodySource{Error: state.ErrorSource}
	if v.Page == frontend.WaBaoIndex {
		if v.Index == nil || state.Index == nil || state.Index.Ads == nil || state.Index.Ads != p.indexAds || (state.Index.Show > 0) != v.Index.ChatShown || len(state.Index.Chat) != len(v.Index.ChatRows) {
			return nil, auth.ErrNativeWaBaoDependency
		}
		source = nativeWaBaoOriginalIndexSource(*state.Index, state.ErrorSource)
	}
	var body bytes.Buffer
	if err := frontend.NativeWaBaoConversionSource(&body, v, source); err != nil {
		return nil, err
	}
	state.ConversionAttempted = true
	class := auth.ClassInfo{}
	if p.resolved.class != nil {
		class = *p.resolved.class
	}
	return s.convertWithControls(ctx, r, p.Values, *p.resolved, class, body.String(), modules, nativeWaBaoOriginalControls{Bindings: bindings})
}

func (s NativeWaBaoService) finishOriginalBody(ctx context.Context, r *http.Request, p NativeWaBaoRequest, v *frontend.WaBaoView) error {
	if p.originalBody == nil {
		return nil
	}
	if s.WholeBody == nil || v == nil || v.ConvertedBody != nil {
		return auth.ErrNativeWaBaoDependency
	}
	body, err := s.WholeBody.ConvertWaBaoOriginalBody(ctx, r, p, *v, s.ModuleTargets, s.Bindings)
	if err != nil {
		return err
	}
	if body == nil {
		return errors.Join(auth.ErrNativeWaBaoDependency, ErrNativeHomepagePending)
	}
	v.ConvertedBody = body
	v.Error, v.FinalError, v.Pagination, v.AdTop, v.AdDown = nil, nil, nil, nil, nil
	if v.Index != nil {
		for i := range v.Index.ChatRows {
			v.Index.ChatRows[i].Nickname, v.Index.ChatRows[i].Content = nil, nil
		}
	}
	return nil
}
