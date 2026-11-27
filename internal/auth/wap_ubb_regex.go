package auth

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var (
	ErrWAPUBBRegexPattern = errors.New("unsupported original UBB literal Regex pattern")
	ErrWAPUBBRegexNull    = errors.New("original UBB Regex argument was null")
	ErrWAPUBBRegexReplace = errors.New("original UBB Regex replacement group number overflow")
	ErrWAPUBBRegexCount   = errors.New("original UBB Regex replacement count out of range")
)

// Only these original, default-option, ASCII patterns are supported. None has
// a repeated capture, lookaround, backreference or zero-length whole match.
var wapUBBRegexPatterns = func() []string {
	plain := func(tag string) string { return `(\[` + tag + `\])(.[^\[]*)(\[\/` + tag + `\])` }
	attr := func(tag string, count int) string {
		return `(\[` + tag + `=` + strings.TrimPrefix(strings.Repeat(`_(.[^\]]*)`, count), "_") + `\])(.[^\[]*)(\[\/` + tag + `\])`
	}
	return []string{
		plain("img"),
		`(\[img\])(.[^\[|^\?^&]*\.(gif|jpg|bmp|jpeg|png|GIF|JPG))(\[\/img\])`,
		`(\[img=(.[^\[|^\?^&]*\.(gif|jpg|bmp|jpeg|png|GIF|JPG))\])(.[^\[]*)(\[\/img\])`,
		plain("bgsound"), plain("call"), attr("call", 1), plain("back"), plain("return"), plain("index"),
		plain("a"), attr("a", 1), plain("url"), attr("url", 1), attr("rndurl", 1), plain("rndtxt"), plain("msg"), plain("friend"),
		attr("anchor", 1), plain("i"), plain("u"), plain("b"), attr("input", 1), attr("option", 1), plain("sel"), attr("ancho", 2),
		attr("input2", 1), attr("option2", 1), plain("sel2"), plain("button2"), attr("urlancho", 2), attr("search", 2),
		attr("new", 2), attr("hot", 2), attr("good", 2), attr("days", 3), plain("login"), plain("mobi"),
		attr("coin", 1), attr("grade", 1), attr("vip", 1), attr("font", 1), attr("size", 1), attr("backcolor", 1), attr("forecolor", 1),
		`\[img=*([0-9]*),*([0-9]*)\](.[^\[]*)\[\/img]`,
		plain("strike"), attr("tq", 1), plain("codo"), attr("u", 1), plain("fly"), attr("show", 2),
		plain("wap1"), plain("wap2"), plain("nologins"), plain("logins"), attr("span", 1), attr("p", 1),
		attr("div5", 1), attr("div4", 1), attr("div3", 1), attr("div2", 1), attr("div1", 1),
		plain("td"), attr("td", 1), plain("tr"), attr("tr", 1), plain("table"), attr("table", 1), attr("div", 1),
	}
}()

type WAPUBBRegex struct{ regex *regexp.Regexp }

type WAPUBBCapture struct {
	Index, Length int
	Value         legacy.Text
}

type WAPUBBGroup struct {
	Success bool
	WAPUBBCapture
	Captures []WAPUBBCapture
}

type WAPUBBMatch struct {
	Success bool
	WAPUBBCapture
	Groups []WAPUBBGroup
}

func NewWAPUBBRegex(pattern string) (*WAPUBBRegex, error) {
	if !slices.Contains(wapUBBRegexPatterns, pattern) {
		return nil, ErrWAPUBBRegexPattern
	}
	r, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	return &WAPUBBRegex{regex: r}, nil
}

// Encode each UTF-16 unit independently. Surrogates map injectively outside the
// BMP; a valid pair remains TWO regex characters, as in the original CLR. The
// catalog contains ASCII literals/classes only, so their membership is intact.
func wapUBBRegexInput(source legacy.Text) (string, []int) {
	var out strings.Builder
	positions := make([]int, 1, len(source)*3+1)
	for i, unit := range source {
		r := rune(unit)
		if unit >= 0xd800 && unit <= 0xdfff {
			r += 0x100000
		}
		out.WriteRune(r)
		for j := 0; j < utf8.RuneLen(r); j++ {
			positions = append(positions, i+1)
		}
	}
	return out.String(), positions
}

func wapUBBRegexEmptyMatch() WAPUBBMatch {
	c := WAPUBBCapture{Value: legacy.Text{}}
	return WAPUBBMatch{WAPUBBCapture: c, Groups: []WAPUBBGroup{{WAPUBBCapture: c, Captures: []WAPUBBCapture{}}}}
}

func (r *WAPUBBRegex) matches(source legacy.Text, limit int) []WAPUBBMatch {
	input, positions := wapUBBRegexInput(source)
	indices := r.regex.FindAllStringSubmatchIndex(input, limit)
	matches := make([]WAPUBBMatch, 0, len(indices))
	for _, index := range indices {
		m := WAPUBBMatch{Success: true, Groups: make([]WAPUBBGroup, len(index)/2)}
		for n := range m.Groups {
			g := WAPUBBGroup{WAPUBBCapture: WAPUBBCapture{Value: legacy.Text{}}, Captures: []WAPUBBCapture{}}
			if index[n*2] >= 0 {
				start, end := positions[index[n*2]], positions[index[n*2+1]]
				g.Success = true
				g.WAPUBBCapture = WAPUBBCapture{Index: start, Length: end - start, Value: concatWAPGateText(source[start:end])}
				g.Captures = append(g.Captures, g.WAPUBBCapture)
			}
			m.Groups[n] = g
		}
		m.WAPUBBCapture = m.Groups[0].WAPUBBCapture
		matches = append(matches, m)
	}
	return matches
}

// Matches is Match/NextMatch over the immutable initial input, followed by the
// actual Match.Empty shape. Replacing the current source must be done separately.
func (r *WAPUBBRegex) Matches(source legacy.Text) ([]WAPUBBMatch, error) {
	if source == nil {
		return nil, ErrWAPUBBRegexNull
	}
	return append(r.matches(source, -1), wapUBBRegexEmptyMatch()), nil
}

type wapUBBReplacementPart struct {
	text  legacy.Text
	group int
	kind  uint16
}

func (r *WAPUBBRegex) replacementParts(replacement legacy.Text) ([]wapUBBReplacementPart, error) {
	var parts []wapUBBReplacementPart
	literal := func(unit uint16) {
		if len(parts) == 0 || parts[len(parts)-1].kind != 0 {
			parts = append(parts, wapUBBReplacementPart{text: legacy.Text{}})
		}
		parts[len(parts)-1].text = append(parts[len(parts)-1].text, unit)
	}
	for i := 0; i < len(replacement); {
		if replacement[i] != '$' || i+1 == len(replacement) {
			literal(replacement[i])
			i++
			continue
		}
		kind, end, group := replacement[i+1], i+2, 0
		switch kind {
		case '$':
			literal('$')
			i = end
			continue
		case '&', '`', '\'', '+', '_':
		default:
			start := i + 1
			braced := replacement[start] == '{'
			if braced {
				start++
			}
			end = start
			var number int64
			for end < len(replacement) && replacement[end] >= '0' && replacement[end] <= '9' {
				number = number*10 + int64(replacement[end]-'0')
				if number > 2147483647 {
					return nil, ErrWAPUBBRegexReplace
				}
				end++
			}
			if end == start || number > int64(r.regex.NumSubexp()) || (braced && (end == len(replacement) || replacement[end] != '}')) {
				literal('$')
				i++
				continue
			}
			if braced {
				end++
			}
			kind, group = 'g', int(number)
		}
		parts = append(parts, wapUBBReplacementPart{kind: kind, group: group})
		i = end
	}
	return parts, nil
}

func (r *WAPUBBRegex) Replace(source, replacement legacy.Text, count int32) (legacy.Text, error) {
	if source == nil || replacement == nil {
		return nil, ErrWAPUBBRegexNull
	}
	parts, err := r.replacementParts(replacement)
	if err != nil {
		return nil, err
	}
	if count < -1 {
		return nil, ErrWAPUBBRegexCount
	}
	if count == 0 {
		return concatWAPGateText(source), nil
	}
	out, start := legacy.Text{}, 0
	for _, m := range r.matches(source, int(count)) {
		out = append(out, source[start:m.Index]...)
		for _, part := range parts {
			switch part.kind {
			case 0:
				out = append(out, part.text...)
			case '&':
				out = append(out, m.Value...)
			case 'g':
				out = append(out, m.Groups[part.group].Value...)
			case '`':
				out = append(out, source[:m.Index]...)
			case '\'':
				out = append(out, source[m.Index+m.Length:]...)
			case '+':
				out = append(out, m.Groups[len(m.Groups)-1].Value...)
			case '_':
				out = append(out, source...)
			}
		}
		start = m.Index + m.Length
	}
	return append(out, source[start:]...), nil
}
