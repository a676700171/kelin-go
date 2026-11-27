package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"kelin-go/internal/branding"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

var ErrWAPSelfAuthorizationPending = errors.New("PageWap self-owned authorization dependency is pending")

func wapSelfAuthorizationPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPSelfAuthorizationPending, name)
}

// This is deployment licensing, not member authentication or view permission.
type WAPSelfAuthorizationState struct {
	Host   string
	Active bool
	Claims licensing.SelfClaims
	Reason error
}

// Only verified self-owned claims can supply the original deployment defaults.
// Keep these private so posted fields cannot manufacture a deployment grant.
type WAPSelfDeployment struct {
	authority *licensing.Authority
	version   legacy.Text
	siteID    legacy.Text
}

// Derived pages read the same verified deployment selected by base Load.
func (d *WAPSelfDeployment) Version() (legacy.Text, error) {
	if d == nil || d.authority == nil {
		return nil, wapSelfAuthorizationPending("verified deployment version")
	}
	return append(legacy.Text{}, d.version...), nil
}

func knownWAPSelfLicenseFailure(err error) bool {
	return errors.Is(err, licensing.ErrSelfUnknown) || errors.Is(err, licensing.ErrSelfSignature) ||
		errors.Is(err, licensing.ErrSelfBinding) || errors.Is(err, licensing.ErrSelfExpired) ||
		errors.Is(err, licensing.ErrSelfRevoked)
}

func ReadWAPSelfDeployment(authority *licensing.Authority, httpHost string, now time.Time) (*WAPSelfDeployment, error) {
	if authority == nil {
		return nil, wapSelfAuthorizationPending("authority configuration")
	}
	deployment := &WAPSelfDeployment{authority: authority, version: legacy.TextFromString("0"), siteID: legacy.TextFromString("0")}
	claims, err := authority.ActiveDeployment(licensing.HostDomain(httpHost), now)
	if err != nil {
		if knownWAPSelfLicenseFailure(err) {
			return deployment, nil
		}
		return nil, err
	}
	deployment.version = legacy.TextFromString(claims.Version)
	deployment.siteID = legacy.TextFromString(strconv.FormatInt(claims.SiteID, 10))
	return deployment, nil
}

type WAPSelfAuthorizationSteps struct {
	Request        func() (*WAPLoadInputRequest, error)
	Clock          func() (time.Time, error)
	Model          WAPBodyUserSteps
	OfficialDomain string
	ObserveClass   func(model *WAPClassModel, property string, value any) error
}

// Replace the retired registration/domain/update interval, without touching
// sessions, membership, view permissions, database rows or remote services.
// Like the original registration marker, an invalid grant marks page titles;
// it is not a newly introduced lock of the whole website.
func ApplyWAPSelfAuthorization(s *WAPLoadBodyState, deployment *WAPSelfDeployment, p WAPSelfAuthorizationSteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if deployment == nil || deployment.authority == nil {
		return wapSelfAuthorizationPending("verified deployment selection")
	}
	if p.Request == nil {
		return wapSelfAuthorizationPending("Request")
	}
	r, err := p.Request()
	if err != nil {
		return err
	}
	if r == nil {
		return legacy.ErrCLRNullString
	}
	if r.ServerVariables == nil {
		return wapSelfAuthorizationPending("Request.ServerVariables")
	}
	variables, err := r.ServerVariables()
	if err != nil {
		return err
	}
	if variables == nil {
		return legacy.ErrCLRNullString
	}
	if variables.Get == nil {
		return wapSelfAuthorizationPending("ServerVariables[HTTP_HOST]")
	}
	host, err := variables.Get(legacy.TextFromString("HTTP_HOST"))
	if err != nil {
		return err
	}
	if host == nil {
		return legacy.ErrCLRNullString
	}
	if p.Clock == nil {
		return wapSelfAuthorizationPending("business clock")
	}
	now, err := p.Clock()
	if err != nil {
		return err
	}
	domain := licensing.HostDomain(host.String())
	siteID, parseErr := legacy.ParseInt64(s.SiteID.String())
	var claims licensing.SelfClaims
	if parseErr == nil {
		claims, err = deployment.authority.Active(domain, siteID, now)
	} else {
		err = licensing.ErrSelfBinding
	}
	if err != nil && !knownWAPSelfLicenseFailure(err) {
		return err
	}
	s.SelfAuthorization = WAPSelfAuthorizationState{Host: domain, Active: err == nil, Reason: err}
	if err == nil {
		s.SelfAuthorization.Claims = claims
		return nil
	}
	prefix := legacy.TextFromString("\u672a\u6fc0\u6d3b" + branding.Domain(p.OfficialDomain))
	site := s.Site
	if wapNullModelReference(site) {
		return legacy.ErrCLRNullString
	}
	if p.Model.UserText == nil || p.Model.SetText == nil {
		return wapSelfAuthorizationPending("site title accessors")
	}
	name, err := p.Model.UserText(s.Site, "sitename")
	if err != nil {
		return err
	}
	if err = p.Model.SetText(site, "sitename", concatWAPGateText(prefix, name)); err != nil {
		return err
	}
	class := s.Class
	if class == nil {
		return legacy.ErrCLRNullString
	}
	name = concatWAPGateText(prefix, s.Class.Name)
	if p.ObserveClass != nil {
		if err = p.ObserveClass(class, "classname", name); err != nil {
			return err
		}
	}
	class.Name = name
	return nil
}

type WAPLoadCompletionSteps struct {
	Deployment *WAPSelfDeployment
	// Production selection runs only after source/prelude/SID have completed.
	// A supplied direct Deployment retains the existing interval-fixture path.
	ResolveDeployment func() (*WAPSelfDeployment, error)
	OfficialDomain    string
	Tail              WAPLoadTailSteps
	// Opt-in lifecycle, never supplied by the retained account-page binders.
	ReferenceLayout *WAPReferenceLayoutLifecycle
}

// This composes state106 through Load's return on one frame. Earlier bootstrap
// and downstream page rendering remain mandatory; no HTTP route uses it yet.
func LoadWAPInputBodyClassTail(s *WAPLoadBodyState, input WAPLoadInputSteps, defaults WAPLoadDefaultsSteps, body WAPLoadBodySteps, class WAPLoadClassSteps, completion WAPLoadCompletionSteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	body.deferReferenceCSS = completion.ReferenceLayout != nil
	deployment := completion.Deployment
	if deployment == nil && completion.ResolveDeployment != nil {
		if err := LoadWAPInput(s, input); err != nil {
			return err
		}
		var err error
		deployment, err = completion.ResolveDeployment()
		if err != nil {
			return err
		}
		if deployment == nil || deployment.authority == nil {
			return wapSelfAuthorizationPending("verified deployment selection")
		}
		defaults.DeploymentVersion, defaults.DeploymentSiteID = deployment.version, deployment.siteID
		body.RequestValue = input.Source.RequestValue
		if err := LoadWAPDefaultsBody(s, s.HostPrefix, defaults, body); err != nil {
			return err
		}
		class.Request, class.ShowTip, class.Site = input.Source.Request, body.ShowTip, body.User
		if err := LoadWAPClass(s, class); err != nil {
			return err
		}
	} else {
		if deployment == nil || deployment.authority == nil {
			return wapSelfAuthorizationPending("verified deployment selection")
		}
		defaults.DeploymentVersion, defaults.DeploymentSiteID = deployment.version, deployment.siteID
		if err := LoadWAPInputBodyClass(s, input, defaults, body, class); err != nil {
			return err
		}
	}
	reference := completion.ReferenceLayout
	if reference != nil && !textEqual(s.Ver, "1") {
		if reference.Prepare == nil {
			return fmt.Errorf("%w: pre-authorization layout", ErrWAPReferencePageModePending)
		}
		if err := reference.Prepare(s); err != nil {
			return err
		}
	}
	if err := ApplyWAPSelfAuthorization(s, deployment, WAPSelfAuthorizationSteps{
		Request: input.Source.Request, Clock: body.Clock, Model: body.User,
		OfficialDomain: completion.OfficialDomain, ObserveClass: class.ObserveSet,
	}); err != nil {
		return err
	}
	tail := completion.Tail
	tail.UserText, tail.UserNumber = body.User.UserText, body.User.UserNumber
	tail.RequestValue, tail.Session, tail.Now = input.Source.RequestValue, input.SID.Session, body.Clock
	tail.ClassParent = func(model any) (int64, error) { return model.(*WAPClassModel).ParentID, nil }
	tail.Request = func() (*WAPLoadTailRequest, error) {
		if input.Source.Request == nil {
			return nil, wapLoadTailPending("Request")
		}
		r, err := input.Source.Request()
		if err != nil || r == nil {
			return nil, err
		}
		return &WAPLoadTailRequest{Cookies: r.Cookies}, nil
	}
	tail.Response = func() (*WAPIndexRedirect, error) {
		if body.Response == nil {
			return nil, wapLoadTailPending("Response")
		}
		r, err := body.Response()
		if err != nil || r == nil {
			return nil, err
		}
		return &WAPIndexRedirect{Redirect: r.Redirect}, nil
	}
	if reference != nil && !textEqual(s.Ver, "1") {
		if reference.Tail == nil {
			return fmt.Errorf("%w: reference layout tail", ErrWAPReferencePageModePending)
		}
		return reference.Tail(s, tail)
	}
	return LoadWAPLiveTail(s, tail)
}
