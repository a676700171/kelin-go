package httpapp

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var nativeHomepageCSSURLs = regexp.MustCompile("(?i)url\\(\\s*[\\x22\\x27]?([^\\s\\x22\\x27)]+)[\\x22\\x27]?\\s*\\)")

func nativeHomepageCSS(css string) error {
	lower := strings.ToLower(css)
	for _, forbidden := range []string{"@import", "expression(", "javascript:", "</style", "{{", ".aspx"} {
		if strings.Contains(lower, forbidden) {
			return fmt.Errorf("%w: unsupported stored CSS", ErrNativeHomepagePending)
		}
	}
	for _, match := range nativeHomepageCSSURLs.FindAllStringSubmatch(css, -1) {
		u, err := url.Parse(match[1])
		if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.ContainsAny(match[1], "\\\r\n") {
			return fmt.Errorf("%w: nonlocal stored CSS asset", ErrNativeHomepagePending)
		}
	}
	return nil
}

var nativeHomepageBackgroundURLs = regexp.MustCompile("(?:webpUrl|jpgUrl)\\s*:\\s*[\\x22\\x27]([^\\x22\\x27]+)[\\x22\\x27]")

// The reviewed widget chooses a local search-banner background. Rebuild that
// effect with CSS image-set; do not execute administrator-supplied JavaScript.
func nativeHomepageSearchBackground(script string) (string, error) {
	for _, marker := range []string{"document.querySelector('.search2')", "supportsWebP", "IntersectionObserver", "backgroundImage", "config.webpUrl", "config.jpgUrl"} {
		if !strings.Contains(script, marker) {
			return "", fmt.Errorf("%w: unrecognized stored client script", ErrNativeHomepagePending)
		}
	}
	matches := nativeHomepageBackgroundURLs.FindAllStringSubmatch(script, -1)
	if len(matches) != 2 {
		return "", ErrNativeHomepagePending
	}
	for _, match := range matches {
		u, err := url.Parse(match[1])
		if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(u.Path, "/Template/") || strings.ContainsAny(match[1], "\"'()\\\r\n") {
			return "", ErrNativeHomepagePending
		}
	}
	css := ".search2{background-image:url('" + matches[1][1] + "');background-image:image-set(url('" + matches[0][1] + "') type('image/webp'),url('" + matches[1][1] + "') type('image/jpeg'));}"
	return css, nativeHomepageCSS(css)
}

func nativeHomepageKnownTabWidget(script string) bool {
	for _, marker := range []string{"TouchSlide(", "slideCell:", "endFun:function(i)", "getElementById", "bd.children[i]", "parentNode.style.height"} {
		if !strings.Contains(script, marker) {
			return false
		}
	}
	return strings.Contains(script, "#tabBox1") && strings.Contains(script, "tabBox1-bd")
}
