package repository

import (
	"slices"

	"kelin-go/internal/auth"
)

const nativeAlbumNameModeSQL = "SELECT @@lower_case_table_names"

// Logical DAL keys stay unchanged. Only the mode read on the admitted capture
// lease can select the server's physical spelling; mode0 remains exact.
func (r NativeMemberAlbumRepository) physicalName(name string) (string, error) {
	if !slices.Contains(append(slices.Clone(nativeAlbumTables), "wap_album_view", "ClassSystypeView", "classsystypeview"), name) {
		return "", auth.ErrNativeMemberAlbum
	}
	switch r.LowerCaseTableNames {
	case 0:
		return name, nil
	case 1:
		if !r.NameModeCaptured {
			return "", auth.ErrNativeMemberAlbum
		}
		switch name {
		case "wap_albumSubject":
			return "wap_albumsubject", nil
		case "ClassSystypeView":
			return "classsystypeview", nil
		default:
			return name, nil
		}
	default:
		return "", auth.ErrNativeMemberAlbum
	}
}
