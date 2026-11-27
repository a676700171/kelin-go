//go:build windows && amd64

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAlbumUploadProductionConfiguration20261111(t *testing.T) {
	raw, err := os.ReadFile("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Decode(strings.NewReader(string(raw)))
	if err != nil || c.AlbumUpload != nil {
		t.Fatal("omitted optional section changed the old configuration", err)
	}
	c.Server.ReferencePostTemplate = true
	root := t.TempDir()
	good := AlbumUpload{ApplicationRoot: filepath.Join(root, "app"), SpoolDirectory: filepath.Join(root, "spool"), WorkingDirectory: filepath.Join(root, "process"), MaxRequestBytes: 4096, MaxFormBytes: 1024, MaxParts: 8, ColorCulture: "zh-CN"}
	c.AlbumUpload = &good
	if err := c.Validate(); err != nil {
		t.Fatal("valid baseline rejected", err)
	}
	for _, test := range []struct {
		name string
		edit func(*AlbumUpload)
	}{
		{"omitted_cwd", func(x *AlbumUpload) { x.WorkingDirectory = "" }},
		{"relative_cwd", func(x *AlbumUpload) { x.WorkingDirectory = "process" }},
		{"budget", func(x *AlbumUpload) { x.MaxFormBytes = x.MaxRequestBytes + 1 }},
		{"parts", func(x *AlbumUpload) { x.MaxParts = 0 }},
		{"culture", func(x *AlbumUpload) { x.ColorCulture = "unqualified" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			copy := good
			test.edit(&copy)
			changed := c
			changed.AlbumUpload = &copy
			if err := changed.Validate(); err == nil {
				t.Fatal("invalid optional configuration accepted")
			}
		})
	}
	t.Run("non_reference", func(t *testing.T) {
		c.Server.ReferencePostTemplate = false
		if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "reference_post_template") {
			t.Fatal("unqualified F activation accepted", err)
		}
	})
}
