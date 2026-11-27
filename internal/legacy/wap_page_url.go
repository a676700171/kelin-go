package legacy

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

var ErrWAPPageURLSearchPending = errors.New("original page URL name or prefix culture search not yet verified")

type wapURLGroup struct {
	name   Text
	values []Text
}

func groupWAPURLValues(values Values) ([]wapURLGroup, error) {
	var groups []wapURLGroup
	for _, p := range values {
		for _, c := range p.Name {
			if c < 32 || c > 126 {
				return nil, ErrWAPPageURLSearchPending
			}
		}
		key := p.Name
		found := -1
		for i, g := range groups {
			if (key == nil) != (g.name == nil) {
				continue
			}
			a, b := append(Text{}, key...), append(Text{}, g.name...)
			for i := range a {
				if a[i] >= 'A' && a[i] <= 'Z' {
					a[i] += 'a' - 'A'
				}
			}
			for i := range b {
				if b[i] >= 'A' && b[i] <= 'Z' {
					b[i] += 'a' - 'A'
				}
			}
			if slices.Equal(a, b) {
				found = i
				break
			}
		}
		if found < 0 {
			groups = append(groups, wapURLGroup{name: key, values: []Text{p.Value}})
		} else {
			groups[found].values = append(groups[found].values, p.Value)
		}
	}
	return groups, nil
}

// HttpValueCollection.ToString uses UrlEncodeUnicode, not UTF-8 UrlEncode.
func encodeWAPQueryUnicode(value Text) Text {
	var out Text
	for _, c := range value {
		if c < 128 {
			out = append(out, TextFromString(URLEncode(Text{c}))...)
		} else {
			hex := strconv.FormatUint(uint64(c), 16)
			out = append(out, '%', 'u')
			for n := len(hex); n < 4; n++ {
				out = append(out, '0')
			}
			out = append(out, TextFromString(hex)...)
		}
	}
	return out
}

// WAPPageURL reproduces PageWap.GetUrlQueryString after System.Web parsing.
// It preserves grouped query keys, decoded form values, and lowercase sid-only
// removal; it must not be replaced with r.URL.String() or URL.Query().Encode().
func WAPPageURL(path Text, values RequestValues, siteID Text) (Text, error) {
	return WAPPageURLWithCultureIndexOf(path, values, siteID, nil)
}

// The original tests each complete segment with CurrentCulture IndexOf("sid=").
// A live culture adapter handles short keys whose values begin with Unicode;
// callers without it retain the existing explicitly bounded ASCII behavior.
func WAPPageURLWithCultureIndexOf(path Text, values RequestValues, siteID Text, indexOf func(Text, Text) (int, error)) (Text, error) {
	path, err := CLRLowerZhCN(path)
	if err != nil {
		return nil, err
	}
	path = path.Replace("/default.aspx", "/wapindex.aspx")
	query, err := groupWAPURLValues(values.Query)
	if err != nil {
		return nil, err
	}
	form, err := groupWAPURLValues(values.Form)
	if err != nil {
		return nil, err
	}
	var combined Text
	for _, g := range query {
		for _, value := range g.values {
			if len(combined) > 0 {
				combined = append(combined, '&')
			}
			if g.name != nil {
				combined = append(combined, encodeWAPQueryUnicode(g.name)...)
				combined = append(combined, '=')
			}
			combined = append(combined, encodeWAPQueryUnicode(value)...)
		}
	}
	if len(form) > 0 {
		combined = append(combined, '&')
	}
	for i, g := range form {
		if i > 0 {
			combined = append(combined, '&')
		}
		combined = append(combined, g.name...)
		combined = append(combined, '=')
		for j, value := range g.values {
			if j > 0 {
				combined = append(combined, ',')
			}
			combined = append(combined, value...)
		}
	}
	var tail Text
	if len(combined) == 0 {
		path = append(TextFromString("/wapindex.aspx?siteid="), siteID...)
	} else {
		for i, item := range splitUnitsForPageURL(combined, '&') {
			removeSID := false
			if indexOf != nil {
				index, err := indexOf(item, TextFromString("sid="))
				if err != nil {
					return nil, err
				}
				removeSID = index == 0
			} else {
				for _, c := range item[:min(len(item), 4)] {
					if c < 32 || c > 126 {
						return nil, ErrWAPPageURLSearchPending
					}
				}
				removeSID = len(item) >= 4 && slices.Equal(item[:4], Text{'s', 'i', 'd', '='})
			}
			if removeSID {
				continue
			}
			if i != 0 {
				tail = append(tail, TextFromString("&amp;")...)
			}
			tail = append(tail, item...)
		}
	}
	if len(path) < 1 {
		return nil, ErrLegacySubstring
	}
	path = path[1:]
	if len(tail) > 0 {
		if len(tail) > 5 && slices.Equal(tail[:5], TextFromString("&amp;")) {
			tail = tail[5:]
		}
		path = append(path, '?')
		path = append(path, tail...)
	}
	return path.Replace("'", "\u2019"), nil
}

// QueryStringText is HttpValueCollection.ToString, without a leading '?' or
// PageWap's form merge, sid removal, path casing or HTML ampersand conversion.
func QueryStringText(values Values) (Text, error) {
	groups, err := groupWAPURLValues(values)
	if err != nil {
		return nil, err
	}
	out := Text{}
	first := true
	for _, group := range groups {
		for _, value := range group.values {
			if !first {
				out = append(out, '&')
			}
			first = false
			if group.name != nil {
				out = append(out, encodeWAPQueryUnicode(group.name)...)
				out = append(out, '=')
			}
			out = append(out, encodeWAPQueryUnicode(value)...)
		}
	}
	return out, nil
}

// Preserve empty unnamed entries: the existing form/request-value projection
// does not retain them, but they are observable in QueryString.ToString().
func ParseQueryStringText(raw, charset string) (Text, error) {
	if _, err := DecodeBytes(nil, charset); err != nil {
		return nil, err
	}
	values := Values{}
	if raw != "" {
		for _, item := range strings.Split(raw, "&") {
			key, value, keyed := strings.Cut(item, "=")
			var name Text
			var err error
			if keyed {
				name, err = URLDecode([]byte(key), charset)
				if err != nil {
					return nil, err
				}
			} else {
				value = key
			}
			decoded, err := URLDecode([]byte(value), charset)
			if err != nil {
				return nil, err
			}
			values = append(values, Parameter{Name: name, Value: decoded})
		}
	}
	return QueryStringText(values)
}

func splitUnitsForPageURL(value Text, separator uint16) []Text {
	var result []Text
	start := 0
	for i, c := range value {
		if c == separator {
			result = append(result, value[start:i])
			start = i + 1
		}
	}
	return append(result, value[start:])
}
