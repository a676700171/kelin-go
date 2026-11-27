package httpapp

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPHomepageHTTPPending = errors.New("original homepage HTTP boundary is pending")
var ErrWAPHomepageResponseEnded = errors.New("original Response.End terminated the request")

type WAPHomepageHTTPOriginalError struct {
	Type     string
	Boundary string
}

func (e *WAPHomepageHTTPOriginalError) Error() string { return e.Type + ": " + e.Boundary }
func (e *WAPHomepageHTTPOriginalError) Unwrap() error { return ErrWAPHomepageHTTPPending }

func wapHomepageHTTPPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPHomepageHTTPPending, name)
}

type WAPHomepageHTTPOptions struct {
	RequestEncoding  string
	UnifiedPageStyle bool
	// Only the original upload entry opts into multipart; old Form admission stays unchanged.
	AlbumUploadMultipart bool
	AlbumUploadSpool     *WAPAlbumUploadSpoolOptions
	AlbumUploadSave      *WAPAlbumUploadSaveOptions
	AlbumUploadPaths     *WAPAlbumUploadPathOptions
	AlbumUploadFilePaths *WAPAlbumUploadFilePathOptions
	// The caller supplies the original live filter/tip chain. A missing chain
	// is not replaced with empty filtering or a successful numeric error page.
	RequestValue   func(legacy.RequestValues, legacy.Text) (legacy.Text, error)
	PageURLIndexOf func(legacy.Text, legacy.Text) (int, error)
	// PageURLValues projects navigation input only; Values retains the raw collections.
	PageURLValues func(legacy.RequestValues) legacy.RequestValues
}

// WAPHomepageHTTP is one request's transport, not an authenticated page. It does
// not open a database/session, select a deployment, initialize WapTool or route.
type WAPHomepageHTTP struct {
	context                  *gin.Context
	options                  WAPHomepageHTTPOptions
	once                     sync.Once
	values                   legacy.RequestValues
	readErr                  error
	uploadFiles              []*wapAlbumUploadHTTPFile
	uploadSpool              *wapAlbumUploadSpool
	uploadClosed             bool
	encoding                 string
	request                  *auth.WAPLoadInputRequest
	vars                     *auth.WAPLoadInputVariables
	cookies                  *auth.WAPLoadTailCookies
	response                 *auth.WAPPageResponse
	cookieObjects            map[string]*auth.WAPLoadTailCookie
	responseCookies          []*wapHomepageResponseCookie
	responseCookieCollection *auth.WAPSiteGateCookies
	contentType              string
	cachePhase               int
	buffer                   legacy.Text
	committed                bool
	ended                    bool
	status                   int
	location                 *string
	referenceSession         *ASPNETSession
	linkReturnSession        bool
	linkReturnSessionLocked  bool
	linkIndexTargetQuery     bool
	referenceTransfers       map[string]bool
}

type WAPHomepageHTTPResponseCookie struct {
	Name, Value, Path legacy.Text
	Expires           *time.Time
	Secure, HttpOnly  bool
}

type wapHomepageResponseCookie struct {
	state  *WAPHomepageHTTPResponseCookie
	object *auth.WAPSiteGateCookie
}

func NewWAPHomepageHTTP(c *gin.Context, options WAPHomepageHTTPOptions) *WAPHomepageHTTP {
	h := &WAPHomepageHTTP{context: c, options: options, cookieObjects: make(map[string]*auth.WAPLoadTailCookie), contentType: "text/html", status: http.StatusOK}
	h.vars = &auth.WAPLoadInputVariables{Get: h.ServerVariable}
	h.cookies = &auth.WAPLoadTailCookies{Get: h.RequestCookie}
	h.request = &auth.WAPLoadInputRequest{
		ServerVariables: func() (*auth.WAPLoadInputVariables, error) { return h.vars, nil },
		Cookies:         func() (*auth.WAPLoadTailCookies, error) { return h.cookies, nil },
	}
	h.responseCookieCollection = &auth.WAPSiteGateCookies{Get: h.responseCookie}
	h.response = &auth.WAPPageResponse{Set: h.setResponse, Cookies: func() (*auth.WAPSiteGateCookies, error) { return h.responseCookieCollection, nil }, Redirect: h.Redirect, Write: h.Write, End: h.End}
	return h
}

func (h *WAPHomepageHTTP) incoming() (*http.Request, error) {
	if h == nil || h.context == nil || h.context.Request == nil {
		return nil, legacy.ErrCLRNullString
	}
	return h.context.Request, nil
}

// Values retains original collection parsing and Form-before-Query lookup.
// Read/parse happens once, at the first reached value/URL boundary, not at bind.
func (h *WAPHomepageHTTP) Values() (legacy.RequestValues, error) {
	if h == nil {
		return legacy.RequestValues{}, legacy.ErrCLRNullString
	}
	h.once.Do(func() {
		r, err := h.incoming()
		if err != nil {
			h.readErr = err
			return
		}
		if r.URL == nil {
			h.readErr = legacy.ErrCLRNullString
			return
		}
		charset := h.options.RequestEncoding
		if charset == "" {
			charset = "utf-8"
		}
		mediaType := ""
		if contentType := r.Header.Get("Content-Type"); contentType != "" {
			var parameters map[string]string
			mediaType, parameters, err = mime.ParseMediaType(contentType)
			if err != nil {
				h.readErr = wapHomepageHTTPPending("malformed Content-Type/charset")
				return
			}
			if value, exists := parameters["charset"]; exists {
				charset = value
			}
			if h.options.AlbumUploadMultipart && mediaType == "multipart/form-data" {
				fallback := h.options.RequestEncoding
				if fallback == "" {
					fallback = "utf-8"
				}
				charset = wapAlbumUploadEncoding(contentType, fallback)
			}
		}
		if _, err := legacy.DecodeBytes(nil, charset); err != nil {
			h.readErr = fmt.Errorf("%w: ContentEncoding: %w", ErrWAPHomepageHTTPPending, err)
			return
		}
		h.encoding = "utf-8"
		if !strings.EqualFold(charset, "utf-8") && !strings.EqualFold(charset, "utf8") {
			h.encoding = "gb2312"
		}
		var body []byte
		switch r.Method {
		case http.MethodGet:
		case http.MethodPost:
			if h.options.AlbumUploadMultipart && mediaType == "multipart/form-data" {
				form, files, err := h.readAlbumUploadMultipart(r.Body, r.ContentLength, charset, r.Header.Get("Content-Type"))
				if err != nil {
					h.readErr = err
					return
				}
				h.values, h.readErr = legacy.ParseRequestValues(r.URL.RawQuery, nil, charset)
				h.values.Form, h.uploadFiles = form, files
				return
			}
			if mediaType != "application/x-www-form-urlencoded" && r.ContentLength != 0 {
				h.readErr = wapHomepageHTTPPending("non-urlencoded request Form")
				return
			}
			if r.Body != nil && mediaType == "application/x-www-form-urlencoded" {
				// This is an unverified transport domain, not a new original size
				// rule or a fabricated IIS rejection. Do not allocate multi-GB forms.
				const observedFormBudget = 4 << 20
				body, err = io.ReadAll(io.LimitReader(r.Body, observedFormBudget+1))
				if err != nil {
					h.readErr = err
					return
				}
				if len(body) > observedFormBudget {
					h.readErr = wapHomepageHTTPPending("large Form/request-limit domain")
					return
				}
			}
		default:
			h.readErr = wapHomepageHTTPPending("request method Form semantics")
			return
		}
		h.values, h.readErr = legacy.ParseRequestValues(r.URL.RawQuery, body, charset)
	})
	return h.values, h.readErr
}

func (h *WAPHomepageHTTP) RequestValue(name legacy.Text) (legacy.Text, error) {
	values, err := h.Values()
	if err != nil {
		return nil, err
	}
	if name == nil {
		return nil, wapHomepageHTTPPending("null GetRequestValue name")
	}
	for _, collection := range []legacy.Values{values.Form, values.Query} {
		for _, parameter := range collection {
			for _, unit := range parameter.Name {
				if unit > 127 {
					return nil, wapHomepageHTTPPending("non-ASCII request-name comparer")
				}
			}
		}
	}
	if h.options.RequestValue == nil {
		return nil, wapHomepageHTTPPending("GetRequestValue live filter/tip chain")
	}
	return h.options.RequestValue(values, name)
}

func (h *WAPHomepageHTTP) ContentEncoding() (string, error) {
	if _, err := h.Values(); err != nil {
		return "", err
	}
	return h.encoding, nil
}

func (h *WAPHomepageHTTP) Request() (*auth.WAPLoadInputRequest, error) {
	if _, err := h.incoming(); err != nil {
		return nil, err
	}
	return h.request, nil
}

func (h *WAPHomepageHTTP) asciiHeader(name string) (legacy.Text, error) {
	r, err := h.incoming()
	if err != nil {
		return nil, err
	}
	values := r.Header.Values(name)
	if len(values) > 1 {
		return nil, wapHomepageHTTPPending("repeated request header " + name)
	}
	if len(values) == 0 {
		return nil, nil
	}
	if values[0] == "" {
		return nil, nil
	}
	for _, value := range []byte(values[0]) {
		if value > 127 || value < 32 && value != '\t' {
			return nil, wapHomepageHTTPPending("request header decoding " + name)
		}
	}
	return legacy.TextFromString(values[0]), nil
}

func (h *WAPHomepageHTTP) ServerVariable(name legacy.Text) (legacy.Text, error) {
	r, err := h.incoming()
	if err != nil {
		return nil, err
	}
	if name == nil {
		return nil, wapHomepageHTTPPending("null ServerVariables key")
	}
	switch strings.ToUpper(name.String()) {
	case "HTTP_HOST":
		if r.Host == "" {
			return nil, nil
		}
		for _, value := range []byte(r.Host) {
			if value > 127 || value < 32 {
				return nil, wapHomepageHTTPPending("HTTP_HOST header decoding")
			}
		}
		return legacy.TextFromString(r.Host), nil
	case "HTTP_USER_AGENT":
		return h.asciiHeader("User-Agent")
	case "HTTP_X_FORWARDED_FOR":
		return h.asciiHeader("X-Forwarded-For")
	case "HTTP_REFERER":
		return h.asciiHeader("Referer")
	case "QUERY_STRING":
		if r.URL == nil {
			return nil, legacy.ErrCLRNullString
		}
		// ServerVariables exposes the original raw query, not decoded values.
		return legacy.TextFromString(r.URL.RawQuery), nil
	case "REMOTE_ADDR":
		return h.UserHostAddress()
	case "LOCAL_ADDR":
		// net/http records the accepted connection's local endpoint, not Host,
		// forwarding headers or the configured wildcard listener address.
		address, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
		if !ok || address == nil || address.IP.To16() == nil || address.Zone != "" {
			return nil, wapHomepageHTTPPending("actual TCP LOCAL_ADDR context")
		}
		return legacy.TextFromString(address.IP.String()), nil
	case "PATH_INFO", "URL":
		return h.Path()
	default:
		return nil, wapHomepageHTTPPending("ServerVariables " + name.String())
	}
}

func (h *WAPHomepageHTTP) UserHostAddress() (legacy.Text, error) {
	r, err := h.incoming()
	if err != nil {
		return nil, err
	}
	if address, ok := originalIISClientIP(r); ok {
		return legacy.TextFromString(address), nil
	}
	address := r.RemoteAddr
	if address == "" {
		return nil, wapHomepageHTTPPending("missing transport peer/UserHostAddress")
	}
	if host, _, err := net.SplitHostPort(address); err == nil {
		address = host
	}
	return legacy.TextFromString(address), nil
}

func (h *WAPHomepageHTTP) Path() (legacy.Text, error) {
	r, err := h.incoming()
	if err != nil {
		return nil, err
	}
	if r.URL == nil {
		return nil, legacy.ErrCLRNullString
	}
	if r.URL.RawPath != "" {
		return nil, wapHomepageHTTPPending("escaped path/IIS path normalization")
	}
	return legacy.TextFromString(r.URL.Path), nil
}

func (h *WAPHomepageHTTP) RawURL() (legacy.Text, error) {
	r, err := h.incoming()
	if err != nil {
		return nil, err
	}
	if r.RequestURI != "" {
		if !strings.HasPrefix(r.RequestURI, "/") {
			return nil, wapHomepageHTTPPending("absolute request-target RawUrl")
		}
		return legacy.TextFromString(r.RequestURI), nil
	}
	if r.URL == nil {
		return nil, legacy.ErrCLRNullString
	}
	return legacy.TextFromString(r.URL.RequestURI()), nil
}

func (h *WAPHomepageHTTP) RequestCookie(name legacy.Text) (*auth.WAPLoadTailCookie, error) {
	header, err := h.asciiHeader("Cookie")
	if err != nil {
		return nil, err
	}
	cookie, exists := auth.FindWAPRequestCookie(header, name)
	if !exists {
		return nil, nil
	}
	key := cookie.Name.String()
	if previous := h.cookieObjects[key]; previous != nil {
		return previous, nil
	}
	object := &auth.WAPLoadTailCookie{Value: func() (legacy.Text, error) { return cookie.Value, nil }}
	h.cookieObjects[key] = object
	return object, nil
}

func (h *WAPHomepageHTTP) Response() (*auth.WAPPageResponse, error) {
	if _, err := h.incoming(); err != nil {
		return nil, err
	}
	return h.response, nil
}

func (h *WAPHomepageHTTP) setResponse(property auth.WAPResponseProperty) error {
	if _, err := h.incoming(); err != nil {
		return err
	}
	if h.ended {
		return ErrWAPHomepageResponseEnded
	}
	if h.committed {
		return &WAPHomepageHTTPOriginalError{Type: "System.Web.HttpException", Boundary: "response setter after Flush; diagnostic error-page serialization is pending"}
	}
	switch property.Name {
	case "ContentType":
		if property.Text == nil {
			return wapHomepageHTTPPending("null Response.ContentType")
		}
		switch property.Text.String() {
		case "text/html", "text/html; charset=utf-8", "text/plain", "text/vnd.wap.wml; charset=utf-8":
			h.contentType = property.Text.String()
			return nil
		default:
			return wapHomepageHTTPPending("Response.ContentType profile " + property.Text.String())
		}
	case "Buffer":
		if property.Number == 1 && h.cachePhase == 0 {
			h.cachePhase = 1
			return nil
		}
	case "Expires":
		if property.Number == -1 && h.cachePhase == 1 {
			h.cachePhase = 2
			return nil
		}
		if property.Number == 0 && h.cachePhase == 3 {
			h.cachePhase = 4
			return nil
		}
	case "ExpiresAbsolute":
		if h.cachePhase == 2 && property.Number >= 0 && property.Number <= 3155378975999999999 {
			h.cachePhase = 3
			return nil
		}
	case "CacheControl":
		if h.cachePhase == 4 && property.Text != nil && property.Text.String() == "no-cache" {
			h.cachePhase = 5
			return nil
		}
	}
	return wapHomepageHTTPPending("Response." + property.Name + " setter/order domain")
}

func (h *WAPHomepageHTTP) Write(value legacy.Text) error {
	if _, err := h.incoming(); err != nil {
		return err
	}
	if h.ended {
		return ErrWAPHomepageResponseEnded
	}
	h.buffer = append(h.buffer, value...)
	return nil
}

// System.Web Clear discards only unsent content, not headers, cookies or
// already-flushed bytes. It does not end the response or restart cache setters.
func (h *WAPHomepageHTTP) Clear() error {
	if _, err := h.incoming(); err != nil {
		return err
	}
	if h.ended {
		return ErrWAPHomepageResponseEnded
	}
	h.buffer = nil
	return nil
}

// Flush commits only reached output. Later failures cannot roll already-sent
// headers/bytes back into an error status or an empty replacement response.
func (h *WAPHomepageHTTP) Flush() error { return h.flush(false) }

func (h *WAPHomepageHTTP) flush(final bool) error {
	if _, err := h.incoming(); err != nil {
		return err
	}
	if h.ended {
		return ErrWAPHomepageResponseEnded
	}
	if h.cachePhase != 0 && h.cachePhase != 5 {
		return wapHomepageHTTPPending("unfinished Response cache setter sequence")
	}
	var body []byte
	if len(h.buffer) != 0 {
		body = []byte(string(utf16.Decode(h.buffer)))
		// Never delay Flush or restyle a tail after bytes have been committed.
		if final && !h.committed && h.options.UnifiedPageStyle && h.location == nil {
			header := h.context.Writer.Header().Clone()
			header.Set("Content-Type", h.contentType)
			styled := decorateUnifiedHTTPBody(body, h.status, header)
			if len(styled) != len(body) {
				h.context.Writer.Header().Del("Content-Length")
			}
			body = styled
		}
	}
	if !h.committed {
		header := h.context.Writer.Header()
		header.Set("X-AspNet-Version", "4.0.30319")
		if h.location != nil {
			header.Set("Location", *h.location)
		}
		for _, cookie := range h.responseCookies {
			value, err := homepageResponseCookieHeader(cookie.state)
			if err != nil {
				return err
			}
			header.Add("Set-Cookie", value)
		}
		if h.cachePhase == 5 {
			header.Set("Cache-Control", "no-cache")
			header.Set("Pragma", "no-cache")
			header.Set("Expires", "-1")
		} else {
			header.Set("Cache-Control", "private")
		}
		if len(h.buffer) == 0 {
			header.Del("Content-Type")
		} else {
			contentType := h.contentType
			if !strings.Contains(contentType, "charset=") {
				contentType += "; charset=utf-8"
			}
			header.Set("Content-Type", contentType)
		}
		h.context.Writer.WriteHeader(h.status)
		h.context.Writer.WriteHeaderNow()
		h.committed = true
	}
	if len(h.buffer) != 0 {
		h.buffer = nil
		if _, err := h.context.Writer.Write(body); err != nil {
			return err
		}
	}
	h.context.Writer.Flush()
	if final {
		h.ended = true
		h.context.Abort()
	}
	return nil
}

// Complete is called only after the whole original lifecycle/derived page has
// returned. Bind never calls it and never opens an incomplete homepage route.
func (h *WAPHomepageHTTP) Complete() error { return h.flush(true) }

func (h *WAPHomepageHTTP) End() error {
	if err := h.flush(true); err != nil {
		return err
	}
	return ErrWAPHomepageResponseEnded
}

func homepageResponseASCII(value legacy.Text) bool {
	for _, unit := range value {
		if unit < 32 || unit > 126 || unit == ';' {
			return false
		}
	}
	return true
}

func (h *WAPHomepageHTTP) AddResponseCookie(cookie *WAPHomepageHTTPResponseCookie) error {
	if _, err := h.incoming(); err != nil {
		return err
	}
	if h.ended {
		return ErrWAPHomepageResponseEnded
	}
	if h.committed {
		return wapHomepageHTTPPending("response cookie after Flush")
	}
	if cookie == nil || cookie.Name == nil || !homepageResponseASCII(cookie.Name) || strings.ContainsAny(cookie.Name.String(), "= ") {
		return wapHomepageHTTPPending("response cookie name domain")
	}
	for _, previous := range h.responseCookies {
		if strings.EqualFold(previous.state.Name.String(), cookie.Name.String()) {
			return wapHomepageHTTPPending("duplicate response Cookie.Add")
		}
	}
	if cookie.Path == nil {
		cookie.Path = legacy.TextFromString("/")
	}
	entry := &wapHomepageResponseCookie{state: cookie}
	entry.object = &auth.WAPSiteGateCookie{SetValue: func(value legacy.Text) error {
		if h.ended {
			return ErrWAPHomepageResponseEnded
		}
		if h.committed {
			return wapHomepageHTTPPending("response cookie Value after Flush")
		}
		if !homepageResponseASCII(value) {
			return wapHomepageHTTPPending("response cookie Value/header encoding")
		}
		entry.state.Value = value
		return nil
	}}
	h.responseCookies = append(h.responseCookies, entry)
	return nil
}

func (h *WAPHomepageHTTP) responseCookie(name legacy.Text) (*auth.WAPSiteGateCookie, error) {
	if _, err := h.incoming(); err != nil {
		return nil, err
	}
	if h.ended {
		return nil, ErrWAPHomepageResponseEnded
	}
	if name == nil || !homepageResponseASCII(name) || strings.ContainsAny(name.String(), "= ") {
		return nil, wapHomepageHTTPPending("response cookie lookup-name domain")
	}
	for _, entry := range h.responseCookies {
		if name != nil && strings.EqualFold(entry.state.Name.String(), name.String()) {
			return entry.object, nil
		}
	}
	if err := h.AddResponseCookie(&WAPHomepageHTTPResponseCookie{Name: name}); err != nil {
		return nil, err
	}
	return h.responseCookies[len(h.responseCookies)-1].object, nil
}

func homepageResponseCookieHeader(cookie *WAPHomepageHTTPResponseCookie) (string, error) {
	if !homepageResponseASCII(cookie.Name) || !homepageResponseASCII(cookie.Value) || !homepageResponseASCII(cookie.Path) {
		return "", wapHomepageHTTPPending("response Cookie header/profile")
	}
	value := cookie.Name.String() + "=" + cookie.Value.String()
	if cookie.Expires != nil {
		if cookie.Expires.Year() < 1 || cookie.Expires.Year() > 9999 {
			return "", wapHomepageHTTPPending("response cookie Expires date domain")
		}
		value += "; expires=" + cookie.Expires.UTC().Format("Mon, 02-Jan-2006 15:04:05 GMT")
	}
	value += "; path=" + cookie.Path.String()
	if cookie.Secure {
		value += "; secure"
	}
	if cookie.HttpOnly {
		value += "; HttpOnly"
	}
	return value, nil
}

func (h *WAPHomepageHTTP) Redirect(target legacy.Text) error {
	if _, err := h.incoming(); err != nil {
		return err
	}
	if h.ended {
		return ErrWAPHomepageResponseEnded
	}
	if target == nil {
		return &WAPHomepageHTTPOriginalError{Type: "System.ArgumentNullException", Boundary: "Redirect(null); original diagnostic error-page serialization is pending"}
	}
	if h.committed {
		return &WAPHomepageHTTPOriginalError{Type: "System.Web.HttpException", Boundary: "Redirect after Flush; diagnostic error-page serialization is pending"}
	}
	for i := 0; i < len(target); i++ {
		unit := target[i]
		if unit < 32 || unit == 127 {
			return wapHomepageHTTPPending("Redirect header control-character domain")
		}
		if unit >= 0xd800 && unit <= 0xdbff {
			if i+1 == len(target) || target[i+1] < 0xdc00 || target[i+1] > 0xdfff {
				return wapHomepageHTTPPending("Redirect unpaired surrogate encoding")
			}
			i++
		} else if unit >= 0xdc00 && unit <= 0xdfff {
			return wapHomepageHTTPPending("Redirect unpaired surrogate encoding")
		}
	}
	value := target.String()
	if strings.ContainsAny(value, "\r\n\t\"'<>\\") || strings.HasPrefix(value, "~") || strings.HasPrefix(value, "//") {
		return wapHomepageHTTPPending("Redirect URL resolution/validation domain")
	}
	for _, segment := range strings.Split(strings.SplitN(value, "?", 2)[0], "/") {
		if segment == "." || segment == ".." {
			return wapHomepageHTTPPending("Redirect dot-path resolution")
		}
	}
	if !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") && strings.Contains(strings.SplitN(value, "?", 2)[0], ":") {
		return wapHomepageHTTPPending("Redirect absolute scheme profile")
	}
	if strings.Contains(strings.SplitN(value, "?", 2)[0], "%") {
		return wapHomepageHTTPPending("Redirect escaped path resolution")
	}
	if value != "" && !strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
		path, err := h.Path()
		if err != nil {
			return err
		}
		if strings.LastIndex(path.String(), "/") != 0 {
			return wapHomepageHTTPPending("Redirect relative non-root application path")
		}
		value = "/" + value
	}
	var encoded strings.Builder
	const hex = "0123456789abcdef"
	for _, unit := range []byte(value) {
		if unit >= 128 {
			encoded.WriteByte('%')
			encoded.WriteByte(hex[unit>>4])
			encoded.WriteByte(hex[unit&15])
		} else {
			encoded.WriteByte(unit)
		}
	}
	location := encoded.String()
	h.location, h.status = &location, http.StatusFound
	h.contentType = "text/html; charset=utf-8"
	h.buffer = legacy.TextFromString("<html><head><title>Object moved</title></head><body>\r\n<h2>Object moved to <a href=\"" + strings.ReplaceAll(location, "&", "&amp;") + "\">here</a>.</h2>\r\n</body></html>\r\n")
	return h.End()
}

func (h *WAPHomepageHTTP) PageURL(site legacy.Text) (legacy.Text, error) {
	values, err := h.Values()
	if err != nil {
		return nil, err
	}
	path, err := h.Path()
	if err != nil {
		return nil, err
	}
	if h.options.PageURLValues != nil {
		values = h.options.PageURLValues(values)
	}
	return legacy.WAPPageURLWithCultureIndexOf(path, values, site, h.options.PageURLIndexOf)
}

func (h *WAPHomepageHTTP) Bind(steps auth.WAPHomepageSteps, state *auth.WAPLoadBodyState) auth.WAPHomepageSteps {
	steps.Input.Source.RequestValue, steps.Input.Source.Request = h.RequestValue, h.Request
	steps.Body.Response, steps.Class.Request = h.Response, h.Request
	query := func() (legacy.Text, error) {
		if state == nil || state.SIDReadState == nil {
			return nil, legacy.ErrCLRNullString
		}
		return h.PageURL(state.SiteID)
	}
	steps.Page.Query, steps.Completion.Tail.URL = query, query
	if steps.Page.WebTemplate != nil {
		web := *steps.Page.WebTemplate
		web.Query = query
		steps.Page.WebTemplate = &web
	}
	return steps
}
