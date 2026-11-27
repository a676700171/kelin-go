package httpapp

import (
	"fmt"
	"slices"
	"syscall"

	"kelin-go/internal/legacy"
)

func albumUploadNativeFullPath(path legacy.Text) (legacy.Text, error) {
	input := append(slices.Clone(path), 0)
	for capacity := uint32(260); ; {
		buffer := make([]uint16, capacity)
		length, err := syscall.GetFullPathName(&input[0], capacity, &buffer[0], nil)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", albumUploadPathPending("unqualified native normalization error"), err)
		}
		if length == 0 {
			return nil, albumUploadPathPending("empty native normalization result")
		}
		if length < capacity {
			full := slices.Clone(legacy.Text(buffer[:length]))
			for len(full) > 0 && albumUploadPathTrailingTrimUnit(full[len(full)-1]) {
				full = full[:len(full)-1]
			}
			return full, nil
		}
		// Required capacity includes NUL; a successful return excludes it.
		capacity = max(length, capacity+1)
		if capacity > 32768 {
			return nil, albumUploadPathPending("native normalization resource boundary")
		}
	}
}
