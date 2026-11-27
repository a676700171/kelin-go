package httpapp

import (
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Uses the already-open self-owned authority, never a new state file, issuer,
// vendor license or member grant. Host and clock are read at the reached edge.
func (f LegacyFlow) homepageDeployment(request func() (*auth.WAPLoadInputRequest, error), clock func() (time.Time, error)) func() (*auth.WAPSelfDeployment, error) {
	return func() (*auth.WAPSelfDeployment, error) {
		if request == nil {
			return nil, wapHomepageHTTPPending("deployment Request")
		}
		r, err := request()
		if err != nil {
			return nil, err
		}
		if r == nil {
			return nil, legacy.ErrCLRNullString
		}
		if r.ServerVariables == nil {
			return nil, wapHomepageHTTPPending("deployment Request.ServerVariables")
		}
		variables, err := r.ServerVariables()
		if err != nil {
			return nil, err
		}
		if variables == nil {
			return nil, legacy.ErrCLRNullString
		}
		if variables.Get == nil {
			return nil, wapHomepageHTTPPending("deployment ServerVariables[HTTP_HOST]")
		}
		host, err := variables.Get(legacy.TextFromString("HTTP_HOST"))
		if err != nil {
			return nil, err
		}
		if host == nil {
			return nil, legacy.ErrCLRNullString
		}
		if clock == nil {
			return nil, wapHomepageHTTPPending("deployment business clock")
		}
		now, err := clock()
		if err != nil {
			return nil, err
		}
		return auth.ReadWAPSelfDeployment(f.SelfLicenses, host.String(), now)
	}
}

// Call after Request and Body.Clock are bound to this request's live adapters.
// Binding itself performs no host, clock, authority or transport operation.
func (f LegacyFlow) bindHomepageDeployment(p auth.WAPHomepageSteps) auth.WAPHomepageSteps {
	if p.Completion.Deployment == nil {
		p.Completion.ResolveDeployment = f.homepageDeployment(p.Input.Source.Request, p.Body.Clock)
	}
	p.Completion.OfficialDomain = f.OfficialDomain
	return p
}
