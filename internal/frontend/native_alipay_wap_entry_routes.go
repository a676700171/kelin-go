package frontend

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type NativeAlipayWAPEntryFrontend struct{ service NativeAlipayWAPEntryService }

func NewNativeAlipayWAPEntryFrontend(service NativeAlipayWAPEntryService) (*NativeAlipayWAPEntryFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("real native alipay entry service required")
	}
	return &NativeAlipayWAPEntryFrontend{service: service}, nil
}

func (f *NativeAlipayWAPEntryFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{
		{http.MethodGet, NativeAlipayWAPEntryPath, f.page},
		{http.MethodGet, NativeAlipayWAPEntryStylesheetPath, f.stylesheet},
	}
}

func (f *NativeAlipayWAPEntryFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("real native alipay entry service required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func (f *NativeAlipayWAPEntryFrontend) RegisterNativeRoutesWithSharedAssets(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("real native alipay entry service required")
	}
	return registerMemberNativeRoutesWithSharedAssets(r, f.nativeRoutes())
}

func nativeAlipayWAPAdmissionRedirect(value string) bool {
	native, err := NativePageURL(value)
	if err != nil || native != value || strings.ContainsAny(value, "\\\r\n\x00") {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery {
		return false
	}
	if u.Path != LoginPath && u.Path != GeneralLoginPath && u.Path != MyFilePath && u.Path != NativeAlipayWAPEntryPath && u.Path != NativeAlipayWAPParentPath {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	site, siteErr := strconv.ParseInt(q.Get("siteid"), 10, 64)
	if err != nil || len(q["siteid"]) != 1 || siteErr != nil || site <= 0 || strconv.FormatInt(site, 10) != q.Get("siteid") {
		return false
	}
	for key, values := range q {
		if len(values) != 1 {
			return false
		}
		switch key {
		case "siteid", "classid":
			if !alipayWAPNumber(values[0], key == "classid") {
				return false
			}
		case "backurl":
			back, err := NativePageURL(values[0])
			if err != nil || back != values[0] {
				return false
			}
			b, err := url.Parse(back)
			if err != nil || b.Fragment != "" || b.RawPath != "" || b.ForceQuery || (b.Path != NativeAlipayWAPEntryPath && b.Path != NativeAlipayWAPParentPath) {
				return false
			}
			fields, err := url.ParseQuery(b.RawQuery)
			if err != nil || len(fields) != 1 || len(fields["siteid"]) != 1 || fields.Get("siteid") != q.Get("siteid") {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (f *NativeAlipayWAPEntryFrontend) page(c *gin.Context) {
	result, err := f.service.ResolveNativeAlipayWAPEntry(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, errors.New("native alipay entry service unavailable"))
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, NativeAlipayWAPEntry{}) || !nativeAlipayWAPAdmissionRedirect(result.RedirectURL) {
			unavailable(c, errors.New("native alipay admission redirect unavailable"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.Status != http.StatusOK {
		unavailable(c, errors.New("native alipay entry status unavailable"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderNativeAlipayWAPEntry(w, result.View) })
}

func (f *NativeAlipayWAPEntryFrontend) stylesheet(c *gin.Context) {
	content, err := nativeAlipayWAPEntryFiles.ReadFile("assets/native-alipay-wap-entry.css")
	if err != nil {
		unavailable(c, errors.New("native alipay entry stylesheet unavailable"))
		return
	}
	c.Header("Cache-Control", "public, max-age=3600")
	c.Data(http.StatusOK, "text/css; charset=utf-8", content)
}
