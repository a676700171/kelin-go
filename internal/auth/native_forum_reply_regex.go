package auth

import (
	"regexp"
	"strconv"
	"strings"
)

// .NET Regex.Replace's replacement string is not a literal. Nicknames and
// protected showhtml can contain dollar substitutions even though the mention
// pattern cannot. Retain the original groups and whole-input substitutions.
func NativeForumReplyRegexReplace(pattern *regexp.Regexp, source, replacement string, count int) string {
	matches := pattern.FindAllStringSubmatchIndex(source, count)
	if len(matches) == 0 {
		return source
	}
	var out strings.Builder
	cursor := 0
	for _, match := range matches {
		out.WriteString(source[cursor:match[0]])
		group := func(n int) string {
			index := n * 2
			if index+1 >= len(match) || match[index] < 0 {
				return ""
			}
			return source[match[index]:match[index+1]]
		}
		for i := 0; i < len(replacement); i++ {
			if replacement[i] != '$' || i+1 == len(replacement) {
				out.WriteByte(replacement[i])
				continue
			}
			next := replacement[i+1]
			switch next {
			case '$':
				out.WriteByte('$')
				i++
			case '&':
				out.WriteString(group(0))
				i++
			case '`':
				out.WriteString(source[:match[0]])
				i++
			case '\'':
				out.WriteString(source[match[1]:])
				i++
			case '_':
				out.WriteString(source)
				i++
			case '+':
				out.WriteString(group(len(match)/2 - 1))
				i++
			case '{':
				end := strings.IndexByte(replacement[i+2:], '}')
				if end < 0 {
					out.WriteByte('$')
					continue
				}
				end += i + 2
				n, err := strconv.Atoi(replacement[i+2 : end])
				if err != nil || n < 0 || n >= len(match)/2 {
					out.WriteByte('$')
					continue
				}
				out.WriteString(group(n))
				i = end
			default:
				if next < '0' || next > '9' {
					out.WriteByte('$')
					continue
				}
				end := i + 1
				for end < len(replacement) && replacement[end] >= '0' && replacement[end] <= '9' {
					end++
				}
				n, err := strconv.Atoi(replacement[i+1 : end])
				if err != nil || n >= len(match)/2 {
					out.WriteByte('$')
					continue
				}
				out.WriteString(group(n))
				i = end - 1
			}
		}
		cursor = match[1]
	}
	out.WriteString(source[cursor:])
	return out.String()
}
