package auth

import (
	"slices"

	"kelin-go/internal/legacy"
)

type NativeMemberSIDMerge struct {
	SID         legacy.Text
	CookieValue legacy.Text
	WriteCookie bool
}

// cookie is the request Cookie value AFTER the native source's ToHtm boundary;
// nil means absent. This component does not guess that conversion, write HTTP,
// choose a site, consult Session or authenticate the merged token.
func MergeNativeMemberSID(request, cookie legacy.Text) (NativeMemberSIDMerge, error) {
	if request == nil {
		return NativeMemberSIDMerge{}, ErrNativeMemberIdentityDependencies
	}
	split := func(v legacy.Text) (legacy.Text, legacy.Text) {
		for i, unit := range v {
			if unit == '-' {
				return v[:i], v[i:]
			}
		}
		return v, legacy.Text{}
	}
	requestToken, requestSuffix := split(request)
	cookieToken, cookieSuffix := split(cookie)
	merged := slices.Clone(request)
	if len(request) == 0 {
		merged = append(slices.Clone(cookieToken), cookieSuffix...)
	} else if len(requestToken) == 0 {
		merged = append(slices.Clone(cookieToken), requestSuffix...)
	} else if len(requestSuffix) == 0 {
		merged = append(slices.Clone(requestToken), cookieSuffix...)
	}
	result := NativeMemberSIDMerge{SID: slices.Clone(merged), WriteCookie: len(request) != 0}
	if result.SID == nil {
		result.SID = legacy.Text{}
	}
	if result.WriteCookie {
		// The latest source writes the merged full value BEFORE comma truncation.
		result.CookieValue = slices.Clone(merged)
	}
	result.SID = slices.Clone(splitUnits(result.SID, ',')[0])
	return result, nil
}

// Latest PageWap accepts bare tokens and preserves partial display fields when
// a suffix is short. It has no old Session sid1 or seventh-field TJ fallback.
func ReadNativeMemberSIDFields(s *SIDReadState) error {
	if s == nil || s.SIDTemp == nil {
		return ErrNativeMemberIdentityDependencies
	}
	if containsUnit(s.SIDTemp, '-') {
		parts := splitUnits(s.SIDTemp, '-')
		for i, field := range []*legacy.Text{&s.SID1, &s.Ver, &s.CS, &s.Lang, &s.MyUA, &s.Width} {
			if i >= len(parts) {
				break
			}
			*field = slices.Clone(parts[i])
		}
	} else if len(s.SIDTemp) != 0 {
		s.SID1 = slices.Clone(s.SIDTemp)
	}
	if len(s.SID1) == 0 {
		return nil
	}
	decoded, err := legacy.DecodeSIDText(s.SID1)
	if err != nil {
		return nil // original catches decode errors; this remains untrusted state
	}
	parts := splitUnits(decoded, '_')
	if textEqual(s.SiteID, "0") {
		s.SiteID = slices.Clone(parts[0])
	}
	if numeric, err := legacy.CLRIsNumericZhCN(s.SiteID); err != nil {
		return err
	} else if !numeric {
		s.SiteID = legacy.TextFromString("0")
	}
	for _, assignment := range []struct {
		index int
		field *legacy.Text
	}{{1, &s.FID}, {2, &s.UserID}, {4, &s.SessionID}} {
		if assignment.index >= len(parts) {
			break
		}
		*assignment.field = slices.Clone(parts[assignment.index])
	}
	return nil
}
