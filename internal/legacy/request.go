package legacy

import (
	"fmt"
	"strings"
)

type Parameter struct {
	Name  Text // nil is the original unnamed key, not an empty key.
	Value Text
}

type Values []Parameter

type RequestValues struct {
	Form, Query Values
}

// ParseRequestValues is for the original URL-encoded login forms. Both query
// and form percent bytes use HttpRequest.ContentEncoding, including CP936.
func ParseRequestValues(query string, body []byte, charset string) (RequestValues, error) {
	q, err := parseValues([]byte(query), charset)
	if err != nil {
		return RequestValues{}, err
	}
	f, err := parseValues(body, charset)
	return RequestValues{Form: f, Query: q}, err
}

func parseValues(raw []byte, charset string) (Values, error) {
	var values Values
	if _, err := DecodeBytes(nil, charset); err != nil {
		return nil, err
	}
	for _, item := range strings.Split(string(raw), "&") {
		if item == "" {
			continue
		}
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
		text, err := URLDecode([]byte(value), charset)
		if err != nil {
			return nil, err
		}
		values = append(values, Parameter{Name: name, Value: text})
	}
	return values, nil
}

func (v Values) Get(name string) Text {
	var out Text
	found := false
	for _, p := range v {
		if p.Name == nil || !strings.EqualFold(p.Name.String(), name) {
			continue
		}
		if found {
			out = append(out, ',')
		}
		if out == nil {
			out = make(Text, 0)
		}
		out = append(out, p.Value...)
		found = true
	}
	return out
}

func (v RequestValues) RawValue(name string) Text {
	value := v.Form.Get(name)
	if len(value) == 0 {
		value = v.Query.Get(name)
	}
	if value == nil {
		value = make(Text, 0)
	}
	return value
}

type ParameterError struct {
	Name  string
	Value Text
}

func (e *ParameterError) Error() string {
	return "legacy numeric parameter validation failed: " + e.Name
}

func (v RequestValues) GetRequestValue(name string, filter InputFilter, admin bool) (Text, error) {
	s := v.RawValue(name)
	switch strings.ToLower(name) {
	case "id", "classid", "siteid", "tositeid", "touserid":
		if len(s.Trim()) != 0 {
			clean := s.Replace("-", "").Replace("_", "").Replace(",", "").Replace("|", "")
			if _, ok := ParseNumeric(clean.String()); !ok {
				return nil, &ParameterError{Name: name, Value: s}
			}
		}
	}
	if admin {
		return filter.Admin(s)
	}
	return filter.WAP(s)
}

func URLDecode(in []byte, charset string) (Text, error) {
	out, buffer := make(Text, 0, len(in)), make([]byte, 0, len(in))
	flush := func() error {
		text, err := DecodeBytes(buffer, charset)
		if err != nil {
			return err
		}
		out = append(out, text...)
		buffer = buffer[:0]
		return nil
	}
	for i := 0; i < len(in); i++ {
		b := in[i]
		if b == '+' {
			buffer = append(buffer, ' ')
			continue
		}
		if b == '%' && i+5 < len(in) && in[i+1] == 'u' {
			if n, ok := hexNumber(in[i+2 : i+6]); ok {
				if err := flush(); err != nil {
					return nil, err
				}
				out = append(out, n)
				i += 5
				continue
			}
		}
		if b == '%' && i+2 < len(in) {
			if n, ok := hexNumber(in[i+1 : i+3]); ok {
				buffer = append(buffer, byte(n))
				i += 2
				continue
			}
		}
		buffer = append(buffer, b)
	}
	if err := flush(); err != nil {
		return nil, err
	}
	// ASP.NET validates UTF-16 after %u decoding, replacing lone surrogates.
	for i := 0; i < len(out); i++ {
		if out[i] >= 0xd800 && out[i] <= 0xdbff && i+1 < len(out) && out[i+1] >= 0xdc00 && out[i+1] <= 0xdfff {
			i++
		} else if out[i] >= 0xd800 && out[i] <= 0xdfff {
			out[i] = 0xfffd
		}
	}
	return out, nil
}

func hexNumber(s []byte) (uint16, bool) {
	var n uint16
	for _, c := range s {
		n <<= 4
		switch {
		case c >= '0' && c <= '9':
			n |= uint16(c - '0')
		case c >= 'a' && c <= 'f':
			n |= uint16(c - 'a' + 10)
		case c >= 'A' && c <= 'F':
			n |= uint16(c - 'A' + 10)
		default:
			return 0, false
		}
	}
	return n, true
}

func (v RequestValues) LoginCredentials(filter InputFilter, admin bool) (name, password Text, err error) {
	nameKey, passKey := "logname", "logpass"
	if admin {
		nameKey, passKey = "UserName", "Password"
	}
	name, err = v.GetRequestValue(nameKey, filter, admin)
	if err != nil {
		return nil, nil, fmt.Errorf("login name preprocessing: %w", err)
	}
	password, err = v.GetRequestValue(passKey, filter, admin)
	if err != nil {
		return nil, nil, fmt.Errorf("password preprocessing: %w", err)
	}
	if admin {
		return CleanAdminCredential(name), CleanAdminCredential(password), nil
	}
	return CleanWAPCredential(name), CleanWAPCredential(password), nil
}
