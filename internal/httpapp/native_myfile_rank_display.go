package httpapp

import (
	"regexp"
	"strings"

	"kelin-go/internal/frontend"
)

type nativeMyFileRankDisplay struct {
	Text    string
	Image   *frontend.MyFileDisplayImage
	Content *frontend.MyFileDisplayContent
}

var nativeMyFileRankImagePattern = regexp.MustCompile(`\[img\](.[^\[]*)\[/img\]`)

// GetLevl/GetHandle only replace matching image tags. Unmatched text stays in
// order as escaped data; this is not a general UBB/HTML execution engine.
func nativeMyFileRankPresentation(value, field string) (nativeMyFileRankDisplay, error) {
	if strings.TrimSpace(value) == "" {
		return nativeMyFileRankDisplay{}, nativeMyFilePresentationPending(field, "actual rank configuration produces empty text; no rank is fabricated")
	}
	if strings.Index(value, "[/img]") <= 0 {
		return nativeMyFileRankDisplay{Text: value}, nil
	}
	matches := nativeMyFileRankImagePattern.FindAllStringSubmatchIndex(value, -1)
	if len(matches) == 0 {
		return nativeMyFileRankDisplay{Text: value}, nil
	}
	parts := make([]frontend.MyFileDisplayPart, 0, len(matches)*2+1)
	position := 0
	for _, match := range matches {
		if match[0] > position {
			parts = append(parts, frontend.MyFileDisplayPart{Text: value[position:match[0]]})
		}
		image, err := nativeMyFileDisplayImage(value[match[2]:match[3]], ".", field)
		if err != nil {
			return nativeMyFileRankDisplay{}, err
		}
		parts = append(parts, frontend.MyFileDisplayPart{Image: image})
		position = match[1]
	}
	if position < len(value) {
		parts = append(parts, frontend.MyFileDisplayPart{Text: value[position:]})
	}
	if len(parts) == 1 && parts[0].Image != nil {
		return nativeMyFileRankDisplay{Image: parts[0].Image}, nil
	}
	return nativeMyFileRankDisplay{Content: &frontend.MyFileDisplayContent{Parts: parts}}, nil
}
