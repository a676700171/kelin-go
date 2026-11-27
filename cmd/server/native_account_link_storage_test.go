package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNativeAccountLinkStorageKeepsPublicFilesAndPrivateSpoolSeparate(t *testing.T) {
	data, resources := nativeAccountStorageFixture(t)
	storage, err := nativeAccountStoragePaths(data, resources)
	if err != nil {
		t.Fatal(err)
	}
	site, err := OpenNativeAccountSiteRoot(storage.SiteRoot, resources)
	if err != nil {
		t.Fatal(err)
	}
	defer site.Close()
	for range 2 {
		options, err := nativeAccountLinkAddStorage(&storage, site)
		if err != nil {
			t.Fatal(err)
		}
		if options.LinkRoot != filepath.Join(storage.SiteRoot, "link") ||
			options.BackupRoot != filepath.Join(storage.BackupRoot, "link") ||
			options.Spool.Directory != filepath.Join(storage.SpoolRoot, "link") ||
			options.FilePaths.WorkingDirectory != storage.WorkingDirectory ||
			options.Spool.MaxRequestBytes != 2097151*1024 || options.Spool.MaxFormBytes != options.Spool.MaxRequestBytes || options.Spool.MaxParts != 2147483647 {
			t.Fatalf("wrong production storage binding: %+v", options)
		}
		for _, root := range []string{options.LinkRoot, options.BackupRoot, options.Spool.Directory} {
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 0 {
				t.Fatal("storage setup wrote business files", root, entries, err)
			}
		}
	}
}

func TestNativeAccountLinkStorageRejectsWrongSiteAndOverlappingParents(t *testing.T) {
	data, resources := nativeAccountStorageFixture(t)
	storage, err := nativeAccountStoragePaths(data, resources)
	if err != nil {
		t.Fatal(err)
	}
	site, err := os.OpenRoot(storage.SiteRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer site.Close()
	wrong, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer wrong.Close()
	if _, err := nativeAccountLinkAddStorage(&storage, wrong); err == nil {
		t.Fatal("unrelated public root accepted")
	}
	bad := storage
	bad.SpoolRoot = bad.SiteRoot
	if _, err := nativeAccountLinkAddStorage(&bad, site); err == nil {
		t.Fatal("public spool parent accepted")
	}
	if _, err := os.Stat(filepath.Join(storage.SiteRoot, "link")); !os.IsNotExist(err) {
		t.Fatal("invalid preflight created a public directory", err)
	}
}

func TestNativeAccountLinkStorageRejectsExistingChildAlias(t *testing.T) {
	data, resources := nativeAccountStorageFixture(t)
	storage, err := nativeAccountStoragePaths(data, resources)
	if err != nil {
		t.Fatal(err)
	}
	site, err := os.OpenRoot(storage.SiteRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer site.Close()
	foreign := t.TempDir()
	if err := os.Symlink(foreign, filepath.Join(storage.SiteRoot, "link")); err != nil {
		t.Skipf("directory symlink unavailable: %v", err)
	}
	if _, err := nativeAccountLinkAddStorage(&storage, site); err == nil {
		t.Fatal("existing link alias accepted")
	}
	entries, err := os.ReadDir(foreign)
	if err != nil || len(entries) != 0 {
		t.Fatal("foreign root changed", entries, err)
	}
}
