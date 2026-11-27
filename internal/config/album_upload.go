package config

import (
	"errors"
	"math"
	"path/filepath"
	"runtime"

	"kelin-go/internal/legacy"
)

// Explicit transport budgets, not replacements for original site quotas.
type AlbumUpload struct {
	ApplicationRoot  string `yaml:"application_root"`
	SpoolDirectory   string `yaml:"spool_directory"`
	WorkingDirectory string `yaml:"file_working_directory"`
	MaxRequestBytes  int64  `yaml:"max_request_bytes"`
	MaxFormBytes     int64  `yaml:"max_form_bytes"`
	MaxParts         int    `yaml:"max_parts"`
	ColorCulture     string `yaml:"color_culture"`
}

func (c AlbumUpload) Validate() error {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return errors.New("album_upload requires the qualified Windows amd64 runtime")
	}
	for _, p := range []string{c.ApplicationRoot, c.SpoolDirectory, c.WorkingDirectory} {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p {
			return errors.New("album_upload requires explicit canonical absolute application, spool and file working directories")
		}
	}
	if c.MaxRequestBytes < 1 || c.MaxRequestBytes == math.MaxInt64 || c.MaxFormBytes < 1 || c.MaxFormBytes > c.MaxRequestBytes || c.MaxParts < 1 {
		return errors.New("album_upload requires explicit valid transport budgets")
	}
	if _, err := legacy.WAPWatermarkColorCultureProfile(c.ColorCulture); err != nil {
		return errors.New("album_upload.color_culture must name a qualified explicit numeric profile")
	}
	return nil
}
