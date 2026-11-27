package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image/gif"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

const NativePublicCaptchaRequestImagePath = "/admin/public-captcha.gif"

// Form production is pure URL construction. Only the subsequent actual image
// GET owns Session and executes the original CreatImage write/render order.
type NativePublicCaptchaRequestImageService struct {
	Sessions  *ASPNETSessionStore
	Render    func(string, *legacy.FrameworkRandom) ([]byte, error)
	NewRandom func() (*legacy.FrameworkRandom, error)
}

func NewNativePublicCaptchaRequestImageService(sessions *ASPNETSessionStore, bitmap *NativePublicCaptchaBitmap) (*NativePublicCaptchaRequestImageService, error) {
	if sessions == nil || sessions.now == nil || sessions.timeout <= 0 || sessions.entries == nil || bitmap == nil || len(bitmap.atlas) != nativePublicCaptchaAtlasBytes {
		return nil, ErrNativePublicCaptchaImage
	}
	return &NativePublicCaptchaRequestImageService{Sessions: sessions, Render: bitmap.Render,
		NewRandom: func() (*legacy.FrameworkRandom, error) {
			return legacy.NewDefaultFrameworkRandom(legacy.EnvironmentTickCount)
		}}, nil
}

func (s *NativePublicCaptchaRequestImageService) RegistrationImageReady(_ int64) bool {
	return s != nil && s.Sessions != nil && s.Sessions.now != nil && s.Sessions.timeout > 0 && s.Sessions.entries != nil && s.Render != nil && s.NewRandom != nil
}

func (s *NativePublicCaptchaRequestImageService) NativeRegistrationImageURL(ctx context.Context, source string, mode int64) (frontend.BookViewImage, error) {
	if !s.RegistrationImageReady(mode) || ctx == nil {
		return frontend.BookViewImage{}, ErrNativePublicCaptchaImage
	}
	if err := ctx.Err(); err != nil {
		return frontend.BookViewImage{}, err
	}
	// The existing form nonce is not the private image Code. Keep its actual
	// original decimal range, without generating Code or touching Session here.
	n, err := strconv.ParseInt(source, 10, 64)
	if err != nil || n < 5000 || n >= 99999 || strconv.FormatInt(n, 10) != source {
		return frontend.BookViewImage{}, ErrNativePublicCaptchaImage
	}
	return frontend.BookViewImage{URL: NativePublicCaptchaRequestImagePath + "?" + url.Values{"r": {source}}.Encode(), Alt: "\u9a8c\u8bc1\u7801"}, nil
}

// Add's real three-parameter callback needs no Session context injection and
// does not rotate CheckCode before its POST comparison.
func (s *NativePublicCaptchaRequestImageService) CaptchaImage(ctx context.Context, r *http.Request, challenge string) (*frontend.BookViewImage, error) {
	if r == nil {
		return nil, ErrNativePublicCaptchaImage
	}
	image, err := s.NativeRegistrationImageURL(ctx, challenge, 0)
	if err != nil {
		return nil, err
	}
	return &image, nil
}

func (s *NativePublicCaptchaRequestImageService) RegisterNativeRoutes(router *gin.Engine) error {
	if !s.RegistrationImageReady(0) || router == nil {
		return ErrNativePublicCaptchaImage
	}
	for _, route := range router.Routes() {
		if route.Method == http.MethodGet && route.Path == NativePublicCaptchaRequestImagePath {
			return ErrNativePublicCaptchaImage
		}
	}
	router.GET(NativePublicCaptchaRequestImagePath, s.serveRequestImage)
	return nil
}

func (s *NativePublicCaptchaRequestImageService) serveRequestImage(c *gin.Context) {
	c.Header("Cache-Control", "no-store, no-cache, max-age=0")
	c.Header("Pragma", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	// Original CreatImage does not read source, mode or query for Code. r is
	// just the form's image cache-buster; every image GET executes independently.
	var cookieValue *string
	if cookie, err := c.Request.Cookie(ASPNETSessionCookieName); err == nil {
		cookieValue = &cookie.Value
	} else if !errors.Is(err, http.ErrNoCookie) {
		c.Status(http.StatusBadRequest)
		return
	}
	session, emit, err := s.Sessions.Open(cookieValue)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	defer session.LockRequest()()
	if emit {
		header, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.Writer.Header().Add("Set-Cookie", header)
	}
	ctx := c.Request.Context()
	if err := ctx.Err(); err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	random, err := s.NewRandom()
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	code, err := nativePublicCaptchaCreateCode(random)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if !session.SetText("CheckCode", legacy.TextFromString(code)) {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	noise, err := s.NewRandom()
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	data, err := s.Render(code, noise)
	if err != nil || len(data) == 0 || len(data) > 65536 {
		c.Status(http.StatusInternalServerError)
		return
	}
	config, err := gif.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != 50 || config.Height != 20 {
		c.Status(http.StatusInternalServerError)
		return
	}
	if err := ctx.Err(); err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	c.Data(http.StatusOK, "image/Gif", data)
}

var _ NativeRouteRegistrar = (*NativePublicCaptchaRequestImageService)(nil)
var _ interface {
	RegistrationImageReady(int64) bool
	NativeRegistrationImageURL(context.Context, string, int64) (frontend.BookViewImage, error)
} = (*NativePublicCaptchaRequestImageService)(nil)
