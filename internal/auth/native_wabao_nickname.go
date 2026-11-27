package auth

import (
	"kelin-go/internal/legacy"
)

// Latest WapTool.GetColorNickName's four-argument overload. Unlike the dt
// overload it checks only .gif/.jpg and does not expire a membership badge.
func NativeWaBaoColorNickname(idname, nickname, lang, ver legacy.Text, matching WAPCultureSteps) (legacy.Text, error) {
	segments := append(append(legacy.Text{}, idname...), uint16('#'))
	split := 0
	for split < len(segments) && segments[split] != '#' {
		split++
	}
	name, color := segments[:split], segments[split+1:]
	end := 0
	for end < len(color) && color[end] != '#' && color[end] != '_' {
		end++
	}
	color = color[:end]
	lower, err := legacy.CLRLowerZhCN(name)
	if err != nil {
		return nil, err
	}
	if matching.IndexOf == nil {
		return nil, ErrNativeWaBaoDependency
	}
	image := false
	for _, ext := range []string{".gif", ".jpg"} {
		i, e := matching.IndexOf(lower, legacy.TextFromString(ext))
		if e != nil {
			return nil, e
		}
		if i > 0 {
			image = true
			break
		}
	}
	out := legacy.Text{}
	if image {
		label, e := GetWAPLang(legacy.TextFromString("\u56fe|\u5716|PIC"), lang)
		if e != nil {
			return nil, e
		}
		out = append(out, legacy.TextFromString(`<img src="`)...)
		out = append(out, name...)
		out = append(out, legacy.TextFromString(`" alt="`)...)
		out = append(out, label...)
		out = append(out, legacy.TextFromString(`"/> `)...)
	}
	if ver.String() != "1" && len(color) > 0 {
		out = append(out, legacy.TextFromString(`<font color="#`)...)
		out = append(out, color...)
		out = append(out, legacy.TextFromString(`">`)...)
		out = append(out, nickname...)
		out = append(out, legacy.TextFromString(`</font>`)...)
	} else {
		out = append(out, nickname...)
	}
	return out, nil
}
