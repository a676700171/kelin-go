package main

import (
 "kelin-go/internal/httpapp"
 "kelin-go/internal/repository"
)

func nativeAccountAdminForumReplyEdit(reads *httpapp.NativeAdminReads, pool repository.NativeAdminDirectPool, userDDL string, present httpapp.NativeAdminForumReplyEditPresenter) (*httpapp.NativeAdminForumReplyEditService, error) {
 if reads == nil || present == nil { return nil, repository.ErrNativeAdminForumReplyEdit }
 store, err := repository.NewNativeAdminForumReplyEditRepository(pool, userDDL)
 if err != nil { return nil, err }
 return httpapp.NewNativeAdminForumReplyEditService(reads, store, present)
}
