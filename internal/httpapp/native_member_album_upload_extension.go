package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
)

// FileInfo here is used only for Extension; the submitted client filename is
// never opened. Preserve Windows client separators/drive text on Linux too,
// rather than making every ordinary upload depend on a Windows process cwd.
func nativeAlbumUploadFileExtension(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, albumUploadFilePathError("System.ArgumentNullException")
	}
	if e := albumUploadPathCharacters(value); e != nil {
		return nil, e
	}
	for i, unit := range value {
		if unit == ':' && (i != 1 || !albumUploadDriveLetter(value[0])) {
			return nil, albumUploadFilePathError("System.NotSupportedException")
		}
		if unit == '?' || unit == '*' {
			return nil, albumUploadFilePathError("System.ArgumentException")
		}
	}
	filename := slices.Clone(value)
	for i := len(filename) - 1; i >= 0; i-- {
		if filename[i] == '/' || filename[i] == '\\' || filename[i] == ':' {
			filename = slices.Clone(filename[i+1:])
			break
		}
	}
	for len(filename) > 0 && (filename[len(filename)-1] == '.' || filename[len(filename)-1] == ' ') {
		filename = filename[:len(filename)-1]
	}
	return albumUploadPathExtension(filename), nil
}
