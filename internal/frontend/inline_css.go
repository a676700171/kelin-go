package frontend

import (
	"errors"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxNativeInlineCSSBytes = 256 << 10

var errNativeInlineCSS = errors.New("native inline CSS is unsafe or malformed")

type inlineCSSToken struct {
	kind byte
	text string
}

type inlineCSSGroup struct {
	close byte
	name  string
}

type inlineCSSScanner struct {
	css    string
	pos    int
	tokens []inlineCSSToken
	groups []inlineCSSGroup
}

// ValidateNativeInlineCSS checks the complete original value without rewriting it.
// It is a lexical safety gate, not a browser's stylesheet grammar implementation.
func ValidateNativeInlineCSS(css string) error {
	if len(css) > maxNativeInlineCSSBytes || !utf8.ValidString(css) || strings.Contains(strings.ToLower(css), "</style") {
		return errNativeInlineCSS
	}
	for _, r := range css {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' {
			return errNativeInlineCSS
		}
	}
	s := inlineCSSScanner{css: css}
	if err := s.scan(); err != nil {
		return err
	}
	for i, token := range s.tokens {
		name := strings.TrimLeft(strings.ToLower(token.text), "_")
		if token.kind != 'i' || (name != "behavior" && name != "-moz-binding" && name != "-ms-behavior") || i+1 >= len(s.tokens) || s.tokens[i+1].kind != ':' {
			continue
		}
		if i > 0 && !strings.ContainsRune("{;}(*", rune(s.tokens[i-1].kind)) {
			continue
		}
		// A following block identifies a selector, not a declaration property.
		depth := 0
		for j := i + 2; j < len(s.tokens); j++ {
			t := s.tokens[j].kind
			if t == '(' || t == '[' {
				depth++
			} else if t == ')' || t == ']' {
				depth--
			} else if depth == 0 && t == '{' {
				break
			} else if depth <= 0 && (t == ';' || t == '}') {
				return errNativeInlineCSS
			}
			if j == len(s.tokens)-1 {
				return errNativeInlineCSS
			}
		}
		if i+2 == len(s.tokens) {
			return errNativeInlineCSS
		}
	}
	return nil
}

func inlineCSSSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func (s *inlineCSSScanner) skipSpaceAndComments() error {
	for s.pos < len(s.css) {
		if inlineCSSSpace(s.css[s.pos]) {
			s.pos++
		} else if strings.HasPrefix(s.css[s.pos:], "/*") {
			end := strings.Index(s.css[s.pos+2:], "*/")
			if end < 0 {
				return errNativeInlineCSS
			}
			s.pos += end + 4
		} else {
			break
		}
	}
	return nil
}

func inlineCSSName(r rune) bool {
	return r == '-' || r == '_' || r == '\\' || r >= utf8.RuneSelf || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

func (s *inlineCSSScanner) escape(continuation bool) (rune, error) {
	s.pos++
	if s.pos == len(s.css) {
		return 0, errNativeInlineCSS
	}
	if s.css[s.pos] == '\n' || s.css[s.pos] == '\r' {
		if !continuation {
			return 0, errNativeInlineCSS
		}
		if s.css[s.pos] == '\r' && s.pos+1 < len(s.css) && s.css[s.pos+1] == '\n' {
			s.pos++
		}
		s.pos++
		return -1, nil
	}
	value, count := rune(0), 0
	for s.pos < len(s.css) && count < 6 {
		c := s.css[s.pos]
		digit := -1
		switch {
		case c >= '0' && c <= '9':
			digit = int(c - '0')
		case c >= 'a' && c <= 'f':
			digit = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			digit = int(c-'A') + 10
		}
		if digit < 0 {
			break
		}
		value = value*16 + rune(digit)
		s.pos++
		count++
	}
	if count > 0 {
		if value == 0 || value > utf8.MaxRune || value >= 0xd800 && value <= 0xdfff {
			return 0, errNativeInlineCSS
		}
		if s.pos < len(s.css) && inlineCSSSpace(s.css[s.pos]) {
			if s.css[s.pos] == '\r' && s.pos+1 < len(s.css) && s.css[s.pos+1] == '\n' {
				s.pos++
			}
			s.pos++
		}
		return value, nil
	}
	r, size := utf8.DecodeRuneInString(s.css[s.pos:])
	s.pos += size
	return r, nil
}

func (s *inlineCSSScanner) name() (string, error) {
	var out strings.Builder
	for s.pos < len(s.css) {
		if strings.HasPrefix(s.css[s.pos:], "/*") {
			end := strings.Index(s.css[s.pos+2:], "*/")
			if end < 0 {
				return "", errNativeInlineCSS
			}
			s.pos += end + 4
			continue
		}
		r, size := utf8.DecodeRuneInString(s.css[s.pos:])
		if !inlineCSSName(r) {
			break
		}
		if r == '\\' {
			var err error
			r, err = s.escape(false)
			if err != nil {
				return "", err
			}
		} else {
			s.pos += size
		}
		out.WriteRune(r)
	}
	return strings.ToLower(out.String()), nil
}

func (s *inlineCSSScanner) quoted() (string, error) {
	quote := s.css[s.pos]
	s.pos++
	var out strings.Builder
	for s.pos < len(s.css) {
		c := s.css[s.pos]
		if c == quote {
			s.pos++
			return out.String(), nil
		}
		if c == '\n' || c == '\r' {
			return "", errNativeInlineCSS
		}
		if c == '\\' {
			r, err := s.escape(true)
			if err != nil {
				return "", err
			}
			if r >= 0 {
				out.WriteRune(r)
			}
		} else {
			r, size := utf8.DecodeRuneInString(s.css[s.pos:])
			out.WriteRune(r)
			s.pos += size
		}
	}
	return "", errNativeInlineCSS
}

func inlineCSSLocalURL(value string) error {
	for _, r := range value {
		if unicode.IsControl(r) || r == '\\' {
			return errNativeInlineCSS
		}
	}
	value = strings.TrimSpace(value)
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || strings.HasPrefix(u.Path, "//") || strings.ContainsRune(u.Path, '\\') {
		return errNativeInlineCSS
	}
	for _, r := range u.Path {
		if unicode.IsControl(r) {
			return errNativeInlineCSS
		}
	}
	return nil
}

func inlineCSSStringImage(name string) bool {
	return name == "image-set" || name == "-webkit-image-set" || name == "image" || name == "src"
}

func (s *inlineCSSScanner) urlValue() error {
	s.pos++ // Opening parenthesis belongs to url(), not an ordinary function.
	if err := s.skipSpaceAndComments(); err != nil {
		return err
	}
	var value string
	if s.pos < len(s.css) && (s.css[s.pos] == '\'' || s.css[s.pos] == '"') {
		var err error
		value, err = s.quoted()
		if err != nil {
			return err
		}
		if err := s.skipSpaceAndComments(); err != nil {
			return err
		}
	} else {
		var out strings.Builder
		for s.pos < len(s.css) && s.css[s.pos] != ')' {
			c := s.css[s.pos]
			if inlineCSSSpace(c) {
				if err := s.skipSpaceAndComments(); err != nil {
					return err
				}
				break
			}
			if strings.HasPrefix(s.css[s.pos:], "/*") {
				if err := s.skipSpaceAndComments(); err != nil {
					return err
				}
				continue
			}
			if strings.ContainsRune("\"'({}", rune(c)) {
				return errNativeInlineCSS
			}
			if c == '\\' {
				r, err := s.escape(false)
				if err != nil {
					return err
				}
				out.WriteRune(r)
			} else {
				r, size := utf8.DecodeRuneInString(s.css[s.pos:])
				out.WriteRune(r)
				s.pos += size
			}
		}
		value = out.String()
	}
	if s.pos == len(s.css) || s.css[s.pos] != ')' {
		return errNativeInlineCSS
	}
	s.pos++
	return inlineCSSLocalURL(value)
}

func (s *inlineCSSScanner) scan() error {
	for s.pos < len(s.css) {
		if err := s.skipSpaceAndComments(); err != nil {
			return err
		}
		if s.pos == len(s.css) {
			break
		}
		c := s.css[s.pos]
		if c == '<' {
			if !strings.HasPrefix(s.css[s.pos:], "<!--") {
				return errNativeInlineCSS
			}
			s.pos += 4
			continue
		}
		if strings.HasPrefix(s.css[s.pos:], "-->") {
			s.pos += 3
			continue
		}
		if c == '\'' || c == '"' {
			value, err := s.quoted()
			if err != nil {
				return err
			}
			if n := len(s.tokens); n >= 2 && s.tokens[n-1].kind == ':' {
				property := strings.TrimLeft(s.tokens[n-2].text, "_")
				if (property == "filter" || property == "-ms-filter") && strings.Contains(strings.ToLower(value), "progid:") {
					return errNativeInlineCSS
				}
			}
			if len(s.groups) > 0 && inlineCSSStringImage(s.groups[len(s.groups)-1].name) {
				if err := inlineCSSLocalURL(value); err != nil {
					return err
				}
			}
			s.tokens = append(s.tokens, inlineCSSToken{kind: 's'})
			continue
		}
		r, _ := utf8.DecodeRuneInString(s.css[s.pos:])
		if c == '@' || inlineCSSName(r) {
			atRule := c == '@'
			if atRule {
				s.pos++
			}
			name, err := s.name()
			if err != nil || name == "" || atRule && name == "import" {
				return errNativeInlineCSS
			}
			s.tokens = append(s.tokens, inlineCSSToken{kind: 'i', text: name})
			if err := s.skipSpaceAndComments(); err != nil {
				return err
			}
			if n := len(s.tokens); name == "progid" && n >= 2 && s.tokens[n-2].kind == ':' && s.pos < len(s.css) && s.css[s.pos] == ':' {
				return errNativeInlineCSS
			}
			if !atRule && s.pos < len(s.css) && s.css[s.pos] == '(' {
				if name == "expression" || name == "progid" {
					return errNativeInlineCSS
				}
				if name == "url" {
					if err := s.urlValue(); err != nil {
						return err
					}
					continue
				}
				if name == "var" || name == "attr" || name == "env" {
					for _, group := range s.groups {
						if inlineCSSStringImage(group.name) {
							return errNativeInlineCSS
						}
					}
				}
				s.groups = append(s.groups, inlineCSSGroup{close: ')', name: name})
				s.tokens = append(s.tokens, inlineCSSToken{kind: '('})
				s.pos++
			}
		} else {
			s.tokens = append(s.tokens, inlineCSSToken{kind: c})
			s.pos++
			switch c {
			case '{':
				s.groups = append(s.groups, inlineCSSGroup{close: '}'})
			case '[':
				s.groups = append(s.groups, inlineCSSGroup{close: ']'})
			case '(':
				s.groups = append(s.groups, inlineCSSGroup{close: ')'})
			case '}', ']', ')':
				if len(s.groups) == 0 || s.groups[len(s.groups)-1].close != c {
					return errNativeInlineCSS
				}
				s.groups = s.groups[:len(s.groups)-1]
			}
		}
		if len(s.groups) > 256 {
			return errNativeInlineCSS
		}
	}
	if len(s.groups) != 0 {
		return errNativeInlineCSS
	}
	return nil
}
