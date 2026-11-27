package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

var ErrNativeForumPublicPending = errors.New("native forum public operation is not migrated")

type NativeForumPublicStore interface {
	Query(context.Context, repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error)
	UpdateAuthorCount(context.Context, int64, int64, int64) (repository.NativeMemberCommonEffectsReceipt, error)
}
type NativeForumPublicService struct {
	Pages            NativeMemberPages
	Sessions         *ASPNETSessionStore
	Visits           *NativeMemberVisitExecutor
	Storage          NativeForumPublicStore
	Authority        *licensing.Authority
	DetailEnabled    bool
	ReplyRoutesReady func() bool
	PostTargets      NativeForumPostTargetSource
}
type NativeForumPublicError struct {
	Stage          string
	Common         *NativeMemberCommonResult
	Visit          *NativeMemberVisitResult
	AuthorCount    *NativeMemberCommonReceipt
	RetryForbidden bool
	Cause          error
}

func (e *NativeForumPublicError) Error() string {
	return "native forum public page failed at " + e.Stage
}
func (e *NativeForumPublicError) Unwrap() error { return e.Cause }

var _ frontend.SearchPageService = NativeForumPublicService{}
var _ frontend.BookListPageService = NativeForumPublicService{}
var _ NativeForumPublicStore = repository.NativeForumPublicRepository{}

func (s NativeForumPublicService) prepare(ctx context.Context, r *http.Request, path string, outcome NativeMemberLayoutOutcome) (nativeMemberResolvedPage, legacy.RequestValues, *ASPNETSession, []string, func(), error) {
	var page nativeMemberResolvedPage
	var values legacy.RequestValues
	cleanup := func() {}
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != path || r.Method != http.MethodGet || s.Sessions == nil || s.Visits == nil || nativeMemberLoginMissing(s.Storage) {
		return page, values, nil, nil, cleanup, ErrNativeMemberPageSource
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		return page, values, nil, nil, cleanup, err
	}
	var sessionValue *string
	if cookie, err := r.Cookie(ASPNETSessionCookieName); err == nil {
		sessionValue = &cookie.Value
	} else if !errors.Is(err, http.ErrNoCookie) {
		return page, values, nil, nil, cleanup, err
	}
	session, emit, err := s.Sessions.Open(sessionValue)
	if err != nil {
		return page, values, nil, nil, cleanup, err
	}
	cleanup = session.LockRequest()
	page, err = s.Pages.resolve(ctx, r, values, session, outcome)
	if err != nil {
		return page, values, session, nil, cleanup, err
	}
	cookies := slices.Clone(page.cookies)
	if emit {
		cookie, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return page, values, session, nil, cleanup, err
		}
		cookies = append(cookies, cookie)
	}
	if err := nativeMemberLoginCookies(cookies); err != nil {
		return page, values, session, nil, cleanup, err
	}
	return page, values, session, cookies, cleanup, nil
}
func nativeForumError(stage string, cause error, page nativeMemberResolvedPage) *NativeForumPublicError {
	common := page.effects
	common.Receipts = slices.Clone(common.Receipts)
	common.Diagnostics = slices.Clone(common.Diagnostics)
	common.MoneyName = slices.Clone(common.MoneyName)
	return &NativeForumPublicError{Stage: stage, Cause: cause, Common: &common, RetryForbidden: common.RetryForbidden}
}

func (s NativeForumPublicService) LoadSearchPage(ctx context.Context, r *http.Request) (frontend.SearchResult, error) {
	page, _, _, cookies, cleanup, err := s.prepare(ctx, r, frontend.SearchPath, NativeMemberLayoutView)
	defer cleanup()
	if err != nil {
		return frontend.SearchResult{}, nativeForumError("search common admission", err, page)
	}
	view := frontend.SearchView{PageContext: page.context, Outcome: frontend.SearchForm, CustomLayout: page.layout}
	status := http.StatusOK
	if page.access == NativeMemberLoginDenied {
		view.Outcome, view.Message, status = frontend.SearchDenied, page.message, http.StatusForbidden
	}
	if err := frontend.ValidateSearchView(view); err != nil {
		return frontend.SearchResult{}, nativeForumError("search display", err, page)
	}
	// Book_Search's source Page_Load is empty. Do not invent a second Visit here.
	return frontend.SearchResult{Status: status, View: view, SetCookies: cookies}, nil
}

func nativeForumNumber(value legacy.Text, fallback, max int64) int64 {
	n, err := legacy.ParseCLRInt64ZhCN(value)
	if err != nil || n < 1 {
		return fallback
	}
	if n > max {
		return max
	}
	return n
}

func nativeForumClassClosed(class *auth.ClassInfo, virtualRoot bool) (bool, bool) {
	if class == nil {
		return false, virtualRoot
	}
	fields := strings.Split(class.SmallImg, "|")
	return len(fields) > 0 && fields[0] == "1", true
}

func nativeForumSize(size int64) int64 {
	if size < 1 {
		return 10
	}
	return min(size, 100)
}
func nativeForumSearchKey(value legacy.Text) (legacy.Text, error) {
	decoded, err := legacy.URLDecode([]byte(value.String()), "utf-8")
	if err != nil {
		return nil, err
	}
	decoded = slices.Clone(decoded[:min(len(decoded), 50)])
	for _, replacement := range [][2]string{{"[", "\uff3b"}, {"]", "\uff3d"}, {"%", "\uff05"}, {"_", "\u2014\u2014"}} {
		decoded = decoded.Replace(replacement[0], replacement[1])
	}
	return decoded, nil
}
func (s NativeForumPublicService) query(values legacy.RequestValues, page nativeMemberResolvedPage) (repository.NativeForumPublicQuery, string, error) {
	read := func(name string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(values, name, page.filter)
	}
	action, err := read("action")
	if err != nil {
		return repository.NativeForumPublicQuery{}, "", err
	}
	mode := action.String()
	if mode != "" && mode != "class" && mode != "search" && mode != "new" {
		return repository.NativeForumPublicQuery{}, "", ErrNativeForumPublicPending
	}
	stype, err := read("stype")
	if err != nil {
		return repository.NativeForumPublicQuery{}, "", err
	}
	if mode != "new" && len(stype) != 0 {
		return repository.NativeForumPublicQuery{}, "", ErrNativeForumPublicPending
	}
	classID, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.context.ClassID))
	if err != nil {
		return repository.NativeForumPublicQuery{}, "", err
	}
	size := page.envelope.Site.MaxPerPageDefault
	if mode != "search" && mode != "new" && page.class != nil && page.class.IsModel != 0 {
		size = page.class.IsModel
	}
	pageText, err := read("page")
	if err != nil {
		return repository.NativeForumPublicQuery{}, "", err
	}
	totalText, err := read("getTotal")
	if err != nil {
		return repository.NativeForumPublicQuery{}, "", err
	}
	query := repository.NativeForumPublicQuery{SiteID: page.envelope.Site.SiteID, ClassID: classID, Size: nativeForumSize(size), Search: mode == "search", Latest: mode == "new"}
	if query.Latest {
		if len(stype) != 0 {
			if _, err := legacy.ParseCLRInt64ZhCN(stype); err != nil {
				return query, "", err
			}
			query.SubType = stype.String()
		}
		parsedSize, err := legacy.ParseCLRInt32(legacy.TextFromString(strconv.FormatInt(size, 10)))
		if err != nil {
			return query, "", err
		}
		query.Size = int64(parsedSize)
		query.Page = 1
		if len(pageText) != 0 {
			n, err := legacy.ParseCLRInt32(pageText)
			if err != nil {
				return query, "", err
			}
			query.Page = int64(n)
		}
		if len(totalText) != 0 {
			n, err := legacy.ParseCLRInt64ZhCN(totalText)
			if err != nil {
				return query, "", err
			}
			query.LatestTotal = &n
		}
		if classID == 0 {
			return query, "\u6240\u6709\u6700\u65b0\u5e16\u5b50", nil
		}
		if page.class == nil {
			return query, "", ErrNativeMemberPageSource
		}
		return query, page.class.Name + ".\u6700\u65b0\u5e16\u5b50", nil
	}
	totalHint, err := legacy.ParseCLRInt64ZhCN(totalText)
	if err != nil || totalHint < 1 || totalHint > 1000000 {
		totalHint = 0
	}
	query.Page = nativeForumNumber(pageText, 1, 1000)
	query.TotalHint = totalHint
	className := page.envelope.Site.SiteName
	if page.class != nil {
		className = page.class.Name
	}
	if !query.Search {
		return query, className, nil
	}
	typ, err := read("type")
	if err != nil {
		return query, "", err
	}
	query.Type = typ.String()
	if !slices.Contains([]string{"title", "content", "author", "days", "pub"}, query.Type) {
		query.Type = ""
	}
	key, err := read("key")
	if err != nil {
		return query, "", err
	}
	key, err = nativeForumSearchKey(key)
	if err != nil {
		return query, "", err
	}
	query.Key = key.String()
	className = "\u67e5\u8be2\u5185\u5bb9:" + query.Key
	if classID != 0 {
		className = page.class.Name + ":" + query.Key
	}
	if len(key.Trim()) != 0 && (query.Type == "days" || query.Type == "pub") {
		numeric, err := legacy.CLRIsNumericZhCN(key)
		if err != nil {
			return query, "", err
		}
		if numeric {
			n, err := legacy.ParseCLRInt64ZhCN(key)
			if err != nil {
				return query, "", err
			}
			query.NumericKey = &n
		} else if query.Type == "pub" {
			query.NoMatch = true
		} else {
			zero := int64(0)
			query.NumericKey = &zero
			query.Key = "0"
		}
	}
	return query, className, nil
}

func nativeForumLink(path string, context frontend.PageContext, params url.Values, includeSID bool) string {
	if params == nil {
		params = url.Values{}
	}
	params.Set("siteid", context.SiteID)
	params.Set("classid", context.ClassID)
	if includeSID {
		params.Set("sid", context.SID)
	}
	return path + "?" + params.Encode()
}

// Rebuild the login continuation only from the normalized native search state.
// The login reader decodes backurl a second time, so encode this inner URL once
// before placing it in the outer login query.
func nativeForumSearchLoginRedirect(query repository.NativeForumPublicQuery, submittedKey string) (string, error) {
	if !query.Search || query.SiteID <= 0 || query.ClassID < 0 {
		return "", ErrNativeForumNavigation
	}
	siteID, classID := strconv.FormatInt(query.SiteID, 10), strconv.FormatInt(query.ClassID, 10)
	search := url.Values{
		"siteid": {siteID}, "classid": {classID}, "action": {"search"},
		"type": {query.Type}, "key": {submittedKey},
	}
	if query.Page > 1 {
		search.Set("page", strconv.FormatInt(query.Page, 10))
	}
	if query.TotalHint > 0 {
		search.Set("getTotal", strconv.FormatInt(query.TotalHint, 10))
	}
	target, err := frontend.NativePageURL(frontend.BookListPath + "?" + search.Encode())
	if err != nil {
		return "", err
	}
	redirect := frontend.LoginPath + "?" + url.Values{
		"siteid": {siteID}, "classid": {classID}, "backurl": {url.QueryEscape(target)},
	}.Encode()
	return frontend.NativePageURL(redirect)
}

func nativeForumPending(key, label string) frontend.BookListLink {
	return frontend.BookListLink{Key: key, Label: label, PendingReason: "\u8be5\u529f\u80fd\u6b63\u5728\u8fc1\u79fb\u4e3a Go"}
}

func nativeForumBindReplyTarget(post repository.NativeForumPublicPost, back NativeForumReturnContext, view *frontend.BookListPost) error {
	if post.ID <= 0 || post.ClassID <= 0 || post.SiteID != back.SiteID {
		return ErrNativeForumNavigation
	}
	if _, err := back.URL(); err != nil {
		return err
	}
	params := url.Values{
		"action": {"class"}, "siteid": {strconv.FormatInt(back.SiteID, 10)},
		"classid": {strconv.FormatInt(post.ClassID, 10)}, "id": {strconv.FormatInt(post.ID, 10)},
		"getTotal": {strconv.FormatInt(post.Replies, 10)}, "lpage": {strconv.FormatInt(back.Page, 10)},
	}
	if back.SID != "" {
		params.Set("sid", back.SID)
	}
	view.Replies.URL, view.Replies.PendingReason = frontend.BookRepliesPath+"?"+params.Encode(), ""
	return nil
}

func nativeForumPost(post repository.NativeForumPublicPost, sequence, hots int64, pinned bool) frontend.BookListPost {
	id := strconv.FormatInt(post.ID, 10)
	view := frontend.BookListPost{ID: id, Sequence: strconv.FormatInt(sequence, 10), Date: post.Date, Views: strconv.FormatInt(post.Views, 10), AuthorPlain: true,
		Title: nativeForumPending("post-"+id, post.Title), Author: frontend.BookListLink{Key: "author-" + id, Label: post.Author}, Replies: nativeForumPending("replies-"+id, strconv.FormatInt(post.Replies, 10))}
	if pinned {
		if post.Top == 1 {
			view.Tags = append(view.Tags, frontend.BookTagPinned)
		} else if post.Top == 2 {
			view.Tags = append(view.Tags, frontend.BookTagGlobal)
		}
	}
	if post.Views >= hots {
		view.Tags = append(view.Tags, frontend.BookTagHot)
	}
	if post.Topic != 0 {
		view.Tags = append(view.Tags, frontend.BookTagTopic)
	}
	if post.Good == 1 {
		view.Tags = append(view.Tags, frontend.BookTagGood)
	}
	if post.Lock == 1 {
		view.Tags = append(view.Tags, frontend.BookTagLocked)
	} else if post.Lock == 2 {
		view.Tags = append(view.Tags, frontend.BookTagEnded)
	}
	if post.Bounty > 0 {
		view.Tags = append(view.Tags, frontend.BookTagBounty)
	}
	if post.Vote > 0 {
		view.Tags = append(view.Tags, frontend.BookTagVote)
	}
	if post.Down == 1 {
		view.Tags = append(view.Tags, frontend.BookTagAttachment)
	} else if post.Down == 2 {
		view.Tags = append(view.Tags, frontend.BookTagSunk)
	}
	if post.Gift > 0 {
		view.Tags = append(view.Tags, frontend.BookTagGift)
	}
	return view
}
func (s NativeForumPublicService) LoadBookListPage(ctx context.Context, r *http.Request) (result frontend.BookListResult, err error) {
	page, values, session, cookies, cleanup, err := s.prepare(ctx, r, frontend.BookListPath, NativeMemberLayoutListTip)
	defer cleanup()
	progress := nativeForumError("list common admission", err, page)
	defer func() {
		if err != nil {
			progress.Cause = err
			result = frontend.BookListResult{}
			err = progress
		}
	}()
	if err != nil {
		return result, err
	}
	denied := func(message string) (frontend.BookListResult, error) {
		view := frontend.BookListView{PageContext: page.context, Outcome: frontend.BookListDenied, Message: message}
		return frontend.BookListResult{Status: http.StatusForbidden, View: view, SetCookies: cookies}, frontend.ValidateBookListView(view)
	}
	if page.access == NativeMemberLoginDenied {
		return denied(page.message)
	}
	query, className, err := s.query(values, page)
	if err != nil {
		return result, err
	}
	if query.Search {
		login, err := s.Pages.setting("KL_search_need_login")
		if err != nil {
			return result, err
		}
		if (login.String() == "1" || legacy.WAPSiteDefault(legacy.TextFromString(page.envelope.Site.Version), 60).String() == "1") && page.user == nil {
			redirect, err := nativeForumSearchLoginRedirect(query, values.Query.Get("key").String())
			if err != nil {
				return result, err
			}
			return frontend.BookListResult{Status: http.StatusFound, RedirectURL: redirect, SetCookies: cookies}, nil
		}
		full, err := s.Pages.setting("KL_FULLSEARCH_bbs")
		if err != nil {
			return result, err
		}
		if full.String() == "1" && query.Type == "title" && strings.TrimSpace(query.Key) != "" {
			return result, fmt.Errorf("%w: native full-text title provider", ErrNativeForumPublicPending)
		}
	} else {
		if query.ClassID == 0 && !query.Latest {
			return denied("\u65e0\u6b64\u680f\u76eeID")
		}
		if query.ClassID != 0 {
			if page.class == nil || page.class.ClassID != query.ClassID {
				return result, ErrNativeMemberPageSource
			}
			if !query.Latest {
				path := strings.ToLower(page.class.TypePath)
				if path != "bbs/index.aspx" && path != "bbs/index.html" && path != "bbs/book_list.html" {
					return frontend.BookListResult{Status: http.StatusFound, RedirectURL: nativeForumLink(frontend.HomepagePath, page.context, nil, false), SetCookies: cookies}, nil
				}
			}
			if closed, known := nativeForumClassClosed(page.class, query.ClassID == 0); !known {
				return result, ErrNativeMemberPageSource
			} else if closed && !page.filter.Manager01 {
				return denied("\u6b64\u680f\u76ee\u5df2\u5173\u95ed\uff01")
			}
		}
		if s.Authority == nil {
			return result, fmt.Errorf("%w: native forum feature authority", ErrNativeForumPublicPending)
		}
		claims, err := s.Authority.Active(licensing.HostDomain(r.Host), query.SiteID, page.envelope.RequestTime)
		if err != nil || !claims.HasFeature("bbs") {
			return denied("\u5f53\u524d\u7ad9\u70b9\u672a\u5f00\u901a\u8bba\u575b\u529f\u80fd\u3002")
		}
	}
	progress.Stage = "forum query"
	list, err := s.Storage.Query(ctx, query)
	if err != nil {
		return result, err
	}
	view := frontend.BookListView{PageContext: page.context, Outcome: frontend.BookListReady, State: frontend.BookListRecords, ClassName: className, CustomLayout: page.layout, Action: "class"}
	if query.Search {
		view.Action = "search"
		view.ModeLinks = []frontend.BookListLink{{Key: "return-search", Label: "\u8fd4\u56de\u641c\u7d22", URL: nativeForumLink(frontend.SearchPath, page.context, nil, false)}}
	} else if query.Latest {
		view.Action = "new"
	} else {
		postLink, err := nativeForumPostEntry(ctx, s.PostTargets, page.context, strconv.FormatInt(list.Page, 10))
		if err != nil {
			return result, err
		}
		view.TopToolbar = []frontend.BookListLink{postLink, nativeForumPending("moderation", "\u7248\u52a1"), nativeForumPending("good", "\u7cbe\u534e"), nativeForumPending("topic", "\u4e13\u9898"), nativeForumPending("rank", "\u6392\u884c")}
		view.BottomToolbar = []frontend.BookListLink{{Key: "search", Label: "\u641c\u7d22", URL: nativeForumLink(frontend.SearchPath, page.context, nil, true)}, nativeForumPending("today", "\u4eca\u65e5"), nativeForumPending("log", "\u65e5\u5fd7"), nativeForumPending("online", "\u5728\u7ebf"), nativeForumPending("prison", "\u76d1\u72f1")}
	}
	hots := int64(5000)
	text := legacy.WAPSiteDefault(legacy.TextFromString(page.envelope.Site.Version), 41)
	if n, parseErr := legacy.ParseCLRInt64ZhCN(text); parseErr == nil {
		hots = n
	}
	back := NativeForumReturnContext{SiteID: query.SiteID, ClassID: query.ClassID, Page: list.Page, TotalHint: list.Total, Action: view.Action, SearchType: query.Type, SearchKey: query.Key, SID: page.context.SID, SubType: query.SubType}
	repliesReady := s.ReplyRoutesReady != nil && s.ReplyRoutesReady()
	bindTargets := func(post repository.NativeForumPublicPost, item *frontend.BookListPost) error {
		if s.DetailEnabled {
			if err := nativeForumBindPostTarget(post, back, item); err != nil {
				return err
			}
		}
		if repliesReady {
			return nativeForumBindReplyTarget(post, back, item)
		}
		return nil
	}
	for n, post := range list.Pinned {
		item := nativeForumPost(post, int64(n+1), hots, true)
		if err := bindTargets(post, &item); err != nil {
			return result, err
		}
		view.Pinned = append(view.Pinned, item)
	}
	for n, post := range list.Posts {
		item := nativeForumPost(post, max(0, list.Page-1)*list.Size+int64(n+1), hots, false)
		if err := bindTargets(post, &item); err != nil {
			return result, err
		}
		view.Posts = append(view.Posts, item)
	}
	if len(view.Posts) == 0 {
		view.State, view.EmptyMessage = frontend.BookListEmpty, "\u6682\u65e0\u8bb0\u5f55"
	}
	view.PageSummary = fmt.Sprintf("\u7b2c %d/%d \u9875\uff0c\u5171 %d \u6761", list.Page, list.Pages, list.Total)
	params := url.Values{"action": {view.Action}, "getTotal": {strconv.FormatInt(list.Total, 10)}}
	if query.Search {
		params.Set("key", query.Key)
		params.Set("type", query.Type)
	}
	if query.Latest && query.SubType != "" {
		params.Set("stype", query.SubType)
	}
	if list.Pages > 1 {
		view.PageJump = &frontend.BookListFragment{Template: `<form action="/bbs/book_list.html" method="get"><input type="hidden" name="siteid" value="{{.Context.SiteID}}"><input type="hidden" name="classid" value="{{.Context.ClassID}}"><input type="hidden" name="sid" value="{{.Context.SID}}"><input type="hidden" name="action" value="{{index .Values "action"}}"><input type="hidden" name="type" value="{{index .Values "type"}}"><input type="hidden" name="key" value="{{index .Values "key"}}"><input type="hidden" name="stype" value="{{index .Values "stype"}}"><input type="hidden" name="getTotal" value="{{index .Values "total"}}"><input type="text" name="page" value="{{index .Values "page"}}"><button class="kl-native-button" type="submit">Go</button></form>`, Values: map[string]string{"action": view.Action, "type": query.Type, "key": query.Key, "stype": query.SubType, "total": strconv.FormatInt(list.Total, 10), "page": strconv.FormatInt(list.Page, 10)}}
	}
	addPage := func(key, label string, n int64) {
		copy := url.Values{}
		for k, v := range params {
			copy[k] = slices.Clone(v)
		}
		copy.Set("page", strconv.FormatInt(n, 10))
		view.PageLinks = append(view.PageLinks, frontend.BookListLink{Key: key, Label: label, URL: nativeForumLink(frontend.BookListPath, page.context, copy, true)})
	}
	if list.Page > 1 {
		addPage("first", "\u9996\u9875", 1)
		addPage("previous", "\u4e0a\u9875", list.Page-1)
	}
	if list.Page < list.Pages {
		addPage("next", "\u4e0b\u9875", list.Page+1)
		lastPage := list.Pages
		if !query.Latest {
			lastPage = min(lastPage, 1000)
		}
		addPage("last", "\u672b\u9875", lastPage)
	}
	parent := "0"
	if page.class != nil {
		parent = strconv.FormatInt(page.class.ParentID, 10)
	}
	view.ReturnLinks = []frontend.BookListLink{{Key: "parent", Label: "\u8fd4\u56de\u4e0a\u7ea7", URL: frontend.HomepagePath + "?" + url.Values{"siteid": {page.context.SiteID}, "classid": {parent}}.Encode()}, {Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: frontend.HomepagePath + "?" + url.Values{"siteid": {page.context.SiteID}}.Encode()}}
	if err := frontend.ValidateBookListView(view); err != nil {
		return result, err
	}
	if query.Search && query.Type == "pub" && query.NumericKey != nil && list.Page == 1 {
		progress.Stage = "forum author count"
		receipt, err := s.Storage.UpdateAuthorCount(ctx, query.SiteID, *query.NumericKey, list.Total)
		progress.AuthorCount = &receipt
		progress.RetryForbidden = progress.RetryForbidden || receipt.Attempted
		if err != nil || !receipt.Confirmed {
			return result, errors.Join(repository.ErrNativeForumPublic, err)
		}
	}
	action := legacy.TextFromString("\u6d4f\u89c8:<a href=\"" + r.URL.RequestURI() + "\">" + className + "</a>")
	if query.Search {
		action = legacy.TextFromString("\u5728\u8bba\u575b\u67e5\u8be2\u5173\u952e\u5b57:" + query.Key)
	} else if query.Latest {
		action = legacy.TextFromString("\u6d4f\u89c8\u6700\u65b0:<a href=\"" + r.URL.RequestURI() + "\">" + className + "</a>")
	}
	frame, err := s.Pages.VisitFrame(ctx, r, values, session, page, action, legacy.TextFromString(className))
	if err != nil {
		return result, err
	}
	progress.Stage = "forum Visit"
	visit, err := s.Visits.ExecuteVisit(ctx, frame)
	progress.Visit = &visit
	progress.RetryForbidden = progress.RetryForbidden || visit.RetryForbidden
	if err != nil {
		return result, err
	}
	if !nativeMemberVisitReturned(visit, false) {
		return result, ErrNativeMemberVisitUnconfirmed
	}
	return frontend.BookListResult{Status: http.StatusOK, View: view, SetCookies: cookies}, nil
}
