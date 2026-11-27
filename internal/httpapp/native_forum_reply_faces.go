package httpapp

import (
	"fmt"
	"net/url"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// The latest ajax DLL pairs raw names/images and tests Trim only for inclusion.
func nativeReplyFaceOptions(configuration string) ([]frontend.BookRepliesFaceOption, error) {
	if !strings.Contains(configuration, "_") {
		configuration = "_"
	}
	parts := strings.Split(configuration, "_")
	names, images := strings.Split(parts[0], "|"), strings.Split(parts[1], "|")
	var options []frontend.BookRepliesFaceOption
	for i, image := range images {
		if i >= len(names) {
			return nil, fmt.Errorf("%w: original face name/image index is out of range", auth.ErrNativeForumReply)
		}
		name := names[i]
		if len(legacy.TextFromString(name).Trim()) == 0 {
			continue
		}
		imageURL := "/bbs/face/" + image
		if !nativeReplyFaceImageURL(imageURL) {
			return nil, fmt.Errorf("%w: original face image URL is not admitted", auth.ErrNativeForumReply)
		}
		options = append(options, frontend.BookRepliesFaceOption{
			Value: image, Label: name, ImageURL: imageURL, InsertText: "/" + name + " ",
		})
	}
	return options, nil
}

func nativeReplyFaceImageURL(value string) bool {
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Opaque != "" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(value, "?#\\") {
		return false
	}
	// Keep the raw URL; decoding only verifies that browser path interpretation
	// cannot escape the original face tree. Empty image names remain admitted.
	decoded := u.Path
	for {
		if !strings.HasPrefix(decoded, "/bbs/face/") || strings.ContainsAny(decoded, "?#\\") {
			return false
		}
		for _, r := range decoded {
			if r < 0x20 || r == 0x7f {
				return false
			}
		}
		for _, segment := range strings.Split(decoded, "/") {
			if segment == "." || segment == ".." {
				return false
			}
		}
		next, err := url.PathUnescape(decoded)
		if err != nil {
			return false
		}
		if next == decoded {
			return true
		}
		decoded = next
	}
}
