package httpapp

import (
	"context"
	"net"
	"net/http"

	"github.com/gin-gonic/gin"
)

const originalIISClientIPHeader = "X-Kelin-IIS-Remote-Addr"

type originalIISClientIPKey struct{}

func originalIISClientIP(r *http.Request) (string, bool) {
	if r == nil {
		return "", false
	}
	ip, ok := r.Context().Value(originalIISClientIPKey{}).(string)
	return ip, ok
}

func isLoopbackTransportPeer(peer string) bool {
	host, _, err := net.SplitHostPort(peer)
	if err != nil {
		host = peer
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// IIS must overwrite this dedicated header with its actual REMOTE_ADDR.
// Keep the TCP peer intact for LOCAL_ADDR and loopback-only preview guards.
func bindOriginalIISClientIP() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request == nil || !isLoopbackTransportPeer(c.Request.RemoteAddr) {
			c.Next()
			return
		}
		values := c.Request.Header.Values(originalIISClientIPHeader)
		if len(values) == 0 {
			c.Next()
			return
		}
		if len(values) != 1 || net.ParseIP(values[0]) == nil {
			unavailable(c)
			c.Abort()
			return
		}
		ctx := context.WithValue(c.Request.Context(), originalIISClientIPKey{}, values[0])
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
