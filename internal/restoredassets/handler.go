// Package restoredassets serves audited style assets and explicitly declared
// layout/avatar/album images, never arbitrary uploads or a filesystem directory listing.
package restoredassets

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxAssetBytes int64 = 32 << 20
const maxPublicBytes int64 = 256 << 20

type assetRecord struct {
	Path        string `json:"path"`
	Bytes       int64  `json:"bytes"`
	SHA256      string `json:"sha256"`
	ContentType string `json:"content_type"`
	LayoutImage bool   `json:"layout_image,omitempty"`
	UserAvatar  bool   `json:"user_avatar,omitempty"`
	AlbumImage  bool   `json:"album_image,omitempty"`
}

type assetManifest struct {
	ResourceRoot string        `json:"resource_root"`
	Assets       []assetRecord `json:"assets"`
}

type publicAsset struct {
	data        []byte
	contentType string
	etag        string
}

// NewHandler validates and snapshots the original bytes at initialization.
// Unknown paths and methods retain next's behavior, including permissions.
func NewHandler(manifestPath, requiredRoot string, next http.Handler) (http.Handler, error) {
	if next == nil {
		return nil, errors.New("public assets require a fallback handler")
	}
	assets, err := loadAssets(manifestPath, requiredRoot)
	if err != nil {
		return nil, err
	}
	return &publicAssetHandler{assets: assets, next: next}, nil
}

func cleanPublicPath(value string) bool {
	if value == "" || strings.HasPrefix(value, "/") || strings.ContainsAny(value, "\\:\x00") || path.Clean(value) != value || value == "." || value == ".." || strings.HasPrefix(value, "../") {
		return false
	}
	// Windows strips these suffixes when opening paths; do not admit aliases.
	for _, part := range strings.Split(value, "/") {
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	return true
}

func forbiddenStorage(value string) bool {
	parts := strings.Split(strings.ToLower(value), "/")
	switch parts[0] {
	case "bbs", "article", "album", "picture", "shop", "temp", "bin", "chat", "im", "wp-content":
		return true
	}
	for _, part := range parts {
		switch part {
		case "uploadfiles", "upload", "uploads", "attachment", "attachments", ".git", ".tools":
			return true
		}
	}
	return false
}

func permittedStorage(entry assetRecord) bool {
	if originalShopStyle(entry) {
		return true
	}
	if entry.LayoutImage && (entry.UserAvatar || entry.AlbumImage) || entry.UserAvatar && entry.AlbumImage {
		return false
	}
	if !entry.LayoutImage && !entry.UserAvatar && !entry.AlbumImage {
		return !forbiddenStorage(entry.Path)
	}
	parts := strings.Split(entry.Path, "/")
	if entry.UserAvatar || entry.AlbumImage {
		// The manifest declares the audited purpose; bytes do not identify an avatar.
		// Unlisted photos and album handlers retain their original fallback.
		if len(parts) < 4 || !strings.EqualFold(parts[0], "album") || !strings.EqualFold(parts[1], "upload") {
			return false
		}
		parts = parts[2:]
	} else {
		if len(parts) < 2 || !strings.EqualFold(parts[0], "UploadFiles") {
			return false
		}
		parts = parts[1:]
	}
	// The flag admits one raster file, not another private storage subtree.
	if forbiddenStorage(strings.Join(parts, "/")) {
		return false
	}
	switch strings.ToLower(path.Ext(entry.Path)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return true
	}
	return false
}

func permittedType(name, contentType string) bool {
	if strings.ContainsAny(contentType, "\r\n\x00") {
		return false
	}
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".css":
		return media == "text/css"
	case ".js":
		return media == "text/javascript" || media == "application/javascript"
	case ".png":
		return media == "image/png"
	case ".jpg", ".jpeg":
		return media == "image/jpeg"
	case ".gif":
		return media == "image/gif"
	case ".bmp":
		return media == "image/bmp"
	case ".webp":
		return media == "image/webp"
	case ".ico":
		return media == "image/x-icon" || media == "image/vnd.microsoft.icon"
	case ".svg":
		return media == "image/svg+xml"
	case ".woff":
		return media == "font/woff" || media == "application/font-woff"
	case ".woff2":
		return media == "font/woff2"
	case ".ttf":
		return media == "font/ttf" || media == "application/x-font-ttf"
	case ".otf":
		return media == "font/otf" || media == "application/x-font-opentype"
	case ".eot":
		return media == "application/vnd.ms-fontobject"
	}
	return false
}

func plainDirectory(name string, checked map[string]bool) bool {
	if checked[name] {
		return true
	}
	info, err := os.Lstat(name)
	if err != nil || !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return false
	}
	parent := filepath.Dir(name)
	if parent != name && !plainDirectory(parent, checked) {
		return false
	}
	checked[name] = true
	return true
}

func loadAssets(manifestPath, requiredRoot string) (map[string]publicAsset, error) {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	var manifest assetManifest
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return nil, err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return nil, errors.New("manifest must contain one JSON object")
	}
	root := filepath.Clean(manifest.ResourceRoot)
	if !filepath.IsAbs(root) || !filepath.IsAbs(requiredRoot) || !strings.EqualFold(root, filepath.Clean(requiredRoot)) || len(manifest.Assets) == 0 {
		return nil, errors.New("exact restored resource root and nonempty allowlist required")
	}
	checkedDirectories := map[string]bool{}
	if !plainDirectory(root, checkedDirectories) {
		return nil, errors.New("resource root must be an existing non-reparse directory")
	}
	// Preflight the declared budget before allocating or reading asset payloads.
	seen := make(map[string]bool, len(manifest.Assets))
	var total int64
	for _, entry := range manifest.Assets {
		if !cleanPublicPath(entry.Path) || !permittedStorage(entry) || !permittedType(entry.Path, entry.ContentType) || entry.Bytes < 0 || entry.Bytes > maxAssetBytes {
			return nil, fmt.Errorf("invalid public asset: %q", entry.Path)
		}
		if decoded, err := hex.DecodeString(entry.SHA256); err != nil || len(decoded) != sha256.Size {
			return nil, fmt.Errorf("invalid asset digest: %q", entry.Path)
		}
		key := "/" + strings.ToLower(entry.Path)
		if seen[key] {
			return nil, fmt.Errorf("case-colliding public path: %q", entry.Path)
		}
		seen[key] = true
		total += entry.Bytes
		if total > maxPublicBytes {
			return nil, errors.New("public style allowlist exceeds 256 MiB")
		}
	}
	assets := make(map[string]publicAsset, len(manifest.Assets))
	for _, entry := range manifest.Assets {
		file := filepath.Join(root, filepath.FromSlash(entry.Path))
		if !plainDirectory(filepath.Dir(file), checkedDirectories) {
			return nil, fmt.Errorf("non-reparse asset required: %q", entry.Path)
		}
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() || info.Size() != entry.Bytes {
			return nil, fmt.Errorf("asset length/type differs: %q", entry.Path)
		}
		data, err := os.ReadFile(file)
		digest := sha256.Sum256(data)
		if err != nil || int64(len(data)) != entry.Bytes || !strings.EqualFold(hex.EncodeToString(digest[:]), entry.SHA256) {
			return nil, fmt.Errorf("asset length/digest differs: %q", entry.Path)
		}
		if entry.LayoutImage || entry.UserAvatar || entry.AlbumImage {
			media, _, _ := mime.ParseMediaType(entry.ContentType)
			if http.DetectContentType(data) != media {
				return nil, fmt.Errorf("public image content/type differs: %q", entry.Path)
			}
		}
		assets["/"+strings.ToLower(entry.Path)] = publicAsset{data: data, contentType: entry.ContentType, etag: `"` + strings.ToLower(entry.SHA256) + `"`}
	}
	return assets, nil
}
