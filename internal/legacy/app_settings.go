package legacy

import (
	"errors"
	"strings"
)

var ErrAppSettingsPending = errors.New("original appSettings adapter is pending")

// The deployed configuration keys are printable ASCII. Non-ASCII key
// comparison needs the invariant-culture NameValueCollection comparer; do not
// silently replace it with Unicode EqualFold or the page's zh-CN culture.
type AppSettings struct{ values map[string]Text }

func AppSettingNameSupported(name string) bool {
	for _, c := range name {
		if c < 32 || c > 126 {
			return false
		}
	}
	return true
}

func NewAppSettings(values map[string]*string) (*AppSettings, error) {
	if values == nil {
		return nil, nil
	}
	s := &AppSettings{values: make(map[string]Text, len(values))}
	for name, value := range values {
		key := strings.ToLower(name)
		if !AppSettingNameSupported(name) {
			return nil, ErrAppSettingsPending
		}
		if _, duplicate := s.values[key]; duplicate {
			return nil, errors.New("duplicate case-insensitive appSettings key")
		}
		var text Text
		if value != nil {
			text = TextFromString(*value)
		}
		s.values[key] = text
	}
	return s, nil
}

func (s *AppSettings) Value(name Text) (Text, error) {
	if s == nil {
		return nil, ErrAppSettingsPending
	}
	if name == nil {
		return nil, nil
	}
	key := name.String()
	if !AppSettingNameSupported(key) {
		return nil, ErrAppSettingsPending
	}
	return s.values[strings.ToLower(key)], nil
}

func GetAppString(name Text, lookup func(Text) (Text, error)) (Text, error) {
	if lookup == nil {
		return nil, ErrAppSettingsPending
	}
	text, err := lookup(name)
	if errors.Is(err, ErrAppSettingsPending) {
		return nil, err
	}
	if err != nil || text == nil {
		return TextFromString(""), nil
	}
	return text, nil
}

func (s *AppSettings) GetAppString(name Text) (Text, error) {
	return GetAppString(name, s.Value)
}
