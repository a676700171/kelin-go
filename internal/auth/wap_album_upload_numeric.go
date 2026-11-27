package auth

import (
	"fmt"

	"kelin-go/internal/legacy"
)

// This is the S WapTool method body. The explicit static initializer belongs
// to its caller and must run before even the null/empty short circuit.
func WAPAlbumUploadReferenceIsNumeric(value legacy.Text, startsWith WAPCultureStartsWith) (bool, error) {
	if len(value) == 0 {
		return false, nil
	}
	trimmed, err := TrimWAPVersionAuto(value)
	if err != nil {
		return false, err
	}
	if startsWith == nil {
		return false, fmt.Errorf("%w: reference IsNumeric culture StartsWith", ErrWAPAlbumUploadPending)
	}
	negative, err := startsWith(trimmed, legacy.TextFromString("-"))
	if err != nil || negative {
		return false, err
	}
	// Only Int64.Parse is inside the original catch. Parse the original value,
	// not the trimmed string used by the earlier culture prefix check.
	return legacy.CLRIsNumericZhCN(value)
}
