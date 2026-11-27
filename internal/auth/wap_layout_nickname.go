package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var (
	ErrWAPLayoutNicknamePending       = errors.New("new WapTool GetColorNickName dependency is pending")
	ErrWAPLayoutNicknameNullReference = errors.New("new WapTool GetColorNickName System.NullReferenceException")
)

type WAPLayoutNicknameSteps struct {
	Now        func() (legacy.CLRDateTimeValue, error)
	Lower      func(legacy.Text) (legacy.Text, error)
	IndexOf    func(source, value legacy.Text) (int, error)
	GetLang    func(value, lang legacy.Text) (legacy.Text, error)
	FormatDays func(value float64, format legacy.Text) (legacy.Text, error)
}

// SOURCE: new-ubb-20261108/WapTool.cs:5899-5938, only the overload with dt.
// Culture operations are lazy seams, not Go Unicode/string approximations.
func RenderWAPLayoutNickname(idname, nickname, lang, ver legacy.Text, end legacy.CLRDateTimeValue, p WAPLayoutNicknameSteps) (legacy.Text, error) {
	joined := append(append(make(legacy.Text, 0, len(idname)+1), idname...), '#')
	first := slices.Index(joined, uint16('#'))
	text := joined[:first]
	color := joined[first+1:]
	if next := slices.Index(color, uint16('#')); next >= 0 {
		color = color[:next]
	}
	if underscore := slices.Index(color, uint16('_')); underscore >= 0 {
		color = color[:underscore]
	}
	image := false
	for _, extension := range []string{".gif", ".jpg", ".png"} {
		if p.Lower == nil {
			return nil, fmt.Errorf("%w: ToLower", ErrWAPLayoutNicknamePending)
		}
		lowered, err := p.Lower(text)
		if err != nil {
			return nil, err
		}
		if lowered == nil {
			return nil, ErrWAPLayoutNicknameNullReference
		}
		if p.IndexOf == nil {
			return nil, fmt.Errorf("%w: IndexOf", ErrWAPLayoutNicknamePending)
		}
		index, err := p.IndexOf(lowered, legacy.TextFromString(extension))
		if err != nil {
			return nil, err
		}
		if index > 0 {
			image = true
			break
		}
	}
	out := make(legacy.Text, 0)
	if image {
		if err := end.Validate(); err != nil {
			return nil, err
		}
		var days int64
		if end.Ticks != 0 {
			if p.Now == nil {
				return nil, fmt.Errorf("%w: DateTime.Now", ErrWAPLayoutNicknamePending)
			}
			now, err := p.Now()
			if err != nil {
				return nil, err
			}
			total, err := legacy.CLRDateTimeTotalDays(end, now)
			if err != nil {
				return nil, err
			}
			if p.FormatDays == nil {
				return nil, fmt.Errorf("%w: TotalDays.ToString(f0)", ErrWAPLayoutNicknamePending)
			}
			formatted, err := p.FormatDays(total, legacy.TextFromString("f0"))
			if err != nil {
				return nil, err
			}
			days, err = legacy.ParseCLRInt64ZhCN(formatted)
			if err != nil {
				return nil, err
			}
		}
		if end.Ticks != 0 && days < 1 {
			out = append(out, legacy.TextFromString("<img src=\"/NetImages/vipx.gif\" alt=\"\u5df2\u8fc7\u671f"+strconv.FormatInt(days, 10)+"\u5929\"/>")...)
		} else {
			if p.GetLang == nil {
				return nil, fmt.Errorf("%w: GetLang", ErrWAPLayoutNicknamePending)
			}
			label, err := p.GetLang(legacy.TextFromString("\u56fe|\u5716|PIC"), lang)
			if err != nil {
				return nil, err
			}
			out = append(out, legacy.TextFromString("<img src=\"")...)
			out = append(out, text...)
			out = append(out, legacy.TextFromString("\" alt=\"")...)
			out = append(out, label...)
			out = append(out, legacy.TextFromString("\"/>")...)
		}
		out = append(out, ' ')
	}
	if !slices.Equal(ver, legacy.TextFromString("1")) && len(color) != 0 {
		out = append(out, legacy.TextFromString("<font color=\"#")...)
		out = append(out, color...)
		out = append(out, legacy.TextFromString("\">")...)
		out = append(out, nickname...)
		out = append(out, legacy.TextFromString("</font>")...)
	} else {
		out = append(out, nickname...)
	}
	return out, nil
}
