package auth

import (
	"errors"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrNativeCharReplaceRequired = errors.New("old replacement text is empty")
var ErrNativeCharReplaceInput = errors.New("invalid native replacement input")

type NativeCharReplaceRule struct {
	ID, SiteID, MakerID, HangBiaoShi int64
	SysType string
	Old, New, ThreeTop, ThreeDown legacy.Text
}

func NativeCharReplaceTextValid(value legacy.Text) bool {
	return value != nil && slices.Equal(value, legacy.TextFromString(value.String()))
}

func CloneNativeCharReplaceRule(rule NativeCharReplaceRule) NativeCharReplaceRule {
	rule.Old, rule.New = slices.Clone(rule.Old), slices.Clone(rule.New)
	rule.ThreeTop, rule.ThreeDown = slices.Clone(rule.ThreeTop), slices.Clone(rule.ThreeDown)
	return rule
}

func NativeCharReplaceRuleEqual(a, b NativeCharReplaceRule) bool {
	return a.ID == b.ID && a.SiteID == b.SiteID && a.MakerID == b.MakerID && a.HangBiaoShi == b.HangBiaoShi && a.SysType == b.SysType &&
		slices.Equal(a.Old, b.Old) && slices.Equal(a.New, b.New) && slices.Equal(a.ThreeTop, b.ThreeTop) && slices.Equal(a.ThreeDown, b.ThreeDown)
}

// Latest add/mod read raw Form values. Applying ToHtm here changes stored rules.
func NativeCharReplaceAddModel(siteID, userID int64, old, replacement legacy.Text) (NativeCharReplaceRule, error) {
	if siteID <= 0 || userID <= 0 || !NativeCharReplaceTextValid(old) || !NativeCharReplaceTextValid(replacement) {
		return NativeCharReplaceRule{}, ErrNativeCharReplaceInput
	}
	if len(old.Trim()) == 0 {
		return NativeCharReplaceRule{}, ErrNativeCharReplaceRequired
	}
	return NativeCharReplaceRule{SiteID: siteID, MakerID: userID, SysType: "charReplace", Old: slices.Clone(old), New: slices.Clone(replacement), ThreeTop: legacy.Text{}, ThreeDown: legacy.Text{}}, nil
}

func NativeCharReplaceModifyModel(current NativeCharReplaceRule, old, replacement legacy.Text) (NativeCharReplaceRule, error) {
	if current.ID <= 0 || current.SiteID <= 0 || !NativeCharReplaceTextValid(old) || !NativeCharReplaceTextValid(replacement) ||
		!NativeCharReplaceTextValid(current.ThreeTop) || !NativeCharReplaceTextValid(current.ThreeDown) {
		return NativeCharReplaceRule{}, ErrNativeCharReplaceInput
	}
	if len(old.Trim()) == 0 {
		return NativeCharReplaceRule{}, ErrNativeCharReplaceRequired
	}
	current = CloneNativeCharReplaceRule(current)
	current.Old, current.New = slices.Clone(old), slices.Clone(replacement)
	// Latest GetModel(id) omits makerid; its new model defaults to zero,
	// and the latest Update SET includes makerid. This is a witnessed quirk.
	current.MakerID = 0
	return current, nil
}

func NativeCharReplaceCacheKey(siteID int64) (legacy.Text, error) {
	if siteID <= 0 { return nil, ErrNativeCharReplaceInput }
	return legacy.TextFromString("CharReplaceToChar" + strconv.FormatInt(siteID, 10)), nil
}
