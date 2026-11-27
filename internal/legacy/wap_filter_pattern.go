package legacy

import (
	"errors"
	"fmt"
)

var ErrWAPFilterPatternPending = errors.New("original WAP regex execution compatibility is pending")

// Reuse the unchanged input-corpus implementation at the live ToHtm boundaries.
// No context or configuration is read by these pure transformations.
func WAPFilterEscapes(value Text) (Text, error) {
	return (InputFilter{Manager: true}).WAP(value)
}

func WAPFilterPattern(value, pattern Text) (Text, error) {
	expression, err := wapFilterPatternUTF16(pattern)
	if err != nil {
		return nil, err
	}
	out, err := applyPatterns(value, []string{expression}, true)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrWAPFilterPatternPending, err)
	}
	return out, nil
}
