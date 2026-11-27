package main

import (
	"errors"
	"net/http"
	"path/filepath"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
)

func albumUploadOptions(c *config.AlbumUpload) (*httpapp.WAPHomepageHTTPOptions, error) {
	if c == nil {
		return nil, nil
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	options := &httpapp.WAPHomepageHTTPOptions{AlbumUploadMultipart: true,
		AlbumUploadSpool:     &httpapp.WAPAlbumUploadSpoolOptions{Directory: c.SpoolDirectory, MaxRequestBytes: c.MaxRequestBytes, MaxFormBytes: c.MaxFormBytes, MaxParts: c.MaxParts},
		AlbumUploadSave:      &httpapp.WAPAlbumUploadSaveOptions{Directory: filepath.Join(c.ApplicationRoot, "album", "upload")},
		AlbumUploadPaths:     &httpapp.WAPAlbumUploadPathOptions{ApplicationRoot: c.ApplicationRoot},
		AlbumUploadFilePaths: &httpapp.WAPAlbumUploadFilePathOptions{WorkingDirectory: c.WorkingDirectory},
	}
	if err := httpapp.ValidateWAPAlbumUploadHTTPOptions(*options); err != nil {
		return nil, err
	}
	return options, nil
}

func configureAlbumUploadFlow(f httpapp.LegacyFlow, c *config.AlbumUpload) (httpapp.LegacyFlow, error) {
	if c == nil {
		return f, nil
	}
	if !f.ReferencePostTemplate {
		return f, errors.New("album upload requires the qualified reference template runtime")
	}
	if err := c.Validate(); err != nil {
		return f, err
	}
	if f.WAPSettings == nil || f.WAPCache == nil || f.WAPBLL == nil || f.Sessions == nil {
		return f, errors.New("album upload requires the existing settings, BLL, tool and Session owners")
	}
	if f.ReferencePostTemplate {
		base := f.WAPCache
		f.WAPAlbumUploadReference = httpapp.NewWAPAlbumUploadReferenceOwner(auth.WAPAlbumUploadReferenceCacheSteps{
			Config: f.WAPSettings.GetAppString, Connection: base.Connection, Clock: base.Clock, IndexOf: base.IndexOf,
		})
		f.WAPAlbumUploadPageReference = httpapp.NewWAPAlbumUploadPageReference(f.WAPSettings)
	}
	profile := c.ColorCulture
	f.WAPAlbumUploadImages = httpapp.NewWAPAlbumUploadImageRuntime(legacy.WAPWatermarkColorSteps{
		Culture: func() (*legacy.WAPWatermarkColorCulture, error) {
			return legacy.WAPWatermarkColorCultureProfile(profile)
		},
	})
	return f, nil
}

func validateAlbumUploadResourceScope(c *config.AlbumUpload, resourceRoot string) error {
	if c == nil || resourceRoot == "" {
		return nil
	}
	if !filepath.IsAbs(resourceRoot) || filepath.Clean(resourceRoot) != resourceRoot {
		return errors.New("upload protection requires a canonical absolute public resource root")
	}
	for _, root := range []string{c.ApplicationRoot, c.SpoolDirectory} {
		for _, pair := range [][2]string{{root, resourceRoot}, {resourceRoot, root}} {
			rel, err := filepath.Rel(pair[0], pair[1])
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
				return errors.New("upload roots must be disjoint from immutable public resources")
			}
		}
	}
	return nil
}

func configuredSiteHandler(f httpapp.LegacyFlow, options *httpapp.WAPHomepageHTTPOptions, manifest, resourceRoot string) (http.Handler, error) {
	site, err := httpapp.NewLegacySiteRuntime(f)
	if err != nil {
		return nil, err
	}
	var routes httpapp.LoginFlow = site
	if options != nil {
		upload, err := httpapp.NewWAPAlbumUploadRuntime(site, *options)
		if err != nil {
			return nil, err
		}
		routes = upload
	}
	h, err := publicStyleHandler(httpapp.Router(routes, httpapp.PendingAuthenticator{}, f), manifest, resourceRoot)
	if err != nil || options == nil {
		return h, err
	}
	return httpapp.NewWAPAlbumUploadResourceHandler(h, *options.AlbumUploadPaths)
}
