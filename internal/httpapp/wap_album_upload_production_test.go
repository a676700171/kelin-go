//go:build windows && amd64

package httpapp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kelin-go/internal/auth"
)

func TestAlbumUploadProductionPreflight20261111(t *testing.T) {
	base := t.TempDir()
	root, spool, working := filepath.Join(base, "app"), filepath.Join(base, "spool"), filepath.Join(base, "process")
	for _, p := range []string{root, spool} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	good := WAPHomepageHTTPOptions{AlbumUploadMultipart: true,
		AlbumUploadSpool:     &WAPAlbumUploadSpoolOptions{Directory: spool, MaxRequestBytes: 4096, MaxFormBytes: 1024, MaxParts: 8},
		AlbumUploadSave:      &WAPAlbumUploadSaveOptions{Directory: filepath.Join(root, "album", "upload")},
		AlbumUploadPaths:     &WAPAlbumUploadPathOptions{ApplicationRoot: root},
		AlbumUploadFilePaths: &WAPAlbumUploadFilePathOptions{WorkingDirectory: working},
	}
	if err := ValidateWAPAlbumUploadHTTPOptions(good); err != nil {
		t.Fatal("valid independent CWD rejected", err)
	}
	for _, p := range []string{working, filepath.Join(root, "album")} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("read-only preflight created a directory", p, err)
		}
	}
	entries, err := os.ReadDir(spool)
	if err != nil || len(entries) != 0 {
		t.Fatal("read-only preflight populated private spool", err)
	}
	if err := os.Mkdir(filepath.Join(root, "child"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		edit func(*WAPHomepageHTTPOptions)
	}{
		{"same_root", func(x *WAPHomepageHTTPOptions) { x.AlbumUploadSpool.Directory = root }},
		{"spool_child", func(x *WAPHomepageHTTPOptions) { x.AlbumUploadSpool.Directory = filepath.Join(root, "child") }},
		{"spool_parent", func(x *WAPHomepageHTTPOptions) { x.AlbumUploadSpool.Directory = base }},
		{"save_owner", func(x *WAPHomepageHTTPOptions) { x.AlbumUploadSave.Directory = spool }},
		{"missing_owner", func(x *WAPHomepageHTTPOptions) { x.AlbumUploadPaths = nil }},
		{"relative_cwd", func(x *WAPHomepageHTTPOptions) { x.AlbumUploadFilePaths.WorkingDirectory = "process" }},
		{"short_cwd", func(x *WAPHomepageHTTPOptions) {
			x.AlbumUploadFilePaths.WorkingDirectory = filepath.Join(base, "PROCES~1")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := good
			s, save, paths, filePaths := *good.AlbumUploadSpool, *good.AlbumUploadSave, *good.AlbumUploadPaths, *good.AlbumUploadFilePaths
			changed.AlbumUploadSpool, changed.AlbumUploadSave, changed.AlbumUploadPaths, changed.AlbumUploadFilePaths = &s, &save, &paths, &filePaths
			test.edit(&changed)
			if err := ValidateWAPAlbumUploadHTTPOptions(changed); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
				t.Fatal("invalid preflight did not reject with Pending", err)
			}
		})
	}
	t.Run("long_derived_save", func(t *testing.T) {
		longRoot := filepath.Join(base, strings.Repeat("x", 249-len(base)))
		if err := os.Mkdir(longRoot, 0700); err != nil {
			t.Fatal(err)
		}
		changed := good
		changed.AlbumUploadPaths = &WAPAlbumUploadPathOptions{ApplicationRoot: longRoot}
		changed.AlbumUploadSave = &WAPAlbumUploadSaveOptions{Directory: filepath.Join(longRoot, "album", "upload")}
		if err := ValidateWAPAlbumUploadHTTPOptions(changed); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
			t.Fatal("overlong derived save accepted", err)
		}
	})
}
