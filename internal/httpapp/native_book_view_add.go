package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const nativeBookViewAddCSRF = "NativeBookViewAdd:CSRF"
const nativeBookViewAddAttempt = "NativeBookViewAdd:Attempt"

type NativeBookViewAddPage struct {
	Policy      auth.NativeBookViewAddPolicy
	Identity    *auth.NativeMemberIdentity
	Access      NativeMemberLoginAccess
	Context     frontend.PageContext
	Filter      legacy.NativeMemberInputFilter
	Layout      *frontend.NativePageLayout
	Cookies     []string
	Message, IP string
	Visit       NativeMemberVisitFrame
	Extras      *repository.NativeBookViewAddActorExtras
}

type NativeBookViewAddPages struct {
	Native     NativeMemberPages
	Repository repository.NativeBookViewAddRepository
}
type nativeBookViewAddProfileCapture struct {
	repository repository.NativeBookViewAddRepository
	profile    *repository.NativeBookViewAddProfile
	calls      int
}

func (s *nativeBookViewAddProfileCapture) GetUserInfo(ctx context.Context, user, site int64, at time.Time) (*auth.UserInfo, error) {
	s.calls++
	if s.calls != 1 {
		return nil, auth.ErrNativeBookViewAddPending
	}
	profile, err := s.repository.ReadBookViewAddProfile(ctx, user, site, at)
	if err != nil {
		return nil, err
	}
	s.profile = &profile
	return profile.User, nil
}

func (s NativeBookViewAddPages) PrepareNativeBookViewAddPage(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (NativeBookViewAddPage, error) {
	pages := s.Native
	capture := &nativeBookViewAddProfileCapture{repository: s.Repository}
	pages.Profiles = capture
	page, err := pages.PrepareNativeBookViewAddPage(ctx, r, values, session)
	if err != nil {
		return page, err
	}
	if page.Policy.User != nil {
		if capture.profile == nil || capture.profile.User == nil {
			return page, auth.ErrNativeBookViewAddPending
		}
		original, current := capture.profile.User, page.Policy.User
		if original.SiteID != current.SiteID || original.UserID != current.UserID || original.Password != current.Password || original.SIDTimeOut != current.SIDTimeOut || original.ManagerLevel != current.ManagerLevel || original.Nickname != current.Nickname || original.IDName != current.IDName || original.SessionTimeout != current.SessionTimeout || original.Money != current.Money || original.Expr != current.Expr || !original.RegTime.Equal(current.RegTime) {
			return page, auth.ErrNativeBookViewAddPending
		}
		extras := capture.profile.Extras
		page.Extras = &extras
	}
	return page, nil
}

type NativeBookViewAddPageSource interface {
	PrepareNativeBookViewAddPage(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativeBookViewAddPage, error)
}

func (s NativeMemberPages) PrepareNativeBookViewAddPage(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (out NativeBookViewAddPage, err error) {
	p, err := s.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return out, err
	}
	out = NativeBookViewAddPage{Identity: p.envelope.Identity.Member, Access: p.access, Context: frontend.ClonePageContext(p.context), Filter: p.filter, Layout: p.layout, Cookies: slices.Clone(p.cookies), Message: p.message, IP: p.ip}
	out.Context.SID = "" // Native identity stays in the existing cookies.
	out.Policy = auth.NativeBookViewAddPolicy{Site: p.envelope.Site, Class: p.class, User: p.user, Now: p.envelope.RequestTime}
	anonymous, err := s.setting("KL_BBS_Anonymous_Open")
	if err != nil {
		return out, err
	}
	out.Policy.AnonymousOpen = anonymous.String()
	limit, err := s.setting("KL_CheckBBSCount")
	if err != nil {
		return out, err
	}
	out.Policy.DailyLimit = limit.String()
	if p.access == NativeMemberLoginAllowed {
		if s.Application == nil {
			return out, auth.ErrNativeBookViewAddPending
		}
		out.Visit, err = s.VisitFrame(ctx, r, values, session, p, legacy.TextFromString("发表新帖。"), legacy.TextFromString("发表主题"))
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

type NativeBookViewAddStore interface {
	ListBookViewAddClasses(context.Context, int64) ([]*auth.ClassInfo, error)
	OpenBookViewAddWrite(context.Context, repository.NativeBookViewAddWrite) (*repository.NativeBookViewAddOperation, error)
}

// Implementations must preserve PageWap's regex replacement and each of up to
// six notification INSERTs before Add. A nil provider is allowed only when the
// real regex finds no matches; it is not an identity/no-op replacement.
type NativeBookViewAddMentions interface {
	PreflightBookViewAddMentions(context.Context, NativeBookViewAddPage, string) error
	ReplaceBookViewAddMentions(context.Context, NativeBookViewAddPage, string) (string, error)
}

type NativeBookViewAddTasks interface {
	PreflightBookViewAddTask(context.Context, NativeBookViewAddPage, repository.NativeBookViewAddActorExtras) error
	CompleteBookViewAddTask(context.Context, NativeBookViewAddPage, repository.NativeBookViewAddActorExtras, int) (NativeBookViewAddTaskResult, error)
}

type NativeBookViewAddTaskResult struct {
	Returned, Ended bool
	Message         string
}

// The non-file branch still creates the original upload directory. This is an
// actual filesystem operation, not an upload capability or unused callback.
type NativeBookViewAddDirectory struct{ Root, BaseRoot string }

func (d NativeBookViewAddDirectory) Prepare(site int64, now time.Time) error {
	if site <= 0 || now.IsZero() || !filepath.IsAbs(d.Root) {
		return auth.ErrNativeBookViewAddPending
	}
	base := d.Root
	if d.BaseRoot != "" {
		if !filepath.IsAbs(d.BaseRoot) {
			return auth.ErrNativeBookViewAddPending
		}
		base = d.BaseRoot
	}
	root, err := filepath.EvalSymlinks(filepath.Clean(base))
	if err != nil {
		return err
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return errors.Join(auth.ErrNativeBookViewAddPending, err)
	}
	targetRoot := root
	if d.BaseRoot != "" {
		targetRoot = filepath.Clean(d.Root)
	}
	target := filepath.Join(targetRoot, strconv.FormatInt(site, 10), now.In(legacy.Shanghai()).Format("2006/01/02"))
	rel, err := filepath.Rel(root, target)
	if err != nil || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return auth.ErrNativeBookViewAddPending
	}
	// Reject pre-existing symlink/reparse ancestors instead of writing outside
	// the configured forum upload root. Parent selects this runtime root.
	parent := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		parent = filepath.Join(parent, part)
		info, err := os.Lstat(parent)
		if err == nil {
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return auth.ErrNativeBookViewAddPending
			}
			continue
		}
		if !os.IsNotExist(err) {
			return err
		}
		if err := os.Mkdir(parent, 0755); err != nil {
			return err
		}
	}
	return nil
}

type NativeBookViewAddService struct {
	Pages     NativeBookViewAddPageSource
	Store     NativeBookViewAddStore
	Sessions  *ASPNETSessionStore
	Cache     *auth.WAPCacheRuntime
	Visits    *NativeMemberVisitExecutor
	Directory NativeBookViewAddDirectory
	Mentions  NativeBookViewAddMentions
	Tasks     NativeBookViewAddTasks
	Matching  auth.WAPCultureSteps
	admitted  bool
}

var _ frontend.BookViewAddPageService = (*NativeBookViewAddService)(nil)
var _ frontend.BookViewAddSubmitService = (*NativeBookViewAddService)(nil)
var _ NativeBookViewAddPageSource = NativeMemberPages{}
var _ NativeBookViewAddPageSource = NativeBookViewAddPages{}
var _ NativeBookViewAddStore = repository.NativeBookViewAddRepository{}

// Native GET/POST composition uses the current real NativeMemberPages and
// selected qualified repository, never an old Book_add loader or HTTP loopback.
// This constructor performs dependency checks, not SQL/runtime acceptance.
func NewNativeBookViewAddService(pages NativeMemberPages, store repository.NativeBookViewAddRepository, sessions *ASPNETSessionStore, cache *auth.WAPCacheRuntime, visits *NativeMemberVisitExecutor, directory NativeBookViewAddDirectory, mentions NativeBookViewAddMentions, tasks NativeBookViewAddTasks) (*NativeBookViewAddService, error) {
	if pages.Application == nil || pages.Prelude == nil || pages.Settings == nil || nativeMemberLoginMissing(pages.Profiles) || nativeMemberLoginMissing(pages.Classes) || pages.Matching.IndexOf == nil || pages.Matching.StartsWith == nil || sessions == nil || cache == nil || visits == nil || visits.now == nil || nativeMemberLoginMissing(visits.count) || nativeMemberLoginMissing(visits.online) || !filepath.IsAbs(directory.Root) ||
		store.Pool.ReadDB == nil || store.Pool.CommandDB == nil || store.Pool.ReadDB == store.Pool.CommandDB || !database.LegacyCommandUsesMatchedRows(store.Pool.CommandDB) || store.Pool.Timeout <= 0 || store.Schema.UserDDL == "" || store.Schema.ClassDDL == "" || visits.binding.ServerUUID == "" || visits.binding.ServerUUID != store.Pool.Binding.ServerUUID || visits.binding.Schema != store.Pool.Binding.Schema || visits.binding.Actor != store.Pool.Binding.Actor {
		return nil, auth.ErrNativeBookViewAddPending
	}
	return &NativeBookViewAddService{Pages: NativeBookViewAddPages{Native: pages, Repository: store}, Store: store, Sessions: sessions, Cache: cache, Visits: visits, Directory: directory, Mentions: mentions, Tasks: tasks, Matching: pages.Matching, admitted: true}, nil
}

func RegisterNativeOrdinaryPostRoutes(engine *gin.Engine, service *NativeBookViewAddService) error {
	if service == nil || !service.admitted || nativeMemberLoginMissing(service.Pages) || nativeMemberLoginMissing(service.Store) || service.Sessions == nil || service.Cache == nil || service.Visits == nil || !filepath.IsAbs(service.Directory.Root) || service.Matching.IndexOf == nil {
		return auth.ErrNativeBookViewAddPending
	}
	page, err := frontend.NewBookViewAddFrontend(service)
	if err != nil {
		return err
	}
	return page.RegisterNativeRoutes(engine)
}

type nativeBookViewAddCacheGuards struct {
	ctx   context.Context
	cache *auth.WAPCacheRuntime
}

func (g nativeBookViewAddCacheGuards) DailyCount(site, user, limit, kind legacy.Text) (bool, error) {
	return auth.CheckWAPUserBBSCount(site, user, limit, kind, g.cache.ReplyGuardSteps(g.ctx))
}
func (g nativeBookViewAddCacheGuards) LockUser(site, user, class legacy.Text) (int64, error) {
	return auth.IsWAPLockUser(site, user, class, g.cache.ReplyGuardSteps(g.ctx))
}

type NativeBookViewAddError struct {
	Stage          string
	RetryForbidden bool
	Progress       repository.NativeBookViewAddWriteProgress
	Cause          error
}

func (e *NativeBookViewAddError) Error() string { return "native Book_View_add failed at " + e.Stage }
func (e *NativeBookViewAddError) Unwrap() error { return e.Cause }

func nativeBookViewAddToken(session *ASPNETSession) (string, error) {
	if token, ok := session.GetString(nativeBookViewAddCSRF); ok && len(token) == 64 {
		return token, nil
	}
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(bytes[:])
	if !session.SetString(nativeBookViewAddCSRF, token) {
		return "", auth.ErrNativeBookViewAddPending
	}
	return token, nil
}

func nativeBookViewAddRequest(r *http.Request) (values legacy.RequestValues, files []*multipart.FileHeader, cleanup func(), err error) {
	cleanup = func() {}
	if r == nil || r.URL == nil {
		return values, nil, cleanup, auth.ErrNativeBookViewAddInput
	}
	if r.Method == http.MethodGet {
		values, err = legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
		return values, nil, cleanup, err
	}
	if r.Method != http.MethodPost {
		return values, nil, cleanup, auth.ErrNativeBookViewAddInput
	}
	if r.Body == nil {
		return values, nil, cleanup, auth.ErrNativeBookViewAddInput
	}
	typeName, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return values, nil, cleanup, err
	}
	if typeName != "multipart/form-data" {
		if typeName != "application/x-www-form-urlencoded" {
			return values, nil, cleanup, auth.ErrNativeBookViewAddInput
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil || len(body) > maxLegacyFormSize {
			return values, nil, cleanup, errors.Join(auth.ErrNativeBookViewAddInput, err)
		}
		values, err = legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
		return values, nil, cleanup, err
	}
	if params["boundary"] == "" {
		return values, nil, cleanup, auth.ErrNativeBookViewAddInput
	}
	// Bounded parsing does not save a challenge file or execute an upload.
	r.Body = http.MaxBytesReader(nil, r.Body, 16<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		return values, nil, cleanup, err
	}
	cleanup = func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}
	values, err = legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		return values, nil, cleanup, err
	}
	for name, items := range r.MultipartForm.Value {
		for _, value := range items {
			values.Form = append(values.Form, legacy.Parameter{Name: legacy.TextFromString(name), Value: legacy.TextFromString(value)})
		}
	}
	for name, items := range r.MultipartForm.File {
		if name != "book_file" {
			return values, nil, cleanup, auth.ErrNativeBookViewAddInput
		}
		files = append(files, items...)
	}
	return values, files, cleanup, nil
}

func nativeBookViewAddScalar(values legacy.RequestValues) error {
	for groupIndex, group := range []legacy.Values{values.Query, values.Form} {
		seen := map[string]bool{}
		for _, field := range group {
			name := strings.ToLower(field.Name.String())
			if seen[name] || name == "userid" || name == "managerlvl" || name == "password" || groupIndex == 0 && (name == "needpw" || name == "secret" || name == "csrf" || name == "book_content") {
				return auth.ErrNativeBookViewAddInput
			}
			seen[name] = true
			if name == "sid" && field.Value.String() != "" {
				return auth.ErrNativeBookViewAddInput
			}
		}
	}
	// Query-first GetRequestValue must not shadow any POST control.
	for _, field := range values.Form {
		if values.Query.Get(field.Name.String()) != nil {
			return auth.ErrNativeBookViewAddInput
		}
	}
	return nil
}

func nativeBookViewAddOptions(value string, faces bool) []frontend.BookViewAddOption {
	if !strings.Contains(value, "_") {
		value = "_"
	}
	parts := strings.Split(value, "_")
	labels := strings.Split(parts[0], "|")
	actual := labels
	if faces {
		actual = strings.Split(parts[1], "|")
	}
	out := []frontend.BookViewAddOption{}
	seen := map[string]bool{}
	for i, label := range labels {
		if i >= len(actual) {
			break
		}
		if actual[i] == "" || label == "" || seen[actual[i]] {
			continue
		}
		seen[actual[i]] = true
		out = append(out, frontend.BookViewAddOption{Value: actual[i], Label: label})
	}
	return out
}

func nativeBookViewAddSelect(options []frontend.BookViewAddOption, value string) []frontend.BookViewAddOption {
	if value != "" && !slices.ContainsFunc(options, func(option frontend.BookViewAddOption) bool { return option.Value == value }) {
		return append(options, frontend.BookViewAddOption{Value: value, Label: value})
	}
	return options
}

func nativeBookViewAddPendingLink(key, label string) frontend.BookListLink {
	return frontend.BookListLink{Key: key, Label: label, PendingReason: "对应完整 native 写链尚未绑定"}
}

func nativeBookViewAddLinks(p NativeBookViewAddPage, page string) ([]frontend.BookListLink, []frontend.BookListLink) {
	q := url.Values{"siteid": {p.Context.SiteID}, "classid": {p.Context.ClassID}, "page": {page}}
	tools := []frontend.BookListLink{}
	for _, item := range []struct{ key, label string }{{"bet", "发表投注帖"}, {"gift", "发表派币帖"}, {"friends", "发表交友帖"}, {"vote", "发表投票帖"}, {"file", "发表文件帖"}, {"ubb", "查看UBB方法"}} {
		if item.key == "ubb" {
			if _, target, _, err := frontend.BookViewUBBLinks(p.Context.SiteID, p.Context.ClassID, page); err == nil {
				tools = append(tools, frontend.BookListLink{Key:item.key,Label:item.label,URL:target})
				continue
			}
		}
		tools = append(tools, nativeBookViewAddPendingLink(item.key, item.label))
	}
	return tools, []frontend.BookListLink{{Key: "list", Label: "返回列表", URL: frontend.BookListPath + "?" + q.Encode()}, {Key: "home", Label: "返回首页", URL: frontend.HomepagePath + "?" + url.Values{"siteid": {p.Context.SiteID}, "classid": {"0"}}.Encode()}}
}

func nativeBookViewAddMessage(code string, a auth.NativeBookViewAddAccess, p auth.NativeBookViewAddPolicy) string {
	switch code {
	case "PWERROR":
		return "密码错误，请重新录入我的密码！"
	case "ERROR_Secret":
		return "暗号错误，如果忘记联系站长索取！"
	case "NULL":
		return "标题最少" + strconv.FormatInt(a.TitleMin, 10) + "字，内容最少" + strconv.FormatInt(a.ContentMin, 10) + "字！"
	case "TITLEMAX":
		message := ""
		if a.TitleMaxEnabled {
			message += "标题最大" + strconv.FormatInt(a.TitleMax, 10) + "字。"
		}
		if a.ContentMaxEnabled {
			message += "内容最大" + strconv.FormatInt(a.ContentMax, 10) + "字。"
		}
		return message
	case "ERR_FORMAT":
		return "取到非法值:$$（请更换手机浏览器或重新编辑！"
	case "REPEAT":
		return "请不要发重复内容！"
	case "MAX":
		return "今天你已超过发帖限制：" + p.DailyLimit + "个帖子了，请明天再来！"
	case "SENDMONEY":
		return "悬赏值只能小于或等于当前余额：" + strconv.FormatInt(p.User.Money, 10)
	case "NOMONEY":
		return "当前余额不足以支付本版发帖费用。"
	case "LOCK":
		return "抱歉，您已经被加入黑名单，请注意发帖规则！"
	case "STYPE":
		return "请选择发帖类别！"
	case "LOGIN":
		return "请先登录后再发帖。"
	case "CLASS":
		return "栏目不存在。"
	case "MODULE":
		return "当前栏目对应非论坛模块。"
	case "CLOSED":
		return "此版已关闭发帖。"
	case "IDENTITY", "SPECIAL":
		return "当前用户级别不允许在本版发表此类帖子。"
	case "REGISTER_WAIT":
		return "注册后的等候时间尚未结束。"
	case "VIEWTYPE":
		return "请选择原八种查看条件。"
	}
	return "此分支尚未完成 native 准入。"
}

var nativeBookViewAddMentionPattern = regexp.MustCompile(`@([0-9a-zA-Z\x{4e00}-\x{9fa5}_-]+)`)
var nativeBookViewAddShowHTMLPattern = regexp.MustCompile(`(\[showhtml\])([\s\S]*?)(\[/showhtml\])`)

func nativeBookViewAddShowHTML(content string) string {
	if strings.Index(content, "[/showhtml]") <= 0 {
		return content
	}
	// Original iterates matches from the initial string, replacing the first
	// current match each time (not a normalized per-block transformation).
	for _, match := range nativeBookViewAddShowHTMLPattern.FindAllStringSubmatch(content, -1) {
		body := strings.NewReplacer("[", "\uff3b", "]", "\uff3d").Replace(match[2])
		body = strings.ReplaceAll(body, "［br］", "[br]")
		body = strings.ReplaceAll(body, "’", "'")
		current := nativeBookViewAddShowHTMLPattern.FindStringIndex(content)
		if current == nil {
			break
		}
		content = content[:current[0]] + "[showhtml]" + body + "[/showhtml]" + content[current[1]:]
	}
	return content + "[next]"
}

func (s *NativeBookViewAddService) LoadBookViewAddPage(ctx context.Context, r *http.Request) (frontend.BookViewAddResult, error) {
	return s.page(ctx, r, false)
}
func (s *NativeBookViewAddService) SubmitBookViewAddPage(ctx context.Context, r *http.Request) (frontend.BookViewAddResult, error) {
	return s.page(ctx, r, true)
}

func (s *NativeBookViewAddService) page(ctx context.Context, r *http.Request, submit bool) (result frontend.BookViewAddResult, err error) {
	progress := &NativeBookViewAddError{Stage: "dependencies"}
	var operation *repository.NativeBookViewAddOperation
	var attempt *nativeBookViewAddAttemptState
	var releaseSession func()
	defer func() {
		if releaseSession != nil {
			defer releaseSession()
		}
		if operation != nil {
			progress.Progress = operation.Progress()
			if closeErr := operation.Close(); closeErr != nil {
				err = errors.Join(err, closeErr)
			}
		}
		if err == nil {
			if validateErr := frontend.ValidateBookViewAddView(result.View); validateErr != nil {
				progress.Stage, err = "native presentation", validateErr
			}
		}
		if err == nil && attempt != nil {
			progress.Stage = "confirmed attempt disposition"
			err = nativeBookViewAddConfirmAttempt(attempt, progress.Progress, result)
		}
		if err != nil {
			progress.Cause = err
			err = progress
			result = frontend.BookViewAddResult{}
		}
	}()
	if s == nil || ctx == nil || r == nil || r.URL == nil || nativeMemberLoginMissing(s.Pages) || nativeMemberLoginMissing(s.Store) || s.Sessions == nil || s.Cache == nil || s.Visits == nil || s.Matching.IndexOf == nil || submit && r.Method != http.MethodPost || !submit && r.Method != http.MethodGet {
		return result, auth.ErrNativeBookViewAddPending
	}
	progress.Stage = "request"
	values, files, cleanup, err := nativeBookViewAddRequest(r)
	defer cleanup()
	if err != nil {
		return result, err
	}
	if err := nativeBookViewAddScalar(values); err != nil {
		return result, err
	}
	if submit && values.Form.Get("action").String() != "gomod" {
		return result, auth.ErrNativeBookViewAddInput
	}
	var cookieValue *string
	cookieCount := 0
	for _, cookie := range r.Cookies() {
		if cookie.Name == ASPNETSessionCookieName {
			cookieCount++
			value := cookie.Value
			cookieValue = &value
		}
	}
	if cookieCount > 1 {
		return result, auth.ErrNativeBookViewAddInput
	}
	session, emit, err := s.Sessions.Open(cookieValue)
	if err != nil {
		return result, err
	}
	releaseSession = session.LockRequest()
	progress.Stage = "native admission"
	p, err := s.Pages.PrepareNativeBookViewAddPage(ctx, r, values, session)
	if err != nil {
		return result, err
	}
	pageText := "1"
	if v, err := legacy.NativeMemberRequestValue(values, "page", p.Filter); err != nil {
		return result, err
	} else if len(v) != 0 {
		n, err := legacy.ParseCLRInt64ZhCN(v)
		if err != nil || n <= 0 {
			return result, auth.ErrNativeBookViewAddInput
		}
		pageText = strconv.FormatInt(n, 10)
	}
	tools, links := nativeBookViewAddLinks(p, pageText)
	result = frontend.BookViewAddResult{Status: 200, View: frontend.BookViewAddView{PageContext: p.Context, Outcome: frontend.BookViewAddForm, Tools: tools, ReturnLinks: links, CustomLayout: p.Layout}, SetCookies: slices.Clone(p.Cookies)}
	if emit {
		cookie, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return result, err
		}
		result.SetCookies = append(result.SetCookies, cookie)
	}
	if p.Access != NativeMemberLoginAllowed {
		result.Status, result.View.Outcome, result.View.Message = 403, frontend.BookViewAddDenied, p.Message
		if result.View.Message == "" {
			result.View.Message = "没有发帖权限。"
		}
		return result, nil
	}
	access, err := auth.NativeBookViewAddAccessFor(p.Policy)
	if err != nil {
		return result, err
	}
	if access.Code != "" {
		result.Status, result.View.Outcome, result.View.Message = 403, frontend.BookViewAddDenied, nativeBookViewAddMessage(access.Code, access, p.Policy)
		return result, nil
	}
	if p.Identity == nil || p.Policy.User == nil || p.Policy.User.UserID <= 0 {
		result.Status, result.View.Outcome, result.View.Message = 503, frontend.BookViewAddPending, "匿名发帖的原用户/奖励写链尚未绑定。"
		return result, nil
	}
	identity := p.Identity.Record()
	if identity.SiteID != p.Policy.Site.UserID || identity.UserID != p.Policy.User.UserID || identity.ManagerLevel.String() != p.Policy.User.ManagerLevel || identity.Password.String() != p.Policy.User.Password || identity.SIDTimeOut.String() != p.Policy.User.SIDTimeOut || p.Policy.User.LockUser == 1 {
		return result, auth.ErrNativeBookViewAddInput
	}
	token, err := nativeBookViewAddToken(session)
	if err != nil {
		return result, err
	}
	form := &frontend.BookViewAddFormData{ActionURL: frontend.BookViewAddPath, ClassID: p.Context.ClassID, Page: pageText, Reshow: "0", SendMoney: "0", ViewType: "0", ViewMoney: "0", Height: "0", ShowAdminReshow: access.Admin, NeedPassword: access.NeedPassword, NeedSecret: access.NeedSecret, UploadPendingReason: "原论坛附件配额/日志/缩图/水印/14 字段写入尚未共同绑定。", ImageUpload: nativeBookViewAddPendingLink("image", "先上传图片"), FriendsProfile: nativeBookViewAddPendingLink("profile", "修改交友资料")}
	form.HiddenFields = []frontend.NativeHiddenField{{Name: "action", Value: "gomod"}, {Name: "siteid", Value: p.Context.SiteID}, {Name: "page", Value: pageText}, {Name: "sid", Value: ""}, {Name: "csrf", Value: token}}
	form.FaceOptions, form.SubTypeOptions = nativeBookViewAddOptions(p.Policy.Class.BBSFace, true), nativeBookViewAddOptions(p.Policy.Class.BBSType, false)
	for i, label := range []string{"0_特殊帖↓", "1_登录可见", "2_手机可见", "3_回复可见", "4_金币可见需要", "5_经验可见需要", "6_付费" + p.Policy.Site.SiteMoneyName + "可见需要", "7_付费RMB可见需要"} {
		form.ViewTypeOptions = append(form.ViewTypeOptions, frontend.BookViewAddOption{Value: strconv.Itoa(i), Label: label})
	}
	if auth.NativeBookViewAddPart(p.Policy.Class.SmallImg, "|", 49) == "1" {
		classes, err := s.Store.ListBookViewAddClasses(ctx, p.Policy.Site.UserID)
		if err != nil {
			return result, err
		}
		form.ClassOptions = append(form.ClassOptions, frontend.BookViewAddOption{Value: p.Context.ClassID, Label: p.Policy.Class.Name})
		for _, class := range classes {
			if class == nil || class.UserID != p.Policy.Site.UserID || class.TypePath != "bbs/index.aspx" {
				return result, auth.ErrNativeBookViewAddPending
			}
			if class.ClassID != p.Policy.Class.ClassID {
				form.ClassOptions = append(form.ClassOptions, frontend.BookViewAddOption{Value: strconv.FormatInt(class.ClassID, 10), Label: class.Name})
			}
		}
	}
	// Empty slot 34 is an optional original override, not a display value.
	if fee := auth.NativeBookViewAddPart(p.Policy.Class.SmallImg, "|", 34); fee != "" {
		form.Notices = append(form.Notices, frontend.BookViewField{Key: "fee", Label: "普通发帖费用/奖励", Text: fee})
	}
	form.Notices = append(form.Notices, frontend.BookViewField{Key: "review", Label: "审核", Text: strconv.FormatInt(p.Policy.Site.IsCheck, 10)})
	result.View.Form = form
	if !submit {
		return result, nil
	}
	if subtle.ConstantTimeCompare([]byte(values.Form.Get("csrf").String()), []byte(token)) != 1 || values.Form.Get("siteid").String() != p.Context.SiteID || values.Form.Get("classid").String() != p.Context.ClassID {
		result.Status, result.View.Outcome, result.View.Message = 403, frontend.BookViewAddDenied, "提交上下文或 CSRF 已失效。"
		return result, nil
	}
	if attempt, ok := session.GetString(nativeBookViewAddAttempt); ok && attempt != "" {
		result.Status, result.View.Outcome, result.View.Message = 503, frontend.BookViewAddPending, "此前提交已进入独立写入前缀；核实实际结果前不得自动重放。"
		return result, nil
	}
	get := func(name string) (string, error) {
		v, err := legacy.NativeMemberRequestValue(values, name, p.Filter)
		return v.String(), err
	}
	input := auth.NativeBookViewAddInput{}
	for _, field := range []struct {
		name   string
		target *string
	}{{"book_title", &input.Title}, {"book_img", &input.Image}, {"face", &input.Face}, {"stype", &input.SubType}, {"reshow", &input.Reshow}, {"sendmoney", &input.SendMoney}, {"viewtype", &input.ViewType}, {"viewmoney", &input.ViewMoney}, {"swidth", &input.Width}} {
		v, err := get(field.name)
		if err != nil {
			return result, err
		}
		*field.target = v
	}
	htmlEditor := auth.NativeBookViewAddPart(p.Policy.Site.Version, "|", 66)
	if _, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(htmlEditor)); err != nil {
		htmlEditor = "1"
	}
	if htmlEditor == "1" {
		input.Content = auth.NativeBookViewAddFilterHTML(values.Form.Get("book_content").String())
	} else {
		input.Content, err = get("book_content")
		if err != nil {
			return result, err
		}
	}
	input.Password, err = legacy.NativeMemberRequestValue(values, "needpw", p.Filter)
	if err != nil {
		return result, err
	}
	input.Secret = values.Form.Get("secret").String()
	previous, _ := session.GetString("content")
	prepared, err := auth.PrepareNativeBookViewAdd(p.Policy, input, previous, nativeBookViewAddCacheGuards{ctx, s.Cache})
	if err != nil {
		return result, err
	}
	// Password/secret have no corresponding redisplay fields and are dropped.
	prepared.Input.Password, prepared.Input.Secret = nil, ""
	input.Password, input.Secret = nil, ""
	form.Title, form.Content, form.Face, form.SubType = prepared.Input.Title, prepared.Input.Content, prepared.Input.Face, prepared.Input.SubType
	form.Reshow, form.SendMoney, form.ViewType, form.ViewMoney, form.Width = prepared.Input.Reshow, prepared.Input.SendMoney, prepared.Input.ViewType, prepared.Input.ViewMoney, prepared.Input.Width
	if !slices.Contains([]string{"0", "1", "2", "3", "4", "5", "6", "7"}, form.ViewType) {
		if prepared.ViewType >= 0 && prepared.ViewType <= 7 {
			form.ViewType = strconv.FormatInt(prepared.ViewType, 10)
		} else {
			form.ViewType = "0"
		}
	}
	form.FaceOptions, form.SubTypeOptions = nativeBookViewAddSelect(form.FaceOptions, form.Face), nativeBookViewAddSelect(form.SubTypeOptions, form.SubType)
	if prepared.Code != "" {
		result.Status, result.View.Outcome, result.View.Message = 400, frontend.BookViewAddInvalid, nativeBookViewAddMessage(prepared.Code, prepared.Access, p.Policy)
		return result, nil
	}
	if len(files) != 0 {
		result.Status, result.View.Outcome, result.View.Message = 503, frontend.BookViewAddPending, form.UploadPendingReason
		return result, nil
	}
	progress.Stage = "continuation preflight"
	if !filepath.IsAbs(s.Directory.Root) {
		return result, auth.ErrNativeBookViewAddPending
	}
	if s.Visits.now == nil || nativeMemberLoginMissing(s.Visits.count) || nativeMemberLoginMissing(s.Visits.online) {
		return result, auth.ErrNativeBookViewAddPending
	}
	if p.Visit.Session != session || p.Visit.Application == nil || p.Visit.SiteID != p.Policy.Site.UserID || p.Visit.UserID != p.Policy.User.UserID || p.Visit.ClassID != p.Policy.Class.ClassID {
		return result, auth.ErrNativeBookViewAddPending
	}
	if p.Extras == nil {
		return result, auth.ErrNativeBookViewAddPending
	}
	extras := *p.Extras
	mentions := nativeBookViewAddMentionPattern.MatchString(prepared.Input.Content)
	if mentions {
		if nativeMemberLoginMissing(s.Mentions) {
			result.Status, result.View.Outcome, result.View.Message = 503, frontend.BookViewAddPending, "原 @ 用户解析/前置消息写入尚未绑定。"
			return result, nil
		}
		if err := s.Mentions.PreflightBookViewAddMentions(ctx, p, prepared.Input.Content); err != nil {
			return result, err
		}
	}
	taskDue := extras.ActionTime.In(legacy.Shanghai()).Format("2006-01-02") == p.Policy.Now.In(legacy.Shanghai()).Format("2006-01-02")
	if taskDue {
		if nativeMemberLoginMissing(s.Tasks) {
			result.Status, result.View.Outcome, result.View.Message = 503, frontend.BookViewAddPending, "当日任务计数/奖励/终止提示尚未绑定。"
			return result, nil
		}
		if err := s.Tasks.PreflightBookViewAddTask(ctx, p, extras); err != nil {
			return result, err
		}
	}
	if err := auth.FinishNativeBookViewAdd(p.Policy, &prepared, 0); err != nil {
		return result, err
	}
	write := repository.NativeBookViewAddWrite{Policy: p.Policy, Extras: extras, Prepared: prepared, Content: prepared.Input.Content, Image: prepared.Input.Image, IP: p.IP}
	operation, err = s.Store.OpenBookViewAddWrite(ctx, write)
	if err != nil {
		return result, err
	}
	// Consume this intent once, before the first independent mutation. Only a
	// fully returned chain can dispose it; uncertain prefixes remain blocked.
	attempt, err = nativeBookViewAddReserveAttempt(session, token, prepared.SessionTitle, prepared.SendMoney > 0)
	if err != nil {
		return result, err
	}
	progress.RetryForbidden = true
	progress.Stage = "original upload directory"
	if err := s.Directory.Prepare(p.Policy.Site.UserID, p.Policy.Now); err != nil {
		return result, err
	}
	if !session.SetString("content", prepared.SessionTitle) {
		return result, auth.ErrNativeBookViewAddPending
	}
	progress.Stage = "content/mention prefix"
	content := prepared.Input.Content
	if mentions {
		content, err = s.Mentions.ReplaceBookViewAddMentions(ctx, p, content)
		if err != nil {
			return result, err
		}
		if content == "" {
			return result, auth.ErrNativeBookViewAddPending
		}
	}
	content = nativeBookViewAddShowHTML(content)
	if err := operation.SetContentBeforeMain(content); err != nil {
		return result, err
	}
	progress.Stage = "main INSERT"
	id, err := operation.InsertMain(ctx)
	if err != nil {
		return result, err
	}
	progress.Stage = "snapshot count/reward UPDATE"
	if err := operation.UpdateReward(ctx); err != nil {
		return result, err
	}
	progress.Stage = "post/bounty bank logs"
	if err := operation.SaveBankLogs(ctx); err != nil {
		return result, err
	}
	progress.Stage = "complete PageWap Visit"
	showTitle, err := auth.ShowWAPTitleImage(legacy.TextFromString(prepared.StoredTitle), legacy.TextFromString("200"), legacy.TextFromString("bbs"), s.Matching.IndexOf, legacy.CLRLowerZhCN)
	if err != nil {
		return result, err
	}
	p.Visit.Action = legacy.TextFromString("发表新帖:<a href='bbs/book_view.aspx?siteid=" + p.Context.SiteID + "&amp;classid=" + p.Context.ClassID + "&amp;id=" + strconv.FormatInt(id, 10) + "'>" + showTitle.String() + "</a>")
	visit, err := s.Visits.ExecuteVisit(ctx, p.Visit)
	if err != nil {
		return result, err
	}
	if !visit.Returned {
		return result, ErrNativeMemberVisitUnconfirmed
	}
	progress.Stage = "original cache invalidation"
	if err := s.Cache.ClearText(auth.SIDCacheBBS, legacy.TextFromString("bbs"+p.Context.SiteID+p.Context.ClassID)); err != nil {
		return result, err
	}
	if err := s.Cache.ClearText(auth.SIDCacheTemp, legacy.TextFromString("bbsTotal"+p.Context.SiteID+p.Context.ClassID)); err != nil {
		return result, err
	}
	progress.Stage = "Action_user_doit(1)"
	task := NativeBookViewAddTaskResult{Returned: true}
	if taskDue {
		task, err = s.Tasks.CompleteBookViewAddTask(ctx, p, extras, 1)
		if err != nil {
			return result, err
		}
		if !task.Returned || task.Ended && task.Message == "" {
			return result, auth.ErrNativeBookViewAddPending
		}
	}
	message := "发表主题成功！"
	if p.Policy.Site.IsCheck == 1 {
		message += "审核后显示！"
	}
	if task.Ended {
		message = task.Message
	}
	details := []string{"获得" + p.Policy.Site.SiteMoneyName + ":" + strconv.FormatInt(prepared.BaseMoney, 10), "获得经验:" + strconv.FormatInt(prepared.BaseExpr, 10)}
	if prepared.MoneyPercent != 0 {
		details = append(details, "身份赠送"+p.Policy.Site.SiteMoneyName+":"+strconv.FormatInt(prepared.MoneyPercent, 10))
	}
	if prepared.ExprPercent != 0 {
		details = append(details, "身份赠送经验:"+strconv.FormatInt(prepared.ExprPercent, 10))
	}
	if prepared.SendMoney > 0 {
		details = append(details, "悬赏扣币:"+strconv.FormatInt(prepared.SendMoney, 10))
	}
	if task.Message != "" {
		details = append(details, task.Message)
	}
	result.View.Outcome, result.View.Form, result.View.Message = frontend.BookViewAddCreated, nil, message
	result.View.Receipt = &frontend.BookViewAddReceipt{PostID: strconv.FormatInt(id, 10), Message: message, Details: details, Continue: frontend.BookListLink{Key: "post", Label: "返回主题", URL: frontend.BookViewPath + "?" + url.Values{"siteid": {p.Context.SiteID}, "classid": {p.Context.ClassID}, "id": {strconv.FormatInt(id, 10)}}.Encode()}}
	// The deferred close/presentation/disposition path releases only this
	// confirmed attempt. Original Session["content"] stays for title REPEAT.
	return result, nil
}
