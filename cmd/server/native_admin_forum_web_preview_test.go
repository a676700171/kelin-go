package main

import (
	"errors"
	"kelin-go/internal/repository"
	"testing"
)

func TestNativeAccountAdminForumWebPreviewRejectsIncompleteRealWiring(t *testing.T) {
	if _, err := nativeAccountAdminForumWebPreview(nil, repository.NativeAdminDirectPool{}, nil); !errors.Is(err, repository.ErrNativeAdminForumWebPreview) {
		t.Fatal(err)
	}
}
