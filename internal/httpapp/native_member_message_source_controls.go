package httpapp

import (
	"regexp"
	"strings"
)

func nativeMessageContentSourceControls(source string, in NativeMemberMessageContentInput) (string, error) {
	if strings.Index(source, "[/a]") > 0 {
		plain := regexp.MustCompile(`(\[a\])([\s\S]*?)(\[/a\])`)
		caption := regexp.MustCompile(`(\[a=(.[^\]]*)\])([\s\S]*?)(\[/a\])`)
		if in.Ver == "1" {
			source = plain.ReplaceAllString(source, "")
			source = caption.ReplaceAllString(source, "")
		} else {
			source = plain.ReplaceAllString(source, `<a name="$2"></a>`)
			source = caption.ReplaceAllString(source, `<a href="#$2">$3</a>`)
		}
	}
	if strings.Index(source, "[/js]") > 0 {
		pattern := regexp.MustCompile(`(\[js\])([\s\S]*?)(\[/js\])`)
		if in.Ver == "1" {
			source = pattern.ReplaceAllString(source, "")
		} else {
			if in.Ver == "0" {
				return "", &NativeMemberMessageContentCapabilityError{Stage: "actual native UBB editor JS interaction", Token: "js"}
			}
			index, e := nativeMessageContentCultureIndex(in.Path, "index", in)
			if e != nil {
				return "", e
			}
			if index <= 0 {
				source = pattern.ReplaceAllString(source, "{\u6b64\u5904UBB\u53ea\u6709\u6392\u7248\u9875\u9762\u6709\u6548\u5176\u5b83\u9875\u9762\u65e0\u6548}")
			} else {
				return "", &NativeMemberMessageContentCapabilityError{Stage: "actual layout script asset/native execution", Token: "js"}
			}
		}
	}
	if strings.Index(source, "[/css]") > 0 && in.Ver == "1" {
		source = regexp.MustCompile(`(\[css\])([\s\S]*?)(\[/css\])`).ReplaceAllString(source, "")
	}
	return source, nil
}
