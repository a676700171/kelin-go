package httpapp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapReferenceLayoutFlags struct{ top, down int64 }
type wapReferenceLayoutFrame struct {
	Mode                *auth.WAPReferencePageModeState
	flags               map[*auth.WAPUserModel]wapReferenceLayoutFlags
	prepared, completed bool
}

func (v *wapReferenceLayoutFrame) setFlag(site any, name string, value int64) error {
	m, ok := site.(*auth.WAPUserModel)
	if !ok || m == nil {
		return auth.ErrWAPReferencePageModePending
	}
	if v.flags == nil {
		v.flags = make(map[*auth.WAPUserModel]wapReferenceLayoutFlags)
	}
	flags := v.flags[m]
	switch name {
	case "sex":
		flags.top = value
	case "age":
		flags.down = value
	default:
		return auth.ErrWAPReferencePageModePending
	}
	v.flags[m] = flags
	return nil
}

func (v *wapReferenceLayoutFrame) flag(site any, name string) (int64, error) {
	m, ok := site.(*auth.WAPUserModel)
	if !ok || m == nil {
		return 0, auth.ErrWAPReferencePageModePending
	}
	switch name {
	case "sex":
		return v.flags[m].top, nil
	case "age":
		return v.flags[m].down, nil
	}
	return 0, auth.ErrWAPReferencePageModePending
}

func referenceLayoutCollection(h *WAPHomepageHTTP, name string) (legacy.Values, error) {
	v, err := h.Values()
	if err != nil {
		return nil, err
	}
	switch name {
	case "QueryString":
		return v.Query, nil
	case "Form":
		return v.Form, nil
	}
	return nil, auth.ErrWAPReferencePageModePending
}

func referenceLayoutAllKeys(values legacy.Values) ([]legacy.Text, error) {
	var keys []legacy.Text
	seen, null := map[string]bool{}, false
	for _, field := range values {
		if field.Name == nil {
			if !null {
				keys = append(keys, nil)
				null = true
			}
			continue
		}
		for _, u := range field.Name {
			if u > 127 {
				return nil, fmt.Errorf("%w: non-ASCII NameValueCollection comparer", auth.ErrWAPReferencePageModePending)
			}
		}
		key := strings.ToLower(field.Name.String())
		if !seen[key] {
			seen[key] = true
			keys = append(keys, slices.Clone(field.Name))
		}
	}
	return keys, nil
}

func (f LegacyFlow) referenceLayoutPageSteps(ctx context.Context, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPReferencePageModeSteps {
	return auth.WAPReferencePageModeSteps{
		Models: func(site legacy.Text) ([]*auth.WAPReferencePageModel, error) {
			return f.referenceLayoutModels(ctx, site)
		},
		RequestValue: base.Input.Source.RequestValue,
		ServerURL:    func() (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString("URL")) },
		RequestType: func() (legacy.Text, error) {
			r, err := h.incoming()
			if err != nil {
				return nil, err
			}
			return legacy.TextFromString(r.Method), nil
		},
		AllKeys: func(name string) ([]legacy.Text, error) {
			values, err := referenceLayoutCollection(h, name)
			if err != nil {
				return nil, err
			}
			return referenceLayoutAllKeys(values)
		},
		Value: func(name string, key legacy.Text) (legacy.Text, error) {
			values, err := referenceLayoutCollection(h, name)
			if err != nil {
				return nil, err
			}
			if _, err := referenceLayoutAllKeys(values); err != nil {
				return nil, err
			}
			return values.Get(key.String()), nil
		},
		Culture: auth.NewWAPCultureSteps(f.Culture),
		Ancestors: func(site legacy.Text, count int32, class, parent legacy.Text) (legacy.Text, error) {
			return auth.GetWAPReferenceClassAncestors(site, count, class, parent, f.WAPCache.ReferenceClassAncestorSteps(ctx))
		},
		Include: func(source, ver, site legacy.Text, typ int64, w *auth.WAPWMLContext) (legacy.Text, error) {
			return f.referenceLayoutInclude(ctx, source, ver, site, typ, w)
		},
		Transfer: newWAPReferenceLayoutTransfer,
	}
}

// Only reference Book_List/Book_View/Book_Re call this binder. It does not execute Load,
// read the database, open a Session, or modify old account-page steps.
func (f LegacyFlow) bindReferenceLayout(ctx context.Context, s *auth.WAPLoadBodyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) (auth.WAPHomepageSteps, *wapReferenceLayoutFrame) {
	x := legacy.TextFromString
	if base.Body.GuestPresentation == nil {
		base.Body.GuestPresentation = auth.ApplyWAPReferenceGuestContentSize
	}
	autoVersion := base.Defaults.AutoVersion
	base.Defaults.LatestLayoutSelector = func(version, ua, fallback legacy.Text) (legacy.Text, error) {
		return auth.ResolveWAPReferenceLatestVersion(version, ua, fallback, autoVersion)
	}
	frame := &wapReferenceLayoutFrame{Mode: &auth.WAPReferencePageModeState{Top: x(""), Down: x(""), Center: x("")}}
	base.Completion.ReferenceLayout = &auth.WAPReferenceLayoutLifecycle{
		Prepare: func(current *auth.WAPLoadBodyState) error {
			if current != s {
				return auth.ErrWAPReferencePageModePending
			}
			if err := auth.PrepareWAPReferencePageMode(s, frame.Mode, auth.WAPReferencePageModePrepareSteps{
				Page: f.referenceLayoutPageSteps(ctx, h, base), URL: base.Completion.Tail.URL, LookupCSS: base.Body.LookupCSS,
			}); err != nil {
				return err
			}
			frame.prepared = true
			return nil
		},
		Tail: func(current *auth.WAPLoadBodyState, p auth.WAPLoadTailSteps) error {
			if current != s || !frame.prepared {
				return auth.ErrWAPReferencePageModePending
			}
			p.ReferenceLayout = &auth.WAPReferenceTailLayout{
				DelOnlineIfDue: func() error {
					return auth.RunWAPReferenceDelOnlineIfDue(s, f.referenceDelOnlineSteps(p))
				},
				Prefix: func() error {
					return auth.ApplyWAPReferenceTailPrefix(s, frame.Mode, auth.WAPReferenceTailPrefixSteps{
						RequestValue: p.RequestValue, Session: p.Session, Response: p.Response,
						SiteText: base.Body.User.UserText, SetSiteText: base.Body.User.SetText, SetPageModeFlag: frame.setFlag,
					})
				},
				Chrome: func(suffix legacy.Text) error {
					return auth.ComposeWAPReferenceTailChrome(s, suffix, auth.WAPReferenceTailChromeSteps{
						GlobalText: func(name string) (legacy.Text, error) {
							switch name {
							case "KL_CSS_DIV_SYSAD_Name":
								return f.referenceLayoutCSSName()
							case "KL_PAGE_TOP":
								if s.PageStatics != nil {
									return s.PageStatics.PageTop, nil
								}
								return s.GlobalTop, nil
							case "KL_PAGE_DOWN":
								if s.PageStatics != nil {
									return s.PageStatics.PageDown, nil
								}
								return s.GlobalDown, nil
							case "KL_PAGE_NOTVIP_TOP":
								if s.PageStatics != nil {
									return s.PageStatics.NotVIPTop, nil
								}
								return s.NonVIPTop, nil
							case "KL_PAGE_NOTVIP_DOWN":
								if s.PageStatics != nil {
									return s.PageStatics.NotVIPDown, nil
								}
								return s.NonVIPDown, nil
							}
							return nil, auth.ErrWAPReferencePageModePending
						},
						UserText: p.UserText, SiteText: p.UserText,
						ObserveContext: func(_ *auth.WAPWMLContext, name string, value any) error {
							if p.ObserveContext != nil {
								return p.ObserveContext(name, value)
							}
							return nil
						},
					})
				},
			}
			if err := auth.LoadWAPLiveTail(s, p); err != nil {
				return err
			}
			frame.completed = true
			return nil
		},
	}
	return base, frame
}
