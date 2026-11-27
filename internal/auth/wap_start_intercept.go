package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

type WAPFilterRegex interface {
	Replace(source, replacement legacy.Text) (legacy.Text, error)
}

type WAPStartInterceptSteps struct {
	Config       func(name string) (legacy.Text, error)
	IndexOf      WAPCultureIndexOf
	CompileRegex func(pattern legacy.Text) (WAPFilterRegex, error)
}

var ErrWAPStartInterceptPending = errors.New("original UBB StartIntercept dependency is missing")

// StartWAPIntercept preserves the original filter orchestration. Non-empty
// filters require a CLR-compatible regex adapter; an empty configured filter
// genuinely skips that work, even for null source/context.
func StartWAPIntercept(source legacy.Text, w *WAPWMLContext, p WAPStartInterceptSteps) (legacy.Text, error) {
	if p.Config == nil {
		return nil, ErrWAPStartInterceptPending
	}
	for _, filter := range []struct{ Key, Tag string }{{"KL_URL_FILTER", "url"}, {"KL_IMG_FILTER", "img"}} {
		value, err := p.Config(filter.Key)
		if err != nil {
			return nil, err
		}
		if textEqual(value, "") {
			continue
		}
		value, err = p.Config(filter.Key)
		if err != nil {
			return nil, err
		}
		if value == nil {
			return nil, legacy.ErrCLRNullString
		}
		if len(value) == 0 {
			continue
		}
		if source == nil {
			return nil, legacy.ErrCLRNullString
		}
		if p.IndexOf == nil {
			return nil, ErrWAPStartInterceptPending
		}
		index, err := p.IndexOf(source, legacy.TextFromString("[/"+filter.Tag+"]"))
		if err != nil {
			return nil, err
		}
		if index <= 0 {
			continue
		}
		if p.CompileRegex == nil {
			return nil, ErrWAPStartInterceptPending
		}
		pattern := concatWAPGateText(legacy.TextFromString(`(\[`+filter.Tag+`\])((/|`), value, legacy.TextFromString(`).[^\[]*)(\[\/`+filter.Tag+`\])`))
		regex, err := p.CompileRegex(pattern)
		if err != nil {
			return nil, err
		}
		replacement := legacy.TextFromString(`<img src="$2" alt="."/>`)
		if filter.Tag == "url" {
			if w == nil {
				return nil, legacy.ErrCLRNullString
			}
			replacement = wapInterceptURLReplacement(w.Ver, "$2")
		}
		if regex == nil {
			return nil, legacy.ErrCLRNullString
		}
		source, err = regex.Replace(source, replacement)
		if err != nil {
			return nil, err
		}
		if filter.Tag == "url" {
			pattern = concatWAPGateText(legacy.TextFromString(`(\[url=((/|`), value, legacy.TextFromString(`).[^\]]*)\])(.[^\[]*)(\[\/url\])`))
			regex, err = p.CompileRegex(pattern)
			if err != nil {
				return nil, err
			}
			replacement = wapInterceptURLReplacement(w.Ver, "$3")
			if regex == nil {
				return nil, legacy.ErrCLRNullString
			}
			source, err = regex.Replace(source, replacement)
			if err != nil {
				return nil, err
			}
		}
		if source == nil {
			return nil, legacy.ErrCLRNullString
		}
		warning := concatWAPGateText(legacy.TextFromString("[/img\u53ea\u80fd\u662f "), value, legacy.TextFromString(" \u5f00\u5934\u7684\u56fe\u7247\u5730\u5740]"))
		if filter.Tag == "url" {
			warning = concatWAPGateText(legacy.TextFromString("[/url\u53ea\u80fd\u94fe\u63a5 "), value, legacy.TextFromString(" \u5f00\u5934\u7684\u5730\u5740]"))
		}
		source = replaceWAPMessageText(source, "[/"+filter.Tag+"]", warning)
	}
	return source, nil
}

func wapInterceptURLReplacement(ver legacy.Text, label string) legacy.Text {
	if textEqual(ver, "0") {
		return legacy.TextFromString(`<a href="javascript:alert('UBB` + "\u65b9\u6cd5" + `:$2');">` + label + `</a>`)
	}
	return legacy.TextFromString(`<a href="$2">` + label + `</a>`)
}
