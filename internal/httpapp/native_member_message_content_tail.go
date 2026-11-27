package httpapp

import (
	"regexp"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeMessageContentReplaceFirst(source string, pattern *regexp.Regexp, replacement string) (string, error) {
	indices := pattern.FindStringSubmatchIndex(source)
	expanded, e := nativeMessageContentExpandReplacement(source, pattern, indices, replacement)
	if e != nil {
		return "", e
	}
	if len(indices) == 0 {
		return source, nil
	}
	return source[:indices[0]] + expanded + source[indices[1]:], nil
}

func nativeMessageContentExpandReplacement(source string, pattern *regexp.Regexp, indices []int, replacement string) (string, error) {
	group := func(number int) legacy.Text {
		if len(indices) == 0 || number*2+1 >= len(indices) || indices[number*2] < 0 {
			return nil
		}
		return legacy.TextFromString(source[indices[number*2]:indices[number*2+1]])
	}
	names := pattern.SubexpNames()
	text := legacy.TextFromString(replacement)
	out := make(legacy.Text, 0, len(text))
	for i := 0; i < len(text); {
		if text[i] != '$' || i+1 == len(text) {
			out = append(out, text[i])
			i++
			continue
		}
		end := i + 2
		var value legacy.Text
		recognized := true
		switch text[i+1] {
		case '$':
			value = legacy.Text{'$'}
		case '&':
			value = group(0)
		case '`':
			if len(indices) > 0 {
				value = legacy.TextFromString(source[:indices[0]])
			}
		case '\'':
			if len(indices) > 0 {
				value = legacy.TextFromString(source[indices[1]:])
			}
		case '_':
			value = legacy.TextFromString(source)
		case '+':
			for number := pattern.NumSubexp(); number >= 1; number-- {
				if len(indices) > number*2 && indices[number*2] >= 0 {
					value = group(number)
					break
				}
			}
		default:
			start := i + 1
			position := start
			braced := text[start] == '{'
			if braced {
				start++
				position++
			}
			number := int64(0)
			for position < len(text) && text[position] >= '0' && text[position] <= '9' {
				number = number*10 + int64(text[position]-'0')
				if number > 2147483647 {
					return "", &NativeMemberMessageContentCapabilityError{Stage: "CLR Regex replacement Int32 overflow", Token: "numeric group"}
				}
				position++
			}
			if position > start && (!braced || position < len(text) && text[position] == '}') && number <= int64(pattern.NumSubexp()) {
				value = group(int(number))
				end = position
				if braced {
					end++
				}
			} else if braced {
				closing := start
				for closing < len(text) && text[closing] != '}' {
					closing++
				}
				recognized = false
				if closing < len(text) {
					name := text[start:closing].String()
					for number, groupName := range names {
						if groupName != "" && name == groupName {
							value = group(number)
							end = closing + 1
							recognized = true
							break
						}
					}
				}
			} else {
				recognized = false
			}
		}
		if !recognized {
			out = append(out, '$')
			i++
			continue
		}
		out = append(out, value...)
		i = end
	}
	return out.String(), nil
}

func nativeMessageContentReplaceAll(source string, pattern *regexp.Regexp, replacement string) (string, error) {
	matches := pattern.FindAllStringSubmatchIndex(source, -1)
	// CLR parses the replacement even when Regex has no current match.
	if len(matches) == 0 {
		if _, e := nativeMessageContentExpandReplacement(source, pattern, nil, replacement); e != nil {
			return "", e
		}
		return source, nil
	}
	var out strings.Builder
	start := 0
	for _, indices := range matches {
		expanded, e := nativeMessageContentExpandReplacement(source, pattern, indices, replacement)
		if e != nil {
			return "", e
		}
		out.WriteString(source[start:indices[0]])
		out.WriteString(expanded)
		start = indices[1]
	}
	out.WriteString(source[start:])
	return out.String(), nil
}

func nativeMessageContentRawIndex(source, value string, in NativeMemberMessageContentInput) (int, error) {
	if in.Matching.IndexOf != nil {
		return in.Matching.IndexOf(legacy.TextFromString(source), legacy.TextFromString(value))
	}
	for _, unit := range source + value {
		if unit > 127 {
			return -1, &NativeMemberMessageContentCapabilityError{Stage: "actual native current-culture path engine", Token: value}
		}
	}
	return strings.Index(source, value), nil
}

func nativeMessageContentCultureIndex(source, value string, in NativeMemberMessageContentInput) (int, error) {
	left, e := legacy.CLRLowerZhCN(legacy.TextFromString(source))
	if e != nil {
		return -1, e
	}
	right, e := legacy.CLRLowerZhCN(legacy.TextFromString(value))
	if e != nil {
		return -1, e
	}
	return nativeMessageContentRawIndex(left.String(), right.String(), in)
}

func nativeMessageContentRawStarts(source, value string, in NativeMemberMessageContentInput) (bool, error) {
	if in.Matching.StartsWith != nil {
		return in.Matching.StartsWith(legacy.TextFromString(source), legacy.TextFromString(value))
	}
	for _, unit := range source + value {
		if unit > 127 {
			return false, &NativeMemberMessageContentCapabilityError{Stage: "actual native current-culture prefix engine", Token: value}
		}
	}
	return strings.HasPrefix(source, value), nil
}

func nativeMessageContentSelected(pagePath, selector string, in NativeMemberMessageContentInput) (bool, error) {
	for _, pair := range [][2]string{{pagePath, selector}, {selector, pagePath}, {"," + selector + ",", "," + in.ClassID + ","}} {
		index, e := nativeMessageContentCultureIndex(pair[0], pair[1], in)
		if e != nil {
			return false, e
		}
		if index >= 0 {
			return true, nil
		}
	}
	return false, nil
}

func nativeMessageContentTail(source string, in NativeMemberMessageContentInput) (string, error) {
	for _, tag := range []string{"u", "ul"} {
		if strings.Index(source, "[/"+tag+"]") <= 0 {
			continue
		}
		pattern := regexp.MustCompile(`(\[` + tag + `=(.[^\]]*)\])([\s\S]*?)(\[/` + tag + `\])`)
		if in.Ver == "1" {
			source = pattern.ReplaceAllString(source, "$3")
			continue
		}
		original := source
		for _, match := range pattern.FindAllStringSubmatch(original, -1) {
			body := strings.ReplaceAll(match[3], "<br/>", "</li><li>")
			replacement := "<" + tag + " class=\"$2\"><li>" + body + "</li></" + tag + ">"
			var e error
			source, e = nativeMessageContentReplaceFirst(source, pattern, replacement)
			if e != nil {
				return "", e
			}
		}
	}
	// These passes follow EndIntercept in exactly the latest source order.
	for _, item := range []struct{ tag, element string }{{"span2", "span"}, {"span1", "span"}, {"span", "span"}, {"p", "p"}, {"div5", "div"}, {"div4", "div"}, {"div3", "div"}, {"div2", "div"}, {"div1", "div"}} {
		if strings.Index(source, "[/"+item.tag+"]") <= 0 {
			continue
		}
		replacement := "<" + item.element + " class=\"$1\">$2</" + item.element + ">"
		if in.Ver == "1" {
			replacement = "$2"
		}
		source = regexp.MustCompile(`\[`+item.tag+`=(.[^\]]*)\]([\s\S]*?)\[/`+item.tag+`\]`).ReplaceAllString(source, replacement)
	}
	if strings.Index(source, "[/table]") > 0 {
		for _, tag := range []string{"td", "tr", "table"} {
			source = regexp.MustCompile(`\[`+tag+`\]([\s\S]*?)\[/`+tag+`\]`).ReplaceAllString(source, "<"+tag+">$1</"+tag+">")
			open := tag
			if tag == "table" {
				open = "talbe"
			}
			source = regexp.MustCompile(`\[`+tag+`=(.[^\]]*)\]([\s\S]*?)\[/`+tag+`\]`).ReplaceAllString(source, "<"+open+" class=\"$1\">$2</"+tag+">")
		}
	}
	if strings.Index(source, "[/div]") > 0 {
		replacement := `<div class="$1">$2</div>`
		if in.Ver == "1" {
			replacement = "$2"
		}
		source = regexp.MustCompile(`\[div=(.[^\]]*)\]([\s\S]*?)\[/div\]`).ReplaceAllString(source, replacement)
	}
	for _, tag := range []string{"wap1", "wap2", "wap3", "wap4", "wap5", "nologins", "logins"} {
		if strings.Index(source, "[/"+tag+"]") <= 0 {
			continue
		}
		visible := false
		switch tag {
		case "wap1":
			visible = in.Ver == "1"
		case "wap2":
			visible = in.Ver == "2" || in.Ver == "0"
		case "wap3":
			visible = in.Ver == "3"
		case "wap4":
			visible = in.Ver == "4"
		case "wap5":
			visible = in.Ver == "5"
		case "nologins":
			visible = in.UserID == "0"
		case "logins":
			visible = in.UserID != "0"
		}
		replacement := ""
		if visible {
			replacement = "$1"
		}
		source = regexp.MustCompile(`\[`+tag+`\]([\s\S]*?)\[/`+tag+`\]`).ReplaceAllString(source, replacement)
	}
	for _, tag := range []string{"show", "noshow"} {
		if strings.Index(source, "[/"+tag+"]") <= 0 {
			continue
		}
		pattern := regexp.MustCompile(`(\[` + tag + `=(.[^\]]*)_(.[^\]]*)\])([\s\S]*?)(\[/` + tag + `\])`)
		original := source
		pagePath := strings.Split(in.Path, "?")[0]
		for _, match := range pattern.FindAllStringSubmatch(original, -1) {
			selector, mode, body := match[2], match[3], match[4]
			if selector == "default" && in.ClassID == "0" && (strings.HasPrefix(in.Path, "/wapindex") || strings.HasPrefix(in.Path, "wapindex")) {
				pagePath = "default"
			}
			selected, e := nativeMessageContentSelected(pagePath, selector, in)
			if e != nil {
				return "", e
			}
			visible := selected
			if selected && mode == "1" {
				visible = in.SiteVIP == "1"
			}
			if selected && mode == "2" {
				visible = in.SiteVIP == "0"
			}
			if tag == "noshow" {
				visible = !visible
			}
			replacement := ""
			if visible {
				replacement = body
			}
			source, e = nativeMessageContentReplaceFirst(source, pattern, replacement)
			if e != nil {
				return "", e
			}
		}
	}
	if strings.Index(source, "[/wap]") > 0 {
		pattern := regexp.MustCompile(`(\[wap=(.[^\]]*)\])([\s\S]*?)(\[/wap\])`)
		original := source
		for _, match := range pattern.FindAllStringSubmatch(original, -1) {
			valid, e := auth.NativeMemberMessageIsNumeric(legacy.TextFromString(match[2]))
			if e != nil {
				return "", e
			}
			replacement := ""
			if !valid {
				replacement = "{\u683c\u5f0f\u9519\u8bef}"
			} else if match[2] == in.Ver {
				replacement = "$3"
			}
			source, e = nativeMessageContentReplaceFirst(source, pattern, replacement)
			if e != nil {
				return "", e
			}
		}
	}
	if strings.Index(source, "[/switch]") > 0 {
		pattern := regexp.MustCompile(`(\[switch=([\s\S]*?)\])([\s\S]*?)(\[/switch\])`)
		original := source
		replacement := ""
		for _, match := range pattern.FindAllStringSubmatch(original, -1) {
			casePattern, e := regexp.Compile(`\{case=` + match[2] + `\}([\s\S]*?)(\{case=[^\}]+\}|\{default\})`)
			if e != nil {
				return "", &NativeMemberMessageContentCapabilityError{Stage: "CLR switch case regex", Token: match[2]}
			}
			selected := casePattern.FindStringSubmatch(match[3])
			if len(selected) > 0 {
				replacement = selected[1]
			} else if index := strings.Index(match[3], "{default}"); index >= 0 {
				replacement = match[3][index+9:]
			}
			// Missing case/default retains the PREVIOUS match's replacement.
			source, e = nativeMessageContentReplaceFirst(source, pattern, replacement)
			if e != nil {
				return "", e
			}
		}
	}
	return source, nil
}
