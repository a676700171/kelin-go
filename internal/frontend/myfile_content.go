package frontend

import (
	"errors"
	"strings"
	"unicode/utf8"
)

func validateMyFileDisplayContent(text string, image *MyFileDisplayImage, content *MyFileDisplayContent) error {
	if content == nil {
		return validateMyFileDisplayImage(text, image)
	}
	if text != "" || image != nil || len(content.Parts) == 0 {
		return errors.New("invalid or ambiguous myfile content display")
	}
	meaningful := false
	for _, part := range content.Parts {
		if part.Image != nil {
			if err := validateMyFileDisplayImage(part.Text, part.Image); err != nil {
				return err
			}
			meaningful = true
			continue
		}
		if part.Text == "" || !utf8.ValidString(part.Text) {
			return errors.New("myfile content text is missing or invalid")
		}
		meaningful = meaningful || strings.TrimSpace(part.Text) != ""
	}
	if !meaningful {
		return errors.New("myfile content has no display value")
	}
	return nil
}

// Copy nested image pointers as well as the ordered parts. Callers still own
// synchronization of their producer data before publishing a view.
func CloneMyFileDisplayContent(content *MyFileDisplayContent) *MyFileDisplayContent {
	if content == nil {
		return nil
	}
	copy := &MyFileDisplayContent{Parts: append([]MyFileDisplayPart(nil), content.Parts...)}
	for i := range copy.Parts {
		if copy.Parts[i].Image != nil {
			image := *copy.Parts[i].Image
			copy.Parts[i].Image = &image
		}
	}
	return copy
}
