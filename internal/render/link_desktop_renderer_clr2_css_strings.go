package render

import "kelin-go/internal/legacy"

func linkDesktopRendererCLR2CSSContains(chars legacy.Text, value uint16) bool {
	for _, c := range chars {
		if c == value {
			return true
		}
	}
	return false
}

// Original parameterless String.Trim RVA34782/13 passes the observed static
// WhitespaceChars array and trimType2 to the already-saved TrimHelper175.
func LinkDesktopRendererCLR2Trim(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	chars := linkDesktopRendererCLR2WhitespaceChars[:]
	start, end := 0, len(value)-1
	for start < len(value) && linkDesktopRendererCLR2CSSContains(chars, value[start]) {
		start++
	}
	for end >= start && linkDesktopRendererCLR2CSSContains(chars, value[end]) {
		end--
	}
	length := end - start + 1
	if length == len(value) {
		return value, nil
	}
	if length == 0 {
		return legacy.Text{}, nil
	}
	out := make(legacy.Text, length)
	copy(out, value[start:start+length])
	return out, nil
}

// Select only missing CSS string hosts for the existing writer algorithms.
// Supplied hosts, sink identity, URL encoder and state callbacks stay intact.
func LinkDesktopHtmlTextWriterCLR2CSSStringHost(h LinkDesktopHtmlTextWriterHost) LinkDesktopHtmlTextWriterHost {
	if h.CssStartsWith == nil {
		h.CssStartsWith = LinkDesktopHttpStringStartsWith
	}
	if h.CssEndsWith == nil {
		h.CssEndsWith = LinkDesktopHttpStringEndsWithChar
	}
	if h.Trim == nil {
		h.Trim = LinkDesktopRendererCLR2Trim
	}
	return h
}
