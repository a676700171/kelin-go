package httpapp

import (
	"fmt"
	"regexp"

	"golang.org/x/net/html"
)

var nativeHomepageOriginalFontColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// The observed original VIP body uses only static six-digit color fonts.
// Do not broaden this admission to style, events, namespaces or executable URLs.
func nativeHomepageOriginalColorFont(n *html.Node) error {
	if n == nil || n.Type != html.ElementNode || n.Data != "font" || len(n.Attr) != 1 ||
		n.Attr[0].Namespace != "" || n.Attr[0].Key != "color" || !nativeHomepageOriginalFontColor.MatchString(n.Attr[0].Val) {
		return fmt.Errorf("%w: original color font requires one static color attribute", ErrNativeHomepagePending)
	}
	return nil
}
