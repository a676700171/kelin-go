package auth

import "kelin-go/internal/legacy"

type WAPImageSteps struct {
	Lower    func(legacy.Text) (legacy.Text, error)
	EndsWith func(legacy.Text, legacy.Text) (bool, error)
}

// ShowWAPImage is the original showImg, including lowercasing the whole value
// even when it is ordinary text. Culture operations must be explicit adapters.
func ShowWAPImage(source legacy.Text, p WAPImageSteps) (legacy.Text, error) {
	if source == nil {
		return legacy.Text{}, nil
	}
	if p.Lower == nil || p.EndsWith == nil {
		return nil, ErrWAPUBBPending
	}
	value, err := p.Lower(source)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	for _, suffix := range []string{".gif", ".jpg", ".jpeg", ".png"} {
		match, err := p.EndsWith(value, legacy.TextFromString(suffix))
		if err != nil {
			return nil, err
		}
		if match {
			return concatWAPGateText(legacy.TextFromString(`<img src="`), value, legacy.TextFromString(`" alt="load..."/>`)), nil
		}
	}
	return concatWAPGateText(value), nil
}
