package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func nativeAccountStorageFixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	data, resources := filepath.Join(root, "data"), filepath.Join(root, "resources")
	for _, directory := range []string{"site/album/upload", "backup", "spool", "work"} {
		if err := os.MkdirAll(filepath.Join(data, filepath.FromSlash(directory)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(resources, 0700); err != nil {
		t.Fatal(err)
	}
	return data, resources
}

func TestNativeAccountStorageUsesSeparatePhysicalDirectories(t *testing.T) {
	data, resources := nativeAccountStorageFixture(t)
	paths, err := nativeAccountStoragePaths(data, resources)
	if err != nil {
		t.Fatal(err)
	}
	if paths.SiteRoot != filepath.Join(data, "site") || paths.AlbumRoot != filepath.Join(data, "site", "album") ||
		paths.BackupRoot != filepath.Join(data, "backup") || paths.SpoolRoot != filepath.Join(data, "spool") || paths.WorkingDirectory != filepath.Join(data, "work") {
		t.Fatalf("wrong storage scope: %+v", paths)
	}
}

func TestNativeAccountStorageRejectsInvalidOrOverlappingRoots(t *testing.T) {
	data, resources := nativeAccountStorageFixture(t)
	file := filepath.Join(data, "file")
	if err := os.WriteFile(file, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, input := range [][2]string{{"", resources}, {"relative", resources}, {file, resources},
		{filepath.Join(data, "missing"), resources}, {data, "relative"}, {data, data}, {data, filepath.Join(data, "site")}, {data, filepath.Dir(data)}} {
		if _, err := nativeAccountStoragePaths(input[0], input[1]); err == nil {
			t.Fatalf("accepted invalid scope: %q", input)
		}
	}
}

func TestNativeAccountSiteRootReadsActualFileAndRejectsEscape(t *testing.T) {
	data, resources := nativeAccountStorageFixture(t)
	paths, err := nativeAccountStoragePaths(data, resources)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.SiteRoot, "message.html"), []byte("actual content"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := OpenNativeAccountSiteRoot(paths.SiteRoot, resources)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	content, err := root.ReadFile("message.html")
	if err != nil || string(content) != "actual content" {
		t.Fatalf("read actual site: %q %v", content, err)
	}
	if _, err := root.Open("../backup/private"); err == nil {
		t.Fatal("site root allowed escape to backup")
	}
	if _, err := root.Open("missing.html"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file cause lost: %v", err)
	}
}

func TestNativeAccountStorageContainmentUsesPathComponents(t *testing.T) {
	root := t.TempDir()
	if nativeAccountPathsOverlap(filepath.Join(root, "site"), filepath.Join(root, "site-other")) {
		t.Fatal("sibling prefix treated as overlap")
	}
	if !nativeAccountPathsOverlap(filepath.Join(root, "site"), filepath.Join(root, "site", "album")) {
		t.Fatal("nested directory not recognized")
	}
}
