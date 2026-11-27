package main

import (
	"context"
	"os"

	"kelin-go/internal/auth"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func installNativeAdminForumRepliesDelete(service *httpapp.NativeAdminForumRepliesPageService,pool repository.NativeAdminDirectPool,userDDL string,siteRoot *os.Root,settings *legacy.AppSettings,matching auth.WAPCultureSteps,scoped bool) error {
	if service == nil || siteRoot == nil { return auth.ErrNativeAdminForumRepliesPending }
	files,err := httpapp.NewNativeAdminForumRepliesDeleteFileOwner(siteRoot,settings,matching); if err != nil { return err }
	schema,err := repository.CaptureNativeAdminForumRepliesDeleteSchema(context.Background(),pool,userDDL,scoped); if err != nil { return err }
	return service.InstallNativeAdminForumRepliesDelete(schema,scoped,files)
}
