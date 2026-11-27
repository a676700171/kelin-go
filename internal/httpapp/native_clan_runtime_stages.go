package httpapp

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var (
	ErrNativeClanWEBMigration  = errors.New("native Clan independent full-source WEB document migration is unconfirmed")
	ErrNativeClanCompactSource = errors.New("latest Clan compact purchase target field declaration is unresolved")
)

func (r *NativeClanRuntime) frame(ctx context.Context, request *http.Request, frame NativeMemberRulesFrame, w *auth.WAPWMLContext) (*nativeClanRuntimeRequest, error) {
	s, err := r.request(ctx, request)
	if err != nil {
		return nil, err
	}
	if frame.Request != request || !reflect.DeepEqual(frame.Page, s.page.context) || w == nil || frame.Site == nil || w.Site == nil {
		return nil, ErrNativeClanRuntime
	}
	return s, nil
}

func nativeClanRuntimeRefresh(w *auth.WAPWMLContext, starts auth.WAPCultureStartsWith) (legacy.Text, error) {
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	if w.Timer == nil || len(w.Timer) == 0 {
		return legacy.Text{}, nil
	}
	if w.URL == nil || starts == nil {
		return nil, ErrNativeClanRuntime
	}
	absolute, err := starts(w.URL, legacy.TextFromString("http"))
	if err != nil {
		return nil, err
	}
	url := slices.Clone(w.URL)
	if !absolute {
		url = append(slices.Clone(w.HTTPStart), w.URL...)
	}
	return legacy.TextFromString(w.Timer.String() + ";url=" + url.String()), nil
}

func (r *NativeClanRuntime) chromeSteps(ctx context.Context, frame NativeMemberRulesFrame) auth.WAPReferenceChromeSteps {
	x := legacy.TextFromString
	access := auth.WAPUserModelAccessors()
	return auth.WAPReferenceChromeSteps{
		ToWML: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			steps, err := r.service.terminalWMLSteps(ctx, frame)
			if err != nil {
				return nil, err
			}
			return auth.ToWAPWML(value, w, steps)
		},
		IndexOf: r.service.Pages.Matching.IndexOf, StartsWith: r.service.Pages.Matching.StartsWith,
		SiteText: access.UserText, SiteNumber: access.UserNumber,
		ClassName: func(value any) (legacy.Text, error) {
			model, ok := value.(*auth.WAPClassModel)
			if !ok || model == nil {
				return nil, legacy.ErrCLRNullString
			}
			return model.Name, nil
		},
		SiteDefault: nativeClanSourceSiteDefault,
		KillNone:    func() (legacy.Text, error) { return r.cache.Text("killNone") },
		NewRandom: func() (auth.WAPChromeRandom, error) {
			return legacy.NewDefaultFrameworkRandom(legacy.EnvironmentTickCount)
		},
		Day: func() (legacy.Text, error) { return x(r.now().In(legacy.Shanghai()).Format("20060102")), nil },
		IsPending: func(err error) bool {
			return errors.Is(err, auth.ErrWAPToWMLPending) || errors.Is(err, auth.ErrWAPExtendPending) || errors.Is(err, ErrNativeMemberPagePending)
		},
	}
}

func (r *NativeClanRuntime) Capture(ctx context.Context, request *http.Request, frame NativeMemberRulesFrame, w *auth.WAPWMLContext, kind frontend.ClanTerminalKind) (NativeClanTerminalOriginalSource, error) {
	s, err := r.frame(ctx, request, frame, w)
	if err != nil {
		return NativeClanTerminalOriginalSource{}, err
	}
	if s.top || s.web || s.down || kind != frontend.ClanTerminalTip && kind != frontend.ClanTerminalPassword {
		return NativeClanTerminalOriginalSource{}, ErrNativeClanRuntime
	}
	initialized, err := r.initializer.prepare(ctx, request, s.page, frame, w, kind)
	if err != nil {
		s.failed = err
		return NativeClanTerminalOriginalSource{}, err
	}
	s.presentation = initialized
	// Factory Timer is the actual inherited request-local value; never derive
	// refresh from generated markup or replace it with an assumed empty string.
	refresh, err := nativeClanRuntimeRefresh(w, r.service.Pages.Matching.StartsWith)
	if err != nil {
		return NativeClanTerminalOriginalSource{}, err
	}
	s.top, s.wml, s.terminal, s.refresh = true, w, kind, refresh.String()
	top, err := auth.ShowWAPReferenceTop(initialized.caption, w, r.chromeSteps(ctx, frame))
	if err != nil {
		s.failed = err
		return NativeClanTerminalOriginalSource{}, err
	}
	if top == nil || top.Text == nil {
		s.failed = ErrNativeClanTerminalSource
		return NativeClanTerminalOriginalSource{}, ErrNativeClanTerminalSource
	}
	return NativeClanTerminalOriginalSource{Top: slices.Clone(top.Text), InheritedRefresh: refresh}, nil
}

func (r *NativeClanRuntime) SelectWEB(ctx context.Context, request *http.Request, frame NativeMemberRulesFrame, w *auth.WAPWMLContext, kind frontend.ClanTerminalKind) (legacy.Text, *frontend.ClanTerminalDocument, error) {
	s, err := r.frame(ctx, request, frame, w)
	if err != nil {
		return nil, nil, err
	}
	if !s.top || s.web || s.down || s.wml != w || s.terminal != kind {
		return nil, nil, ErrNativeClanRuntime
	}
	s.web = true
	if kind == frontend.ClanTerminalTip {
		s.selected = legacy.Text{}
		return legacy.Text{}, nil, nil
	}
	selected, err := r.referenceWEB(ctx, s, w)
	if err != nil {
		s.failed = err
		return nil, nil, err
	}
	s.selected = slices.Clone(selected)
	return selected, nil, nil
}

func (r *NativeClanRuntime) CaptureDown(ctx context.Context, request *http.Request, frame NativeMemberRulesFrame, w *auth.WAPWMLContext, kind frontend.ClanTerminalKind) (legacy.Text, error) {
	s, err := r.frame(ctx, request, frame, w)
	if err != nil {
		return nil, err
	}
	if !s.top || !s.web || s.down || s.wml != w || s.terminal != kind || s.selected == nil || len(s.selected) != 0 {
		return nil, ErrNativeClanRuntime
	}
	s.down = true
	down, err := auth.ShowWAPReferenceDown(w, r.chromeSteps(ctx, frame))
	if err != nil {
		s.failed = err
		return nil, err
	}
	if down == nil || down.Text == nil {
		s.failed = ErrNativeClanTerminalSource
		return nil, ErrNativeClanTerminalSource
	}
	return slices.Clone(down.Text), nil
}

// Source expectation was prepared from the full actual source before this
// independent migration. No gate, conversion, CSS selection or source read
// repeats here; the original shell is retained around an independently typed
// frontend body and a separate one-use terminal Claim still follows.
func (r *NativeClanRuntime) MigrateWEB(ctx context.Context, request *http.Request, frame NativeMemberRulesFrame, source NativeClanTerminalOriginalSource, converted string, view frontend.ClanTerminalView) (NativeClanTerminalWEBMigration, error) {
	s, err := r.request(ctx, request)
	if err != nil {
		return NativeClanTerminalWEBMigration{}, err
	}
	if frame.Request != request || !reflect.DeepEqual(frame.Page, s.page.context) || !s.top || !s.web || s.migrated || s.presentation == nil || view.Kind != s.terminal || view.Page != s.kind || view.Source == nil || source.ExpectedWEB == nil || source.ExpectedWEB.Original == nil || source.InheritedRefresh.String() != s.refresh || source.ExpectedWEB.RefreshContent != s.refresh || !slices.Equal(source.WEB, s.selected) || (len(s.selected) == 0) != s.down {
		return NativeClanTerminalWEBMigration{}, ErrNativeClanRuntime
	}
	if source.ExpectedWEB.Original.Source != converted {
		return NativeClanTerminalWEBMigration{}, ErrNativeClanWEBMigration
	}
	doc, err := frontend.MigrateClanOriginalTerminalDocument(view, converted, s.refresh)
	if err != nil {
		s.failed = err
		return NativeClanTerminalWEBMigration{}, err
	}
	s.expected = frontend.CloneClanTerminalDocument(source.ExpectedWEB)
	s.migrated = true
	return NativeClanTerminalWEBMigration{Document: doc}, nil
}

func (r *NativeClanRuntime) referenceWEB(ctx context.Context, s *nativeClanRuntimeRequest, w *auth.WAPWMLContext) (legacy.Text, error) {
	state := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{SiteID: legacy.TextFromString(s.page.context.SiteID), Ver: slices.Clone(s.page.display.Ver), CS: slices.Clone(s.page.envelope.SIDFields.CS)}, WML: w}
	steps := r.bll.BindTemplate(ctx, auth.WAPWebTemplateSteps{Config: r.service.Pages.Settings.GetAppString, CSS: func(site, cs legacy.Text) (legacy.Text, error) { return r.users.GetWAPWebCSS(ctx, site, cs) }, IndexOf: r.service.Pages.Matching.IndexOf, StartsWith: r.service.Pages.Matching.StartsWith})
	return auth.ShowNativeClanReferenceWEBView(state, legacy.TextFromString(s.page.context.ClassID), auth.WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return r.service.Pages.setting("KL_Open_Web") }, Template: steps})
}

func nativeClanRuntimePurchase(kind frontend.ClanPageKind) bool {
	return kind == frontend.ClanBuyMembers || kind == frontend.ClanBuyPower || kind == frontend.ClanBuyAdminPower
}

func (r *NativeClanRuntime) PurchaseWEB(ctx context.Context, request *http.Request, kind frontend.ClanPageKind, page frontend.PageContext) (legacy.Text, error) {
	s, err := r.request(ctx, request)
	if err != nil {
		return nil, err
	}
	if kind != s.kind || !nativeClanRuntimePurchase(kind) || !reflect.DeepEqual(page, s.page.context) || s.web {
		return nil, ErrNativeClanRuntime
	}
	s.web = true
	_, w, _, err := r.service.terminalEngine(ctx, request, s.page, s.values, s.class, frontend.ClanTerminalPassword, s.class.Name)
	if err != nil {
		return nil, err
	}
	continuation, err := r.LoginContinuation(ctx, request, kind, page)
	if err != nil {
		return nil, err
	}
	w.URL = continuation
	scheme := "http"
	if request.TLS != nil {
		scheme = "https"
	}
	w.HTTPStart = legacy.TextFromString(scheme + "://" + request.Host + "/")
	if legacy.WAPSiteDefault(legacy.TextFromString(s.page.envelope.Site.Version), 17).String() == "1" {
		w.HTTPStart = legacy.TextFromString("/")
	}
	return r.referenceWEB(ctx, s, w)
}

func (r *NativeClanRuntime) CompactPurchaseTarget(ctx context.Context, request *http.Request, kind frontend.ClanPageKind, page frontend.PageContext) (legacy.Text, error) {
	s, err := r.request(ctx, request)
	if err != nil {
		return nil, err
	}
	if kind != s.kind || !nativeClanRuntimePurchase(kind) || !reflect.DeepEqual(page, s.page.context) || s.page.display.Ver.String() != "1" {
		return nil, ErrNativeClanRuntime
	}
	return nil, ErrNativeClanCompactSource
}

func (r *NativeClanRuntime) ExceptionText(ctx context.Context, request *http.Request, cause error) (legacy.Text, error) {
	if _, err := r.request(ctx, request); err != nil {
		return nil, err
	}
	if cause == nil {
		return nil, ErrNativeClanRuntime
	}
	typeName, message := "", ""
	switch {
	case errors.Is(cause, legacy.ErrCLRFormat):
		typeName, message = "System.FormatException", "\u8f93\u5165\u5b57\u7b26\u4e32\u7684\u683c\u5f0f\u4e0d\u6b63\u786e\u3002"
	case errors.Is(cause, legacy.ErrCLROverflow):
		typeName, message = "System.OverflowException", "\u503c\u5bf9 Int64 \u800c\u8a00\u592a\u5927\u6216\u592a\u5c0f\u3002"
	case errors.Is(cause, legacy.ErrCLRNullString):
		typeName, message = "System.NullReferenceException", "\u672a\u5c06\u5bf9\u8c61\u5f15\u7528\u8bbe\u7f6e\u5230\u5bf9\u8c61\u7684\u5b9e\u4f8b\u3002"
	default:
		return nil, ErrNativeClanRuntime
	}
	return legacy.TextFromString(typeName + ": " + message), nil
}

func nativeClanSourceSiteDefault(value legacy.Text, index int32) (legacy.Text, error) {
	text := append(slices.Clone(value), legacy.TextFromString("||||||||||||||||||||||||||||||||||||||")...)
	if index < 0 {
		return legacy.TextFromString("0"), nil
	}
	start, slot := 0, int32(0)
	for i := 0; i <= len(text); i++ {
		if i == len(text) || text[i] == '|' {
			if slot == index {
				return append(legacy.Text{}, text[start:i]...), nil
			}
			slot++
			start = i + 1
		}
	}
	return legacy.TextFromString("0"), nil
}
