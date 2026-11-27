package frontend

import (
	"strconv"
	"strings"
	"time"
)

// These are display projections only. Admission, monetary rules, identity and
// native action URLs remain in the already validated backend view.
type bookViewOriginalAuthor struct {
	BookViewAuthor
	ProfileLink  *BookListLink
	RelatedLinks []BookListLink
}

type bookViewOriginalAction struct {
	BookListLink
	Class string
}

type bookViewOriginalForm struct {
	BookViewForm
	LeadingTools, AttachmentTools []BookListLink
}

func bookViewOriginalAuthorDisplay(author *BookViewAuthor) *bookViewOriginalAuthor {
	if author == nil {
		return nil
	}
	out := &bookViewOriginalAuthor{BookViewAuthor: *author}
	for _, link := range author.Links {
		if out.ProfileLink == nil && (link.Key == "profile" || link.Key == "author-profile") {
			copy := link
			out.ProfileLink = &copy
			continue
		}
		out.RelatedLinks = append(out.RelatedLinks, link)
	}
	return out
}

func bookViewOriginalFormDisplay(form *BookViewForm) *bookViewOriginalForm {
	if form == nil {
		return nil
	}
	out := &bookViewOriginalForm{BookViewForm: *form}
	for _, link := range form.Tools {
		switch link.Key {
		case "attachment", "attachments", "reply-attachment", "reply-attachments":
			out.AttachmentTools = append(out.AttachmentTools, link)
		default:
			out.LeadingTools = append(out.LeadingTools, link)
		}
	}
	return out
}

func bookViewOriginalActions(links []BookListLink) (share, more, other []bookViewOriginalAction, pending string) {
	var reasons []string
	for _, link := range links {
		// The latest HTML has a like control, not the WML flower/egg pair.
		// Retain actual native actions, but do not invent a like URL or count
		// from an unimplemented WML-labelled placeholder.
		if (link.Key == "support" || link.Key == "oppose") && link.URL == "" {
			if !containsBookViewOriginalReason(reasons, link.PendingReason) {
				reasons = append(reasons, link.PendingReason)
			}
			continue
		}
		action := bookViewOriginalAction{BookListLink: link, Class: "urlbtn"}
		switch link.Key {
		case "like":
			action.Class = "share-total"
			share = append(share, action)
		case "favorite":
			action.Class = "fav-link add"
			share = append(share, action)
		case "reward", "give-money", "backtop", "report", "follow", "author-follow", "manage":
			more = append(more, action)
		default:
			other = append(other, action)
		}
	}
	// Original action position is explicit; each group's own equal-key order
	// stays stable and unknown native capabilities are never dropped.
	ordered := make([]bookViewOriginalAction, 0, len(more))
	for _, key := range []string{"reward", "give-money", "backtop", "report", "follow", "author-follow", "manage"} {
		for _, action := range more {
			if action.Key == key {
				ordered = append(ordered, action)
			}
		}
	}
	return share, ordered, other, strings.Join(reasons, " / ")
}

func containsBookViewOriginalReason(reasons []string, value string) bool {
	for _, reason := range reasons {
		if reason == value {
			return true
		}
	}
	return false
}

func bookViewOriginalReplyDate(value string) string {
	// Do not parse a host timezone or mutate stored dates. Unknown explicit
	// display text remains visible instead of becoming a fabricated date.
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04:05.000000"} {
		if date, err := time.Parse(layout, value); err == nil && date.Format(layout) == value {
			return date.Format("01-02 15:04")
		}
	}
	return value
}

func bookViewOriginalReplyFloor(value, lang string) string {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 || strconv.FormatInt(n, 10) != value {
		return value
	}
	if lang == "2" {
		return value + "F"
	}
	if n == 1 {
		if lang == "1" {
			return "\u6c99\u767c"
		}
		return "\u6c99\u53d1"
	}
	if n == 2 {
		return "\u6905\u5b50"
	}
	if n == 3 {
		return "\u5730\u677f"
	}
	if lang == "1" {
		return value + "\u6a13"
	}
	return value + "\u697c"
}
