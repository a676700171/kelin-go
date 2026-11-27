package main

import (
	"errors"
	"os"
	"path/filepath"

	"kelin-go/internal/auth"
	"kelin-go/internal/httpapp"
)

// Link images are public, while request spools and overwrite backups remain
// private siblings under the explicitly configured native data root.
func nativeAccountLinkAddStorage(storage *NativeAccountStoragePaths, site *os.Root) (httpapp.WAPLinkAddLatestHTTPOptions, error) {
	var options httpapp.WAPLinkAddLatestHTTPOptions
	if storage == nil || site == nil {
		return options, auth.ErrWAPLinkPending
	}
	actual, err := nativeAccountPhysicalDirectory(site.Name())
	if err != nil || !nativeAccountPathWithin(actual, storage.SiteRoot) || !nativeAccountPathWithin(storage.SiteRoot, actual) {
		return options, errors.Join(auth.ErrWAPLinkPending, err)
	}
	parents := []string{storage.SiteRoot, storage.BackupRoot, storage.SpoolRoot}
	for i, parent := range parents {
		for j := i + 1; j < len(parents); j++ {
			if nativeAccountPathsOverlap(parent, parents[j]) {
				return options, auth.ErrWAPLinkPending
			}
		}
	}
	children := make([]string, len(parents))
	for i, parent := range parents {
		root, err := os.OpenRoot(parent)
		if err != nil {
			return options, err
		}
		mode := os.FileMode(0700)
		if i == 0 {
			mode = 0755
		}
		mkdirErr := root.Mkdir("link", mode)
		info, statErr := root.Lstat("link")
		closeErr := root.Close()
		if mkdirErr != nil && !errors.Is(mkdirErr, os.ErrExist) {
			return options, errors.Join(mkdirErr, closeErr)
		}
		if statErr != nil || closeErr != nil {
			return options, errors.Join(statErr, closeErr)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return options, auth.ErrWAPLinkPending
		}
		children[i], err = nativeAccountPhysicalDirectory(filepath.Join(parent, "link"))
		if err != nil || !nativeAccountPathWithin(parent, children[i]) || nativeAccountPathsOverlap(children[i], storage.AlbumRoot) {
			return options, errors.Join(auth.ErrWAPLinkPending, err)
		}
	}
	options = httpapp.WAPLinkAddLatestHTTPOptions{
		LinkRoot: children[0], BackupRoot: children[1],
		Spool: httpapp.WAPAlbumUploadSpoolOptions{
			Directory: children[2], MaxRequestBytes: 2097151 * 1024,
			MaxFormBytes: 2097151 * 1024, MaxParts: 2147483647,
		},
		FilePaths: httpapp.WAPAlbumUploadFilePathOptions{WorkingDirectory: storage.WorkingDirectory},
	}
	return options, httpapp.ValidateWAPLinkAddLatestHTTPOptions(options)
}
