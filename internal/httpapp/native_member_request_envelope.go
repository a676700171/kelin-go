package httpapp

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeMemberEnvelopeDependencies = errors.New("native member request envelope dependencies unavailable")
var ErrNativeMemberEnvelopeSite = errors.New("native member selected site unavailable")

type NativeMemberSiteReader interface {
	GetSiteInfo(context.Context, int64, time.Time) (*auth.SiteInfo, error)
}

// An envelope is a real data snapshot, NOT approval to render private data or
// execute a page. Site/class gates and migrated layout selection follow it.
type NativeMemberRequestEnvelope struct {
	SiteSelection auth.NativeMemberSiteResolution
	Deployment    auth.NativeMemberSiteDeployment
	Site          *auth.SiteInfo
	ClassID       legacy.Text
	SIDFields     auth.SIDReadState
	Identity      auth.NativeMemberIdentityResult
	SetCookies    []string
	RequestTime   time.Time
}

type NativeMemberRequestResolver struct {
	Sites       NativeMemberSiteReader
	Identities  auth.NativeMemberIdentityService
	Deployment  *auth.NativeMemberSiteDeployment
	Deployments NativeMemberDeploymentResolver
	// Bootstrap uses only global filters. Site/role filtering is built after
	// actual site/class/member reads, not inferred from the posted request.
	BootstrapFilter legacy.NativeMemberInputFilter
	Now             func() time.Time
}

var _ NativeMemberSiteReader = repository.Users{}

func (s NativeMemberRequestResolver) Resolve(ctx context.Context, r *http.Request, values legacy.RequestValues) (NativeMemberRequestEnvelope, error) {
	if ctx == nil || r == nil || r.URL == nil || r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") ||
		nativeMemberLoginMissing(s.Sites) || s.Identities.Store == nil || s.Now == nil ||
		(s.Deployment == nil && nativeMemberLoginMissing(s.Deployments)) ||
		(s.Deployment != nil && !nativeMemberLoginMissing(s.Deployments)) ||
		s.BootstrapFilter.HasSite || s.BootstrapFilter.SiteFilter != "" || s.BootstrapFilter.SiteList != 0 ||
		s.BootstrapFilter.Manager01 || s.BootstrapFilter.Manager04 {
		return NativeMemberRequestEnvelope{}, ErrNativeMemberEnvelopeDependencies
	}
	if err := ctx.Err(); err != nil {
		return NativeMemberRequestEnvelope{}, err
	}
	requestedSite, err := legacy.NativeMemberRequestValue(values, "siteid", s.BootstrapFilter)
	if err != nil {
		return NativeMemberRequestEnvelope{}, err
	}
	class, err := legacy.NativeMemberRequestValue(values, "classid", s.BootstrapFilter)
	if err != nil {
		return NativeMemberRequestEnvelope{}, err
	}
	if numeric, err := legacy.CLRIsNumericZhCN(class); err != nil {
		return NativeMemberRequestEnvelope{}, err
	} else if !numeric {
		class = legacy.TextFromString("0")
	}
	if classID, err := legacy.ParseCLRInt64ZhCN(class); err != nil || classID < 0 {
		return NativeMemberRequestEnvelope{}, ErrNativeMemberEnvelopeDependencies
	}
	requestedSID, err := legacy.NativeMemberRequestValue(values, "sid", s.BootstrapFilter)
	if err != nil {
		return NativeMemberRequestEnvelope{}, err
	}
	cookieName, err := nativeMemberSIDCookieName(r.Host)
	if err != nil {
		return NativeMemberRequestEnvelope{}, err
	}
	var cookieSID legacy.Text
	if cookie, err := r.Cookie(cookieName); err == nil {
		cookieSID, err = s.BootstrapFilter.ToHtm(legacy.TextFromString(cookie.Value))
		if err != nil {
			return NativeMemberRequestEnvelope{}, err
		}
	}
	merge, err := nativePublicDisplayMerge(values, requestedSID, cookieSID)
	if err != nil {
		return NativeMemberRequestEnvelope{}, err
	}
	// Read SID fields with site=0 to retain the decoded candidate separately.
	// ResolveNativeMemberSite alone decides whether that candidate may be used.
	fields := auth.SIDReadState{SIDTemp: merge.SID, SiteID: legacy.TextFromString("0"), SID1: legacy.Text{},
		Ver: legacy.Text{}, CS: legacy.TextFromString("0"), Lang: legacy.Text{}, MyUA: legacy.TextFromString("0"), Width: legacy.Text{},
		FID: legacy.Text{}, UserID: legacy.TextFromString("0"), SessionID: legacy.Text{}}
	if err := auth.ReadNativeMemberSIDFields(&fields); err != nil {
		return NativeMemberRequestEnvelope{}, err
	}
	now := s.Now()
	deployment := s.Deployment
	if !nativeMemberLoginMissing(s.Deployments) {
		deployment, err = s.Deployments.ResolveNativeMemberDeployment(ctx, r, now)
		if err != nil || deployment == nil {
			if err == nil {
				err = ErrNativeMemberEnvelopeDependencies
			}
			return NativeMemberRequestEnvelope{}, err
		}
	}
	selection, err := auth.ResolveNativeMemberSite(auth.NativeMemberSiteResolutionInput{
		RequestedSiteID: requestedSite, DecodedSIDSiteID: fields.SiteID, Deployment: deployment,
	})
	if err != nil {
		return NativeMemberRequestEnvelope{}, err
	}
	if !selection.LookupSite || selection.SiteID <= 0 {
		return NativeMemberRequestEnvelope{}, ErrNativeMemberEnvelopeSite
	}
	site, err := s.Sites.GetSiteInfo(ctx, selection.SiteID, now)
	if err != nil {
		return NativeMemberRequestEnvelope{}, err
	}
	if site == nil || site.UserID != selection.SiteID || site.SiteID != selection.SiteID {
		return NativeMemberRequestEnvelope{}, ErrNativeMemberEnvelopeSite
	}
	identity, err := s.Identities.Verify(ctx, selection.SiteID, fields.SID1)
	if err != nil {
		return NativeMemberRequestEnvelope{}, err
	}
	fields.SiteID = slices.Clone(selection.SiteText)
	copySite := *site
	result := NativeMemberRequestEnvelope{SiteSelection: selection, Deployment: *deployment, Site: &copySite, ClassID: slices.Clone(class),
		SIDFields: fields, Identity: identity, RequestTime: now}
	if merge.WriteCookie {
		expires, err := legacy.AddLegacyYear(now)
		if err != nil {
			return NativeMemberRequestEnvelope{}, err
		}
		cookie := (legacy.SIDCookie{Name: cookieName, Value: merge.CookieValue.String(), Expires: &expires}).Header()
		if err := nativeMemberLoginCookies([]string{cookie}); err != nil {
			return NativeMemberRequestEnvelope{}, err
		}
		result.SetCookies = []string{cookie}
	}
	return result, nil
}
