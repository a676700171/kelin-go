package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberSiteResolutionDependencies = errors.New("native member site resolution configuration unavailable")

// These are resolved deployment values, not layout versions or a SID identity.
// Empty strings retain the latest source's empty-config branches.
type NativeMemberSiteDeployment struct {
	DefaultSiteID string
	BaoMaColorRed string
	Version       string
	SiteID        string
}

type NativeMemberSiteResolutionInput struct {
	RequestedSiteID  legacy.Text
	DecodedSIDSiteID legacy.Text // nil means SID decoding supplied no site field
	Deployment       *NativeMemberSiteDeployment
}

type NativeMemberSiteResolution struct {
	SiteText   legacy.Text
	SiteID     int64
	LookupSite bool
}

func nativeMemberNormalizeSite(value legacy.Text) (legacy.Text, error) {
	numeric, err := legacy.CLRIsNumericZhCN(value)
	if err != nil {
		return nil, err
	}
	if !numeric {
		return legacy.TextFromString("0"), nil
	}
	return slices.Clone(value), nil
}

// ResolveNativeMemberSite selects only the latest PageWap's site lookup input.
// It never authenticates the decoded SID, performs a lookup, or uses Session.
func ResolveNativeMemberSite(input NativeMemberSiteResolutionInput) (NativeMemberSiteResolution, error) {
	if input.Deployment == nil {
		return NativeMemberSiteResolution{}, ErrNativeMemberSiteResolutionDependencies
	}
	deployment := *input.Deployment
	sidSite := slices.Clone(input.DecodedSIDSiteID)
	site, err := nativeMemberNormalizeSite(input.RequestedSiteID)
	if err != nil {
		return NativeMemberSiteResolution{}, fmt.Errorf("native member site resolution request normalization: %w", err)
	}
	// The source compares the text "0", not the numeric value zero. "00" or
	// "+0" therefore do not select the decoded SID's site.
	if site.String() == "0" && input.DecodedSIDSiteID != nil {
		site, err = nativeMemberNormalizeSite(sidSite)
		if err != nil {
			return NativeMemberSiteResolution{}, fmt.Errorf("native member site resolution SID site normalization: %w", err)
		}
	}
	if deployment.DefaultSiteID != "" {
		site = legacy.TextFromString(deployment.DefaultSiteID)
	}
	if deployment.BaoMaColorRed != "" {
		site = legacy.TextFromString("1000")
	}
	if deployment.Version == "2" || deployment.Version == "3" {
		// This Parse precedes the later IsNumeric guard. An invalid configured
		// default can fail here; the forced deployment site is not parsed here.
		selected, parseErr := legacy.ParseCLRInt64ZhCN(site)
		if parseErr != nil {
			return NativeMemberSiteResolution{}, fmt.Errorf("native member site resolution deployment range: %w", parseErr)
		}
		if selected > 200 || selected < 101 {
			site = legacy.TextFromString(deployment.SiteID)
		}
	}
	lookup := site.String() != "0"
	if lookup {
		// Preserve the original lookup decision before the final guard. An
		// invalid nonempty override normalizes to "0" but still enters lookup.
		site, err = nativeMemberNormalizeSite(site)
		if err != nil {
			return NativeMemberSiteResolution{}, fmt.Errorf("native member site resolution final normalization: %w", err)
		}
	}
	value, err := legacy.ParseCLRInt64ZhCN(site)
	if err != nil {
		return NativeMemberSiteResolution{}, fmt.Errorf("native member site resolution lookup value: %w", err)
	}
	return NativeMemberSiteResolution{SiteText: slices.Clone(site), SiteID: value, LookupSite: lookup}, nil
}
