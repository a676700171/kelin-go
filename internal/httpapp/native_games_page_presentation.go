package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// One process-lifetime real formatting/cache binding, shared by directory and
// waBao. It is not an identity conversion fallback or a second database pool.
type NativeGamesPagePresentation struct {
	formatting NativeMemberRulesFormatting
	siteStore  auth.NativeMemberRulesStore
	pages      NativeMemberPages
}

func NewNativeGamesPagePresentation(users repository.Users, pages NativeMemberPages, formatting NativeMemberRulesFormatting) (*NativeGamesPagePresentation, error) {
	if users.DB == nil || users.Timeout <= 0 || pages.Settings == nil || pages.Matching.IndexOf == nil || formatting.WML == nil || formatting.StepBuilder == nil {
		return nil, ErrNativeMemberRulesFormatting
	}
	return &NativeGamesPagePresentation{formatting: formatting, siteStore: repository.NativeMemberRulesRepository{Users: users}, pages: pages}, nil
}

func nativeGamesDisplayContext(page nativeMemberResolvedPage, w *auth.WAPWMLContext, class auth.ClassInfo) error {
	if w == nil || page.envelope.Site == nil {
		return ErrNativeMemberRulesFormatting
	}
	x := legacy.TextFromString
	w.Class, w.ParentID, w.Title = auth.WAPClassModelFromInfo(&class), x(strconv.FormatInt(class.ParentID, 10)), x(class.Name)
	w.CS, w.MyUA, w.IP = append(legacy.Text{}, page.envelope.SIDFields.CS...), append(legacy.Text{}, page.myUA...), x(page.ip)
	if page.envelope.Identity.Member != nil {
		w.SID1 = page.envelope.Identity.Member.SID1()
	} else {
		w.SID1 = legacy.Text{}
	}
	w.ShowLink = append(legacy.Text{}, legacy.WAPSiteDefault(legacy.TextFromString(page.envelope.Site.Version), 6)...)
	return nil
}

func (s *NativeGamesPagePresentation) convert(ctx context.Context, r *http.Request, values legacy.RequestValues, page nativeMemberResolvedPage, class auth.ClassInfo, source string, modules NativeHomepageModuleTargetSource) (*frontend.HomepageContent, error) {
	return s.convertWithControls(ctx, r, values, page, class, source, modules, nil)
}

func (s *NativeGamesPagePresentation) convertWithControls(ctx context.Context, r *http.Request, values legacy.RequestValues, page nativeMemberResolvedPage, class auth.ClassInfo, source string, modules NativeHomepageModuleTargetSource, controls NativeGamesOriginalControlSource) (*frontend.HomepageContent, error) {
	return s.convertWithNavigation(ctx, r, values, page, class, source, modules, controls, nil)
}

func (s *NativeGamesPagePresentation) convertWithNavigation(ctx context.Context, r *http.Request, values legacy.RequestValues, page nativeMemberResolvedPage, class auth.ClassInfo, source string, modules NativeHomepageModuleTargetSource, controls NativeGamesOriginalControlSource, descriptors NativeOriginalNavigationDescriptorSource) (*frontend.HomepageContent, error) {
	if s == nil || ctx == nil || r == nil || r.URL == nil || page.envelope.Site == nil || page.access == NativeMemberLoginDenied || s.formatting.WML == nil || s.formatting.StepBuilder == nil || s.pages.Matching.IndexOf == nil || nativeMemberLoginMissing(s.siteStore) {
		return nil, ErrNativeMemberRulesFormatting
	}
	site, err := (NativeMemberRulesService{Store: s.siteStore}).rulesSite(ctx, page)
	if err != nil {
		return nil, err
	}
	frame := nativeMemberRulesFrame("games", r, values, page, site)
	frame.Class = &class
	// Latest class-zero games directory keeps an empty class model. The shared
	// member formatter validates nonempty class ownership; admit the original
	// no-class frame first, then install its empty display model below.
	if class.ClassID == 0 && class.UserID == 0 {
		frame.Class = nil
	}
	w, err := s.formatting.context(ctx, frame)
	if err != nil {
		return nil, err
	}
	if err = nativeGamesDisplayContext(page, w, class); err != nil {
		return nil, err
	}
	w.UA = legacy.TextFromString(r.UserAgent())
	steps, err := s.formatting.StepBuilder(ctx, frame)
	if err != nil {
		return nil, err
	}
	// The missing SID2 context is checked at its actual reached Extend stage,
	// after GetCodeWEB/GetAllMid may have introduced it from stored content.
	// A pre-scan of only the request's initial text would silently erase it.
	originalExtend := steps.Extend
	if originalExtend == nil {
		return nil, auth.ErrWAPToWMLPending
	}
	steps.Extend = func(value legacy.Text, context *auth.WAPWMLContext) (legacy.Text, error) {
		position, e := s.pages.Matching.IndexOf(value, legacy.TextFromString("[sid2]"))
		if e != nil {
			return nil, e
		}
		if position >= 0 {
			return nil, errors.Join(ErrNativeMemberRulesFormatting, auth.ErrWAPExtendPending)
		}
		return originalExtend(value, context)
	}
	converted, err := auth.ToWAPWML(legacy.TextFromString(source), w, steps)
	if err != nil {
		return nil, err
	}
	// The original conversion output is parsed once as DOM. Do not run the
	// homepage UBB translator again: literal brackets restored by ToWML must
	// remain literal, and a dynamic list must not execute twice.
	definition := nativeHomepageDefinition{content: &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}},
		page: page, class: class, resource: "/", forum: true, moduleTargets: modules, convertedControls: controls, convertedDescriptors: descriptors, ctx: ctx, forumDefinitions: map[string]*frontend.HomepageContent{}}
	context := map[string]string{"siteid": page.context.SiteID, "classid": page.context.ClassID, "sid": page.context.SID, "sitename": page.context.SiteName,
		"classname": class.Name, "nickname": w.Nickname.String(), "userid": w.UserID.String()}
	body, err := definition.convertedFragment(converted.String(), context)
	if err != nil {
		return nil, err
	}
	if strings.Contains(body, "native-widget-pending") || strings.Contains(body, "data-native-homepage-pending") {
		return nil, ErrNativeHomepagePending
	}
	definition.content.Template = body
	return definition.content, nil
}

func (s *NativeGamesPagePresentation) ConvertDirectory(ctx context.Context, r *http.Request, values legacy.RequestValues, page nativeMemberResolvedPage, class auth.ClassInfo, view frontend.NativeGamesDirectoryView, slots frontend.NativeGamesDirectorySourceSlots, modules NativeHomepageModuleTargetSource, controls NativeGamesDirectoryControls) (*frontend.HomepageContent, error) {
	var source bytes.Buffer
	if err := frontend.NativeGamesDirectoryConversionSource(&source, view, slots); err != nil {
		return nil, err
	}
	return s.convertWithControls(ctx, r, values, page, class, source.String(), modules, nativeGamesDirectoryOriginalControls{Controls: controls})
}
