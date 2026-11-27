package auth

import (
	_ "embed"
	"encoding/binary"
	"errors"

	"kelin-go/internal/legacy"
)

//go:embed testdata/ordinal_cookie_names.bin
var ordinalCookieNames []byte

// SIDRequestState is untrusted PageWap input. Neither source selection nor
// ReadSIDFields authenticates a user or replaces site normalization/lookup.
type SIDRequestState struct {
	SIDReadState
	ClassID legacy.Text
}

var ErrSIDSourceNull = errors.New("legacy SID source encountered a null string")

// SelectRequestSID preserves the original request/cookie source order and
// partial assignments. host is the original HTTP_HOST, not X-Forwarded-Host.
// A nil host models CLR null; cookies is the already-decoded header text.
func SelectRequestSID(values legacy.RequestValues, filter legacy.InputFilter, host, cookies legacy.Text, state *SIDRequestState) error {
	if state == nil {
		return ErrSIDSourceNull
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"siteid", &state.SiteID}, {"classid", &state.ClassID}, {"sid", &state.SIDTemp}} {
		value, err := values.GetRequestValue(field.name, filter, false)
		if err != nil {
			return err
		}
		*field.out = value
	}
	if host == nil {
		return ErrSIDSourceNull
	}
	name := append(legacy.TextFromString("sid"), splitUnits(host, '.')[0]...)
	if textEqual(state.SIDTemp, "") {
		for _, cookie := range parseSIDCookies(cookies) {
			if equalCookieName(cookie.name, name) {
				state.SIDTemp = cookie.value
				break // ASP.NET takes the first matching Cookie, not the last.
			}
		}
	}
	if state.SIDTemp == nil {
		return ErrSIDSourceNull
	}
	state.SIDTemp = splitUnits(state.SIDTemp, ',')[0]
	return nil
}

type sidRequestCookie struct{ name, value legacy.Text }

// This models only request Cookie names/values used by the source stage.
// Response-cookie merging, header decoding, limits and validation are upstream.
func parseSIDCookies(header legacy.Text) []sidRequestCookie {
	var cookies []sidRequestCookie
	for _, segment := range splitUnits(header, ';') {
		segment = segment.Trim()
		if len(segment) == 0 {
			continue
		}
		cookie := parseSIDCookie(segment)
		if len(cookies) > 0 && len(cookie.name) > 0 && cookie.name[0] == '$' {
			// ASP.NET applies $Path/$Domain to the preceding cookie and ignores
			// other $ attributes; none change the name/value consumed here.
			continue
		}
		cookies = append(cookies, cookie)
	}
	return cookies
}

func parseSIDCookie(segment legacy.Text) sidRequestCookie {
	var cookie sidRequestCookie
	first := true
	var groups []struct {
		name   legacy.Text
		values []legacy.Text
	}
	for start := 0; start < len(segment); {
		end := start
		for end < len(segment) && segment[end] != '&' {
			end++
		}
		if first {
			equal := unitIndex(segment[start:end], '=')
			if equal >= 0 {
				cookie.name = segment[start : start+equal]
				start += equal + 1
			} else if end == len(segment) {
				cookie.name = segment
				return cookie // A bare name has a null Value, not an empty Value.
			}
			first = false
		}
		var name legacy.Text
		value := segment[start:end]
		if equal := unitIndex(value, '='); equal >= 0 {
			name, value = value[:equal], value[equal+1:]
		}
		group := -1
		for i := range groups {
			if equalCookieName(groups[i].name, name) {
				group = i
				break
			}
		}
		if group < 0 {
			groups = append(groups, struct {
				name   legacy.Text
				values []legacy.Text
			}{name: name})
			group = len(groups) - 1
		}
		groups[group].values = append(groups[group].values, value)
		start = end + 1
	}
	cookie.value = legacy.Text{}
	for _, group := range groups {
		if len(cookie.value) > 0 {
			cookie.value = append(cookie.value, '&')
		}
		for i, value := range group.values {
			if i > 0 {
				cookie.value = append(cookie.value, '&')
			}
			if group.name != nil {
				cookie.value = append(cookie.value, group.name...)
				cookie.value = append(cookie.value, '=')
			}
			cookie.value = append(cookie.value, value...)
		}
	}
	return cookie
}

func unitIndex(text legacy.Text, value uint16) int {
	for i, unit := range text {
		if unit == value {
			return i
		}
	}
	return -1
}

func equalCookieName(left, right legacy.Text) bool {
	// CLR ordinal folding keeps Kelvin and final sigma separate from K/sigma;
	// Unicode simple folding from Go must not merge those Cookie subkeys.
	if (left == nil) != (right == nil) || len(left) != len(right) {
		return false
	}
	for i, unit := range left {
		a := binary.LittleEndian.Uint16(ordinalCookieNames[int(unit)*2:])
		b := binary.LittleEndian.Uint16(ordinalCookieNames[int(right[i])*2:])
		if a != b {
			return false
		}
	}
	return true
}
