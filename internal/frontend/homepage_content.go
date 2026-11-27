package frontend

import (
	"errors"
	"html/template"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func renderHomepageContent(content *HomepageContent, page PageContext) (template.HTML, error) {
	if content == nil || strings.TrimSpace(content.Template) == "" || len(content.Template) > maxLayoutSource || !utf8.ValidString(content.Template) || strings.Contains(strings.ToLower(content.Template), ".aspx") || strings.Contains(content.Template, "<%") {
		return "", errors.New("homepage content must be a migrated Go definition")
	}
	for key, value := range content.Values {
		if key == "" || !utf8.ValidString(key) || !utf8.ValidString(value) {
			return "", errors.New("invalid homepage value")
		}
	}
	for key, items := range content.Lists {
		if key == "" || !utf8.ValidString(key) {
			return "", errors.New("invalid homepage list key")
		}
		seen := make(map[string]bool)
		for _, item := range items {
			for _, value := range []string{item.Key, item.Label, item.Detail, item.URL, item.ExternalURL, item.PendingReason, item.ImageURL, item.ImageAlt} {
				if !utf8.ValidString(value) {
					return "", errors.New("homepage item is not UTF-8")
				}
			}
			if item.Key == "" || seen[item.Key] || strings.TrimSpace(item.Label) == "" {
				return "", errors.New("homepage list item identity is missing or duplicated")
			}
			seen[item.Key] = true
			if item.URL != "" {
				if item.PendingReason != "" || item.ExternalURL != "" {
					return "", errors.New("pending homepage item must not be active")
				}
				if _, err := NativePageURL(item.URL); err != nil {
					return "", err
				}
			}
			if item.ExternalURL != "" && (item.PendingReason != "" || !homepageExternalURL(item.ExternalURL)) {
				return "", errors.New("invalid homepage outbound item")
			}
			if item.ImageURL == "" && item.ImageAlt != "" || item.ImageURL != "" && (!myFileImageURL(item.ImageURL) || strings.TrimSpace(item.ImageAlt) == "" || layoutURLHasLegacyTarget(item.ImageURL)) {
				return "", errors.New("invalid homepage image")
			}
		}
	}
	t, err := template.New("homepage-content").Funcs(template.FuncMap{"index": homepageIndex}).Option("missingkey=error").Parse(content.Template)
	if err != nil {
		return "", err
	}
	var body layoutBuffer
	if err := t.Execute(&body, struct {
		Context PageContext
		Values  map[string]string
		Lists   map[string][]HomepageItem
	}{page, content.Values, content.Lists}); err != nil {
		return "", err
	}
	z := html.NewTokenizer(strings.NewReader(body.String()))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		token := z.Token()
		if kind == html.StartTagToken || kind == html.EndTagToken || kind == html.SelfClosingTagToken {
			switch token.Data {
			case "html", "head", "body", "base", "meta", "title":
				return "", errors.New("homepage content cannot replace document metadata")
			}
		}
	}
	if z.Err() != io.EOF {
		return "", z.Err()
	}
	nodes, err := html.ParseFragment(strings.NewReader(body.String()), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", err
	}
	var visit func(*html.Node) error
	visit = func(n *html.Node) error {
		if nodeAttr(n, "data-native-slot") != "" || nodeAttr(n, "id") == "main" || strings.HasPrefix(nodeAttr(n, "id"), "homepage-") {
			return errors.New("homepage content overrides protected chrome")
		}
		if err := validateHomepageContentURLs(n); err != nil {
			return err
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	var normalized strings.Builder
	for _, node := range nodes {
		if err := visit(node); err != nil {
			return "", err
		}
		if err := html.Render(&normalized, node); err != nil {
			return "", err
		}
	}
	if strings.TrimSpace(normalized.String()) == "" {
		return "", errors.New("homepage content cannot silently become an empty page")
	}
	return template.HTML(normalized.String()), nil
}

// Go's built-in index silently supplies zero values for missing map keys.
// A missing required query/value must remain a visible preflight failure.
func homepageIndex(value any, keys ...any) (any, error) {
	v := reflect.ValueOf(value)
	for _, key := range keys {
		for v.IsValid() && (v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer) {
			if v.IsNil() {
				return nil, errors.New("homepage index has a nil receiver")
			}
			v = v.Elem()
		}
		if !v.IsValid() {
			return nil, errors.New("homepage index receiver is missing")
		}
		k := reflect.ValueOf(key)
		switch v.Kind() {
		case reflect.Map:
			if !k.IsValid() || !k.Type().AssignableTo(v.Type().Key()) {
				return nil, errors.New("homepage map index type is invalid")
			}
			v = v.MapIndex(k)
			if !v.IsValid() {
				return nil, errors.New("homepage required map key is missing")
			}
		case reflect.Array, reflect.Slice, reflect.String:
			if !k.IsValid() {
				return nil, errors.New("homepage list index is missing")
			}
			var position int64
			switch k.Kind() {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				position = k.Int()
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
				if k.Uint() >= uint64(v.Len()) {
					return nil, errors.New("homepage list index is out of range")
				}
				position = int64(k.Uint())
			default:
				return nil, errors.New("homepage list index type is invalid")
			}
			if position < 0 || position >= int64(v.Len()) {
				return nil, errors.New("homepage list index is out of range")
			}
			v = v.Index(int(position))
		default:
			return nil, errors.New("homepage index receiver is not a map or list")
		}
	}
	if !v.IsValid() {
		return nil, errors.New("homepage indexed value is missing")
	}
	return v.Interface(), nil
}
