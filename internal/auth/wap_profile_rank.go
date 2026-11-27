package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPProfileRankPending = errors.New("original profile rank helper dependency is pending")

type WAPProfileMedalSteps struct {
	IndexOf WAPCultureIndexOf
}

type wapProfileRankSteps struct {
	ParseInt64 func(legacy.Text) (int64, error)
}

// GetWAPProfileHandle returns the original rank title (the middle field),
// using the captured Framework zh-CN integer grammar, not host culture.
func GetWAPProfileHandle(level legacy.Text, expr, money int64, typ legacy.Text) (legacy.Text, error) {
	return wapProfileRank(level, expr, money, typ, 1, wapProfileRankSteps{})
}

// GetWAPProfileLevel selects the original third field; it is not the title.
func GetWAPProfileLevel(level legacy.Text, expr, money int64, typ legacy.Text) (legacy.Text, error) {
	return wapProfileRank(level, expr, money, typ, 2, wapProfileRankSteps{})
}

func wapProfileRank(level legacy.Text, expr, money int64, typ legacy.Text, part int, p wapProfileRankSteps) (legacy.Text, error) {
	empty := legacy.Text{}
	score := expr
	if len(typ) == 1 && typ[0] == '1' {
		score = money
	}
	if len(level) == 0 {
		return empty, nil
	}
	parts := splitUnits(level, '_')
	thresholds := splitUnits(parts[0], '|')
	if part < 0 || part >= len(parts) {
		return empty, nil
	}
	values := splitUnits(parts[part], '|')
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	for index := len(thresholds) - 1; index >= 0; index-- {
		threshold, err := parse(thresholds[index])
		if err != nil {
			if errors.Is(err, ErrWAPProfileRankPending) {
				return nil, err
			}
			return empty, nil
		}
		if score <= threshold {
			continue
		}
		if index >= len(values) {
			return empty, nil
		}
		return values[index], nil
	}
	return empty, nil
}

// GetWAPProfileMedal has no original catch. Empty entries are skipped, but
// every nonempty entry reaches the original current-culture IndexOf.
func GetWAPProfileMedal(moneyName, httpStart legacy.Text, p WAPProfileMedalSteps) (legacy.Text, error) {
	result := legacy.Text{}
	if len(moneyName) == 0 {
		return result, nil
	}
	text := legacy.TextFromString
	for _, entry := range splitUnits(moneyName, '|') {
		if len(entry) == 0 {
			continue
		}
		if p.IndexOf == nil {
			return nil, ErrWAPProfileRankPending
		}
		index, err := p.IndexOf(entry, text("XinZhang"))
		if err != nil {
			return nil, err
		}
		if index < -2147483648 || index > 2147483647 {
			return nil, ErrWAPProfileRankPending
		}
		path := legacy.Text{}
		if index < 0 {
			path = text("bbs/medal/")
		}
		result = wapProfileOnlineConcat(result, text("<img src=\""), httpStart, path, entry, text("\" alt=\".\"/>"))
	}
	return result, nil
}
