package httpapp

import (
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Opt in independently without changing any of the site's existing endpoints.
// Transport configuration is shared; page, HTTP and upload owners are not.
type WAPAlbumUploadRuntime struct {
	*LegacySiteRuntime
	options WAPHomepageHTTPOptions
}

func NewWAPAlbumUploadRuntime(site *LegacySiteRuntime, options WAPHomepageHTTPOptions) (*WAPAlbumUploadRuntime, error) {
	if site == nil || site.WAPSettings == nil {
		return nil, auth.ErrWAPAlbumUploadPending
	}
	if options.AlbumUploadSpool != nil {
		value := *options.AlbumUploadSpool
		options.AlbumUploadSpool = &value
	}
	if options.AlbumUploadSave != nil {
		value := *options.AlbumUploadSave
		options.AlbumUploadSave = &value
	}
	if options.AlbumUploadPaths != nil {
		value := *options.AlbumUploadPaths
		options.AlbumUploadPaths = &value
	}
	if options.AlbumUploadFilePaths != nil {
		value := *options.AlbumUploadFilePaths
		options.AlbumUploadFilePaths = &value
	}
	return &WAPAlbumUploadRuntime{LegacySiteRuntime: site, options: options}, nil
}

func newWAPAlbumUploadConfiguredState(config func(legacy.Text) (legacy.Text, error)) (*auth.WAPAlbumUploadState, error) {
	if config == nil {
		return nil, legacy.ErrAppSettingsPending
	}
	instance, err := config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return nil, err
	}
	denied, err := config(legacy.TextFromString("KL_NotDownAndUpload"))
	if err != nil {
		return nil, err
	}
	return auth.NewWAPAlbumUploadState(instance, denied), nil
}

func (f *WAPAlbumUploadRuntime) ServeWAPAlbumUpload(c *gin.Context) error {
	if f == nil || f.LegacySiteRuntime == nil || f.WAPSettings == nil {
		return auth.ErrWAPAlbumUploadPending
	}
	state, err := newWAPAlbumUploadConfiguredState(f.WAPSettings.GetAppString)
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, f.options)
	return f.WAPHomepageRuntime.dispatchAlbumUploadHTTP(h, state, auth.WAPAlbumUploadPageSteps{}, nil)
}
