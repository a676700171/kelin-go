package frontend

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

type WaBaoFrontend struct{ service WaBaoPageService }

func NewWaBaoFrontend(service WaBaoPageService) (*WaBaoFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("real waBao page/action service is required")
	}
	return &WaBaoFrontend{service}, nil
}

func (f *WaBaoFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("waBao native engine and real service are required")
	}
	var routes []nativeRoute
	for _, page := range waBaoPages {
		p := page
		routes = append(routes, nativeRoute{http.MethodGet, waBaoPath(p), func(c *gin.Context) { f.handle(c, p) }})
		if p == WaBaoDoit || p == WaBaoRebate || p == WaBaoRanking {
			routes = append(routes, nativeRoute{http.MethodPost, waBaoPath(p), func(c *gin.Context) { f.handle(c, p) }})
		}
	}
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("waBao route already registered: %s", key)
		}
		existing[key] = true
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

// Validate protocol shape only. Blank/non-numeric/out-of-range user entries go
// unchanged to backend so the original NULL/NUMBER/NOMONEY branches remain real.
func waBaoCommandFields(values url.Values, required, optional []string) error {
	allowed := make(map[string]bool)
	for _, key := range append(append([]string(nil), required...), optional...) {
		allowed[key] = true
	}
	for _, key := range required {
		if len(values[key]) != 1 {
			return fmt.Errorf("waBao command field missing or repeated: %s", key)
		}
	}
	for key, entries := range values {
		if !allowed[key] || len(entries) != 1 || !waBaoText(entries[0]) {
			return errors.New("waBao command contains invalid or unexpected fields")
		}
	}
	return nil
}

func waBaoPostFields(c *gin.Context, required, optional []string) (url.Values, error) {
	if !strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "application/x-www-form-urlencoded") {
		return nil, errors.New("waBao form requires urlencoded fields")
	}
	if err := waBaoPreparePost(c); err != nil {
		return nil, err
	}
	if len(c.Request.URL.RawQuery) != 0 {
		return nil, errors.New("waBao form action must not mix query and body fields")
	}
	values := c.Request.PostForm
	if err := waBaoCommandFields(values, required, optional); err != nil {
		return nil, err
	}
	return values, nil
}

func waBaoPreparePost(c *gin.Context) error {
	if !strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "application/x-www-form-urlencoded") {
		return errors.New("waBao form requires urlencoded fields")
	}
	var source io.ReadCloser
	var err error
	if c.Request.GetBody != nil {
		source, err = c.Request.GetBody()
	} else {
		source = c.Request.Body
	}
	if err != nil {
		return err
	}
	if source == nil {
		return errors.New("waBao form body is absent")
	}
	raw, err := io.ReadAll(io.LimitReader(source, (64<<10)+1))
	closeErr := source.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if len(raw) > 64<<10 {
		return errors.New("waBao form exceeds original native limit")
	}
	saved := bytes.Clone(raw)
	c.Request.Body = io.NopCloser(bytes.NewReader(saved))
	c.Request.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(saved)), nil }
	return c.Request.ParseForm()
}

func waBaoEffectiveValue(r *http.Request, key string) string {
	if r.GetBody == nil {
		return ""
	}
	body, err := r.GetBody()
	if err != nil {
		return ""
	}
	defer body.Close()
	raw, err := io.ReadAll(io.LimitReader(body, (64<<10)+1))
	if err != nil || len(raw) > 64<<10 {
		return ""
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, raw, "utf-8")
	if err != nil {
		return ""
	}
	return values.RawValue(key).String()
}

func waBaoPasswordSubmission(r *http.Request) bool {
	for _, values := range []url.Values{r.PostForm, r.URL.Query()} {
		for key := range values {
			if strings.EqualFold(key, "go") || strings.EqualFold(key, "needpassword") {
				return true
			}
		}
	}
	return false
}

func (f *WaBaoFrontend) handle(c *gin.Context, page WaBaoPage) {
	var result WaBaoResult
	var err error
	managementPost := c.Request.Method == http.MethodPost && (page == WaBaoRanking || page == WaBaoRebate)
	if managementPost {
		if err = waBaoPreparePost(c); err != nil {
			unavailable(c, err)
			return
		}
	}
	if managementPost && (page == WaBaoRanking || waBaoPasswordSubmission(c.Request)) {
		service, ok := f.service.(WaBaoManagementPasswordPageService)
		if !ok || nativeServiceMissing(service) {
			err = errors.New("waBao original management callback is required")
		} else {
			result, err = service.SubmitWaBaoManagementPassword(c.Request.Context(), c.Request, page)
		}
	} else if c.Request.Method == http.MethodPost && page == WaBaoDoit {
		var q url.Values
		// In a pre-selection form, content/mymoney may be absent in the original
		// HTML. Forward those empty values to the real backend NULL branch.
		q, err = waBaoPostFields(c, []string{"action", "siteid", "classid", "id", "mywaBao", "sid"}, []string{"bt", "content", "mymoney"})
		if err == nil && q.Get("action") != "gomod" {
			err = errors.New("waBao wager action must be gomod")
		}
		if err == nil {
			result, err = f.service.SubmitWaBaoBet(c.Request.Context(), c.Request, WaBaoBetCommand{q.Get("siteid"), q.Get("classid"), q.Get("sid"), q.Get("action"), q.Get("id"), q.Get("mywaBao"), q.Get("content"), q.Get("mymoney")})
		}
	} else if c.Request.Method == http.MethodPost && page == WaBaoRebate {
		value := func(key string) string { return waBaoEffectiveValue(c.Request, key) }
		if value("action") != "gomod" {
			err = errors.New("waBao rebate action must be gomod")
		} else {
			result, err = f.service.SubmitWaBaoRebate(c.Request.Context(), c.Request, WaBaoRebateCommand{value("siteid"), value("classid"), value("sid"), value("action"), value("type"), value("num"), value("per"), value("message")})
		}
	} else if page == WaBaoRedeem {
		var q url.Values
		q, err = url.ParseQuery(c.Request.URL.RawQuery)
		if err == nil && q.Get("action") == "add" {
			err = waBaoCommandFields(q, []string{"action", "siteid", "classid"}, nil)
			if err == nil {
				result, err = f.service.RedeemWaBao(c.Request.Context(), c.Request, WaBaoRedeemCommand{q.Get("siteid"), q.Get("classid"), q.Get("action")})
			}
		} else if err == nil {
			result, err = f.service.LoadWaBaoPage(c.Request.Context(), c.Request, page)
		}
	} else {
		result, err = f.service.LoadWaBaoPage(c.Request.Context(), c.Request, page)
	}
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.LoginRedirect != "" {
		if err = ValidateWaBaoLoginRedirectResult(result); err != nil {
			unavailable(c, err)
			return
		}
		for _, cookie := range result.SetCookies {
			c.Writer.Header().Add("Set-Cookie", cookie)
		}
		c.Redirect(http.StatusFound, result.LoginRedirect)
		return
	}
	if result.PasswordChallenge != nil {
		if err = ValidateWaBaoManagementPasswordResult(result, page); err != nil {
			unavailable(c, err)
			return
		}
		respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderWaBaoManagementPassword(w, *result.PasswordChallenge) })
		return
	}
	if result.View.Page != page || result.Status != http.StatusOK && result.Status != http.StatusBadRequest && result.Status != http.StatusUnauthorized && result.Status != http.StatusForbidden && result.Status != http.StatusNotFound && result.Status != http.StatusConflict && result.Status != http.StatusTooManyRequests && result.Status != http.StatusServiceUnavailable || (result.View.MutationCommitted || result.View.Info == "OK") && result.Status != http.StatusOK {
		unavailable(c, errors.New("waBao result page/status differs from actual original outcome"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderWaBaoPage(w, result.View) })
}
