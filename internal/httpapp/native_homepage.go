package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var ErrNativeHomepagePending = errors.New("native homepage operation is not migrated")

type NativeHomepageChildren interface {
	GetWAPChildList(context.Context, int64, int64) ([]*auth.WAPClassModel, error)
}

// The provider shares the account admission and session, but reads the actual
// selected class tree. It never invokes PageWap, BLL or a legacy HTTP endpoint.
type NativeHomepageService struct {
	Pages               NativeMemberPages
	Children            NativeHomepageChildren
	Style               NativeHomepageStyleReader
	WML                 NativeHomepageWMLReader
	ForumEnabled        bool
	ForumSummary        *NativeHomepageForumProvider
	ModuleTargets       NativeHomepageModuleTargetSource
	LinkIndexRegistered func() bool
	Visits              *NativeMemberVisitExecutor
	Sessions            *ASPNETSessionStore
	HTTPStart           string
}

type NativeHomepageError struct {
	Stage          string
	Visit          *NativeMemberVisitResult
	Common         *NativeMemberCommonResult
	RetryForbidden bool
	Cause          error
}

func (e *NativeHomepageError) Error() string { return "native homepage failed at " + e.Stage }
func (e *NativeHomepageError) Unwrap() error { return e.Cause }

var _ frontend.HomepagePageService = NativeHomepageService{}

func (s NativeHomepageService) LoadHomepagePage(ctx context.Context, r *http.Request) (result frontend.HomepageResult, err error) {
	progress := &NativeHomepageError{Stage: "request"}
	defer func() {
		if err != nil {
			progress.Cause = err
			err, result = progress, frontend.HomepageResult{}
		}
	}()
	if ctx == nil || r == nil || r.URL == nil || (r.URL.Path != "/" && r.URL.Path != frontend.HomepagePath) ||
		(r.Method != http.MethodGet && r.Method != http.MethodPost) || r.Host == "" ||
		strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") || s.Sessions == nil || s.Visits == nil ||
		nativeMemberLoginMissing(s.Children) || !nativeMyFileResourcePrefix(s.HTTPStart) {
		return result, ErrNativeMemberPageSource
	}
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil || len(body) > maxLegacyFormSize {
			return result, errors.Join(err, ErrNativeMemberPageSource)
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return result, err
	}
	var sessionValue *string
	if cookie, cookieErr := r.Cookie(ASPNETSessionCookieName); cookieErr == nil {
		sessionValue = &cookie.Value
	}
	session, emitCookie, err := s.Sessions.Open(sessionValue)
	if err != nil {
		return result, err
	}
	defer session.LockRequest()()
	progress.Stage = "common admission"
	// Homepage uses list/index HTML, not the member account view template.
	page, err := s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutListTip)
	common := page.effects
	common.Receipts, common.Diagnostics = slices.Clone(common.Receipts), slices.Clone(common.Diagnostics)
	progress.Common, progress.RetryForbidden = &common, common.RetryForbidden
	for _, receipt := range common.Receipts {
		progress.RetryForbidden = progress.RetryForbidden || receipt.Attempted
	}
	if err != nil {
		return result, err
	}
	result.SetCookies = slices.Clone(page.cookies)
	if emitCookie {
		cookie, cookieErr := ASPNETSessionCookieHeader(session.ID())
		if cookieErr != nil {
			return result, cookieErr
		}
		result.SetCookies = append(result.SetCookies, cookie)
	}
	if err := nativeMemberLoginCookies(result.SetCookies); err != nil {
		return result, err
	}
	if page.access == NativeMemberLoginDenied {
		result.Status = http.StatusForbidden
		denied := page.context
		denied.SID, denied.ClassID = "", ""
		result.View = frontend.HomepageView{PageContext: denied, Outcome: frontend.HomepageDenied, Message: page.message}
		return result, frontend.ValidateHomepageView(result.View)
	}
	siteID, classID := page.envelope.Site.SiteID, int64(0)
	classID, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.context.ClassID))
	if err != nil {
		return result, err
	}
	class := page.class
	if classID == 0 {
		site := page.envelope.Site
		class = &auth.ClassInfo{UserID: siteID, Name: site.SiteName, Position: site.SitePosition, SiteImg: site.SiteImg,
			Introduce: site.SiteUpTip, DownTip: site.SiteDownTip, RowRemark: site.SiteRowRemark, SiteList: site.SiteListFlag}
	}
	if class == nil || class.UserID != siteID || class.ClassID != classID {
		return result, ErrNativeMemberPageSource
	}
	progress.Stage = "selected child tree"
	rows, err := s.Children.GetWAPChildList(ctx, siteID, classID)
	if err != nil {
		return result, err
	}
	output, err := legacy.NativeMemberRequestValue(values, "output", page.filter)
	if err != nil {
		return result, err
	}
	if output.String() == "json" {
		data, encodeErr := auth.SerializeWAPReferenceClassListJSON(auth.WAPClassListFromRows(rows))
		if encodeErr != nil {
			return result, encodeErr
		}
		result.Status, result.JSON = http.StatusOK, json.RawMessage(data.String())
		return result, frontend.ValidateHomepageJSON(result.JSON)
	}
	if rows == nil && classID != 0 && !nativeHomepageContainerPath(class.TypePath) {
		progress.Stage = "module target"
		internal, external, targetErr := s.moduleTarget(class.TypePath, page.context)
		if targetErr != nil {
			return result, targetErr
		}
		result.Status, result.RedirectURL, result.ExternalRedirectURL = http.StatusFound, internal, external
		return result, nil
	}
	progress.Stage = "selected stylesheet definition"
	style := page.style
	if s.Pages.Styles == nil {
		style, err = s.style(ctx, page)
		if err != nil {
			return result, err
		}
		page.context.Stylesheets = append(slices.Clone(page.context.Stylesheets), style.Stylesheets...)
	}
	classCopy := *class
	progress.Stage = "site introduction getwml expansion"
	classCopy.Introduce, err = s.expandWML(ctx, page, classCopy.Introduce, map[int64]bool{}, 0)
	if err != nil {
		return result, err
	}
	progress.Stage = "site footer getwml expansion"
	classCopy.DownTip, err = s.expandWML(ctx, page, classCopy.DownTip, map[int64]bool{}, 0)
	if err != nil {
		return result, err
	}
	rows = slices.Clone(rows)
	progress.Stage = "child row remark getwml expansion"
	for i, row := range rows {
		if row == nil {
			return result, ErrNativeMemberPageSource
		}
		copy := *row
		remark, expandErr := s.expandWML(ctx, page, row.RowRemark.String(), map[int64]bool{}, 0)
		if expandErr != nil {
			return result, expandErr
		}
		copy.RowRemark = legacy.TextFromString(remark)
		rows[i] = &copy
	}
	progress.Stage = "complete display definition"
	var originalSources []string
	content, err := s.contentContextSources(ctx, page, classCopy, rows, &originalSources)
	if err != nil {
		return result, err
	}
	progress.Stage = "selected content partner placement"
	partnerInContent, err := nativeHomepagePartnerInContent(page, originalSources)
	if err != nil {
		return result, err
	}
	var inlineCSS strings.Builder
	if s.Pages.Styles == nil {
		for _, css := range style.InlineCSS {
			inlineCSS.WriteString("<style>" + css + "</style>")
		}
	}
	content.Template = inlineCSS.String() + content.Template
	progress.Stage = "homepage index WEB shell"
	layout, err := s.indexLayout(ctx, page, classID)
	if err != nil {
		return result, err
	}
	result.Status, result.View = http.StatusOK, frontend.HomepageView{PageContext: page.context,
		Outcome: frontend.HomepageReady, Title: nativeHomepageLanguage(class.Name, page.context.Lang), Content: content, CustomLayout: layout, PartnerInContent: partnerInContent}
	progress.Stage = "homepage complete display preflight"
	if err := frontend.ValidateHomepageView(result.View); err != nil {
		return result, err
	}
	result.View.Content = frontend.CloneHomepageContent(result.View.Content)
	progress.Stage = "homepage Visit frame"
	frame, err := s.Pages.VisitFrame(ctx, r, values, session, page, legacy.TextFromString("view"), legacy.TextFromString(class.Name))
	if err != nil {
		return result, err
	}
	progress.Stage = "homepage Visit"
	visit, err := s.Visits.ExecuteVisit(ctx, frame)
	progress.Visit = &visit
	progress.RetryForbidden = progress.RetryForbidden || visit.RetryForbidden
	for _, receipt := range visit.Receipts {
		progress.RetryForbidden = progress.RetryForbidden || receipt.Attempted
	}
	if err != nil {
		return result, err
	}
	if !nativeMemberVisitReturned(visit, false) {
		return result, ErrNativeMemberVisitUnconfirmed
	}
	return result, nil
}

func nativeHomepageContainerPath(path string) bool {
	switch strings.ToLower(strings.TrimSpace(path)) {
	case "", "null/index.asp", "null/index.aspx", "null/index.html", "wapindex.html", "/wapindex.html":
		return true
	}
	return false
}

func nativeHomepageModuleTarget(path string, page frontend.PageContext) (internal, external string, err error) {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(strings.ToLower(path), "http") {
		path = strings.NewReplacer("[sid]", page.SID, "[siteid]", page.SiteID, "[classid]", page.ClassID, "&amp;", "&").Replace(path)
		u, parseErr := url.Parse(path)
		if parseErr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
			strings.ContainsAny(path, "\r\n\x00\\") || strings.Contains(strings.ToLower(path), ".aspx") {
			return "", "", fmt.Errorf("%w: configured outbound module", ErrNativeHomepagePending)
		}
		return "", u.String(), nil
	}
	path = "/" + strings.TrimPrefix(path, "/")
	// Only routes registered by this complete candidate may become active.
	switch strings.ToLower(path) {
	case frontend.HomepagePath, frontend.LoginPath, frontend.GeneralLoginPath, frontend.MyFilePath, frontend.LogoutPath:
		path += "?" + url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}, "sid": {page.SID}}.Encode()
		if _, err := frontend.NativePageURL(path); err != nil {
			return "", "", err
		}
		return path, "", nil
	default:
		return "", "", fmt.Errorf("%w: module %s requires its real HTML provider", ErrNativeHomepagePending, path)
	}
}

func (s NativeHomepageService) moduleTarget(path string, page frontend.PageContext) (string, string, error) {
	// The latest WapIndex transfer passes site and column, not the current
	// session identity. Never advertise a module absent from this engine.
	if strings.EqualFold(strings.TrimSpace(path), "link/index.aspx") && s.LinkIndexRegistered != nil && s.LinkIndexRegistered() {
		target := NativeWAPLinkIndexPath + "?" + url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}}.Encode()
		return target, "", nil
	}
	if _, owned := nativeHomepageModulePath(path); owned && s.ModuleTargets != nil {
		target, err := s.ModuleTargets.ResolveNativeHomepageModuleTarget(context.Background(), path, page)
		return target, "", err
	}
	normalized := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(path), "/"))
	if s.ForumEnabled && (normalized == "bbs/index.aspx" || normalized == "bbs/book_list.aspx" || normalized == "bbs/book_list.html") {
		target := frontend.BookListPath + "?" + url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}, "sid": {page.SID}}.Encode()
		return target, "", nil
	}
	return nativeHomepageModuleTarget(path, page)
}

func nativeHomepageLanguage(value, lang string) string {
	parts := strings.Split(value, "|")
	index, err := strconv.Atoi(lang)
	if err == nil && index >= 0 && index < len(parts) {
		return parts[index]
	}
	return parts[0]
}

func (s NativeHomepageService) indexLayout(ctx context.Context, page nativeMemberResolvedPage, classID int64) (*frontend.NativePageLayout, error) {
	open, err := s.Pages.setting("KL_Open_Web")
	if err != nil || open.String() != "1" || (page.display.Ver.String() != "3" && page.display.Ver.String() != "4") {
		return nil, err
	}
	// The original index WEB template is root-only and selects the list fields.
	if classID != 0 {
		return nil, nil
	}
	model, err := s.Pages.Templates.GetWAPWebTemplate(ctx, page.envelope.Site.SiteID, 0)
	if err != nil || model == nil {
		return nil, err
	}
	if model.SiteID != page.envelope.Site.SiteID || model.ClassID != 0 {
		return nil, ErrNativeMemberPageSource
	}
	body, config := model.HTML3List, model.Config3List
	if page.display.Ver.String() == "4" {
		body, config = model.HTML4List, model.Config4List
	}
	if body == nil {
		return nil, ErrNativeMemberPageSource
	}
	if body.String() == "" || body.String() == "<P>&nbsp;</P>" {
		return nil, nil
	}
	if config == nil {
		return nil, ErrNativeMemberPageSource
	}
	return MigrateNativeMemberLayout(config.String(), body.String())
}
