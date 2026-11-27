package httpapp

import (
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// All copies of the public Link flow share this owner. Route inspection is
// deferred until a request, after the complete native application is assembled.
type nativeWAPLinkChromeOwner struct{ engine *gin.Engine }

func (o *nativeWAPLinkChromeOwner) rewrite(source legacy.Text, w *auth.WAPWMLContext) legacy.Text {
	if o == nil || o.engine == nil {
		return source
	}
	routes := o.engine.Routes()
	source = rewriteNativeWAPLinkSharedNavigationHTML(source, w, routes)
	return rewriteNativeWAPLinkHeaderSearchHTML(source, w, routes)
}
