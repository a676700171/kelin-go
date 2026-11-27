package httpapp

import (
	"path/filepath"
	"strings"

	"kelin-go/internal/legacy"
)

// This preflight reads existing ancestor metadata only. Persistent directories
// are prepared outside the server; request-owned spools are never shared.
func ValidateWAPAlbumUploadHTTPOptions(o WAPHomepageHTTPOptions) error {
	if !o.AlbumUploadMultipart || o.AlbumUploadSpool == nil || o.AlbumUploadSave == nil || o.AlbumUploadPaths == nil || o.AlbumUploadFilePaths == nil {
		return albumUploadPathPending("incomplete explicit upload configuration")
	}
	root := o.AlbumUploadPaths.ApplicationRoot
	spool := o.AlbumUploadSpool.Directory
	for _, p := range []string{root, spool} {
		if _, err := albumUploadDirectoryPath(WAPAlbumUploadPathOptions{ApplicationRoot: p}, legacy.TextFromString(p)); err != nil {
			return err
		}
	}
	for _, pair := range [][2]string{{root, spool}, {spool, root}} {
		rel, err := filepath.Rel(pair[0], pair[1])
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return albumUploadPathPending("application and private spool roots must be disjoint")
		}
	}
	if o.AlbumUploadSave.Directory != filepath.Join(root, "album", "upload") {
		return albumUploadPathPending("upload transport paths must share the configured application owner")
	}
	if _, err := albumUploadDirectoryPath(*o.AlbumUploadPaths, legacy.TextFromString(o.AlbumUploadSave.Directory)); err != nil {
		return err
	}
	// CLR FileInfo resolves relative names against the original process CWD,
	// not the request's Server.MapPath execution directory.
	working := o.AlbumUploadFilePaths.WorkingDirectory
	if _, err := albumUploadPathRoot(WAPAlbumUploadPathOptions{ApplicationRoot: working}); err != nil {
		return err
	}
	if strings.ContainsRune(working, '~') {
		return albumUploadPathPending("unqualified short working-directory alias")
	}
	_, err := newWAPAlbumUploadSpool(*o.AlbumUploadSpool)
	return err
}
