package frontend

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Only explicit local native redirects may bypass page rendering. Validate
// every header first so rejected results emit neither a cookie nor Location.
func respondNativeRedirect(c *gin.Context, status int, cookies []string, target string) {
	location, err := NativePageURL(target)
	if err != nil || status != http.StatusFound && status != http.StatusSeeOther {
		unavailable(c, errors.New("invalid native page redirect"))
		return
	}
	for _, cookie := range cookies {
		if strings.ContainsAny(cookie, "\r\n") {
			unavailable(c, errors.New("invalid native redirect cookie"))
			return
		}
		if _, err := http.ParseSetCookie(cookie); err != nil {
			unavailable(c, errors.New("invalid native redirect cookie"))
			return
		}
	}
	for _, cookie := range cookies {
		c.Writer.Header().Add("Set-Cookie", cookie)
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "same-origin")
	c.Header("Location", location)
	c.Status(status)
	c.Abort()
}
