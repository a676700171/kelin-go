package frontend

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

func homepageExternalURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.Opaque == "" &&
		!strings.ContainsAny(value, "\\\r\n\t") && !layoutURLHasLegacyTarget(value)
}

// Configured outbound links do not become an internal ASPX alias. Forms and
// protected chrome still use the existing native URL validator.
func validateHomepageContentURLs(n *html.Node) error {
	if n.Data == "iframe" {
		if err := validateHomepageWeatherFrame(n); err != nil {
			return err
		}
	}
	copy := *n
	copy.Attr = nil
	for _, attr := range n.Attr {
		if (n.Data == "a" || n.Data == "area") && attr.Key == "href" && homepageExternalURL(attr.Val) {
			continue
		}
		copy.Attr = append(copy.Attr, attr)
	}
	return validateLayoutURLs(&copy)
}

func respondHomepageExternalRedirect(c *gin.Context, status int, cookies []string, target string) {
	if !homepageExternalURL(target) || status != http.StatusFound && status != http.StatusSeeOther {
		unavailable(c, errors.New("invalid homepage outbound redirect"))
		return
	}
	for _, cookie := range cookies {
		if strings.ContainsAny(cookie, "\r\n") {
			unavailable(c, errors.New("invalid homepage redirect cookie"))
			return
		}
		if _, err := http.ParseSetCookie(cookie); err != nil {
			unavailable(c, err)
			return
		}
	}
	for _, cookie := range cookies {
		c.Writer.Header().Add("Set-Cookie", cookie)
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "same-origin")
	c.Header("Location", target)
	c.Status(status)
	c.Abort()
}
