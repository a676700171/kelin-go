package frontend

import (
	"net/url"
	"strings"
)

type bookRepliesIconDisplay struct {
	BookViewImage
	Class string
}

func bookRepliesOriginalIcons(icons []BookViewImage) []bookRepliesIconDisplay {
	display := make([]bookRepliesIconDisplay, 0, len(icons))
	for _, icon := range icons {
		class := "kl-replies-author-icon"
		// Classify only source-proven image paths; never derive sex or presence.
		if parsed, err := url.Parse(icon.URL); err == nil {
			switch parsed.Path {
			case "/Template/default/useinfo/mr.png", "/Template/default/useinfo/mr-off.png",
				"/Template/default/useinfo/miss.png", "/Template/default/useinfo/miss-off.png":
				class = "Sex kl-replies-author-icon"
			}
		}
		display = append(display, bookRepliesIconDisplay{BookViewImage: icon, Class: class})
	}
	return display
}

func bookRepliesOriginalReservedID(value string) bool {
	value = strings.ToLower(value)
	return strings.HasPrefix(value, "book-replies-") || value == "comments" || value == "comment-post" || value == "bbsrelist"
}
