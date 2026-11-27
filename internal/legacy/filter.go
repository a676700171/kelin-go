package legacy

import (
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/dlclark/regexp2"
)

type InputFilter struct {
	KLIn        string
	KLFilterAll string
	HasSite     bool
	SiteList    int64
	SiteFilter  string
	Manager     bool // Result of the original CheckManagerLvl("04", classadmin).
}

func (f InputFilter) Admin(s Text) (Text, error) {
	if len(s) == 0 {
		return s, nil
	}
	s = escapeCommon(s)
	if f.KLIn == "" {
		return s, nil
	}
	// BasePage does NOT discard empty patterns; a trailing | is observable.
	return applyPatterns(s, strings.Split(f.KLIn, "|"), false)
}

func (f InputFilter) WAP(s Text) (Text, error) {
	if len(s) == 0 {
		return s, nil
	}
	if f.HasSite && !f.Manager {
		switch f.SiteList {
		case 1:
			s = s.Replace("[url", "[***").Replace("[anchor", "[***")
		case 2:
			s = s.Replace("[img", "[***")
		case 3:
			s = s.Replace("[", "*").Replace("]", "*")
		}
	}
	s = escapeCommon(s)
	for _, pair := range [][2]string{{"\u20ac", "*"}, {"%1A", "*"}, {"&#xFFE5;", "*"}} {
		s = s.Replace(pair[0], pair[1])
	}
	for _, c := range "\u0002\u000f\u001b\u001f\u0001\f\v\u000f\b\u0006\u0005\u0004\u0013\u001a\u039b\u03a8\u0011\u0014\u0012\u001e\u0015\a\u0017\u000e\u0019\u0010\u001d\u0016\u026c\u079d\u0763" {
		s = s.Replace(string(c), "\u25cf")
	}
	patterns := f.KLIn + "|" + f.KLFilterAll
	if f.HasSite && !f.Manager {
		patterns += "|" + f.SiteFilter
	}
	patterns = strings.NewReplacer("[", "", "]", "", "*", "", "+", "", ".", `\.`).Replace(patterns)
	var err error
	s, err = applyPatterns(s, strings.Split(patterns, "|"), true)
	if err != nil {
		return nil, err
	}
	if !f.Manager {
		s = s.Replace("[sid]", "[sid2]").Replace("[sid1]", "[sid2]")
	}
	return s, nil
}

func escapeCommon(s Text) Text {
	// Keep this order: replacing ampersands first changes later entity matches.
	for _, p := range [][2]string{{"&", "&amp;"}, {"\"", "\u201c"}, {"'", "\u2018"}, {"<", "&lt;"}, {">", "&gt;"}, {"$", "$$"}, {"\r\n", "[br]"}} {
		s = s.Replace(p[0], p[1])
	}
	return s
}

func applyPatterns(s Text, patterns []string, skipEmpty bool) (Text, error) {
	for _, p := range patterns {
		if p == "" && skipEmpty {
			continue
		}
		re, err := regexp2.Compile(regexUTF16(p), regexp2.IgnoreCase)
		if err != nil {
			continue // Original catches invalid Regex.Replace patterns and keeps the input.
		}
		units := make([]rune, len(s))
		for i, c := range s {
			units[i] = rune(c)
		}
		match, err := re.FindRunesMatch(units)
		if err != nil {
			return nil, fmt.Errorf("legacy regex execution: %w", err)
		}
		out, copied := make(Text, 0, len(s)), 0
		for match != nil {
			out = append(out, s[copied:match.Index]...)
			out = append(out, '*')
			copied = match.Index + match.Length
			match, err = re.FindNextMatch(match)
			if err != nil {
				return nil, fmt.Errorf("legacy regex execution: %w", err)
			}
		}
		s = append(out, s[copied:]...)
	}
	return s, nil
}

func regexUTF16(pattern string) string {
	var out strings.Builder
	for _, r := range pattern {
		if r <= 0xffff {
			out.WriteRune(r)
		} else {
			h, l := utf16.EncodeRune(r)
			fmt.Fprintf(&out, `\u%04X\u%04X`, h, l)
		}
	}
	return out.String()
}
