package httpapp

import (
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Original PageWap cctor reads these once, while InstanceName is looked up
// again at each BLL constructor. Retired vendor fields are not reintroduced.
type WAPPageStatics = auth.WAPPageStaticValues

func NewWAPPageStatics(settings *legacy.AppSettings) (*WAPPageStatics, error) {
	s := &WAPPageStatics{}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{
		{"KL_DelOnlineTime", &s.DelOnlineTime}, {"KL_PAGE_TOP", &s.PageTop}, {"KL_PAGE_DOWN", &s.PageDown},
		{"KL_PAGE_NOTVIP_TOP", &s.NotVIPTop}, {"KL_PAGE_NOTVIP_DOWN", &s.NotVIPDown},
		{"KL_CHECKCODE", &s.CheckCode}, {"KL_In_Open", &s.InOpen}, {"KL_Open_Web", &s.OpenWeb},
		{"KL_CloseWeb_Tip", &s.CloseTip}, {"KL_Open_Redirect", &s.OpenRedirect},
	} {
		value, err := settings.GetAppString(legacy.TextFromString(field.name))
		if err != nil {
			return nil, err
		}
		*field.out = value
	}
	s.DomainCache = &auth.WAPPageDomainCache{}
	return s, nil
}

func (f LegacyFlow) bindHomepageConfig(p auth.WAPHomepageSteps, web auth.WAPLiveIndexWebSteps) (auth.WAPHomepageSteps, auth.WAPLiveIndexWebSteps) {
	p.Defaults.MoneyName = auth.WAPSiteMoneyName
	p = f.bindHomepageVersion(p)
	if f.WAPSettings != nil {
		read := func(name legacy.Text) (legacy.Text, error) {
			value, err := f.WAPSettings.GetAppString(name)
			if err != nil {
				return nil, fmt.Errorf("%w: appSettings: %w", auth.ErrWAPBootstrapPending, err)
			}
			return value, nil
		}
		p.Bootstrap.Config = func(name string) (legacy.Text, error) { return read(legacy.TextFromString(name)) }
		web.Template.Config = read
	}
	if f.WAPStatics != nil {
		p.Bootstrap.CloseTip = func() (legacy.Text, error) { return f.WAPStatics.CloseTip, nil }
		web.OpenWeb = func() (legacy.Text, error) { return f.WAPStatics.OpenWeb, nil }
	}
	return p, web
}
