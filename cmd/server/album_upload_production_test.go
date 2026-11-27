//go:build windows && amd64

package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/config"
	"kelin-go/internal/httpapp"
)

func TestAlbumUploadProductionDisabled20261111(t *testing.T) {
	flow := httpapp.LegacyFlow{ReferencePostTemplate: false, LayoutVersion: "5"}
	configured, err := configureAlbumUploadFlow(flow, nil)
	if err != nil || !reflect.DeepEqual(flow, configured) {
		t.Fatal("nil optional flow changed old behavior", err)
	}
	options, err := albumUploadOptions(nil)
	if err != nil || options != nil {
		t.Fatal("nil optional options changed old behavior", err)
	}
	if _, err := configureAlbumUploadFlow(flow, &config.AlbumUpload{}); err == nil || !strings.Contains(err.Error(), "qualified reference template runtime") {
		t.Fatal("direct F helper did not stop at the reference gate", err)
	}
}

func TestAlbumUploadProductionResourceScope20261111(t *testing.T) {
	base := t.TempDir()
	resource := filepath.Join(base, "reference", "resources")
	good := config.AlbumUpload{ApplicationRoot: filepath.Join(base, "app"), SpoolDirectory: filepath.Join(base, "spool")}
	if err := validateAlbumUploadResourceScope(nil, "old-relative-root"); err != nil {
		t.Fatal("nil optional scope changed old behavior", err)
	}
	if err := validateAlbumUploadResourceScope(&good, resource); err != nil {
		t.Fatal("disjoint baseline rejected", err)
	}
	for _, owner := range []string{"app", "spool"} {
		for _, target := range []string{resource, filepath.Dir(resource), filepath.Join(resource, "child")} {
			t.Run(owner+"_"+filepath.Base(target), func(t *testing.T) {
				changed := good
				if owner == "app" {
					changed.ApplicationRoot = target
				} else {
					changed.SpoolDirectory = target
				}
				if err := validateAlbumUploadResourceScope(&changed, resource); err == nil {
					t.Fatal("writable root overlaps immutable resources")
				}
			})
		}
	}
}
