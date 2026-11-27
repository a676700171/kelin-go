package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPMyIDPending = errors.New("original GetMyID dependency is pending")

type WAPMyIDSteps struct {
	Lower   func(legacy.Text) (legacy.Text, error)
	IndexOf WAPCultureIndexOf
	GetLang func(title, lang legacy.Text) (legacy.Text, error)
}

// GetWAPMyID preserves the two independent current-culture ToLower/IndexOf
// calls, strict index > 0, original unescaped image source and GetLang timing.
func GetWAPMyID(id, lang legacy.Text, p WAPMyIDSteps) (legacy.Text, error) {
	text := legacy.TextFromString
	getLang := p.GetLang
	if getLang == nil {
		getLang = GetWAPLang
	}
	if id == nil || len(id) == 0 {
		var err error
		id, err = getLang(text("\u666e\u901a\u4f1a\u5458|\u666e\u901a\u6703\u54e1|Ordinary Members"), lang)
		if err != nil {
			return nil, err
		}
	}
	containsImage := false
	for _, extension := range []string{".gif", ".jpg"} {
		if id == nil {
			return nil, legacy.ErrCLRNullString
		}
		if p.Lower == nil {
			return nil, fmt.Errorf("%w: String.ToLower", ErrWAPMyIDPending)
		}
		lower, err := p.Lower(id)
		if err != nil {
			return nil, err
		}
		if lower == nil {
			return nil, legacy.ErrCLRNullString
		}
		if p.IndexOf == nil {
			return nil, fmt.Errorf("%w: String.IndexOf", ErrWAPMyIDPending)
		}
		index, err := p.IndexOf(lower, text(extension))
		if err != nil {
			return nil, err
		}
		if index > 0 {
			containsImage = true
			break
		}
	}
	if !containsImage {
		return id, nil
	}
	label, err := getLang(text("\u56fe|\u5716|PIC"), lang)
	if err != nil {
		return nil, err
	}
	return concatWAPGateText(text("<img src=\""), id, text("\" alt=\""), label, text("\"/>")), nil
}
