package main

import (
 "errors"
 "testing"
 "kelin-go/internal/repository"
)

func TestNativeAccountAdminForumReplyEditRequiresRealPoolSchemaAndPresenter(t *testing.T) {
 if _, err := nativeAccountAdminForumReplyEdit(nil, repository.NativeAdminDirectPool{}, "", nil); !errors.Is(err, repository.ErrNativeAdminForumReplyEdit) { t.Fatal(err) }
}
