package repository

import (
	"strings"

	"kelin-go/internal/auth"
)

// This validates explicit assembly inputs only. Every operation still admits
// its actual lease and rechecks its exact SHOW CREATE metadata before SQL.
func (r NativeMemberAlbumRepository) ValidateNativeAlbumConfiguration() error {
	if r.Pool.ReadDB == nil || r.Pool.CommandDB == nil || r.Pool.Timeout <= 0 || !nativeAdminDirectBindingValid(r.Pool.Binding) {
		return auth.ErrNativeMemberAlbum
	}
	for _, name := range nativeAlbumTables {
		if _, e := r.table(name); e != nil {
			return e
		}
		physical, e := r.physicalName(name)
		if e != nil {
			return e
		}
		if !strings.HasPrefix(r.Schema[name], "CREATE TABLE `"+physical+"` (") {
			return auth.ErrNativeMemberAlbum
		}
	}
	// View metadata failure belongs to the route that actually uses that view.
	// Do not prevent all metadata-only/other-family routes from being mounted.
	// Each reached view lease still rechecks all four captured SHOW columns.
	if r.ClassViewName != "ClassSystypeView" && r.ClassViewName != "classsystypeview" {
		return auth.ErrNativeMemberAlbum
	}
	if r.AlbumView != "" && (r.AlbumViewCharacterSetClient == "" || r.AlbumViewCollationConnection == "") {
		return auth.ErrNativeMemberAlbum
	}
	if r.ClassView != "" && (r.ClassViewCharacterSetClient == "" || r.ClassViewCollationConnection == "") {
		return auth.ErrNativeMemberAlbum
	}
	if _, e := r.table(r.ClassViewName); e != nil {
		return e
	}
	return nil
}
