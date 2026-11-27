package main

import (
	"os"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestNativeAdminGlobalForumDeleteInstallationDoesNotInventSiteRoot(t *testing.T) {
	if err := installNativeAdminGlobalForumDelete(nil, nil, repository.NativeAdminDirectPool{}, "", nil, nil, auth.WAPCultureSteps{}); err != nil {
		t.Fatal("read-only composition should retain absent capability", err)
	}
}
func TestNativeAdminGlobalForumDeleteInstallationRejectsMissingActualPool(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	setting := "exe"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_NotDownAndUpload": &setting})
	if err != nil {
		t.Fatal(err)
	}
	matching := auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }, StartsWith: func(a, b legacy.Text) (bool, error) { return strings.HasPrefix(a.String(), b.String()), nil }}
	if err := installNativeAdminGlobalForumDelete(nil, nil, repository.NativeAdminDirectPool{}, "not-a-real-witness", root, settings, matching); err == nil {
		t.Fatal("guessed schema/no pool published a delete capability")
	}
}
