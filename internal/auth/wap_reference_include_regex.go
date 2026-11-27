package auth

import (
	"errors"
	"fmt"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceIncludeRegex = errors.New("invalid original CLR include Regex syntax")

func referenceIncludeRangePattern(boundaries []uint16, negate, inClass bool) string {
	points := make([]int, 0, len(boundaries)+2)
	if negate {
		points = append(points, 0)
	}
	for _, boundary := range boundaries {
		points = append(points, int(boundary))
	}
	if len(points)%2 != 0 {
		points = append(points, 65536)
	}
	var out strings.Builder
	if !inClass {
		out.WriteByte('[')
	}
	for n := 0; n < len(points); n += 2 {
		if points[n] >= points[n+1] {
			continue
		}
		fmt.Fprintf(&out, `\u%04X`, points[n])
		if points[n+1]-points[n] > 1 {
			fmt.Fprintf(&out, `-\u%04X`, points[n+1]-1)
		}
	}
	if !inClass {
		out.WriteByte(']')
	}
	return out.String()
}

// regexp2 also accepts PCRE property/hex syntax and Unicode options absent in
// CLR. Validate active syntax (not escaped literals or comments), and restore
// CLR's own property ranges before handing the pattern to the regex engine.
func referenceIncludeCLRPattern(pattern legacy.Text) (string, error) {
	var out strings.Builder
	write := func(value legacy.Text) { out.WriteString(referenceIncludeRegexPattern(value)) }
	inClass, firstClass := false, false
	classStart := 0
	var classParents []int
	ignoreSpace := false
	var options []bool
	for n := 0; n < len(pattern); {
		unit := pattern[n]
		if !inClass && ignoreSpace && unit == '#' {
			end := n
			for end < len(pattern) && pattern[end] != '\n' {
				end++
			}
			write(pattern[n:end])
			n = end
			continue
		}
		if !inClass && unit == '(' && n+2 < len(pattern) && pattern[n+1] == '?' && pattern[n+2] == '#' {
			end := n + 3
			for end < len(pattern) && pattern[end] != ')' {
				end++
			}
			if end < len(pattern) {
				end++
			}
			write(pattern[n:end])
			n = end
			continue
		}
		if unit == '\\' && n+1 < len(pattern) {
			escape := pattern[n+1]
			if escape == 'x' && n+2 < len(pattern) && pattern[n+2] == '{' {
				return "", ErrWAPReferenceIncludeRegex
			}
			setName := ""
			if escape == 'w' || escape == 'W' || escape == 'd' || escape == 'D' || escape == 's' || escape == 'S' {
				setName = string(rune(escape | 0x20))
			}
			if setName != "" || escape == 'p' || escape == 'P' {
				// A category is not a legal range endpoint in the original CLR.
				first := classStart + 1
				if first < len(pattern) && pattern[first] == '^' {
					first++
				}
				if inClass && n > first+1 && pattern[n-1] == '-' {
					slashes := 0
					for before := n - 2; before >= first && pattern[before] == '\\'; before-- {
						slashes++
					}
					if slashes%2 == 0 {
						return "", ErrWAPReferenceIncludeRegex
					}
				}
				end, name := n+1, setName
				if setName == "" {
					if n+2 >= len(pattern) || pattern[n+2] != '{' {
						return "", ErrWAPReferenceIncludeRegex
					}
					end = n + 3
					for end < len(pattern) && pattern[end] != '}' {
						end++
					}
					if end == len(pattern) {
						return "", ErrWAPReferenceIncludeRegex
					}
					name = pattern[n+3 : end].String()
				}
				if inClass && end+2 < len(pattern) && pattern[end+1] == '-' && pattern[end+2] != ']' && pattern[end+2] != '[' {
					return "", ErrWAPReferenceIncludeRegex
				}
				negate := escape == 'P' || escape == 'W' || escape == 'D' || escape == 'S'
				if boundaries, ok := wapReferenceIncludeBlocks[name]; ok {
					out.WriteString(referenceIncludeRangePattern(boundaries, negate, inClass))
				} else if boundaries, ok := wapReferenceIncludeCategories[name]; ok && (setName != "" || name != "w" && name != "d" && name != "s") {
					out.WriteString(referenceIncludeRangePattern(boundaries, negate, inClass))
				} else {
					return "", ErrWAPReferenceIncludeRegex
				}
				n = end + 1
			} else {
				write(pattern[n : n+2])
				n += 2
			}
			firstClass = false
			continue
		}
		if !inClass && unit == '(' {
			if n+2 < len(pattern) && pattern[n+1] == '?' {
				end, off, nextSpace := n+2, false, ignoreSpace
				for end < len(pattern) {
					flag := pattern[end]
					if flag == 'u' || flag == 'U' {
						return "", ErrWAPReferenceIncludeRegex
					}
					if flag == '-' || flag == '+' {
						off = flag == '-'
					} else if strings.ContainsRune("iImMnNsSxXdD", rune(flag)) {
						if flag == 'x' || flag == 'X' {
							nextSpace = !off
						}
					} else {
						break
					}
					end++
				}
				if end > n+2 && end < len(pattern) && (pattern[end] == ':' || pattern[end] == ')') {
					if pattern[end] == ':' {
						options = append(options, ignoreSpace)
					}
					ignoreSpace = nextSpace
					write(pattern[n : end+1])
					n = end + 1
					continue
				}
			}
			options = append(options, ignoreSpace)
		} else if !inClass && unit == ')' && len(options) != 0 {
			ignoreSpace = options[len(options)-1]
			options = options[:len(options)-1]
		} else if !inClass && unit == '[' {
			inClass, firstClass = true, true
			classStart = n
		} else if inClass && unit == '[' && n > 0 && pattern[n-1] == '-' {
			classParents = append(classParents, classStart)
			classStart, firstClass = n, true
		} else if inClass && unit == ']' && !firstClass {
			if len(classParents) == 0 {
				inClass = false
			} else {
				classStart = classParents[len(classParents)-1]
				classParents = classParents[:len(classParents)-1]
			}
		} else if inClass && !(firstClass && unit == '^') {
			firstClass = false
		}
		write(pattern[n : n+1])
		n++
	}
	return out.String(), nil
}
