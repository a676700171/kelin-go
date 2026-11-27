package legacy

import (
	"errors"
	"strings"

	"github.com/dlclark/regexp2"
)

var ErrNativeMemberSignedClassPending = errors.New("native signed class parameter is not migrated")

// The two manager checks are distinct in the newest PageWap.ToHtm. Neither
// role result may be inferred from form fields or collapsed into the old flag.
type NativeMemberInputFilter struct {
	KLIn, KLFilterAll, SiteFilter string
	HasSite                       bool
	SiteList                      int64
	Manager04, Manager01          bool
}

func (f NativeMemberInputFilter) ToHtm(value Text) (Text, error) {
	if len(value) == 0 {
		return Text{}, nil
	}
	value = append(Text{}, value...)
	if f.HasSite && !f.Manager04 {
		switch f.SiteList {
		case 1:
			value = value.Replace("[url", "\uff3b url").Replace("[anchor", "\uff3b anchor")
		case 2:
			value = value.Replace("[img", "\uff3b img")
		case 3:
			value = value.Replace("[", "\uff3b").Replace("]", "\uff3d")
		}
	}
	// Unlike the old helper this does not encode &, double every $, replace
	// control characters, or substitute left quotation marks.
	for _, pair := range [][2]string{{"\"", "\u201d"}, {"'", "\u2019"}, {"<", "&lt;"}, {">", "&gt;"}, {"$0", "$$0"}, {"\r\n", "[br]"}} {
		value = value.Replace(pair[0], pair[1])
	}
	patterns := f.KLIn + "|" + f.KLFilterAll
	if f.HasSite && !f.Manager04 {
		patterns += "|" + f.SiteFilter
	}
	if !f.Manager01 {
		patterns += "|action="
	}
	patterns = strings.NewReplacer("[", "", "]", "", "*", "", "+", "", ".", `\.`).Replace(patterns)
	var err error
	value, err = applyPatterns(value, strings.Split(patterns, "|"), true)
	if err != nil {
		return nil, err
	}
	for _, pair := range [][2]string{{"javascript", "\uff4aavascript"}, {"fromCharCode", "\uff46romCharCode"}, {"click", "\uff43lick"}} {
		value, err = nativeMemberFilterReplace(value, pair[0], TextFromString(pair[1]))
		if err != nil {
			return nil, err
		}
	}
	for _, suffix := range []string{".js", ".Js", ".JS", ".jS"} {
		value = value.Replace(suffix, ".\uff4a\uff53")
	}
	if !f.Manager04 {
		value = value.Replace("[sid]", "[sid2]").Replace("[sid1]", "[sid2]")
	}
	return value, nil
}

func nativeMemberFilterReplace(value Text, pattern string, replacement Text) (Text, error) {
	re, err := regexp2.Compile(pattern, regexp2.IgnoreCase)
	if err != nil {
		return nil, err
	}
	units := make([]rune, len(value))
	for i, unit := range value {
		units[i] = rune(unit)
	}
	match, err := re.FindRunesMatch(units)
	if err != nil {
		return nil, err
	}
	out, copied := make(Text, 0, len(value)), 0
	for match != nil {
		out = append(out, value[copied:match.Index]...)
		out = append(out, replacement...)
		copied = match.Index + match.Length
		match, err = re.FindNextMatch(match)
		if err != nil {
			return nil, err
		}
	}
	return append(out, value[copied:]...), nil
}

// Ordinary parameters are Form-first in the latest PageWap. The login
// backurl is a separate, explicitly Query-first branch and must not use this.
func NativeMemberRequestValue(values RequestValues, name string, filter NativeMemberInputFilter) (Text, error) {
	value := values.Form.Get(name)
	if len(value) == 0 {
		value = values.Query.Get(name)
	}
	if value == nil {
		value = Text{}
	}
	switch strings.ToLower(name) {
	case "id", "classid", "siteid", "tositeid", "touserid":
		if strings.EqualFold(name, "classid") {
			trim := value.Trim()
			for i, unit := range trim {
				if unit == ',' && i > 0 {
					// The original reaches a signed host/SQL command branch, not
					// normal multi-column navigation. No archived command executes.
					return nil, ErrNativeMemberSignedClassPending
				}
			}
		}
		if len(value.Trim()) != 0 {
			clean := value.Replace("-", "").Replace("_", "").Replace(",", "").Replace("|", "")
			numeric, err := CLRIsNumericZhCN(clean)
			if err != nil {
				return nil, err
			}
			if !numeric {
				return nil, &ParameterError{Name: name, Value: value}
			}
		}
	}
	return filter.ToHtm(value)
}
