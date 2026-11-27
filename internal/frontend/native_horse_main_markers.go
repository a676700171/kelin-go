package frontend

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"golang.org/x/net/html"
)

// Default shells need this check too; custom protected-slot comparison alone
// does not prevent converted rich content from masquerading as another main.
func horseMainMarkers(body []byte, expected int) error {
	z := html.NewTokenizer(bytes.NewReader(body))
	count := 0
	for tokenType := z.Next(); tokenType != html.ErrorToken; tokenType = z.Next() {
		if tokenType != html.StartTagToken && tokenType != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		id, slot, classes := "", "", ""
		for _, attr := range token.Attr {
			switch attr.Key {
			case "id":
				id = attr.Val
			case "data-native-slot":
				slot = attr.Val
			case "class":
				classes += " " + attr.Val
			}
		}
		for _, class := range strings.Fields(classes) {
			if class == "kl-native-main" {
				count++
				if token.Data != "main" || id != "main" || slot != "body" {
					return errors.New("horse content/layout overrides protected main marker")
				}
			}
		}
	}
	if z.Err() != io.EOF {
		return z.Err()
	}
	if count != expected {
		return errors.New("horse rendered main marker count changed")
	}
	return nil
}
