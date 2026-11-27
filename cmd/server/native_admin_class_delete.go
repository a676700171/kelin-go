package main

import "kelin-go/internal/httpapp"

func nativeAccountAdminClassDeleteRoutes(admin *httpapp.NativeAdminSite, layout *httpapp.NativeAdminLayoutClassProvider) (*httpapp.NativeAdminClassDeleteRegistrar, error) {
	if layout == nil || layout.Class == nil {
		return nil, httpapp.ErrNativeAdminClassDelete
	}
	provider, err := httpapp.NewNativeAdminClassDeleteService(layout.Class)
	if err != nil {
		return nil, err
	}
	return admin.InstallNativeAdminClassDeletePages(provider)
}
