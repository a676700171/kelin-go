package httpapp

import (
	"context"
	"regexp"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var nativeMessageCodePattern = regexp.MustCompile(`(\[code\])(.[^\[]*)(\[/code\])`)

func nativeMessageCode(ctx context.Context, source string, store NativeMemberMessageCodeStore, scope auth.NativeMemberMessageScope) (string, error) {
	if strings.Index(source, "[/code]") <= 0 {
		return source, nil
	}
	if ctx == nil {
		return "", auth.ErrNativeMemberMessage
	}
	pattern := nativeMessageCodePattern
	original := source
	for _, match := range pattern.FindAllStringSubmatch(original, -1) {
		rawID := legacy.TextFromString(match[2])
		numeric, e := auth.NativeMemberMessageIsNumeric(rawID)
		if e != nil {
			return "", e
		}
		replacement := "{\u683c\u5f0f\u9519\u8bef}"
		if numeric {
			if nativeMemberLoginMissing(store) {
				return "", &NativeMemberMessageContentCapabilityError{Stage: "code actual native repository", Token: match[2]}
			}
			text, e := store.ReadMessageCode(ctx, scope, rawID)
			if e != nil {
				if !nativeMessageSourceCaught(e) {
					return "", e
				}
				return nativeMessageContentReplaceAll(source, pattern, replacement)
			}
			if text == nil {
				return "", auth.ErrNativeMemberMessage
			}
			replacement = text.String()
		}
		source, e = nativeMessageContentReplaceFirst(source, pattern, replacement)
		if e != nil {
			return "", e
		}
	}
	return source, nil
}
