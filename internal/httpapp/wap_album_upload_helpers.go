package httpapp

import (
	"errors"
	"fmt"
	"math"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func NewWAPAlbumUploadPageReference(settings *legacy.AppSettings) *auth.WAPAlbumUploadReferencePageStatics {
	return auth.NewWAPAlbumUploadReferencePageStatics(auth.WAPAlbumUploadReferencePageSteps{Config: settings.GetAppString})
}

func (f LegacyFlow) initializeAlbumUploadPageReference(s *auth.WAPAlbumUploadState) error {
	if !f.ReferencePostTemplate || f.WAPAlbumUploadPageReference == nil {
		return nil
	}
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	owner := f.WAPAlbumUploadPageReference
	if owner.Common() != f.WAPStatics {
		return fmt.Errorf("%w: selected S PageWap static pointer", auth.ErrWAPAlbumUploadPending)
	}
	if err := owner.Ensure(); err != nil {
		return err
	}
	s.PageStatics = owner.Common()
	return nil
}

func (f LegacyFlow) bindAlbumUploadHelpers(h *WAPHomepageHTTP, p auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	toolEnsure := func() error {
		if f.WAPCache == nil {
			return fmt.Errorf("%w: upload WapTool static owner", auth.ErrWAPAlbumUploadPending)
		}
		return f.WAPCache.Ensure()
	}
	if p.NewRandom == nil {
		p.NewRandom = f.newWAPRandom
	}
	if p.IsNotChinese == nil {
		p.IsNotChinese = func(value legacy.Text) (bool, error) {
			if err := toolEnsure(); err != nil {
				return false, err
			}
			return legacy.CLRIsNotChineseZhCN(value)
		}
	}
	if p.SiteDefault == nil {
		modelText := p.ModelText
		p.SiteDefault = func(owner any, slot int64) (legacy.Text, error) {
			if modelText == nil {
				return nil, fmt.Errorf("%w: upload Site.Version", auth.ErrWAPAlbumUploadPending)
			}
			version, err := modelText(owner, "Version")
			if err != nil {
				return nil, err
			}
			if err := toolEnsure(); err != nil {
				return nil, err
			}
			if slot < math.MinInt32 || slot > math.MaxInt32 {
				return nil, fmt.Errorf("%w: upload SiteDefault Int32 slot", auth.ErrWAPAlbumUploadPending)
			}
			return legacy.WAPSiteDefault(version, int32(slot)), nil
		}
	}
	if p.Host == nil {
		p.Host = func() (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString("HTTP_HOST")) }
	}
	if f.ReferencePostTemplate {
		lower, startsWith, indexOf := p.Lower, p.StartsWith, p.IndexOf
		if p.ExtensionListed == nil {
			p.ExtensionListed = func(list, extension legacy.Text) (bool, error) {
				if err := toolEnsure(); err != nil {
					return false, err
				}
				return auth.WAPAlbumUploadExtensionListed(list, extension, lower)
			}
		}
		if p.DangerousExtension == nil {
			pageOwner := f.WAPAlbumUploadPageReference
			p.DangerousExtension = func(extension legacy.Text) (bool, error) {
				if err := pageOwner.Ensure(); err != nil {
					return false, err
				}
				return auth.WAPAlbumUploadDangerousExtension(extension, lower, startsWith, indexOf)
			}
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, legacy.ErrLegacyTickCountPending) || errors.Is(err, legacy.ErrWAPGDIPending) || prior != nil && prior(err)
	}
	return p
}
