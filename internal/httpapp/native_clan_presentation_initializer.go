package httpapp

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

var ErrNativeClanPresentationInitialization = errors.New("native Clan presentation initialization failed")

// Deployment licensing is the existing real Go Authority, never posted input,
// display CSS/version, a vendor DLL, or assumed successful activation.
type NativeClanPresentationInitializer struct {
	pages      NativeMemberPages
	deployment NativeMemberDeploymentSource
	statics    *auth.WAPAlbumUploadReferencePageStatics
	cache      *auth.WAPCacheRuntime
	now        func() time.Time
	mu         sync.Mutex
}

type nativeClanInitializedPresentation struct {
	statics               *auth.WAPPageStaticValues
	authorization         auth.WAPSelfAuthorizationState
	wml                   *auth.WAPWMLContext
	normalTop, normalDown legacy.Text
	caption               legacy.Text
	random                auth.WAPChromeRandom
}

type NativeClanDemoPresentationError struct{}

func (*NativeClanDemoPresentationError) Error() string {
	return "original Clan template site cannot register members"
}

func newNativeClanPresentationInitializer(pages NativeMemberPages, cache *auth.WAPCacheRuntime, now func() time.Time) (*NativeClanPresentationInitializer, error) {
	deployment, ok := pages.Requests.Deployments.(NativeMemberDeploymentSource)
	if !ok || deployment.Authority == nil || deployment.Settings != pages.Settings || pages.Settings == nil || cache == nil || now == nil {
		return nil, ErrNativeClanPresentationInitialization
	}
	return &NativeClanPresentationInitializer{pages: pages, deployment: deployment, cache: cache, now: now, statics: auth.NewWAPAlbumUploadReferencePageStatics(auth.WAPAlbumUploadReferencePageSteps{Config: pages.Settings.GetAppString})}, nil
}

func (i *NativeClanPresentationInitializer) prepare(ctx context.Context, request *http.Request, page nativeMemberResolvedPage, frame NativeMemberRulesFrame, w *auth.WAPWMLContext, kind frontend.ClanTerminalKind) (*nativeClanInitializedPresentation, error) {
	if i == nil || ctx == nil || request == nil || frame.Request != request || frame.Site == nil || w == nil || page.chrome.ClanOriginal == nil || page.envelope.Site == nil {
		return nil, ErrNativeClanPresentationInitialization
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	mode := page.chrome.ClanOriginal
	if mode.ModeTop == nil || mode.ModeDown == nil {
		return nil, ErrNativeClanPresentationInitialization
	}
	if err := i.statics.Ensure(); err != nil {
		return nil, err
	}
	if err := i.cache.Ensure(); err != nil {
		return nil, err
	}
	claims, licenseErr := i.deployment.Authority.Active(licensing.HostDomain(request.Host), page.envelope.Site.SiteID, i.now())
	if licenseErr != nil && !errors.Is(licenseErr, licensing.ErrSelfUnknown) && !errors.Is(licenseErr, licensing.ErrSelfSignature) && !errors.Is(licenseErr, licensing.ErrSelfBinding) && !errors.Is(licenseErr, licensing.ErrSelfExpired) && !errors.Is(licenseErr, licensing.ErrSelfRevoked) {
		return nil, licenseErr
	}
	licensed := licenseErr == nil
	if licensed && (claims.Version != page.envelope.Deployment.Version || claims.SiteID != page.envelope.Site.SiteID) {
		return nil, ErrNativeClanPresentationInitialization
	}
	// One real default Framework Random belongs to this initialization. It is
	// shared by the reached source display branches; showTop owns another one.
	random, err := legacy.NewDefaultFrameworkRandom(legacy.EnvironmentTickCount)
	if err != nil {
		return nil, err
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	common := i.statics.Common()
	if common == nil {
		return nil, ErrNativeClanPresentationInitialization
	}
	if !licensed {
		common.CSSDivSysAdName = legacy.TextFromString("content")
		if err = i.cache.ApplyNativeClanFreeDisplayKillNone(); err != nil {
			return nil, err
		}
		pieces := nativeClanInitSplit(common.URLInfo, '|')
		if len(pieces) > 3 {
			common.PageTop, common.PageDown = slices.Clone(pieces[0]), slices.Clone(pieces[1])
		}
		if common.PageDown.String() == "" {
			common.PageDown = legacy.TextFromString("Powered by [url=http://site.example.invalid]site.example.invalid[/url]")
		}
	}
	statics := *common
	site := *frame.Site
	site.Sex, site.Age = 0, 0
	if len(mode.ModeTop) != 0 {
		site.Sex = 1
	}
	if len(mode.ModeDown) != 0 {
		site.Age = 1
	}
	class, ok := w.Class.(*auth.WAPClassModel)
	if !ok || class == nil {
		return nil, ErrNativeClanPresentationInitialization
	}
	classCopy := *class
	user, ok := w.User.(*auth.WAPUserModel)
	if !ok || user == nil {
		user = auth.NewWAPUserModel()
	}
	userCopy := *user
	version := nativeClanInitSplit(append(slices.Clone(site.Version), legacy.TextFromString("|||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||||")...), '|')
	if len(version) <= 17 {
		return nil, ErrNativeClanPresentationInitialization
	}
	if len(mode.ModeTop) != 0 {
		version[10] = slices.Clone(mode.ModeTop)
	}
	if len(mode.ModeDown) != 0 {
		version[11] = slices.Clone(mode.ModeDown)
	}
	deploymentVersion := page.envelope.Deployment.Version
	if licensed && (deploymentVersion == "2" || deploymentVersion == "3") && site.SiteID > 100 && site.SiteID < 201 {
		suffix := legacy.TextFromString("-site.example.invalid\u67ef\u6797\u7f51\u7ad9\u6a21\u677f")
		site.SiteName = append(slices.Clone(site.SiteName), suffix...)
		classCopy.Name = append(slices.Clone(classCopy.Name), suffix...)
		if err = nativeClanApplyTemplateDisplayAds(version, &statics, random); err != nil {
			return nil, err
		}
	}
	w.Site, w.Class, w.User = &site, &classCopy, &userCopy
	caption := slices.Clone(w.Title)
	// The latest base producer does not set wmlVo.title; showTop receives its
	// caption argument independently. Do not seed [title] from that argument.
	w.Title = legacy.TextFromString("")
	if len(mode.ModeTop) == 0 {
		if page.style.OriginalSource == nil {
			return nil, ErrNativeClanPresentationInitialization
		}
		w.CSS = slices.Clone(page.style.OriginalSource)
	} else {
		w.CSS = legacy.TextFromString("")
	}
	continuation, err := legacy.WAPPageURLWithCultureIndexOf(legacy.TextFromString(request.URL.Path), frame.Values, legacy.TextFromString(page.context.SiteID), i.pages.Matching.IndexOf)
	if err != nil {
		return nil, err
	}
	w.URL = continuation.Replace("wapindex.aspx?", "wapindex.html?")
	scheme := "http"
	if request.TLS != nil {
		scheme = "https"
	}
	w.HTTPStart = legacy.TextFromString(scheme + "://" + request.Host + "/")
	if version[17].String() == "1" {
		w.HTTPStart = legacy.TextFromString("/")
	}
	suffix := legacy.TextFromString("")
	kill, err := i.cache.Text("killNone")
	if err != nil {
		return nil, err
	}
	if kill.String() == "1" {
		n, err := random.NextRange(6000, 99999)
		if err != nil {
			return nil, err
		}
		suffix = legacy.TextFromString(strconv.Itoa(n))
	}
	if site.SiteID > 100 && site.SiteID < 111 {
		n, err := random.NextRange(6000, 99999)
		if err != nil {
			return nil, err
		}
		suffix = legacy.TextFromString(strconv.Itoa(n))
		if user.UserID > 1000 {
			return nil, &NativeClanDemoPresentationError{}
		}
	}
	state := &auth.WAPLoadBodyState{PageStatics: &statics, Site: &site, User: &userCopy, Class: &classCopy, WML: w, VersionValues: version}
	access := auth.WAPUserModelAccessors()
	if err = auth.ComposeWAPReferenceTailChrome(state, suffix, auth.WAPReferenceTailChromeSteps{
		CSSName: func() (legacy.Text, error) { return statics.CSSDivSysAdName, nil }, UserText: access.UserText, SiteText: access.UserText,
	}); err != nil {
		return nil, err
	}
	result := &nativeClanInitializedPresentation{statics: &statics, wml: w, normalTop: slices.Clone(w.GlobalTop), normalDown: slices.Clone(w.GlobalDown), caption: caption, random: random, authorization: auth.WAPSelfAuthorizationState{Host: licensing.HostDomain(request.Host), Active: licensed, Reason: licenseErr}}
	if licensed {
		result.authorization.Claims = claims
	}
	if kind == frontend.ClanTerminalTip {
		w.Money, w.Experience = 0, 0
		w.DefaultLang, w.ParentID, w.SiteUsername, w.CityCode = legacy.TextFromString("0"), legacy.TextFromString("0"), legacy.Text{}, legacy.Text{}
		w.ShowLink = legacy.TextFromString("1")
		w.ManagerLevel = legacy.TextFromString("02")
		if page.user != nil {
			w.ManagerLevel = legacy.TextFromString(page.user.ManagerLevel)
		}
		w.GlobalTop, w.GlobalDown = slices.Clone(statics.PageTop), slices.Clone(statics.PageDown)
		if len(mode.ModeTop) != 0 {
			w.GlobalTop = slices.Clone(mode.ModeTop)
		}
		if len(mode.ModeDown) != 0 {
			w.GlobalDown = slices.Clone(mode.ModeDown)
		}
	}
	return result, nil
}

func nativeClanInitSplit(value legacy.Text, separator uint16) []legacy.Text {
	var values []legacy.Text
	start := 0
	for index := 0; index <= len(value); index++ {
		if index == len(value) || value[index] == separator {
			values = append(values, append(legacy.Text{}, value[start:index]...))
			start = index + 1
		}
	}
	return values
}

func nativeClanApplyTemplateDisplayAds(values []legacy.Text, statics *auth.WAPPageStaticValues, random auth.WAPChromeRandom) error {
	pieces := nativeClanInitSplit(statics.URLInfo, '|')
	wrap := func(value legacy.Text) (legacy.Text, error) {
		name := statics.CSSDivSysAdName
		if len(name) == 0 {
			n, err := random.NextRange(6000, 99999)
			if err != nil {
				return nil, err
			}
			name = legacy.TextFromString("sysad" + strconv.Itoa(n))
		}
		result := append(legacy.TextFromString("[div="), name...)
		result = append(result, ']')
		result = append(result, value...)
		return append(result, legacy.TextFromString("[/div]")...), nil
	}
	if len(pieces) > 3 {
		if len(pieces[0].Trim()) != 0 {
			ad, err := wrap(pieces[0])
			if err != nil {
				return err
			}
			values[10] = append(ad, values[10]...)
		}
		if len(pieces[1].Trim()) != 0 {
			ad, err := wrap(pieces[1])
			if err != nil {
				return err
			}
			values[11] = append(values[11], ad...)
		}
	} else {
		ad, err := wrap(legacy.TextFromString("Powered by [url=http://site.example.invalid]site.example.invalid[/url]"))
		if err != nil {
			return err
		}
		values[11] = append(values[11], ad...)
	}
	lower, err := legacy.CLRLowerZhCN(values[11])
	if err != nil {
		return err
	}
	if !nativeClanInitContains(lower, legacy.TextFromString("kelink.com")) {
		ad, err := wrap(legacy.TextFromString("Powered by [url=http://site.example.invalid]site.example.invalid[/url]"))
		if err != nil {
			return err
		}
		values[11] = ad
	}
	return nil
}

func nativeClanInitContains(value, needle legacy.Text) bool {
	for index := 0; index+len(needle) <= len(value); index++ {
		if slices.Equal(value[index:index+len(needle)], needle) {
			return true
		}
	}
	return false
}
