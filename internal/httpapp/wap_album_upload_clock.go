package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) bindAlbumUploadClock(base auth.WAPHomepageSteps, p auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	readNow := func() (legacy.CLRDateTimeValue, error) {
		if base.Body.Clock == nil {
			return legacy.CLRDateTimeValue{}, auth.ErrWAPAlbumUploadPending
		}
		now, err := base.Body.Clock()
		if err != nil {
			return legacy.CLRDateTimeValue{}, err
		}
		return legacy.CLRBusinessDateTime(now, 2)
	}
	if p.DatePath == nil {
		p.DatePath = func() (legacy.Text, error) {
			if f.WAPCache == nil {
				return nil, auth.ErrWAPAlbumUploadPending
			}
			// The original explicit WapTool cctor precedes its static method body.
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return legacy.WAPAlbumUploadDatePath(readNow)
		}
	}
	if p.ClockText == nil {
		p.ClockText = func() (legacy.Text, error) {
			now, err := readNow()
			if err != nil {
				return nil, err
			}
			return legacy.WAPAlbumUploadClockText(now)
		}
	}
	if p.Now == nil {
		p.Now = readNow
	}
	return p
}
