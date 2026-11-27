package httpapp

import (
	"bufio"
	"bytes"
	"errors"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	htmltoken "golang.org/x/net/html"
)

const htmlPageCompatBufferLimit = 8 << 20

type htmlPageAlias struct {
	original, public string
	methods          map[string]bool
}

type htmlPageCatalog struct {
	original       map[string]*htmlPageAlias
	public         map[string]*htmlPageAlias
	foldedOriginal map[string]*htmlPageAlias
	foldedPublic   map[string]*htmlPageAlias
}

// HTMLCompatibleHandler must be constructed after all Go routes are registered.
// It aliases only actual static .aspx routes. It never synthesizes page success.
func HTMLCompatibleHandler(router *gin.Engine) http.Handler {
	catalog := buildHTMLPageCatalog(router.Routes())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		original := catalog.originalAlias(r.URL.Path)
		if alias := original; alias != nil && (r.Method == http.MethodGet || r.Method == http.MethodHead) && alias.methods[r.Method] {
			target := *r.URL
			target.Path, target.RawPath = alias.public, ""
			target.Scheme, target.Host, target.User = "", "", nil
			w.Header().Set("Location", target.RequestURI())
			w.Header().Set("Content-Length", "0")
			w.WriteHeader(http.StatusPermanentRedirect)
			return
		}
		incoming := r
		alias := catalog.publicAlias(r.URL.Path)
		if alias == nil {
			alias = original
		}
		if alias != nil && r.URL.Path != alias.original {
			r = r.Clone(r.Context())
			mapped := *r.URL
			mapped.Path, mapped.RawPath = alias.original, ""
			r.URL = &mapped
			r.RequestURI = mapped.RequestURI()
		}
		capture := &htmlPageResponse{target: w, catalog: catalog, request: incoming}
		router.ServeHTTP(capture, r)
		capture.finish()
	})
}

func buildHTMLPageCatalog(routes gin.RoutesInfo) htmlPageCatalog {
	c := htmlPageCatalog{original: make(map[string]*htmlPageAlias), public: make(map[string]*htmlPageAlias), foldedOriginal: make(map[string]*htmlPageAlias), foldedPublic: make(map[string]*htmlPageAlias)}
	existing := make(map[string]bool)
	for _, route := range routes {
		existing[strings.ToLower(route.Path)] = true
	}
	for _, route := range routes {
		if !strings.HasSuffix(strings.ToLower(route.Path), ".aspx") || strings.ContainsAny(route.Path, ":*") {
			continue
		}
		public := route.Path[:len(route.Path)-5] + ".html"
		// A real .html route is never replaced with a different handler.
		if existing[strings.ToLower(public)] || htmlPagePatternCollision(routes, public) {
			continue
		}
		alias := c.original[route.Path]
		if alias == nil {
			alias = &htmlPageAlias{original: route.Path, public: public, methods: make(map[string]bool)}
			c.original[route.Path], c.public[public] = alias, alias
		}
		alias.methods[route.Method] = true
	}
	// Case-fold only unambiguous names. Distinct registered case-sensitive
	// routes retain exact aliases instead of silently selecting a different page.
	ambiguous := make(map[string]bool)
	for path, alias := range c.original {
		folded := strings.ToLower(path)
		if c.foldedOriginal[folded] != nil {
			ambiguous[folded] = true
		}
		c.foldedOriginal[folded] = alias
		c.foldedPublic[strings.ToLower(alias.public)] = alias
	}
	for folded := range ambiguous {
		delete(c.foldedOriginal, folded)
		delete(c.foldedPublic, folded[:len(folded)-5]+".html")
	}
	return c
}

func htmlPagePatternCollision(routes gin.RoutesInfo, path string) bool {
	parts := strings.Split(strings.TrimPrefix(strings.ToLower(path), "/"), "/")
	for _, route := range routes {
		pattern := strings.ToLower(route.Path)
		if !strings.HasSuffix(pattern, ".html") || !strings.ContainsAny(pattern, ":*") {
			continue
		}
		segments := strings.Split(strings.TrimPrefix(pattern, "/"), "/")
		matched := true
		for i, segment := range segments {
			if strings.HasPrefix(segment, "*") {
				return matched
			}
			if i >= len(parts) || !strings.HasPrefix(segment, ":") && segment != parts[i] {
				matched = false
				break
			}
		}
		if matched && len(parts) == len(segments) {
			return true
		}
	}
	return false
}

func (c htmlPageCatalog) originalAlias(path string) *htmlPageAlias {
	if alias := c.original[path]; alias != nil {
		return alias
	}
	return c.foldedOriginal[strings.ToLower(path)]
}

func (c htmlPageCatalog) publicAlias(path string) *htmlPageAlias {
	if alias := c.public[path]; alias != nil {
		return alias
	}
	return c.foldedPublic[strings.ToLower(path)]
}

func (c htmlPageCatalog) rewriteURL(value string, request *http.Request) (string, bool) {
	if value == "" {
		return value, false
	}
	u, err := url.Parse(value)
	if err != nil || u.Opaque != "" || u.User != nil || u.Path == "" {
		return value, false
	}
	if u.Scheme != "" && !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return value, false
	}
	if u.Host != "" && !strings.EqualFold(u.Host, request.Host) {
		return value, false
	}
	if u.Scheme != "" && u.Host == "" {
		return value, false
	}
	base := htmlPageBaseURL(request)
	resolved := base.ResolveReference(u)
	if !strings.EqualFold(resolved.Host, request.Host) || !strings.EqualFold(resolved.Scheme, "http") && !strings.EqualFold(resolved.Scheme, "https") {
		return value, false
	}
	alias := c.originalAlias(resolved.Path)
	if alias == nil || !strings.HasSuffix(strings.ToLower(u.Path), ".aspx") {
		return value, false
	}
	u.Path = u.Path[:len(u.Path)-5] + ".html"
	u.RawPath = ""
	return u.String(), true
}

func htmlPageBaseURL(request *http.Request) *url.URL {
	base := *request.URL
	if base.Scheme == "" {
		base.Scheme = "http"
		if request.TLS != nil {
			base.Scheme = "https"
		}
	}
	if base.Host == "" {
		base.Host = request.Host
	}
	return &base
}

type htmlPageResponse struct {
	target      http.ResponseWriter
	catalog     htmlPageCatalog
	request     *http.Request
	status      int
	body        bytes.Buffer
	passthrough bool
	forcePass   bool
}

func (w *htmlPageResponse) Header() http.Header { return w.target.Header() }

func (w *htmlPageResponse) WriteHeader(status int) {
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		w.target.WriteHeader(status)
		return
	}
	if w.status != 0 {
		return
	}
	w.status = status
	if w.forcePass || htmlPageBodyMustPass(w.Header(), status) {
		w.pass()
	}
}

func (w *htmlPageResponse) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if w.passthrough {
		if w.request.Method == http.MethodHead {
			return len(p), nil
		}
		return w.target.Write(p)
	}
	if htmlPageBodyMustPass(w.Header(), w.status) || len(p) > htmlPageCompatBufferLimit-w.body.Len() {
		w.pass()
		if w.request.Method == http.MethodHead {
			return len(p), nil
		}
		return w.target.Write(p)
	}
	return w.body.Write(p)
}

func (w *htmlPageResponse) rewriteLocation() {
	values := w.Header().Values("Location")
	if len(values) == 0 {
		return
	}
	for i, value := range values {
		if next, changed := w.catalog.rewriteURL(value, w.request); changed {
			values[i] = next
		}
	}
	w.Header()["Location"] = values
}

func (w *htmlPageResponse) pass() {
	if w.passthrough {
		return
	}
	w.passthrough = true
	w.rewriteLocation()
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.target.WriteHeader(w.status)
	if w.body.Len() > 0 {
		if w.request.Method != http.MethodHead {
			_, _ = w.target.Write(w.body.Bytes())
		}
		w.body.Reset()
	}
}

func htmlPageBodyMustPass(header http.Header, status int) bool {
	if status == http.StatusSwitchingProtocols || status == http.StatusNoContent || status == http.StatusNotModified || status == http.StatusPartialContent || header.Get("Content-Range") != "" || header.Get("Content-Disposition") != "" {
		return true
	}
	for _, value := range header.Values("Content-Encoding") {
		encoding := strings.TrimSpace(value)
		if encoding != "" && !strings.EqualFold(encoding, "identity") {
			return true
		}
	}
	if len(header.Values("Content-Type")) > 1 {
		return true
	}
	if contentType := header.Get("Content-Type"); contentType != "" {
		return !htmlPageUTF8HTML(contentType)
	}
	return false
}

func htmlPageUTF8HTML(contentType string) bool {
	media, params, err := mime.ParseMediaType(contentType)
	if err != nil || media != "text/html" {
		return false
	}
	charset := strings.ToLower(params["charset"])
	return charset == "" || charset == "utf-8" || charset == "utf8" || charset == "us-ascii"
}

func (w *htmlPageResponse) finish() {
	if w.passthrough {
		return
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.rewriteLocation()
	data := w.body.Bytes()
	contentType := w.Header().Get("Content-Type")
	if contentType == "" && len(data) > 0 {
		contentType = http.DetectContentType(data)
	}
	if !htmlPageBodyMustPass(w.Header(), w.status) && htmlPageUTF8HTML(contentType) {
		if next, changed := rewriteHTMLPageBody(data, w.catalog, w.request); changed {
			data = next
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.Header().Del("ETag")
			w.Header().Del("Content-MD5")
			w.Header().Del("Digest")
			if w.Header().Get("Content-Type") == "" {
				w.Header().Set("Content-Type", contentType)
			}
		}
	}
	w.target.WriteHeader(w.status)
	if len(data) > 0 && w.request.Method != http.MethodHead {
		_, _ = w.target.Write(data)
	}
}

// Flush switches to byte-preserving streaming before sending any buffered data.
func (w *htmlPageResponse) Flush() {
	w.pass()
	if flusher, ok := w.target.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *htmlPageResponse) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.target.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	if w.status != 0 || w.body.Len() > 0 {
		w.pass()
	} else {
		w.passthrough = true
	}
	return hijacker.Hijack()
}

func (w *htmlPageResponse) Push(target string, options *http.PushOptions) error {
	if pusher, ok := w.target.(http.Pusher); ok {
		return pusher.Push(target, options)
	}
	return http.ErrNotSupported
}

func (w *htmlPageResponse) CloseNotify() <-chan bool {
	if notifier, ok := w.target.(http.CloseNotifier); ok {
		return notifier.CloseNotify()
	}
	return nil
}

func (w *htmlPageResponse) EnableFullDuplex() error {
	w.forcePass = true
	if w.status != 0 || w.body.Len() > 0 {
		w.pass()
	}
	return http.NewResponseController(w.target).EnableFullDuplex()
}

func (w *htmlPageResponse) ReadFrom(reader io.Reader) (int64, error) {
	// Hide ReadFrom from io.Copy to avoid recursive dispatch.
	return io.Copy(struct{ io.Writer }{w}, reader)
}

func (w *htmlPageResponse) Unwrap() http.ResponseWriter { return w.target }

func rewriteHTMLPageBody(source []byte, catalog htmlPageCatalog, request *http.Request) ([]byte, bool) {
	z := htmltoken.NewTokenizer(bytes.NewReader(source))
	var result bytes.Buffer
	changed := false
	baseSeen := false
	effectiveRequest := request
	for {
		kind := z.Next()
		raw := z.Raw()
		if kind == htmltoken.ErrorToken {
			if !errors.Is(z.Err(), io.EOF) {
				return source, false
			}
			result.Write(raw)
			return result.Bytes(), changed
		}
		if kind == htmltoken.StartTagToken || kind == htmltoken.SelfClosingTagToken {
			next, edited := rewriteHTMLPageTag(raw, catalog, effectiveRequest)
			if !baseSeen && htmlPageBaseTag(raw) {
				// Token() can normalize its tokenizer buffer; keep original bytes.
				raw = bytes.Clone(raw)
				token := z.Token()
				for _, attr := range token.Attr {
					if attr.Key != "href" {
						continue
					}
					if reference, err := url.Parse(attr.Val); err == nil {
						baseSeen = true
						effectiveRequest = request.Clone(request.Context())
						effectiveRequest.URL = htmlPageBaseURL(request).ResolveReference(reference)
					}
					break
				}
			}
			if edited {
				result.Write(next)
				changed = true
				continue
			}
			result.Write(raw)
			continue
		}
		result.Write(raw)
	}
}

func htmlPageBaseTag(source []byte) bool {
	i := 1
	for i < len(source) && !htmlPageTagSpace(source[i]) && source[i] != '>' && source[i] != '/' {
		i++
	}
	return strings.EqualFold(string(source[1:i]), "base")
}

func htmlPageTagSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func rewriteHTMLPageTag(source []byte, catalog htmlPageCatalog, request *http.Request) ([]byte, bool) {
	i := 1
	for i < len(source) && !htmlPageTagSpace(source[i]) && source[i] != '>' && source[i] != '/' {
		i++
	}
	var result bytes.Buffer
	copied := 0
	changed := false
	for i < len(source) {
		for i < len(source) && htmlPageTagSpace(source[i]) {
			i++
		}
		if i >= len(source) || source[i] == '>' || source[i] == '/' {
			break
		}
		start := i
		for i < len(source) && !htmlPageTagSpace(source[i]) && source[i] != '=' && source[i] != '>' && source[i] != '/' {
			i++
		}
		if i == start {
			i++
			continue
		}
		name := strings.ToLower(string(source[start:i]))
		for i < len(source) && htmlPageTagSpace(source[i]) {
			i++
		}
		if i >= len(source) || source[i] != '=' {
			continue
		}
		i++
		for i < len(source) && htmlPageTagSpace(source[i]) {
			i++
		}
		if i >= len(source) {
			break
		}
		quote := byte(0)
		if source[i] == '\'' || source[i] == '"' {
			quote = source[i]
			i++
		}
		valueStart := i
		if quote != 0 {
			for i < len(source) && source[i] != quote {
				i++
			}
		} else {
			for i < len(source) && !htmlPageTagSpace(source[i]) && source[i] != '>' {
				i++
			}
		}
		valueEnd := i
		if name == "href" || name == "src" || name == "action" || name == "formaction" {
			value := html.UnescapeString(string(source[valueStart:valueEnd]))
			if next, edited := catalog.rewriteURL(value, request); edited {
				result.Write(source[copied:valueStart])
				if quote == 0 {
					result.WriteByte('"')
				}
				result.WriteString(html.EscapeString(next))
				if quote == 0 {
					result.WriteByte('"')
				}
				copied = valueEnd
				changed = true
			}
		}
		if quote != 0 && i < len(source) {
			i++
		}
	}
	if !changed {
		return source, false
	}
	result.Write(source[copied:])
	return result.Bytes(), true
}
