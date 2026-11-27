package auth

import (
	"fmt"
	"slices"
	"sync"

	"kelin-go/internal/legacy"
)

type WAPAlbumUploadReferencePageSteps struct {
	// Config is the GetAppString boundary, not raw appSettings lookup.
	Config func(legacy.Text) (legacy.Text, error)
}

type WAPAlbumUploadReferencePageStatics struct {
	common *WAPPageStaticValues
	steps  WAPAlbumUploadReferencePageSteps
	once   sync.Once
	err    error
}

type WAPPageInitializationError struct{ Cause error }

func (e *WAPPageInitializationError) Error() string {
	return "original PageWap static initialization failed"
}
func (e *WAPPageInitializationError) Unwrap() error   { return e.Cause }
func (e *WAPPageInitializationError) CLRType() string { return "System.TypeInitializationException" }

func NewWAPAlbumUploadReferencePageStatics(p WAPAlbumUploadReferencePageSteps) *WAPAlbumUploadReferencePageStatics {
	// DomainCache is an existing Go companion, not an extra S cctor statement
	// or a binding of the five dormant registration/domain strings below.
	return &WAPAlbumUploadReferencePageStatics{common: &WAPPageStaticValues{DomainCache: &WAPPageDomainCache{}}, steps: p}
}

func (r *WAPAlbumUploadReferencePageStatics) Common() *WAPPageStaticValues {
	if r == nil {
		return nil
	}
	return r.common
}

func (r *WAPAlbumUploadReferencePageStatics) Ensure() error {
	if r == nil || r.common == nil {
		return fmt.Errorf("%w: S PageWap static owner", ErrWAPAlbumUploadPending)
	}
	r.once.Do(func() {
		if err := r.initialize(); err != nil {
			r.err = &WAPPageInitializationError{Cause: err}
		}
	})
	return r.err
}

func (r *WAPAlbumUploadReferencePageStatics) fields() []struct {
	name string
	out  *legacy.Text
} {
	s := r.common
	return []struct {
		name string
		out  *legacy.Text
	}{
		{"KL_DelOnlineTime", &s.DelOnlineTime}, {"KL_PAGE_TOP", &s.PageTop},
		{"KL_PAGE_DOWN", &s.PageDown}, {"KL_PAGE_NOTVIP_TOP", &s.NotVIPTop},
		{"KL_PAGE_NOTVIP_DOWN", &s.NotVIPDown}, {"KL_CHECKCODE", &s.CheckCode},
		{"KL_CSS_DIV_SYSAD_Name", &s.CSSDivSysAdName}, {"KL_In_Open", &s.InOpen},
		{"KL_Open_Web", &s.OpenWeb}, {"KL_CloseWeb_Tip", &s.CloseTip},
		{"KL_Open_Redirect", &s.OpenRedirect}, {"KL_GetIP_FromCDN", &s.GetIPFromCDN},
		{"KL_WAPAdmin_NeedPassWord", &s.AdminNeedPassword}, {"KL_Site_NeedPassWord", &s.SiteNeedPassword},
		{"KL_VisiteCount_Detail", &s.VisitCountDetail}, {"KL_Mast_Login_INFO", &s.MustLoginInfo},
		{"KL_CLOSE_LOG_INFO", &s.CloseLogInfo}, {"KL_VisiteCount_Close", &s.VisitCountClose},
		{"KL_VisiteCount_LightSeconds", &s.VisitCountLightSeconds},
		{"KL_OnlineUpdate_LightSeconds", &s.OnlineUpdateLightSeconds},
		{"KL_ClassCount_LightSeconds", &s.ClassCountLightSeconds},
	}
}

func (r *WAPAlbumUploadReferencePageStatics) initialize() error {
	for _, field := range r.fields() {
		if r.steps.Config == nil {
			return fmt.Errorf("%w: S PageWap GetAppString", ErrWAPAlbumUploadPending)
		}
		value, err := r.steps.Config(legacy.TextFromString(field.name))
		if err != nil {
			return err
		}
		*field.out = slices.Clone(value)
	}
	s := r.common
	s.Reg = legacy.TextFromString("")
	s.Fun = legacy.TextFromString("")
	s.UP = false
	s.AllDomainList = legacy.TextFromString("")
	s.TopDomain = legacy.TextFromString("")
	s.URLInfo = legacy.TextFromString("")
	return nil
}
