package httpapp

import (
	"bytes"
	"mime"
	"net/http"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

const unifiedPageCSS = "/Template/unified/kelin-compact.css?v=20261115-compact-go-v3"
const unifiedPageEvents = "/Template/unified/kelin-events.js?v=20261110"
const unifiedPageEventsTag = `<script src="` + unifiedPageEvents + `" id="kelin-unified-events"></script>` + "\n"

var unifiedPageEventCall = regexp.MustCompile(`(^|[^a-zA-Z0-9_$])doane[\t\n\f\r ]*\(`)

func (f LegacyFlow) UnifiedPageStyleEnabled() bool {
	return f.UnifiedPageStyle
}

// Add presentation markers without reserializing a single original token.
// This runs only on already-buffered complete HTML, never on streamed output,
// AJAX fragments, downloads, WML, redirects, or unsuccessful responses.
func decorateUnifiedHTTPBody(body []byte, status int, header http.Header) []byte {
	if status != http.StatusOK || header.Get("Location") != "" || header.Get("Content-Disposition") != "" || header.Get("Content-Encoding") != "" {
		return body
	}
	if contentType := header.Get("Content-Type"); contentType != "" {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || mediaType != "text/html" && mediaType != "application/xhtml+xml" {
			return body
		}
	}
	z := html.NewTokenizer(bytes.NewReader(body))
	htmlAt, openHead, headAt, bodyAt, closeBody, closeHTML, offset := -1, -1, -1, -1, -1, -1, 0
	hasStyle, needsEvents, hasEvents := false, false, false
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		raw := z.Raw()
		start := offset
		offset += len(raw)
		if kind != html.StartTagToken && kind != html.EndTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		name, attrs := z.TagName()
		var tagAttrs []html.Attribute
		for attrs {
			key, value, more := z.TagAttr()
			attrs = more
			tagAttrs = append(tagAttrs, html.Attribute{Key: string(key), Val: string(value)})
			if (kind == html.StartTagToken || kind == html.SelfClosingTagToken) && strings.HasPrefix(string(key), "on") && unifiedPageEventCall.Match(value) {
				needsEvents = true
			}
		}
		switch string(name) {
		case "frameset":
			return body
		case "html":
			if kind == html.StartTagToken {
				if htmlAt != -1 {
					return body
				}
				htmlAt = start + 1 + len(name)
				for _, attr := range tagAttrs {
					if attr.Key == "data-kelin-unified" {
						return body
					}
				}
			} else {
				closeHTML = start
			}
		case "head":
			if kind == html.StartTagToken {
				if openHead != -1 {
					return body
				}
				openHead = start
			}
			if kind == html.EndTagToken && headAt == -1 {
				headAt = start
			}
		case "body":
			if kind == html.StartTagToken {
				if bodyAt != -1 {
					return body
				}
				bodyAt = start
			}
			if kind == html.EndTagToken {
				closeBody = start
			}
		case "link":
			if (kind == html.StartTagToken || kind == html.SelfClosingTagToken) && htmlAt >= 0 && bodyAt == -1 && headAt == -1 {
				var href, rel string
				for _, attr := range tagAttrs {
					if attr.Key == "href" {
						href = attr.Val
					}
					if attr.Key == "rel" {
						rel = attr.Val
					}
				}
				path, _, _ := strings.Cut(href, "?")
				hasStyle = hasStyle || strings.EqualFold(rel, "stylesheet") && strings.EqualFold(path, "/Template/unified/kelin-compact.css")
			}
		case "script":
			if kind == html.StartTagToken {
				for _, attr := range tagAttrs {
					if attr.Key == "src" {
						path, _, _ := strings.Cut(attr.Val, "?")
						hasEvents = hasEvents || strings.EqualFold(path, "/Template/unified/kelin-events.js")
					}
				}
			}
		}
	}
	if htmlAt < 0 || bodyAt < htmlAt || closeBody < bodyAt || closeHTML < closeBody {
		return body
	}
	if openHead == -1 && headAt == -1 {
		// Original missing-record tips omit both head tags. The browser creates
		// an implicit head; insert its stylesheet before body, keeping raw tokens.
		headAt = bodyAt
	} else if openHead < htmlAt || headAt < openHead || bodyAt < headAt {
		return body
	}
	const marker = ` data-kelin-unified="1"`
	const stylesheet = `<link rel="stylesheet" id="kelin-unified-style" href="` + unifiedPageCSS + `"/>` + "\n"
	result := make([]byte, 0, len(body)+len(marker)+len(stylesheet)+len(unifiedPageEventsTag))
	result = append(result, body[:htmlAt]...)
	result = append(result, marker...)
	result = append(result, body[htmlAt:headAt]...)
	if !hasStyle {
		result = append(result, stylesheet...)
	}
	// Restore only the missing event dependency, not the full theme script
	// whose global "$" would replace the page's existing jQuery binding.
	if needsEvents && !hasEvents {
		result = append(result, unifiedPageEventsTag...)
	}
	return append(result, body[headAt:]...)
}

func unifiedPageResponse(c *http.Request, response Response, enabled bool) Response {
	if !enabled || c == nil || c.Method != http.MethodGet && c.Method != http.MethodPost {
		return response
	}
	body := decorateUnifiedHTTPBody(response.Body, response.Status, response.Header)
	if len(body) != len(response.Body) {
		response.Header = response.Header.Clone()
		response.Header.Del("Content-Length")
		response.Body = body
	}
	return response
}
