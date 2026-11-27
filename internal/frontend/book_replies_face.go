package frontend

import (
	"embed"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	BookRepliesFaceStylesheetPath = "/Template/unified/kelin-book-replies-face.css"
	BookRepliesFaceScriptPath     = "/Template/unified/kelin-book-replies-face.js"
	BookRepliesFaceAssetVersion   = "20261118-face-popup-v1"
)

//go:embed assets/book-replies-face.css assets/book-replies-face.js
var bookRepliesFaceAssets embed.FS

// Register once alongside the two page registrars; no data or mutation route.
type BookRepliesFaceAssetsFrontend struct{}

func (f BookRepliesFaceAssetsFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	return registerNativeRoutes(r, f.nativeRoutes())
}

// Shared startup admits only the existing four exact original asset owners.
func (f BookRepliesFaceAssetsFrontend) RegisterNativeRoutesWithSharedAssets(r *gin.Engine) error {
	return registerMemberNativeRoutesWithSharedAssets(r, f.nativeRoutes())
}

func (BookRepliesFaceAssetsFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{
		{http.MethodGet, BookRepliesFaceStylesheetPath, bookRepliesFaceStylesheet},
		{http.MethodGet, BookRepliesFaceScriptPath, bookRepliesFaceScript},
	}
}

func bookRepliesFaceStylesheet(c *gin.Context) {
	bookRepliesFaceAsset(c, "assets/book-replies-face.css", "text/css; charset=utf-8")
}

func bookRepliesFaceScript(c *gin.Context) {
	bookRepliesFaceAsset(c, "assets/book-replies-face.js", "application/javascript; charset=utf-8")
}

func bookRepliesFaceAsset(c *gin.Context, name, mime string) {
	data, err := bookRepliesFaceAssets.ReadFile(name)
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, mime, data)
}

func bookRepliesFaceOptionValid(option BookRepliesFaceOption) bool {
	if bookViewText(option.ImageURL, option.InsertText) != nil ||
		option.ImageURL != "/bbs/face/"+option.Value || option.InsertText != "/"+option.Label+" " {
		return false
	}
	return bookRepliesFaceImageURL(option.ImageURL)
}

// Keep the raw URL, using the same repeated-decoding boundary as its producer.
func bookRepliesFaceImageURL(value string) bool {
	u, err := url.Parse(value)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Opaque != "" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(value, "?#\\") {
		return false
	}
	decoded := u.Path
	for {
		if !strings.HasPrefix(decoded, "/bbs/face/") || strings.ContainsAny(decoded, "?#\\") {
			return false
		}
		for _, r := range decoded {
			if r < 0x20 || r == 0x7f {
				return false
			}
		}
		for _, segment := range strings.Split(decoded, "/") {
			if segment == "." || segment == ".." {
				return false
			}
		}
		next, err := url.PathUnescape(decoded)
		if err != nil {
			return false
		}
		if next == decoded {
			return true
		}
		decoded = next
	}
}
