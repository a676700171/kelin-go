package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPVersionAutoSteps struct {
	Config  func(legacy.Text) (legacy.Text, error)
	Split   func(legacy.Text) ([]legacy.Text, error)
	Trim    func(legacy.Text) (legacy.Text, error)
	Lower   func(legacy.Text) (legacy.Text, error)
	IndexOf WAPCultureIndexOf
}

var ErrWAPVersionAutoPending = errors.New("original automatic version dependency is pending")

func wapVersionAutoPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPVersionAutoPending, name)
}

// GetWAPVersionAuto reads each reached configuration tier afresh. This method
// has no WapTool field boundary and must not initialize a shared cache.
func GetWAPVersionAuto(ua legacy.Text, p WAPVersionAutoSteps) (legacy.Text, error) {
	if ua == nil || len(ua) == 0 {
		return legacy.TextFromString("1"), nil
	}
	for _, tier := range []struct{ key, version string }{
		{"KL_GoVersion0", "2"},
		{"KL_GoVersion1", "1"},
		{"KL_GoVersion4", "4"},
		{"KL_GoVersion3", "3"},
		{"KL_GoVersion2", "2"},
	} {
		if p.Config == nil {
			return nil, wapVersionAutoPending("GetAppString")
		}
		config, err := p.Config(legacy.TextFromString(tier.key))
		if err != nil {
			return nil, err
		}
		if p.Split == nil {
			return nil, wapVersionAutoPending("String.Split")
		}
		terms, err := p.Split(config)
		if err != nil {
			return nil, err
		}
		for _, term := range terms {
			if p.Trim == nil {
				return nil, wapVersionAutoPending("String.Trim")
			}
			trimmed, err := p.Trim(term)
			if err != nil {
				return nil, err
			}
			if len(trimmed) == 0 {
				continue
			}
			if p.Lower == nil {
				return nil, wapVersionAutoPending("String.ToLower")
			}
			// Original ToLower is repeated for each nonempty term; do not move
			// it before the skip branch or reuse a normalized UA across tiers.
			lowerUA, err := p.Lower(ua)
			if err != nil {
				return nil, err
			}
			lowerTerm, err := p.Lower(term)
			if err != nil {
				return nil, err
			}
			needle, err := p.Trim(lowerTerm)
			if err != nil {
				return nil, err
			}
			if p.IndexOf == nil {
				return nil, wapVersionAutoPending("culture String.IndexOf")
			}
			index, err := p.IndexOf(lowerUA, needle)
			if err != nil {
				return nil, err
			}
			if index >= 0 {
				return legacy.TextFromString(tier.version), nil
			}
		}
	}
	return legacy.TextFromString("1"), nil
}

func SplitWAPVersionAuto(value legacy.Text) ([]legacy.Text, error) {
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	return splitUnits(value, '|'), nil
}

// The original Framework String.Trim whitespace set is independently captured
// over all BMP units by the module oracle; lone surrogates are not whitespace.
func TrimWAPVersionAuto(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	space := func(unit uint16) bool {
		return unit >= 0x0009 && unit <= 0x000d || unit >= 0x2000 && unit <= 0x200a ||
			unit == 0x0020 || unit == 0x0085 || unit == 0x00a0 || unit == 0x1680 ||
			unit == 0x2028 || unit == 0x2029 || unit == 0x202f || unit == 0x205f || unit == 0x3000
	}
	start, end := 0, len(value)
	for start < end && space(value[start]) {
		start++
	}
	for end > start && space(value[end-1]) {
		end--
	}
	return value[start:end], nil
}
