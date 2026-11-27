package httpapp

import (
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Activation is explicit; a comparison engine does not supply numeric culture.
type WAPAlbumUploadImageRuntime struct {
	backend func() (legacy.WAPGDIBackend, error)
	colors  legacy.WAPWatermarkColorSteps
}

func NewWAPAlbumUploadImageRuntime(colors legacy.WAPWatermarkColorSteps) *WAPAlbumUploadImageRuntime {
	return &WAPAlbumUploadImageRuntime{backend: legacy.NewWAPGDIBackend, colors: colors}
}

func (f LegacyFlow) bindAlbumUploadImages(p auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	images := f.WAPAlbumUploadImages
	if images == nil || p.Thumbnail != nil && p.Watermark != nil {
		return p
	}
	culture := auth.NewWAPCultureSteps(f.Culture)
	open := func() (legacy.WAPGDIBackend, error) {
		if f.WAPCache == nil {
			return nil, fmt.Errorf("%w: upload image WapTool static owner", auth.ErrWAPAlbumUploadPending)
		}
		// Static initialization is outside the original S thumbnail catch.
		if err := f.WAPCache.Ensure(); err != nil {
			return nil, err
		}
		if images.backend == nil {
			return nil, fmt.Errorf("%w: upload image backend factory", legacy.ErrWAPGDIPending)
		}
		return images.backend()
	}
	lower, indexOf, pending, exceptionText := p.Lower, p.IndexOf, p.IsPending, p.ExceptionText
	if p.Thumbnail == nil {
		p.Thumbnail = func(source, target legacy.Text, width, height int32, mode legacy.Text) error {
			backend, err := open()
			if err != nil {
				return err
			}
			return auth.MakeWAPAlbumUploadThumbnail(f.ReferencePostTemplate, source, target, width, height, mode, auth.WAPAlbumUploadThumbnailSteps{
				Backend: backend, Lower: lower, EndsWith: culture.EndsWith, IsPending: pending,
			})
		}
	}
	if p.Watermark == nil {
		p.Watermark = func(source, target, text, logo legacy.Text, size int64, color legacy.Text) error {
			backend, err := open()
			if err != nil {
				return err
			}
			textBackend, ok := backend.(legacy.WAPGDITextBackend)
			if !ok || textBackend == nil {
				return fmt.Errorf("%w: upload image text backend", legacy.ErrWAPGDIPending)
			}
			return auth.AddWAPAlbumWatermarkTextWithColor(source, target, text, logo, size, color, auth.WAPAlbumWatermarkTextSteps{
				WAPAlbumWatermarkPictureSteps: auth.WAPAlbumWatermarkPictureSteps{
					Backend: textBackend, Lower: lower, EndsWith: culture.EndsWith, IsPending: pending, ExceptionText: exceptionText,
				},
				Backend: textBackend, IndexOf: indexOf,
			}, images.colors)
		}
	}
	return p
}
