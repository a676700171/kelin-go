package frontend

import (
	"errors"
	"strings"
	"unicode/utf8"
)

func validateMyFileDisplayImage(text string, image *MyFileDisplayImage) error {
	if image == nil {
		if strings.TrimSpace(text) == "" || !utf8.ValidString(text) {
			return errors.New("myfile text or image display is missing")
		}
		return nil
	}
	if text != "" || strings.TrimSpace(image.Alt) == "" || !utf8.ValidString(image.Alt) || !utf8.ValidString(image.URL) || !myFileImageURL(image.URL) || layoutURLHasLegacyTarget(image.URL) {
		return errors.New("invalid or ambiguous myfile image display")
	}
	return nil
}
