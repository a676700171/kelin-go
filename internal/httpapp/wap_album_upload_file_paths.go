package httpapp

import (
	"errors"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// WorkingDirectory is the configured original process directory. Resolving a
// submitted filename never changes the Go process directory or opens that file.
type WAPAlbumUploadFilePathOptions struct{ WorkingDirectory string }

func albumUploadFilePathError(kind string) error {
	return &wapAlbumUploadPathException{cause: errors.New("original upload string path rejected argument"), clrType: kind}
}

func albumUploadPathCharacters(value legacy.Text) error {
	for _, unit := range value {
		if unit < 32 || unit == '"' || unit == '<' || unit == '>' || unit == '|' {
			return albumUploadFilePathError("System.ArgumentException")
		}
	}
	return nil
}

func albumUploadPathFileName(value legacy.Text) (legacy.Text, error) {
	if err := albumUploadPathCharacters(value); err != nil {
		return nil, err
	}
	if value == nil {
		return nil, nil
	}
	for index := len(value) - 1; index >= 0; index-- {
		if value[index] == '\\' || value[index] == '/' || value[index] == ':' {
			return slices.Clone(value[index+1:]), nil
		}
	}
	return slices.Clone(value), nil
}

func albumUploadPathFullName(options WAPAlbumUploadFilePathOptions, value legacy.Text) (legacy.Text, error) {
	cwd, err := albumUploadPathRoot(WAPAlbumUploadPathOptions{ApplicationRoot: options.WorkingDirectory})
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, albumUploadFilePathError("System.ArgumentNullException")
	}
	trimEnd, tailControl := albumUploadPathTrimSuffix(value)
	if trimEnd > 0 && len(value.Trim()) == 0 {
		if err := albumUploadPathCharacters(value[:trimEnd]); err != nil {
			return nil, err
		}
		return nil, albumUploadPathPending("unqualified Unicode whitespace normalization profile")
	}
	if tailControl && trimEnd > 0 {
		if err := albumUploadPathCharacters(value[:trimEnd]); err != nil {
			return nil, err
		}
		// Profiles differ at trim/validation and native normalization boundaries.
		return nil, albumUploadPathPending("unqualified trailing control normalization order")
	}
	if err := albumUploadPathCharacters(value); err != nil {
		return nil, err
	}
	if trimEnd == 0 {
		return nil, albumUploadFilePathError("System.ArgumentException")
	}
	path := value.Replace("/", "\\")
	for _, unit := range legacy.TextFromString(cwd) {
		if unit == '~' {
			return nil, albumUploadPathPending("unqualified short working-directory alias")
		}
	}
	for index, unit := range path {
		if unit == ':' && (index != 1 || !albumUploadDriveLetter(path[0])) {
			return nil, albumUploadFilePathError("System.NotSupportedException")
		}
		if unit == '?' || unit == '*' || unit == '~' {
			return nil, albumUploadPathPending("unqualified wildcard or extended path")
		}
	}
	if len(path) >= 2 && path[0] == '\\' && path[1] == '\\' {
		return nil, albumUploadPathPending("unqualified UNC or device namespace")
	}
	base := legacy.TextFromString(cwd)
	switch {
	case len(path) >= 2 && path[1] == ':':
		if len(path) == 2 || path[2] != '\\' {
			if albumUploadASCIIUpper(path[0]) != albumUploadASCIIUpper(base[0]) {
				return nil, albumUploadPathPending("unqualified other-drive current directory")
			}
			path = append(append(slices.Clone(base), '\\'), path[2:]...)
		}
	case path[0] == '\\':
		path = append(slices.Clone(base[:2]), path...)
	default:
		path = append(append(slices.Clone(base), '\\'), path...)
	}
	// Device aliases and padded intermediate components require a different
	// CLR normalization domain. They are not ordinary drive-absolute filenames.
	components := albumUploadPathComponents(path[3:])
	for componentIndex, component := range components {
		if slices.Equal(component, legacy.TextFromString("..")) && len(path) >= 260 {
			return nil, albumUploadPathPending("unqualified pre-normalization length cancellation")
		}
		if len(component) == 0 || slices.Equal(component, legacy.TextFromString(".")) || slices.Equal(component, legacy.TextFromString("..")) {
			continue
		}
		if componentIndex == len(components)-1 && albumUploadPathMixedDotTail(component) {
			return nil, albumUploadPathPending("unqualified trim exposing dot-component normalization")
		}
		if len(component) > 255 && (component[len(component)-1] == '.' || albumUploadPathTrailingTrimUnit(component[len(component)-1])) {
			return nil, albumUploadPathPending("unqualified component length across trailing normalization")
		}
		if component[len(component)-1] == '.' || component[len(component)-1] == ' ' {
			if componentIndex != len(components)-1 {
				return nil, albumUploadPathPending("unqualified padded path component")
			}
		}
		stem := component
		for index, unit := range component {
			if unit == '.' {
				stem = component[:index]
				break
			}
		}
		if len(stem) > 0 && stem[len(stem)-1] == ' ' {
			return nil, albumUploadPathPending("unqualified padded device stem")
		}
		for _, device := range []string{"CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9"} {
			if albumUploadPathASCIIPrefix(stem, legacy.TextFromString(device)) && len(stem) == len(device) {
				return nil, albumUploadPathPending("unqualified reserved device alias")
			}
		}
	}
	full, err := albumUploadNativeFullPath(path)
	if err != nil {
		return nil, err
	}
	if len(full) < 3 || !albumUploadDriveLetter(full[0]) || full[1] != ':' || full[2] != '\\' {
		return nil, albumUploadPathPending("unqualified normalized alias or namespace")
	}
	for _, component := range albumUploadPathComponents(full[3:]) {
		if len(component) <= 255 {
			continue
		}
		// Only unchanged ordinary components establish the shared CLR failure.
		// This is an outcome intersection, not Legacy's normalization order.
		if !slices.ContainsFunc(components, func(raw legacy.Text) bool { return slices.Equal(raw, component) }) {
			return nil, albumUploadPathPending("unqualified normalized component length")
		}
		return nil, albumUploadFilePathError("System.IO.PathTooLongException")
	}
	if len(full) >= 260 {
		return nil, albumUploadPathPending("unqualified CLR total length profile")
	}
	return full, nil
}

func albumUploadPathTrailingTrimUnit(unit uint16) bool {
	switch unit {
	case 9, 10, 11, 12, 13, 32, 133, 160:
		return true
	}
	return false
}

func albumUploadPathTrimSuffix(value legacy.Text) (end int, control bool) {
	end = len(value)
	for end > 0 && albumUploadPathTrailingTrimUnit(value[end-1]) {
		unit := value[end-1]
		control = control || unit < 32
		end--
	}
	return
}

func albumUploadPathMixedDotTail(value legacy.Text) bool {
	dot, extended := false, false
	for index := len(value) - 1; index >= 0; index-- {
		unit := value[index]
		if unit != '.' && !albumUploadPathTrailingTrimUnit(unit) {
			break
		}
		dot = dot || unit == '.'
		extended = extended || unit == 133 || unit == 160
	}
	return dot && extended
}

func albumUploadPathComponents(value legacy.Text) []legacy.Text {
	var out []legacy.Text
	start := 0
	for index, unit := range value {
		if unit == '\\' {
			out = append(out, value[start:index])
			start = index + 1
		}
	}
	return append(out, value[start:])
}

func albumUploadDriveLetter(unit uint16) bool {
	return unit >= 'A' && unit <= 'Z' || unit >= 'a' && unit <= 'z'
}

func albumUploadASCIIUpper(unit uint16) uint16 {
	if unit >= 'a' && unit <= 'z' {
		return unit - ('a' - 'A')
	}
	return unit
}

func albumUploadPathASCIIPrefix(source, prefix legacy.Text) bool {
	if len(source) < len(prefix) {
		return false
	}
	for index, unit := range prefix {
		if unit > 127 || source[index] > 127 || albumUploadASCIIUpper(source[index]) != albumUploadASCIIUpper(unit) {
			return false
		}
	}
	return true
}

// The captured immutable FullPath getter only scans UTF-16; unlike the
// constructor, it performs no metadata access and has no callback error domain.
func albumUploadPathExtension(full legacy.Text) legacy.Text {
	for index := len(full) - 1; index >= 0; index-- {
		switch full[index] {
		case '.':
			return slices.Clone(full[index:])
		case '\\', '/', ':':
			return legacy.TextFromString("")
		}
	}
	return legacy.TextFromString("")
}

func albumUploadPathSafeTarget(options WAPAlbumUploadFilePathOptions, dir, name legacy.Text) (legacy.Text, error) {
	fullDir, err := albumUploadPathFullName(options, dir)
	if err != nil {
		return nil, err
	}
	for _, unit := range fullDir {
		if unit > 127 {
			return nil, albumUploadPathPending("unqualified non-ASCII directory ordinal case mapping")
		}
	}
	if fullDir[len(fullDir)-1] != '\\' {
		fullDir = append(fullDir, '\\')
	}
	fileName, err := albumUploadPathFileName(name)
	if err != nil {
		return nil, err
	}
	if fileName == nil {
		return nil, albumUploadFilePathError("System.ArgumentNullException")
	}
	combined := append(slices.Clone(fullDir), fileName...)
	target, err := albumUploadPathFullName(options, combined)
	if err != nil {
		return nil, err
	}
	if !albumUploadPathASCIIPrefix(target, fullDir) {
		return nil, &wapAlbumUploadPathException{cause: errors.New("Invalid upload path."), clrType: "System.InvalidOperationException"}
	}
	return target, nil
}

func (h *WAPHomepageHTTP) bindAlbumUploadFilePaths(p auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	if h == nil || h.options.AlbumUploadFilePaths == nil {
		return p
	}
	options := *h.options.AlbumUploadFilePaths
	if p.FileExtension == nil {
		p.FileExtension = func(value legacy.Text) (legacy.Text, error) {
			if h.uploadClosed {
				return nil, albumUploadPathPending("expired FileInfo frame")
			}
			full, err := albumUploadPathFullName(options, value)
			if err != nil {
				return nil, err
			}
			return albumUploadPathExtension(full), nil
		}
	}
	if p.SafeUploadPath == nil {
		p.SafeUploadPath = func(dir, name legacy.Text) (legacy.Text, error) {
			if h.uploadClosed {
				return nil, albumUploadPathPending("expired safe-path frame")
			}
			return albumUploadPathSafeTarget(options, dir, name)
		}
	}
	return p
}
