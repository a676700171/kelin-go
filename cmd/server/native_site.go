package main

import (
	"net/http"

	"kelin-go/internal/httpapp"
)

// This candidate entry never constructs a historical Page/Album runtime. All
// required page and upload operations must come from real native registrars.
// Main may select a bounded real native module before the full site migrates;
// absent modules stay unregistered, never legacy fallbacks or fake success.
func configuredNativeSiteHandler(registrars []httpapp.NativeRouteRegistrar, options *httpapp.WAPHomepageHTTPOptions, manifest, resourceRoot string) (http.Handler, error) {
	router, err := httpapp.NativeApplication(registrars...)
	if err != nil {
		return nil, err
	}
	h, err := publicStyleHandler(router, manifest, resourceRoot)
	if err != nil || options == nil {
		return h, err
	}
	return httpapp.NewWAPAlbumUploadResourceHandler(h, *options.AlbumUploadPaths)
}
