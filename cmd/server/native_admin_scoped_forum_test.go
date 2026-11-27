package main

import (
	"testing"

	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

func TestNativeAccountScopedForumInstallerRequiresActualSources(t *testing.T) {
	if err := installNativeAdminScopedForumPage(nil, &httpapp.NativeAdminReads{}, repository.NativeAdminDirectPool{}, repository.NativeAdminForumReviewSchema{}); err == nil {
		t.Fatal("unbound scoped main installer succeeded")
	}
}
