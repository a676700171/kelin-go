package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeClanFrameKey struct{}
type nativeClanFrame struct {
	service     *NativeClanService
	page        nativeMemberResolvedPage
	values      legacy.RequestValues
	class       auth.ClassInfo
	kind        frontend.ClanPageKind
	mode        frontend.ClanBodyMode
	after, web  frontend.ClanSourceText
	descriptors map[string]bool
	converted   atomic.Bool
}

func nativeClanDescriptorKey(method, target string) (string, error) {
	checked, err := frontend.NativePageURL(target)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(checked)
	if err != nil || u.IsAbs() || u.Host != "" || u.Fragment != "" {
		return "", repositoryClanPresentationError()
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", err
	}
	return method + " " + u.Path + "?" + q.Encode(), nil
}

func repositoryClanPresentationError() error {
	return errors.New("native clan presentation binding is unconfirmed")
}

func (f *nativeClanFrame) OriginalNativeDescriptor(method, target string, page frontend.PageContext) bool {
	if f == nil || !reflect.DeepEqual(page, f.page.context) {
		return false
	}
	key, err := nativeClanDescriptorKey(method, target)
	return err == nil && f.descriptors[key]
}

func nativeClanCollectDescriptors(value reflect.Value, out map[string]bool) {
	if !value.IsValid() {
		return
	}
	if value.Type() == reflect.TypeOf(frontend.ClanLink{}) {
		link := value.Interface().(frontend.ClanLink)
		if key, err := nativeClanDescriptorKey(http.MethodGet, link.URL); err == nil {
			out[key] = true
		}
		return
	}
	if value.Type() == reflect.TypeOf(frontend.ClanFormBinding{}) {
		form := value.Interface().(frontend.ClanFormBinding)
		if form.Bound {
			if key, err := nativeClanDescriptorKey(http.MethodPost, form.URL); err == nil {
				out[key] = true
			}
		}
		return
	}
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !value.IsNil() {
			nativeClanCollectDescriptors(value.Elem(), out)
		}
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if value.Field(i).CanInterface() {
				nativeClanCollectDescriptors(value.Field(i), out)
			}
		}
	case reflect.Array, reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			nativeClanCollectDescriptors(value.Index(i), out)
		}
	}
}

func (s *NativeClanService) bindFrame(r *http.Request, page nativeMemberResolvedPage, values legacy.RequestValues, class auth.ClassInfo, view frontend.ClanPageView, mode frontend.ClanBodyMode) {
	f := &nativeClanFrame{service: s, page: page, values: values, class: class, kind: view.Kind, mode: mode, descriptors: map[string]bool{}}
	switch view.Kind {
	case frontend.ClanMain, frontend.ClanHome, frontend.ClanProfile, frontend.ClanRule, frontend.ClanApp, frontend.ClanAdmins:
		f.after = view.Error
	}
	switch view.Kind {
	case frontend.ClanBuyMembers:
		f.web = view.BuyMembers.WebTemplate
	case frontend.ClanBuyPower:
		f.web = view.BuyPower.WebTemplate
	case frontend.ClanBuyAdminPower:
		f.web = view.BuyAdminPower.WebTemplate
	}
	nativeClanCollectDescriptors(reflect.ValueOf(view), f.descriptors)
	*r = *r.WithContext(context.WithValue(r.Context(), nativeClanFrameKey{}, f))
}

// This is the actual existing native ToWAPWML pipeline, reached only by whole
// bodies and purchase web shells. Direct response and raw purchases skip it.
func (s *NativeClanService) toWML(ctx context.Context, r *http.Request, f *nativeClanFrame, source string) (string, error) {
	p := s.Presentation
	if p == nil || p.formatting.WML == nil || p.formatting.StepBuilder == nil || p.pages.Matching.IndexOf == nil || nativeMemberLoginMissing(p.siteStore) {
		return "", ErrNativeMemberRulesFormatting
	}
	site, err := (NativeMemberRulesService{Store: p.siteStore}).rulesSite(ctx, f.page)
	if err != nil {
		return "", err
	}
	frame := nativeMemberRulesFrame("clan", r, f.values, f.page, site)
	frame.Class = &f.class
	if f.class.ClassID == 0 && f.class.UserID == 0 {
		frame.Class = nil
	}
	w, err := p.formatting.context(ctx, frame)
	if err != nil {
		return "", err
	}
	if err = nativeGamesDisplayContext(f.page, w, f.class); err != nil {
		return "", err
	}
	w.UA = legacy.TextFromString(r.UserAgent())
	steps, err := p.formatting.StepBuilder(ctx, frame)
	if err != nil {
		return "", err
	}
	originalExtend := steps.Extend
	if originalExtend == nil {
		return "", auth.ErrWAPToWMLPending
	}
	steps.Extend = func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		position, e := p.pages.Matching.IndexOf(value, legacy.TextFromString("[sid2]"))
		if e != nil {
			return nil, e
		}
		if position >= 0 {
			return nil, errors.Join(ErrNativeMemberRulesFormatting, auth.ErrWAPExtendPending)
		}
		return originalExtend(value, w)
	}
	converted, err := auth.ToWAPWML(legacy.TextFromString(source), w, steps)
	return converted.String(), err
}

func (s *NativeClanService) ConvertClanBody(ctx context.Context, r *http.Request, in frontend.ClanBodyInput) (*frontend.HomepageContent, error) {
	if s == nil || ctx == nil || r == nil {
		return nil, repositoryClanPresentationError()
	}
	f, ok := r.Context().Value(nativeClanFrameKey{}).(*nativeClanFrame)
	if !ok || f.service != s || in.Kind != f.kind || in.Mode != f.mode || in.SourceVersion != f.page.display.Ver.String() || !reflect.DeepEqual(in.Context, f.page.context) || !reflect.DeepEqual(in.AfterBody, f.after) || !reflect.DeepEqual(in.WebTemplate, f.web) || !f.converted.CompareAndSwap(false, true) {
		return nil, repositoryClanPresentationError()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var source string
	var err error
	switch in.Mode {
	case frontend.ClanBodyWhole:
		source, err = s.toWML(ctx, r, f, in.Body)
	case frontend.ClanBodyDirect, frontend.ClanBodyPurchase:
		source = in.Body
	case frontend.ClanBodyPurchaseWeb:
		if in.SourceVersion == "1" || in.WebTemplate.Value == nil || *in.WebTemplate.Value == "" {
			return nil, repositoryClanPresentationError()
		}
		source, err = s.toWML(ctx, r, f, *in.WebTemplate.Value)
		if err == nil {
			source = strings.ReplaceAll(source, "[view]", in.Body)
		}
	default:
		return nil, repositoryClanPresentationError()
	}
	if err != nil {
		return nil, err
	}
	if in.AfterBody.Value != nil {
		source += *in.AfterBody.Value
	}
	d := nativeHomepageDefinition{content: &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}}, page: f.page, class: f.class, resource: "/", forum: true, moduleTargets: s.ModuleTargets, convertedControls: s.Controls, convertedDescriptors: f, ctx: ctx, forumDefinitions: map[string]*frontend.HomepageContent{}}
	userid, nickname := "0", "\u6e38\u5ba2"
	if f.page.user != nil {
		userid = strconv.FormatInt(f.page.user.UserID, 10)
		nickname = f.page.user.Nickname
	}
	values := map[string]string{"siteid": f.page.context.SiteID, "classid": f.page.context.ClassID, "sid": f.page.context.SID, "sitename": f.page.context.SiteName, "classname": f.class.Name, "nickname": nickname, "userid": userid}
	body, err := d.convertedFragment(source, values)
	if err != nil {
		return nil, err
	}
	if strings.Contains(body, "native-widget-pending") || strings.Contains(body, "data-native-homepage-pending") {
		return nil, ErrNativeHomepagePending
	}
	d.content.Template = body
	return d.content, nil
}
