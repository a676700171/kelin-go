package auth

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPMidInput struct {
	Ver, Lang, Source, Module               legacy.Text
	UserID, HTTPStart, SiteID, ClassID, SID legacy.Text
	WML                                     *WAPWMLContext
}

type WAPToWMLSteps struct {
	StartIntercept    func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	GetCodeWEB        func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	GetAllMid         func(WAPMidInput) (legacy.Text, error)
	Extend, UBB       func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	Simplify          func(legacy.Text) (legacy.Text, error)
	Traditional       func(legacy.Text) (legacy.Text, error)
	IndexOf           WAPCultureIndexOf
	IncludeBBSReplies bool
}

var (
	ErrWAPToWMLPending = errors.New("ToWML content/conversion dependencies are missing")
	ErrWAPCodeNull     = errors.New("original code Regex argument was null")
	ErrWAPCodeReplace  = errors.New("original code Regex replacement group number overflow")
)

// ToWAPWML is the complete original orchestration. Its dependencies must be
// original content/UBB/language adapters, never identity fallbacks in HTTP.
func ToWAPWML(source legacy.Text, w *WAPWMLContext, p WAPToWMLSteps) (legacy.Text, error) {
	if len(source) == 0 {
		return legacy.Text{}, nil
	}
	if p.StartIntercept == nil || p.GetCodeWEB == nil || p.GetAllMid == nil || p.Extend == nil || p.UBB == nil || p.Simplify == nil || p.Traditional == nil || p.IndexOf == nil {
		return nil, ErrWAPToWMLPending
	}
	source, err := p.StartIntercept(source, w)
	if err != nil {
		return nil, err
	}
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	code := false
	if !textEqual(w.Ver, "1") && !textEqual(w.Ver, "2") {
		if source == nil {
			return nil, legacy.ErrCLRNullString
		}
		index, err := p.IndexOf(source, legacy.TextFromString("[/code]"))
		if err != nil {
			return nil, err
		}
		code = index > 0
	}
	if code {
		source, err = rewriteWAPCodes(source, w, p.GetCodeWEB)
		if err != nil {
			return nil, err
		}
	}
	for _, module := range []string{"getwml", "wml", "article", "bbs", "bbstopic", "download", "dl", "guessbook", "picture", "shop", "video", "ring", "link", "linkactive", "yuehui", "online", "adlink", "gongqiu", "album", "rizhi", "weibo", "games", "users", "airplane", "hotel", "paimai", "chat", "guangbo", "novel", "section", "wabao"} {
		source, err = p.GetAllMid(WAPMidInput{Ver: w.Ver, Lang: w.Lang, Source: source, Module: legacy.TextFromString(module), UserID: w.UserID, HTTPStart: w.HTTPStart, SiteID: w.SiteID, ClassID: w.ClassID, SID: w.SID, WML: w})
		if err != nil {
			return nil, err
		}
		if module == "bbs" && p.IncludeBBSReplies {
			index, err := p.IndexOf(source, legacy.TextFromString("[bbsre="))
			if err != nil {
				return nil, err
			}
			if index >= 0 {
				source, err = p.GetAllMid(WAPMidInput{Ver: w.Ver, Lang: w.Lang, Source: source, Module: legacy.TextFromString("bbsre"), UserID: w.UserID, HTTPStart: w.HTTPStart, SiteID: w.SiteID, ClassID: w.ClassID, SID: w.SID, WML: w})
				if err != nil {
					return nil, err
				}
			}
		}
	}
	source, err = p.Extend(source, w)
	if err != nil {
		return nil, err
	}
	source, err = p.UBB(source, w)
	if err != nil {
		return nil, err
	}
	if source == nil {
		return nil, legacy.ErrCLRNullString
	}
	source = source.Replace("\uff3b", "[").Replace("\uff3d", "]")
	source = replaceWAPMessageText(source, "[sid]", w.SID)
	if textEqual(w.DefaultLang, "1") && textEqual(w.Lang, "0") {
		source, err = p.Simplify(source)
		if err != nil {
			return nil, err
		}
	}
	if textEqual(w.DefaultLang, "0") && textEqual(w.Lang, "1") {
		source, err = p.Traditional(source)
		if err != nil {
			return nil, err
		}
	}
	return source, nil
}

type wapCodeMatch struct{ Start, Content, End int }

// This is only the original fixed (\[code\])(.[^\[]*)(\[\/code\])
// regex, not a general .NET regex engine. Dot consumes one UTF-16 unit except LF;
// the rest of group 2 greedily consumes units other than '[' (including LF).
func wapCodeMatches(source legacy.Text) []wapCodeMatch {
	open, close := legacy.TextFromString("[code]"), legacy.TextFromString("[/code]")
	var matches []wapCodeMatch
	for i := 0; i+len(open) < len(source); i++ {
		if !slices.Equal(source[i:i+len(open)], open) {
			continue
		}
		content := i + len(open)
		if source[content] == '\n' {
			continue
		}
		end := content + 1
		for end < len(source) && source[end] != '[' {
			end++
		}
		if end+len(close) <= len(source) && slices.Equal(source[end:end+len(close)], close) {
			matches = append(matches, wapCodeMatch{Start: i, Content: content, End: end + len(close)})
			i = end + len(close) - 1
		}
	}
	return matches
}

func rewriteWAPCodes(source legacy.Text, w *WAPWMLContext, fetch func(legacy.Text, *WAPWMLContext) (legacy.Text, error)) (legacy.Text, error) {
	if source == nil {
		// Original Match(null) is caught, but its catch's Replace(null) escapes.
		return nil, ErrWAPCodeNull
	}
	original := source
	for _, match := range wapCodeMatches(original) {
		value := original[match.Content : match.End-7]
		replacement := legacy.TextFromString("\u007b\u683c\u5f0f\u9519\u8bef\u007d")
		if _, err := legacy.ParseInt64(value.String()); err == nil {
			var err error
			replacement, err = fetch(value, w)
			if err != nil {
				if errors.Is(err, ErrWAPToWMLPending) {
					return nil, err
				}
				return replaceAllWAPCodeErrors(source), nil
			}
		}
		next, err := replaceFirstWAPCode(source, replacement)
		if err != nil {
			return replaceAllWAPCodeErrors(source), nil
		}
		source = next
		// NextMatch walks the initial source, while Replace(…,1) targets the
		// first match in the CURRENT source, including injected code tokens.
	}
	return source, nil
}

func replaceAllWAPCodeErrors(source legacy.Text) legacy.Text {
	out, start := legacy.Text{}, 0
	for _, match := range wapCodeMatches(source) {
		out = append(out, source[start:match.Start]...)
		out = append(out, legacy.TextFromString("{\u683c\u5f0f\u9519\u8bef}")...)
		start = match.End
	}
	return append(out, source[start:]...)
}

func replaceFirstWAPCode(source, replacement legacy.Text) (legacy.Text, error) {
	if source == nil || replacement == nil {
		return nil, ErrWAPCodeNull
	}
	matches := wapCodeMatches(source)
	var m wapCodeMatch
	if len(matches) != 0 {
		m = matches[0]
	}
	group := func(n int) legacy.Text {
		if len(matches) == 0 {
			return nil
		}
		switch n {
		case 0:
			return source[m.Start:m.End]
		case 1:
			return source[m.Start:m.Content]
		case 2:
			return source[m.Content : m.End-7]
		default:
			return source[m.End-7 : m.End]
		}
	}
	out := concatWAPGateText(source[:m.Start])
	for i := 0; i < len(replacement); {
		if replacement[i] != '$' || i+1 == len(replacement) {
			out = append(out, replacement[i])
			i++
			continue
		}
		var value legacy.Text
		tokenEnd := i + 2
		switch replacement[i+1] {
		case '$':
			value = legacy.Text{'$'}
		case '&':
			value = group(0)
		case '`':
			value = source[:m.Start]
		case '\'':
			value = source[m.End:]
		case '+':
			value = group(3)
		case '_':
			value = source
		default:
			start, end := i+1, i+1
			braced := replacement[start] == '{'
			if braced {
				start++
				end++
			}
			var n int64
			for end < len(replacement) && replacement[end] >= '0' && replacement[end] <= '9' {
				n = n*10 + int64(replacement[end]-'0')
				if n > 2147483647 {
					return nil, ErrWAPCodeReplace
				}
				end++
			}
			valid := end > start && (!braced || (end < len(replacement) && replacement[end] == '}')) && n <= 3
			if !valid {
				out = append(out, '$')
				i++
				continue
			}
			value = group(int(n))
			tokenEnd = end
			if braced {
				tokenEnd++
			}
		}
		out = append(out, value...)
		i = tokenEnd
	}
	// CLR parses replacement tokens even when the input has no regex match.
	if len(matches) == 0 {
		return source, nil
	}
	return append(out, source[m.End:]...), nil
}
