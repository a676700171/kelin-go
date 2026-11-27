package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

type NativeForumReplyStore interface {
	ReadReplyPost(context.Context, repository.NativeForumPostQuery) (*repository.NativeForumPostSnapshot, error)
	ReadReplyUserState(context.Context, int64, int64) (repository.NativeForumReplyUserState, error)
	ReadReplyTarget(context.Context, repository.NativeForumReplyQuery, int64) (*repository.NativeForumDetailReply, error)
	ReadReplyPage(context.Context, repository.NativeForumReplyQuery, int64, bool) (repository.NativeForumReplyPage, error)
	ReplyElapsed(context.Context, int64, int64, string) (int64, error)
	ReplyCountToday(context.Context, int64, int64) (int64, error)
	HasReplyToday(context.Context, int64, int64, int64) (bool, error)
	ReplyLock(context.Context, int64, int64, int64) (int64, error)
	ReplyMention(context.Context, int64, string, bool) (string, string, error)
	InsertReply(context.Context, *auth.WAPBBSReplyModel) (repository.NativeForumReplyReceipt, error)
	UpdateReplyPost(context.Context, int64, int64, int64, int64, *time.Time) (repository.NativeForumReplyReceipt, error)
	InsertReplyMessage(context.Context, repository.NativeForumReplyMessage) (repository.NativeForumReplyReceipt, error)
	UpdateReplyUser(context.Context, int64, int64, int64, int64, int64) (repository.NativeForumReplyReceipt, error)
	ReplyBankLog(context.Context, int64, int64, int64, string, string, string, string) (repository.NativeForumReplyReceipt, error)
	ReplyActionProgress(context.Context, int64, int64) (repository.NativeForumReplyReceipt, error)
	ReplyCompletedActions(context.Context, int64, int64) (int64, error)
	ReplyActionReward(context.Context, int64, int64, int64, int64) (repository.NativeForumReplyReceipt, error)
	ReplyStorageReady() bool
}

type NativeForumReplyService struct {
	Public       NativeForumPublicService
	Storage      NativeForumReplyStore
	Content      NativeForumDetailContentLoader
	Cache        *NativeForumReplyCache
	Now          func() (time.Time, error)
	Random       func() (*legacy.FrameworkRandom, error)
	PasswordGate auth.NativeMemberPasswordGate
	// These capabilities only become true after real native routes/resources
	// have been installed in THIS Application, not when a URL passes validation.
	ProfileReady    bool
	AttachmentReady bool
	Presentation    NativeForumReplyPresentation
	RoutesInstalled bool
}

type NativeForumReplyPresentation interface {
	Author(context.Context, *auth.UserInfo, string, string, string, time.Time) (frontend.BookViewAuthor, error)
	Chrome(context.Context, *http.Request, frontend.PageContext, NativeMemberChromePlan) (*frontend.BookListFragment, *frontend.BookListFragment, *frontend.BookListFragment, *frontend.BookListFragment, error)
}

type NativeForumReplyError struct {
	Stage                                 string
	Common                                *NativeForumPublicError
	Receipts                              []repository.NativeForumReplyReceipt
	Visits                                []NativeMemberVisitResult
	SessionContentWritten, RetryForbidden bool
	Cause                                 error
}

func (e *NativeForumReplyError) Error() string { return "native original reply failed at " + e.Stage }
func (e *NativeForumReplyError) Unwrap() error { return e.Cause }

var _ frontend.BookRepliesPageService = NativeForumReplyService{}
var _ frontend.BookRepliesSubmitService = NativeForumReplyService{}
var _ frontend.BookViewSubmitService = NativeForumReplyService{}
var _ NativeForumReplyStore = repository.NativeForumReplyRepository{}

type nativeReplyPage struct {
	page                                                               nativeMemberResolvedPage
	values                                                             legacy.RequestValues
	session                                                            *ASPNETSession
	cookies                                                            []string
	query                                                              repository.NativeForumReplyQuery
	post                                                               repository.NativeForumDetailPost
	backURL, detailURL, filterText, replyText, replyIDText, toUserText string
	waitText, dailyText                                                string
	floor, replyID, toUser                                             int64
	policy                                                             auth.NativeForumReplyPolicy
	progress                                                           *NativeForumReplyError
	flash                                                              *nativeReplyFlash
	passwordState                                                      frontend.BookRepliesPasswordState
}

func nativeReplySingle(values legacy.Values, key string) (legacy.Text, error) {
	count := 0
	for _, p := range values {
		if p.Name != nil && strings.EqualFold(p.Name.String(), key) {
			count++
		}
	}
	if count > 1 {
		return nil, auth.ErrNativeForumReply
	}
	value := values.Get(key)
	if value == nil {
		value = legacy.Text{}
	}
	return value, nil
}

func nativeReplyBody(r *http.Request) ([]byte, error) {
	if r.Method == http.MethodGet {
		return nil, nil
	}
	if r.Method != http.MethodPost || r.Body == nil {
		return nil, auth.ErrNativeForumReply
	}
	media, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/x-www-form-urlencoded" {
		return nil, auth.ErrNativeForumReply
	}
	if charset := strings.ToLower(params["charset"]); charset != "" && charset != "utf-8" {
		return nil, auth.ErrNativeForumReply
	}
	const maximum = 4 << 20
	body, err := io.ReadAll(io.LimitReader(r.Body, maximum+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maximum {
		return nil, auth.ErrNativeForumReply
	}
	return body, nil
}

func (s NativeForumReplyService) prepare(ctx context.Context, r *http.Request, path string) (p nativeReplyPage, cleanup func(), err error) {
	cleanup = func() {}
	p.progress = &NativeForumReplyError{Stage: "common admission"}
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != path || s.Public.Sessions == nil || s.Public.Visits == nil || nativeMemberLoginMissing(s.Storage) || !s.Storage.ReplyStorageReady() {
		return p, cleanup, auth.ErrNativeForumReply
	}
	body, err := nativeReplyBody(r)
	if err != nil {
		return p, cleanup, err
	}
	p.values, err = legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return p, cleanup, err
	}
	// Canonical forms never contain duplicate controls or a query/form identity
	// disagreement. Raw secret remains a Form-only string, like latest add.
	for _, key := range []string{"action", "siteid", "classid", "id", "sid", "csrf", "lpage", "reply", "replyid", "touserid", "content", "face", "sendmsg", "sendmsg2", "secret", "needpassword"} {
		f, e := nativeReplySingle(p.values.Form, key)
		if e != nil {
			return p, cleanup, e
		}
		q, e := nativeReplySingle(p.values.Query, key)
		if e != nil {
			return p, cleanup, e
		}
		if len(f) > 0 && len(q) > 0 && !slices.Equal(f, q) {
			return p, cleanup, auth.ErrNativeForumReply
		}
	}
	var cookieValue *string
	if cookie, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookieValue = &cookie.Value
	} else if !errors.Is(e, http.ErrNoCookie) {
		return p, cleanup, e
	}
	session, emit, e := s.Public.Sessions.Open(cookieValue)
	if e != nil {
		return p, cleanup, e
	}
	p.session = session
	cleanup = session.LockRequest()
	p.page, err = s.Public.Pages.resolve(ctx, r, p.values, session, NativeMemberLayoutView)
	p.progress.Common = nativeForumError("reply common admission", err, p.page)
	p.progress.RetryForbidden = p.progress.Common.RetryForbidden
	if err != nil {
		return p, cleanup, err
	}
	p.cookies = slices.Clone(p.page.cookies)
	if emit {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return p, cleanup, e
		}
		p.cookies = append(p.cookies, header)
	}
	if err := nativeMemberLoginCookies(p.cookies); err != nil {
		return p, cleanup, err
	}
	return p, cleanup, nil
}

func (p *nativeReplyPage) read(key string) (legacy.Text, error) {
	return legacy.NativeMemberRequestValue(p.values, key, p.page.filter)
}

func (s NativeForumReplyService) identify(ctx context.Context, r *http.Request, p *nativeReplyPage) error {
	p.progress.Stage = "reply scoped target admission"
	if p.page.envelope.Site == nil {
		return auth.ErrNativeForumReply
	}
	site := p.page.envelope.Site.SiteID
	class, err := strconv.ParseInt(p.page.context.ClassID, 10, 64)
	if err != nil || class <= 0 {
		return auth.ErrNativeForumReply
	}
	id, err := p.read("id")
	if err != nil {
		return err
	}
	post, err := legacy.ParseCLRInt64ZhCN(id)
	if err != nil || post <= 0 {
		return auth.ErrNativeForumReply
	}
	p.query = repository.NativeForumReplyQuery{SiteID: site, ClassID: class, PostID: post, Page: 1, Size: 10, Descending: true}
	lpage, err := p.read("lpage")
	if err != nil {
		return err
	}
	back, err := nativeForumDetailBack(r, p.page, class, nativeForumNumber(lpage, 1, math.MaxInt32))
	if err != nil {
		return err
	}
	if r.Method == http.MethodPost {
		token, e := nativeReplySingle(p.values.Form, "csrf")
		if e != nil || len(token) != 64 {
			return auth.ErrNativeForumReply
		}
		bound, ok := p.session.GetString("NativeForumReply:Context:" + token.String())
		if !ok {
			return auth.ErrNativeForumReply
		}
		back, e = ParseNativeForumReturnContext(bound, site)
		if e != nil {
			return e
		}
		if lpage.String() != strconv.FormatInt(back.Page, 10) {
			return auth.ErrNativeForumReply
		}
	}
	back.SID = ""
	p.backURL, err = back.URL()
	if err != nil {
		return err
	}
	// lpage is recovered from the actual typed list query, not a hidden guess.
	detail := url.Values{"siteid": {p.page.context.SiteID}, "classid": {p.page.context.ClassID}, "id": {strconv.FormatInt(post, 10)}, "lpage": {strconv.FormatInt(back.Page, 10)}, "return": {p.backURL}}
	p.detailURL = frontend.BookViewPath + "?" + detail.Encode()
	snapshot, err := s.Storage.ReadReplyPost(ctx, repository.NativeForumPostQuery{SiteID: site, ClassID: class, PostID: post})
	if err != nil {
		return err
	}
	if snapshot == nil {
		return nil
	}
	p.post = snapshot.Post
	if p.post.SiteID != site || p.post.ClassID != class || p.post.ID != post || p.page.class == nil || p.page.class.UserID != site || p.page.class.ClassID != class {
		return auth.ErrNativeForumReply
	}
	if s.Public.Authority == nil {
		return auth.ErrNativeForumReply
	}
	// Authority checks are shared with the native forum, not a new role policy.
	claims, err := s.Public.Authority.Active(nativeReplyHost(r.Host), site, p.page.envelope.RequestTime)
	if err != nil || !claims.HasFeature("bbs") {
		return auth.ErrNativeForumReply
	}
	path := strings.ToLower(p.page.class.TypePath)
	if path != "bbs/index.aspx" && path != "bbs/index.html" && path != "bbs/book_list.html" {
		return auth.ErrNativeForumReply
	}
	role := "02"
	if p.page.user != nil {
		role = p.page.user.ManagerLevel
	}
	p.policy, err = auth.NativeForumReplyPolicyFrom(*p.page.envelope.Site, *p.page.class, nativeForumDetailUserText(p.page), role)
	if err != nil {
		return err
	}
	if err := s.bindSecretPolicy(p, role); err != nil {
		return err
	}
	for _, item := range []struct {
		key    string
		target *string
		number *int64
	}{{"reply", &p.replyText, &p.floor}, {"replyid", &p.replyIDText, &p.replyID}, {"touserid", &p.toUserText, &p.toUser}} {
		value, e := p.read(item.key)
		if e != nil {
			return e
		}
		text, e := auth.NativeForumReplyNumeric(value.String(), "0")
		if e != nil {
			return e
		}
		number, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(text))
		if e != nil {
			return e
		}
		if item.key != "reply" && number < 0 {
			return auth.ErrNativeForumReply
		}
		*item.target = strconv.FormatInt(number, 10)
		*item.number = number
	}
	return s.verifyDirectedTarget(ctx, p)
}

func (s NativeForumReplyService) bindSecretPolicy(p *nativeReplyPage, role string) error {
	// Exact latest IsCheckManagerLvl overload, with its intentionally empty admin.
	secretRole, err := auth.IsWAPCheckManagerLevel(legacy.TextFromString("|00|01|03|04|"), legacy.Text{}, auth.WAPInputManagerSteps{UserID: func() (legacy.Text, error) { return legacy.TextFromString(nativeForumDetailUserText(p.page)), nil }, User: func() (any, error) { return p.page.user, nil }, ManagerLevel: func(any) (legacy.Text, error) { return legacy.TextFromString(role), nil }, IndexOf: s.Public.Pages.Matching.IndexOf})
	if err != nil {
		return err
	}
	p.policy.NeedSecret = p.page.class.TopicID != "" && p.page.class.TopicID != "0" && secretRole
	return nil
}

func (s NativeForumReplyService) verifyDirectedTarget(ctx context.Context, p *nativeReplyPage) error {
	if p.replyID < 0 || p.toUser < 0 {
		return auth.ErrNativeForumReply
	}
	if p.floor < 0 {
		return errors.Join(auth.ErrNativeForumReply, errors.New("native original signed quote floor display seam is not installed"))
	}
	if p.floor != 0 && p.replyID != 0 {
		target, err := s.Storage.ReadReplyTarget(ctx, p.query, p.replyID)
		if err != nil {
			return err
		}
		if target == nil || target.SiteID != p.query.SiteID || target.ClassID.Int64 != p.query.ClassID || target.PostID != p.query.PostID || target.AuthorID.Int64 < 0 {
			return auth.ErrNativeForumReply
		}
		// A directed notification can only address this verified reply's actor.
		if p.toUser != target.AuthorID.Int64 {
			return auth.ErrNativeForumReply
		}
		if target.AuthorID.Int64 == 0 {
			return errors.Join(auth.ErrNativeForumReply, errors.New("native original anonymous quote profile display seam is not installed"))
		}
	} else if p.replyID != 0 || p.toUser != 0 {
		return auth.ErrNativeForumReply
	}
	return nil
}

func nativeReplyHost(host string) string {
	// Keep the same Authority host normalization used by native forum pages.
	return licensing.HostDomain(host)
}

func nativeReplyTokenKey(p nativeReplyPage) string {
	hash := sha256.Sum256([]byte(p.backURL))
	return "NativeForumReply:CSRF:" + p.page.context.SiteID + ":" + p.page.context.ClassID + ":" + strconv.FormatInt(p.query.PostID, 10) + ":" + nativeForumDetailUserText(p.page) + ":" + hex.EncodeToString(hash[:]) + ":floor=" + strconv.FormatInt(p.floor, 10) + ":reply=" + strconv.FormatInt(p.replyID, 10) + ":actor=" + strconv.FormatInt(p.toUser, 10)
}
func nativeReplyToken(p nativeReplyPage, create bool) (string, error) {
	if p.session == nil {
		return "", auth.ErrNativeForumReply
	}
	key := nativeReplyTokenKey(p)
	if pending, _ := p.session.GetString(key + ":pending"); pending != "" {
		return "", auth.ErrNativeForumReply
	}
	value, _ := p.session.GetString(key)
	if value != "" || !create {
		return value, nil
	}
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	value = hex.EncodeToString(bytes)
	if !p.session.SetString(key, value) || !p.session.SetString("NativeForumReply:Context:"+value, p.backURL) {
		return "", auth.ErrNativeForumReply
	}
	return value, nil
}
func nativeReplyCheckToken(p nativeReplyPage) error {
	identity := p.page.envelope.Identity
	if p.page.user == nil {
		if identity.Outcome != auth.NativeMemberIdentityAnonymous || identity.Member != nil {
			return auth.ErrNativeForumReply
		}
	} else {
		if identity.Outcome != auth.NativeMemberIdentityConfirmed || identity.Member == nil {
			return auth.ErrNativeForumReply
		}
		record := identity.Member.Record()
		if record.SiteID != p.query.SiteID || record.UserID != p.page.user.UserID {
			return auth.ErrNativeForumReply
		}
	}
	expected, err := nativeReplyToken(p, false)
	if err != nil {
		return err
	}
	supplied, err := nativeReplySingle(p.values.Form, "csrf")
	if err != nil {
		return err
	}
	if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(supplied.String())) != 1 {
		return auth.ErrNativeForumReply
	}
	if sid, err := nativeReplySingle(p.values.Form, "sid"); err != nil || sid.String() != p.page.context.SID || p.page.user != nil && len(sid) == 0 || p.page.user == nil && len(sid) != 0 {
		return auth.ErrNativeForumReply
	}
	return nil
}

func (p *nativeReplyPage) receipt(value repository.NativeForumReplyReceipt, err error) error {
	p.progress.Receipts = append(p.progress.Receipts, value)
	p.progress.Stage = value.Stage
	p.progress.RetryForbidden = p.progress.RetryForbidden || value.Attempted
	if err != nil || !value.Confirmed {
		return errors.Join(auth.ErrNativeForumReply, err)
	}
	return nil
}

func (s NativeForumReplyService) visit(ctx context.Context, r *http.Request, p *nativeReplyPage, action string) error {
	frame, err := s.Public.Pages.VisitFrame(ctx, r, p.values, p.session, p.page, legacy.TextFromString(action), legacy.TextFromString(p.post.Title.String))
	if err != nil {
		return err
	}
	p.progress.Stage = "reply Visit"
	value, err := s.Public.Visits.ExecuteVisit(ctx, frame)
	p.progress.Visits = append(p.progress.Visits, value)
	p.progress.RetryForbidden = p.progress.RetryForbidden || value.RetryForbidden
	if err != nil || !nativeMemberVisitReturned(value, false) {
		return errors.Join(ErrNativeMemberVisitUnconfirmed, err)
	}
	return nil
}

func nativeReplyFail(p nativeReplyPage, err error) error {
	if p.progress == nil {
		return err
	}
	p.progress.Cause = err
	return p.progress
}
