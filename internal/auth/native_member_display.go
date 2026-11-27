package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberDisplayDependencies = errors.New("native member display dependency unavailable")

type NativeMemberDisplayInput struct {
	Ver, Lang, Width, UA legacy.Text
	Site                 *SiteInfo
}

type NativeMemberDisplayPolicy struct {
	Config  func(string) (legacy.Text, error)
	IndexOf WAPCultureIndexOf
}

type NativeMemberDisplay struct {
	Ver, Lang, Width, MoneyName legacy.Text
}

// GetNativeMemberVersionAuto reads only reached configuration tiers. The
// latest source deliberately maps both GoVersion0 and GoVersion1 to HTML2.
func GetNativeMemberVersionAuto(ua legacy.Text, p NativeMemberDisplayPolicy) (legacy.Text, error) {
	if len(ua) == 0 {
		return legacy.TextFromString("2"), nil
	}
	for _, tier := range []struct{ key, version string }{
		{"KL_GoVersion0", "2"}, {"KL_GoVersion1", "2"},
		{"KL_GoVersion4", "4"}, {"KL_GoVersion3", "3"}, {"KL_GoVersion2", "2"},
	} {
		if p.Config == nil {
			return nil, fmt.Errorf("%w: appSettings", ErrNativeMemberDisplayDependencies)
		}
		config, err := p.Config(tier.key)
		if err != nil {
			return nil, err
		}
		if config == nil {
			return nil, legacy.ErrCLRNullString
		}
		for _, term := range splitUnits(config, '|') {
			trimmed, err := TrimWAPVersionAuto(term)
			if err != nil {
				return nil, err
			}
			if len(trimmed) == 0 {
				continue
			}
			lowerUA, err := legacy.CLRLowerZhCN(ua)
			if err != nil {
				return nil, err
			}
			lowerTerm, err := legacy.CLRLowerZhCN(term)
			if err != nil {
				return nil, err
			}
			needle, err := TrimWAPVersionAuto(lowerTerm)
			if err != nil {
				return nil, err
			}
			if p.IndexOf == nil {
				return nil, fmt.Errorf("%w: UA matching", ErrNativeMemberDisplayDependencies)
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
	return legacy.TextFromString("2"), nil
}

// ResolveNativeMemberDisplay derives display fields without mutating the site
// or authenticating SID fields. No site means site-only defaults are skipped.
func ResolveNativeMemberDisplay(input NativeMemberDisplayInput, p NativeMemberDisplayPolicy) (NativeMemberDisplay, error) {
	result := NativeMemberDisplay{
		Ver: append(legacy.Text{}, input.Ver...), Lang: append(legacy.Text{}, input.Lang...),
		Width: append(legacy.Text{}, input.Width...),
	}
	if input.Site != nil {
		site := *input.Site
		version := legacy.TextFromString(site.Version)
		if len(result.Ver) == 0 {
			result.Ver = slices.Clone(legacy.WAPSiteDefault(version, 0))
		}
		if len(result.Lang) == 0 {
			result.Lang = slices.Clone(legacy.WAPSiteDefault(version, 1))
		}
		if len(result.Lang) == 0 {
			result.Lang = legacy.TextFromString("0")
		}
		if len(result.Width) == 0 {
			result.Width = slices.Clone(legacy.WAPSiteDefault(version, 2))
		}
		numeric, err := nativeMemberDisplayNumeric(result.Width)
		if err != nil {
			return NativeMemberDisplay{}, err
		}
		if !numeric {
			result.Width = legacy.TextFromString("0")
		}
		result.MoneyName = NativeMemberMoneyName(legacy.TextFromString(site.SiteMoneyName), result.Lang)
	}
	if len(result.Ver) == 0 || textEqual(result.Ver, "0") {
		ver, err := GetNativeMemberVersionAuto(input.UA, p)
		if err != nil {
			return NativeMemberDisplay{}, err
		}
		result.Ver = ver
	}
	if textEqual(result.Ver, "1") {
		result.Ver = legacy.TextFromString("2")
	}
	return result, nil
}

func NativeMemberMoneyName(value, lang legacy.Text) legacy.Text {
	if len(value) != 0 {
		return slices.Clone(value)
	}
	index, err := legacy.ParseCLRInt64ZhCN(lang)
	if err != nil || index < 0 || index > 2 {
		index = 2
	}
	return legacy.TextFromString([]string{"\u79ef\u5206", "\u7a4d\u5206", "Integral"}[index])
}

// The newest WapTool.IsNumeric rejects a minus-prefixed trimmed value before
// its parse. The existing general legacy numeric helper has another domain.
func nativeMemberDisplayNumeric(value legacy.Text) (bool, error) {
	if len(value) == 0 {
		return false, nil
	}
	trimmed, err := TrimWAPVersionAuto(value)
	if err != nil {
		return false, err
	}
	if len(trimmed) != 0 && trimmed[0] == '-' {
		return false, nil
	}
	_, err = legacy.ParseCLRInt64ZhCN(value)
	return err == nil, nil
}

// NativeMemberIPToNumber is the source's dot-segment string transform, not an
// IPv4 parser. Invalid, negative or overflowing transformed text becomes zero.
func NativeMemberIPToNumber(value legacy.Text) (int64, error) {
	if len(value) == 0 {
		return 0, nil
	}
	joined := legacy.Text{}
	for _, part := range splitUnits(value, '.') {
		if len(part) == 3 {
			joined = append(joined, part...)
		} else {
			padded := append(append(legacy.Text{}, part...), '0', '0', '0')
			joined = append(joined, padded[:3]...)
		}
	}
	numeric, err := nativeMemberDisplayNumeric(joined)
	if err != nil || !numeric {
		return 0, err
	}
	return legacy.ParseCLRInt64ZhCN(joined)
}
