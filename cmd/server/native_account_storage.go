package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type NativeAccountStoragePaths struct {
	SiteRoot, AlbumRoot, BackupRoot, SpoolRoot, WorkingDirectory string
}

// The site contains public files; backups and request spools stay outside it.
func nativeAccountStoragePaths(dataRoot, resourceRoot string) (NativeAccountStoragePaths, error) {
	var paths NativeAccountStoragePaths
	base, err := nativeAccountPhysicalDirectory(dataRoot)
	if err != nil {
		return paths, err
	}
	resource, err := nativeAccountPhysicalDirectory(resourceRoot)
	if err != nil {
		return paths, err
	}
	if nativeAccountPathsOverlap(base, resource) {
		return paths, errors.New("native writable data and immutable resources overlap")
	}
	requested := []string{"site", "site/album", "backup", "spool", "work"}
	resolved := make([]string, len(requested))
	for i, name := range requested {
		resolved[i], err = nativeAccountPhysicalDirectory(filepath.Join(base, filepath.FromSlash(name)))
		if err != nil {
			return paths, err
		}
		if !nativeAccountPathWithin(base, resolved[i]) || nativeAccountPathsOverlap(resolved[i], resource) {
			return paths, errors.New("native data directory resolves outside its configured scope")
		}
	}
	if !nativeAccountPathWithin(resolved[0], resolved[1]) || nativeAccountPathWithin(resolved[1], resolved[0]) {
		return paths, errors.New("native album directory is not inside the public site")
	}
	for _, private := range resolved[2:] {
		if nativeAccountPathsOverlap(resolved[0], private) {
			return paths, errors.New("native private data overlaps the public site")
		}
	}
	for i := 2; i < len(resolved); i++ {
		for j := i + 1; j < len(resolved); j++ {
			if nativeAccountPathsOverlap(resolved[i], resolved[j]) {
				return paths, errors.New("native backup, spool and work directories overlap")
			}
		}
	}
	return NativeAccountStoragePaths{
		SiteRoot: resolved[0], AlbumRoot: resolved[1], BackupRoot: resolved[2],
		SpoolRoot: resolved[3], WorkingDirectory: resolved[4],
	}, nil
}

// The caller keeps the returned root alive until the HTTP server has stopped.
func OpenNativeAccountSiteRoot(siteRoot, resourceRoot string) (*os.Root, error) {
	site, err := nativeAccountPhysicalDirectory(siteRoot)
	if err != nil {
		return nil, err
	}
	resource, err := nativeAccountPhysicalDirectory(resourceRoot)
	if err != nil {
		return nil, err
	}
	if nativeAccountPathsOverlap(site, resource) {
		return nil, errors.New("native site and immutable resources overlap")
	}
	return os.OpenRoot(site)
}

func nativeAccountPhysicalDirectory(value string) (string, error) {
	if value == "" || !filepath.IsAbs(value) {
		return "", errors.New("native storage requires an explicit absolute directory")
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(value))
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("native storage is not a directory: %s", value)
	}
	return resolved, nil
}

func nativeAccountPathWithin(parent, child string) bool {
	if runtime.GOOS == "windows" {
		parent, child = strings.ToLower(parent), strings.ToLower(child)
	}
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

func nativeAccountPathsOverlap(first, second string) bool {
	return nativeAccountPathWithin(first, second) || nativeAccountPathWithin(second, first)
}
