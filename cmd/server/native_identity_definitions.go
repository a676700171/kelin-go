package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeAccountIdentityDefinitionsModule(pages httpapp.NativeMemberPages, sessions *httpapp.ASPNETSessionStore, pool repository.NativeAdminDirectPool, gate auth.NativeMemberPasswordGate, storage *NativeAccountStoragePaths, siteRoot *os.Root, now func() time.Time, navigation httpapp.NativeIdentityDefinitionsNavigation) (*httpapp.NativeIdentityDefinitionsModule, error) {
	// Preserve the existing no-storage constructor: absent real storage never
	// publishes a text-only substitute for the original upload-capable forms.
	if storage == nil && siteRoot == nil {
		return nil, nil
	}
	if storage == nil || siteRoot == nil || sessions == nil || now == nil || pages.Settings == nil || pages.Application == nil || pages.Prelude == nil || pages.Matching.IndexOf == nil || gate.Now == nil || gate.CheckCode == nil || gate.PasswordPromptDisabled == nil {
		return nil, httpapp.ErrNativeIdentityDefinitions
	}
	profiles, ok := pages.Profiles.(repository.Users)
	common, commonOK := pages.Prelude.Store.(httpapp.NativeMemberCommonEffectsAdapter)
	if !ok || !commonOK || profiles.DB != pool.ReadDB || profiles.Timeout != pool.Timeout || pool.CommandDB == nil ||
		common.Repository.DB != pool.CommandDB || common.Repository.Timeout != pool.Timeout || common.Repository.Binding != pool.Binding ||
		pages.Prelude.Binding != (httpapp.NativeMemberCommonBinding{ServerUUID: pool.Binding.ServerUUID, Schema: pool.Binding.Schema, Actor: pool.Binding.Actor}) {
		return nil, httpapp.ErrNativeIdentityDefinitions
	}
	instance, err := pages.Settings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return nil, err
	}
	runtime := &repository.WAPBLLRuntime{Resolve: func(value legacy.Text) (*repository.WAPBLLConnection, error) {
		if !slices.Equal(value, instance) {
			return nil, httpapp.ErrNativeIdentityDefinitions
		}
		return &repository.WAPBLLConnection{Users: profiles, CommandDB: pool.CommandDB, Identity: slices.Clone(instance)}, nil
	}}
	store := repository.NativeAdminUserEditorRoutesRepository{Pool: pool, Runtime: runtime, Instance: slices.Clone(instance)}
	groupStore := repository.NativeGroupViewPermissionRepository{Runtime: runtime, Instance: slices.Clone(instance)}
	albumStore, _, err := repository.CaptureNativeMemberAlbumRepository(context.Background(), pool)
	if err != nil {
		return nil, err
	}
	iconRoot, backupRoot, spoolRoot, err := nativeAccountIdentityStorage(storage, siteRoot)
	if err != nil {
		return nil, err
	}
	files := httpapp.NativeIdentityIconFiles{Files: httpapp.NativeAlbumFiles{Root: iconRoot, SiteRoot: storage.SiteRoot, BackupRoot: backupRoot}}
	upload, err := httpapp.NewNativeIdentityIconUploadSteps(albumStore, files, now, pages.Matching.IndexOf)
	if err != nil {
		return nil, err
	}
	return httpapp.NewNativeIdentityDefinitionsModule(httpapp.NativeIdentityDefinitionsModuleOptions{
		Files: files,
		Definitions: httpapp.NativeIdentityDefinitionsService{Pages: pages, Sessions: sessions, Store: store, Gate: gate, Upload: upload,
			SpoolOptions: &httpapp.WAPAlbumUploadSpoolOptions{Directory: spoolRoot}, Navigation: navigation, ShowImg: nativeAccountIdentityDefinitionShowImg},
		GroupView: httpapp.NativeGroupViewPermissionService{Pages: pages, Sessions: sessions, Store: groupStore, Navigation: navigation,
			ShowImg: nativeAccountGroupShowImg, ClassName: httpapp.NativeGroupViewClassNameDisplay, TextTail: httpapp.NativeGroupViewLatestTextTail},
	})
}

func nativeAccountIdentityDefinitionShowImg(value string) (string, *frontend.BookViewImage, error) {
	content, err := nativeAccountGroupShowImg(value)
	if err != nil {
		return "", nil, err
	}
	if content == nil || len(content.Parts) > 1 {
		return "", nil, httpapp.ErrNativeIdentityDefinitions
	}
	if len(content.Parts) == 0 {
		return "", nil, nil
	}
	part := content.Parts[0]
	if part.Image == nil {
		return part.Text, nil, nil
	}
	if part.Text != "" {
		return "", nil, httpapp.ErrNativeIdentityDefinitions
	}
	return "", &frontend.BookViewImage{URL: part.Image.URL, Alt: part.Image.Alt}, nil
}

func nativeAccountIdentityStorage(storage *NativeAccountStoragePaths, siteRoot *os.Root) (string, string, string, error) {
	if storage == nil || siteRoot == nil {
		return "", "", "", httpapp.ErrNativeIdentityDefinitions
	}
	actual, err := nativeAccountPhysicalDirectory(siteRoot.Name())
	if err != nil {
		return "", "", "", err
	}
	if !nativeAccountPathWithin(actual, storage.SiteRoot) || !nativeAccountPathWithin(storage.SiteRoot, actual) {
		return "", "", "", httpapp.ErrNativeIdentityDefinitions
	}
	parents := []string{storage.SiteRoot, storage.BackupRoot, storage.SpoolRoot}
	children := make([]string, len(parents))
	for i, parent := range parents {
		verified, err := nativeAccountPhysicalDirectory(parent)
		if err != nil {
			return "", "", "", err
		}
		root, err := os.OpenRoot(verified)
		if err != nil {
			return "", "", "", err
		}
		mode := os.FileMode(0700)
		if i == 0 {
			mode = 0755
		}
		mkdirErr := root.Mkdir("identity", mode)
		closeErr := root.Close()
		if mkdirErr != nil && !errors.Is(mkdirErr, os.ErrExist) {
			return "", "", "", errors.Join(mkdirErr, closeErr)
		}
		if closeErr != nil {
			return "", "", "", closeErr
		}
		children[i], err = nativeAccountPhysicalDirectory(filepath.Join(verified, "identity"))
		if err != nil {
			return "", "", "", err
		}
		if !nativeAccountPathWithin(verified, children[i]) || nativeAccountPathsOverlap(children[i], storage.AlbumRoot) {
			return "", "", "", httpapp.ErrNativeIdentityDefinitions
		}
	}
	for i := range children {
		for j := i + 1; j < len(children); j++ {
			if nativeAccountPathsOverlap(children[i], children[j]) {
				return "", "", "", httpapp.ErrNativeIdentityDefinitions
			}
		}
	}
	return children[0], children[1], children[2], nil
}
