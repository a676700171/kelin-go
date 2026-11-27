package httpapp

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const nativeAdminOwnerRenameCSRF = "NativeAdminOwnerRename:CSRF"
const nativeAdminOwnerRenameGateCSRF = "NativeAdminOwnerRename:GateCSRF"

type NativeAdminOwnerRenameStore interface {
	RenameNativeAdminOwner(context.Context, repository.NativeAdminOwnerRenameInput) (repository.NativeAdminOwnerRenameResult, error)
}
type NativeAdminOwnerRenameSettingsNavigation interface{ NativeAdminOwnerRenameSettingsURL(int64) (string, bool) }

type NativeAdminOwnerRenameService struct {
	Pages              NativeMemberPages
	Sessions           *ASPNETSessionStore
	Storage            NativeAdminOwnerRenameStore
	Gate               auth.NativeMemberPasswordGate
	SettingsNavigation NativeAdminOwnerRenameSettingsNavigation
}

func (s *NativeAdminOwnerRenameService) LoadAdminOwnerRenamePage(ctx context.Context, request *http.Request) (frontend.AdminOwnerRenameResult, error) {
	return s.execute(ctx, request, http.MethodGet)
}
func (s *NativeAdminOwnerRenameService) SubmitAdminOwnerRenamePage(ctx context.Context, request *http.Request) (frontend.AdminOwnerRenameResult, error) {
	return s.execute(ctx, request, http.MethodPost)
}

func nativeAdminOwnerRenameInput(values legacy.RequestValues, method string) error {
	for _, group := range []struct {
		fields  legacy.Values
		allowed map[string]bool
	}{{values.Query, map[string]bool{"siteid": true, "classid": true, "action": true, "par0": true}}, {values.Form, map[string]bool{"siteid": true, "classid": true, "action": true, "par0": true, "csrf": true, "g": true, "needpassword": true}}} {
		seen := map[string]bool{}
		for _, field := range group.fields {
			name := strings.ToLower(field.Name.String())
			if !group.allowed[name] || seen[name] {
				return repository.ErrNativeAdminOwnerRenameStorage
			}
			seen[name] = true
		}
	}
	if method == http.MethodPost {
		if values.Form.Get("csrf") == nil || values.Form.Get("siteid") == nil {
			return repository.ErrNativeAdminOwnerRenameStorage
		}
		if values.Form.Get("needpassword") != nil {
			if values.Form.Get("action") != nil || values.Form.Get("par0") != nil || values.Query.Get("action") != nil || values.Query.Get("par0") != nil {
				return repository.ErrNativeAdminOwnerRenameStorage
			}
		} else if values.Form.Get("action").String() != "gomod" || values.Form.Get("par0") == nil {
			return repository.ErrNativeAdminOwnerRenameStorage
		}
	}
	return nil
}

func nativeAdminOwnerRenameReturn(raw string, site string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.Fragment != "" || !strings.HasPrefix(u.Path, "/admin/") || !strings.HasSuffix(u.Path, ".html") || strings.ContainsAny(raw, "\x00\r\n\\") {
		return false
	}
	values, err := url.ParseQuery(u.RawQuery)
	if err != nil || values.Get("siteid") != site {
		return false
	}
	for key, value := range values {
		if len(value) != 1 || strings.EqualFold(key, "sid") {
			return false
		}
	}
	return true
}

func nativeAdminOwnerRenameContext(source frontend.PageContext) (frontend.PageContext, error) {
	if err := frontend.ValidatePageContextNavigation(source); err != nil {
		return frontend.PageContext{}, err
	}
	page := frontend.ClonePageContext(source)
	if nav := page.Navigation; nav != nil {
		for _, target := range []*string{&nav.LoginURL, &nav.MyFileURL, &nav.LogoutURL, &nav.RegistrationURL} {
			if *target == "" {
				continue
			}
			u, err := url.Parse(*target)
			if err != nil {
				return frontend.PageContext{}, err
			}
			query, err := url.ParseQuery(u.RawQuery)
			if err != nil {
				return frontend.PageContext{}, err
			}
			for key := range query {
				if strings.EqualFold(key, "sid") {
					delete(query, key)
				}
			}
			u.RawQuery = query.Encode()
			*target = u.String()
		}
	}
	page.SID = ""
	return page, frontend.ValidatePageContextNavigation(page)
}

func (s *NativeAdminOwnerRenameService) execute(ctx context.Context, request *http.Request, method string) (result frontend.AdminOwnerRenameResult, err error) {
	if s == nil || ctx == nil || request == nil || request.URL == nil || request.Method != method || request.URL.Path != frontend.AdminOwnerRenamePath || s.Sessions == nil || nativeMemberLoginMissing(s.Storage) || nativeMemberLoginMissing(s.SettingsNavigation) || s.Gate.Now == nil {
		return result, repository.ErrNativeAdminOwnerRenameStorage
	}
	var body []byte
	if method == http.MethodPost {
		if request.Body == nil {
			return result, repository.ErrNativeAdminOwnerRenameStorage
		}
		body, err = io.ReadAll(io.LimitReader(request.Body, maxLegacyFormSize+1))
		if err != nil || len(body) > maxLegacyFormSize {
			return result, errors.Join(repository.ErrNativeAdminOwnerRenameStorage, err)
		}
	}
	values, err := legacy.ParseRequestValues(request.URL.RawQuery, body, "utf-8")
	if err != nil {
		return result, err
	}
	if err := nativeAdminOwnerRenameInput(values, method); err != nil {
		return result, err
	}
	var cookie *string
	for _, value := range request.Cookies() {
		if value.Name != ASPNETSessionCookieName {
			continue
		}
		if cookie != nil {
			return result, repository.ErrNativeAdminOwnerRenameStorage
		}
		copy := value.Value
		cookie = &copy
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return result, err
	}
	defer session.LockRequest()()
	page, err := s.Pages.resolve(ctx, request, values, session, NativeMemberLayoutView)
	if err != nil {
		return result, err
	}
	result.SetCookies = slices.Clone(page.cookies)
	if emit {
		line, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return result, err
		}
		result.SetCookies = append(result.SetCookies, line)
	}
	if err := nativeMemberLoginCookies(result.SetCookies); err != nil {
		return result, err
	}
	publicContext, err := nativeAdminOwnerRenameContext(page.context)
	if err != nil {
		return result, err
	}
	view := frontend.AdminOwnerRenameView{PageContext: publicContext, CustomLayout: page.layout}
	result.Status, result.View = http.StatusForbidden, view
	deny := func(outcome frontend.AdminOwnerRenameOutcome, status int, message string) (frontend.AdminOwnerRenameResult, error) {
		result.Status = status
		result.View.Outcome = outcome
		result.View.Message = message
		result.View.Form = nil
		return result, nil
	}
	if page.access != NativeMemberLoginAllowed || page.envelope.Identity.Member == nil || page.user == nil {
		return deny(frontend.AdminOwnerRenameDenied, http.StatusForbidden, "\u8bf7\u5148\u767b\u5f55\u5e76\u4f7f\u7528\u771f\u5b9e\u7ba1\u7406\u8eab\u4efd\u3002")
	}
	member := page.envelope.Identity.Member
	identity := member.Record()
	if identity.UserID != page.user.UserID || identity.SiteID != page.user.SiteID || page.user.LockUser == 1 || identity.ManagerLevel.String() != page.user.ManagerLevel || identity.ManagerLevel.String() != "00" {
		return deny(frontend.AdminOwnerRenameDenied, http.StatusForbidden, "\u60a8\u6ca1\u6709\u6743\u9650\uff01")
	}
	if values.Form.Get("siteid") != nil && values.Form.Get("siteid").String() != page.context.SiteID {
		return deny(frontend.AdminOwnerRenameDenied, http.StatusForbidden, "\u63d0\u4ea4\u7f51\u7ad9\u4e0a\u4e0b\u6587\u65e0\u6548\u3002")
	}
	gatePost := method == http.MethodPost && values.Form.Get("needpassword") != nil
	csrfKey := nativeAdminOwnerRenameCSRF
	if gatePost {
		csrfKey = nativeAdminOwnerRenameGateCSRF
	}
	if method == http.MethodPost {
		token, _ := session.GetString(csrfKey)
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(values.Form.Get("csrf").String())) != 1 {
			return deny(frontend.AdminOwnerRenameDenied, http.StatusForbidden, "\u8868\u5355\u5df2\u5931\u6548\uff1b\u672a\u6267\u884c\u5199\u5165\u3002")
		}
	}
	password := legacy.TextFromString("")
	if gatePost {
		password, err = legacy.NativeMemberRequestValue(values, "needpassword", page.filter)
		if err != nil {
			return result, err
		}
	}
	gateInput := auth.NativeMemberPasswordGateInput{Identity: member.PasswordIdentity(), Submitted: password}
	if gateInput.Identity == nil {
		return result, repository.ErrNativeAdminOwnerRenameStorage
	}
	name := "GET" + gateInput.Identity.UserIDText.String()
	count := 0
	for _, cookie := range request.Cookies() {
		if cookie.Name == name {
			count++
			gateInput.Cookie = &auth.NativeMemberPasswordCookie{Name: cookie.Name, Value: legacy.TextFromString(cookie.Value)}
		}
	}
	if count > 1 {
		return deny(frontend.AdminOwnerRenameDenied, http.StatusForbidden, "\u7ba1\u7406\u5bc6\u7801 Cookie \u4e0d\u660e\u786e\u3002")
	}
	gate, err := s.Gate.Evaluate(gateInput)
	if err != nil {
		return result, err
	}
	if gatePost {
		if !session.SetString(csrfKey, "") {
			return result, repository.ErrNativeAdminOwnerRenameStorage
		}
	}
	if gate.Outcome == auth.NativeMemberPasswordRequired || gate.Outcome == auth.NativeMemberPasswordRejected {
		token, err := nativeAdminReadCSRF(&adminPageContext{session: session}, nativeAdminOwnerRenameGateCSRF)
		if err != nil {
			return result, err
		}
		result.Status = http.StatusOK
		result.View.Outcome = frontend.AdminOwnerRenamePasswordRequired
		if gate.Outcome == auth.NativeMemberPasswordRejected {
			result.Status = http.StatusForbidden
			result.View.Outcome = frontend.AdminOwnerRenamePasswordRejected
		}
		result.View.PasswordPrompt = &frontend.AdminOwnerRenamePasswordPrompt{CSRF: token, ClientIP: page.ip, ShowDisableHint: true}
		return result, nil
	}
	if gate.Outcome != auth.NativeMemberPasswordGranted && gate.Outcome != auth.NativeMemberPasswordBypassed {
		return deny(frontend.AdminOwnerRenameDenied, http.StatusForbidden, "\u8bf7\u5148\u767b\u5f55\u3002")
	}
	if write := gate.CookieWrite; write != nil {
		result.SetCookies = append(result.SetCookies, (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header())
	}
	if err := nativeMemberLoginCookies(result.SetCookies); err != nil {
		return result, err
	}
	version := page.envelope.Deployment.Version
	if version == "0" || version == "1" || page.context.SiteID != "1000" || gateInput.Identity.UserIDText.String() != page.context.SiteID || identity.UserID != 1000 || identity.SiteID != 1000 {
		return deny(frontend.AdminOwnerRenameScopeDenied, http.StatusForbidden, "\u8bf4\u660e\uff1a\u5355\u7528\u6237\u5efa\u7ad9\u7cfb\u7edf\u4e2d\u7684\u4e2a\u4eba\u7248\uff0cDIY\u7248\u624d\u53ef\u4ee5\u4fee\u6539\uff0c\u540c\u65f6\u53ea\u80fd\u4fee\u6539\u6b63\u8d85\u7ea7\u7ba1\u7406\u5458\u7684\u7528\u6237\u540d\uff01\u539f\u56e0\u7528\u6237\u540d\u5373\u662f\u4e8c\u7ea7\u57df\u540d\u57df\u540d\u4e2d\u6700\u524d\u9762\u7684\u90e8\u5206\uff0c\u4e0d\u80fd\u968f\u610f\u6539\u52a8\u3002")
	}
	returnURL, ready := s.SettingsNavigation.NativeAdminOwnerRenameSettingsURL(identity.SiteID)
	if !ready || !nativeAdminOwnerRenameReturn(returnURL, page.context.SiteID) {
		return deny(frontend.AdminOwnerRenamePending, http.StatusServiceUnavailable, "\u539f\u8bbe\u7f6e\u8fd4\u56de\u9875\u9762\u5c1a\u672a\u5b9e\u9645\u63a5\u5165\u3002")
	}
	result.View.ReturnURL = returnURL
	par0 := page.user.Username
	result.Status, result.View.Outcome = http.StatusOK, frontend.AdminOwnerRenameFormReady
	if method == http.MethodGet && values.Query.Get("action").String() == "gomod" {
		return deny(frontend.AdminOwnerRenameDenied, http.StatusForbidden, "\u8bf7\u4f7f\u7528\u539f\u4fdd\u5b58\u8868\u5355\u63d0\u4ea4\u3002")
	}
	if method == http.MethodPost && !gatePost {
		par0Text, err := legacy.NativeMemberRequestValue(values, "par0", page.filter)
		if err != nil {
			return result, err
		}
		par0 = par0Text.String()
		if !session.SetString(nativeAdminOwnerRenameCSRF, "") {
			return result, repository.ErrNativeAdminOwnerRenameStorage
		}
		receipt, writeErr := s.Storage.RenameNativeAdminOwner(ctx, repository.NativeAdminOwnerRenameInput{SiteID: identity.SiteID, UserID: identity.UserID, DeploymentVersion: version, Role: identity.ManagerLevel.String(), OldUsername: page.user.Username, NewUsername: par0})
		result.View.Receipt = &frontend.AdminOwnerRenameReceipt{Attempted: receipt.Attempted, Complete: receipt.Complete, ConfirmedCommands: receipt.ConfirmedCommands, UserMatched: receipt.UserMatched, CounterMatched: receipt.CounterMatched}
		if writeErr != nil || !receipt.Attempted || !receipt.Complete || receipt.ConfirmedCommands != 2 {
			if receipt.Attempted {
				return deny(frontend.AdminOwnerRenameReviewRequired, http.StatusConflict, "\u66f4\u65b0\u672a\u5168\u90e8\u786e\u8ba4\uff1b\u53ef\u80fd\u5df2\u6709\u90e8\u5206\u5199\u5165\uff0c\u8bf7\u6838\u5bf9\uff0c\u4e0d\u8981\u91cd\u590d\u63d0\u4ea4\u3002")
			}
			return deny(frontend.AdminOwnerRenamePending, http.StatusServiceUnavailable, "\u5f53\u524d\u66f4\u65b0\u4f9d\u8d56\u672a\u901a\u8fc7\u6821\u9a8c\uff1b\u672a\u6267\u884c\u5199\u5165\u3002")
		}
		result.View.Outcome = frontend.AdminOwnerRenameUpdated
	}
	token, err := nativeAdminReadCSRF(&adminPageContext{session: session}, nativeAdminOwnerRenameCSRF)
	if err != nil {
		return result, err
	}
	result.View.Form = &frontend.AdminOwnerRenameForm{Par0: par0, CSRF: token}
	return result, nil
}

var _ frontend.AdminOwnerRenamePageService = (*NativeAdminOwnerRenameService)(nil)
var _ frontend.AdminOwnerRenameSubmitService = (*NativeAdminOwnerRenameService)(nil)
