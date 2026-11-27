package httpapp

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

type NativeMemberDeploymentResolver interface {
	ResolveNativeMemberDeployment(context.Context, *http.Request, time.Time) (*auth.NativeMemberSiteDeployment, error)
}

// This uses the already configured Go-owned authority. It neither issues a
// grant nor reads a vendor DLL/key, and never guesses a version from CSS/Host.
type NativeMemberDeploymentSource struct {
	Authority *licensing.Authority
	Settings  *legacy.AppSettings
}

func (s NativeMemberDeploymentSource) ResolveNativeMemberDeployment(ctx context.Context, r *http.Request, now time.Time) (*auth.NativeMemberSiteDeployment, error) {
	if ctx == nil || r == nil || r.Host == "" || s.Authority == nil || s.Settings == nil {
		return nil, ErrNativeMemberEnvelopeDependencies
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	defaultSite, err := s.Settings.GetAppString(legacy.TextFromString("KL_Default_Siteid"))
	if err != nil {
		return nil, err
	}
	baoma, err := s.Settings.GetAppString(legacy.TextFromString("KL_BaoMa_Color_Red"))
	if err != nil {
		return nil, err
	}
	result := &auth.NativeMemberSiteDeployment{DefaultSiteID: defaultSite.String(), BaoMaColorRed: baoma.String(), Version: "0", SiteID: "0"}
	claims, err := s.Authority.ActiveDeployment(licensing.HostDomain(r.Host), now)
	if err != nil {
		if errors.Is(err, licensing.ErrSelfUnknown) || errors.Is(err, licensing.ErrSelfSignature) ||
			errors.Is(err, licensing.ErrSelfBinding) || errors.Is(err, licensing.ErrSelfExpired) || errors.Is(err, licensing.ErrSelfRevoked) {
			return result, nil
		}
		return nil, err
	}
	result.Version, result.SiteID = claims.Version, strconv.FormatInt(claims.SiteID, 10)
	return result, nil
}
