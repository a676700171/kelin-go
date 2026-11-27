package httpapp

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeMemberAlbumStore interface {
	auth.NativeAlbumReadStore
	auth.NativeAlbumMutationStore
	auth.NativeAlbumUploadStore
	auth.NativeAlbumActionStore
	auth.NativeAlbumPaidReadStore
	ReadAlbumClassOptions(context.Context, auth.NativeAlbumScope) ([]*auth.ClassInfo, error)
	ReadAlbumAds(context.Context, auth.NativeAlbumScope) (*auth.WAPAdShowModel, error)
	ReadAlbumReplyElapsed(context.Context, auth.NativeAlbumScope, string) (int64, error)
}
type NativeMemberAlbumContent struct {
	Content           legacy.Text
	Context           frontend.PageContext
	Site              *auth.SiteInfo
	Class             *auth.ClassInfo
	Ver, Path, UserID string
}
type NativeMemberAlbumService struct {
	Pages           NativeMemberPages
	Store           NativeMemberAlbumStore
	Sessions        *ASPNETSessionStore
	Gate            auth.NativeMemberPasswordGate
	Files           NativeAlbumFiles
	Visits          *NativeMemberVisitExecutor
	Now             func() (time.Time, error)
	TickCount       func() (int32, error)
	Content         func(context.Context, NativeMemberAlbumContent) (string, error)
	ProfileURL      func(siteID, userID, backURL string) (string, error)
	UpgradeURL      func(frontend.PageContext, string) (string, error)
	Downloads       *NativeAlbumDownloads
	FilePathOptions *WAPAlbumUploadFilePathOptions
	SpoolOptions    *WAPAlbumUploadSpoolOptions
	Observe         func(NativeMemberAlbumObservation)
}
type NativeMemberAlbumObservation struct {
	Kind                 frontend.MemberAlbumKind
	Path                 string
	Receipts             []auth.NativeAlbumReceipt
	Visits               []NativeMemberVisitResult
	SwallowedImageErrors []error
	RetryForbidden       bool
	Cause                error
}
type NativeAlbumActionSnapshot struct {
	Time  time.Time
	State string
}
type NativeMemberAlbumError struct {
	Stage                string
	Common               NativeMemberCommonResult
	Receipts             []auth.NativeAlbumReceipt
	Visits               []NativeMemberVisitResult
	RetryForbidden       bool
	Cause                error
	SwallowedImageErrors []error
}

func (e *NativeMemberAlbumError) Error() string { return "native member album failed at " + e.Stage }
func (e *NativeMemberAlbumError) Unwrap() error { return e.Cause }

type nativeAlbumFrame struct {
	page              nativeMemberResolvedPage
	values            legacy.RequestValues
	session           *ASPNETSession
	files             []auth.NativeAlbumUploadFile
	scope             auth.NativeAlbumScope
	base              frontend.MemberAlbumView
	get               func(string) (legacy.Text, error)
	action, path      string
	id                int64
	post              bool
	cookies           []string
	progress          *NativeMemberAlbumError
	continuation      string
	continuationActor int64
	spool             *wapAlbumUploadSpool
	nonce             string
	wait              legacy.Text
	responseWriter    http.ResponseWriter
	initialBook       *auth.WAPAlbumBook
	initialCategory   *auth.WAPAlbumListSubject
}

var _ frontend.MemberAlbumPageService = NativeMemberAlbumService{}
var _ NativeMemberAlbumStore = repository.NativeMemberAlbumRepository{}

func (s NativeMemberAlbumService) LoadMemberAlbumPage(ctx context.Context, r *http.Request, kind frontend.MemberAlbumKind) (frontend.MemberAlbumResult, error) {
	if r == nil || r.Method != http.MethodGet {
		return frontend.MemberAlbumResult{}, auth.ErrNativeMemberAlbum
	}
	return s.run(ctx, r, kind)
}
func (s NativeMemberAlbumService) SubmitMemberAlbumPage(ctx context.Context, r *http.Request, kind frontend.MemberAlbumKind) (frontend.MemberAlbumResult, error) {
	if r == nil || r.Method != http.MethodPost {
		return frontend.MemberAlbumResult{}, auth.ErrNativeMemberAlbum
	}
	return s.run(ctx, r, kind)
}

func (s NativeMemberAlbumService) open(ctx context.Context, r *http.Request, kind frontend.MemberAlbumKind) (f nativeAlbumFrame, unlock func() error, err error) {
	unlock = func() error { return nil }
	f.progress = &NativeMemberAlbumError{Stage: "request"}
	target, e := frontend.MemberAlbumPath(kind)
	if e != nil {
		return f, unlock, e
	}
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != target || r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") || r.Method != http.MethodGet && r.Method != http.MethodPost || s.Sessions == nil || s.Now == nil || nativeMemberLoginMissing(s.Store) {
		return f, unlock, auth.ErrNativeMemberAlbum
	}
	f.path, f.post = target, r.Method == http.MethodPost
	var body []byte
	if f.post && r.Body != nil {
		if kind == frontend.MemberAlbumUpload && strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
			if s.SpoolOptions == nil {
				return f, unlock, auth.ErrNativeMemberAlbum
			}
			f.spool, e = newWAPAlbumUploadSpool(nativeAlbumOriginalSpoolOptions(*s.SpoolOptions))
			if e != nil {
				return f, unlock, e
			}
			unlock = func() error { return f.spool.close() }
			values, files, e := readWAPAlbumUploadMultipartBody(r.Body, r.ContentLength, "utf-8", r.Header.Get("Content-Type"), f.spool)
			if e != nil {
				return f, unlock, e
			}
			f.values, e = legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
			if e != nil {
				return f, unlock, e
			}
			f.values.Form = values
			for _, file := range files {
				f.files = append(f.files, auth.NativeAlbumUploadFile{Name: slices.Clone(file.FileName), Length: file.length(), Reader: file.reader})
			}
		} else {
			if r.ContentLength > nativeAlbumOriginalRequestBytes {
				return f, unlock, auth.ErrNativeMemberAlbum
			}
			body, e = io.ReadAll(io.LimitReader(r.Body, nativeAlbumOriginalRequestBytes+1))
			if e != nil {
				return f, unlock, e
			}
			if int64(len(body)) > nativeAlbumOriginalRequestBytes {
				return f, unlock, auth.ErrNativeMemberAlbum
			}
			f.values, e = legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
			if e != nil {
				return f, unlock, e
			}
		}
	} else {
		f.values, e = legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
		if e != nil {
			return f, unlock, e
		}
	}
	var cookie *string
	if c, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookie = &c.Value
	}
	session, emit, e := s.Sessions.Open(cookie)
	if e != nil {
		return f, unlock, e
	}
	f.session = session
	sessionUnlock := session.LockRequest()
	unlock = func() error {
		sessionUnlock()
		if f.spool != nil {
			return f.spool.close()
		}
		return nil
	}
	if e := nativeAlbumRestoreContinuation(r, &f); e != nil {
		return f, unlock, e
	}
	f.post = r.Method == http.MethodPost
	f.progress.Stage = "native page admission"
	f.page, e = s.Pages.resolve(ctx, r, f.values, session, NativeMemberLayoutView)
	if e != nil {
		return f, unlock, e
	}
	f.progress.Common = f.page.effects
	f.progress.RetryForbidden = f.page.effects.RetryForbidden
	random, e := legacy.NewDefaultFrameworkRandom(s.TickCount)
	if e != nil {
		return f, unlock, e
	}
	nonce, e := random.NextRange(5000, 99999)
	if e != nil {
		return f, unlock, e
	}
	f.nonce = strconv.Itoa(nonce)
	f.cookies = slices.Clone(f.page.cookies)
	if emit {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return f, unlock, e
		}
		f.cookies = append(f.cookies, header)
	}
	if e := nativeMemberLoginCookies(f.cookies); e != nil {
		return f, unlock, e
	}
	f.get = func(name string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(f.values, name, f.page.filter)
	}
	action, e := f.get("action")
	if e != nil {
		return f, unlock, e
	}
	f.action = action.String()
	if kind == frontend.MemberAlbumReplies {
		f.action = f.values.Form.Get("action").String()
	}
	site, e := strconv.ParseInt(f.page.context.SiteID, 10, 64)
	if e != nil || site <= 0 {
		return f, unlock, auth.ErrNativeMemberAlbum
	}
	class, e := strconv.ParseInt(f.page.context.ClassID, 10, 64)
	if e != nil || class < 0 {
		return f, unlock, auth.ErrNativeMemberAlbum
	}
	actor := int64(0)
	if member := f.page.envelope.Identity.Member; member != nil {
		actor = member.Record().UserID
	}
	f.scope = auth.NativeAlbumScope{SiteID: site, ActorID: actor, ClassID: class}
	id, e := f.get("id")
	if e != nil {
		return f, unlock, e
	}
	if kind == frontend.MemberAlbumCategoryDelete {
		id = f.values.Query.Get("id")
	}
	if kind == frontend.MemberAlbumDelete || kind == frontend.MemberAlbumCategoryDelete {
		numeric, e := auth.NativeAlbumIsNumeric(id)
		if e != nil {
			return f, unlock, e
		}
		if !numeric {
			id = legacy.TextFromString("0")
		}
	}
	// picDIY uses id only in its navigation. It does not parse or load a book.
	if kind != frontend.MemberAlbumResize && (kind != frontend.MemberAlbumMove || f.action == "gomod") && len(id) != 0 {
		f.id, e = legacy.ParseCLRInt64ZhCN(id)
		if e != nil {
			return f, unlock, e
		}
	}
	page, e := f.get("lpage")
	if e != nil {
		return f, unlock, e
	}
	if len(page) == 0 {
		page, e = f.get("page")
		if e != nil {
			return f, unlock, e
		}
	}
	original := int64(1)
	if kind != frontend.MemberAlbumResize && len(page) != 0 {
		original, e = legacy.ParseCLRInt64ZhCN(page)
		if e != nil {
			return f, unlock, e
		}
		if original < 1 {
			original = 1
		}
	}
	variant := "HTML"
	if f.page.display.Ver.String() == "1" {
		variant = "TEXT"
	}
	f.base = frontend.MemberAlbumView{PageContext: f.page.context, Kind: kind, Outcome: frontend.MemberAlbumReady, Variant: variant, Title: nativeAlbumPageTitle(kind), RecordID: strconv.FormatInt(f.id, 10), SmallTypeID: "0", OriginalPage: strconv.FormatInt(original, 10), CustomLayout: f.page.layout}
	if kind == frontend.MemberAlbumResize {
		f.base.RecordID = id.String()
		if len(page) != 0 {
			f.base.OriginalPage = page.String()
		}
	}
	if kind == frontend.MemberAlbumMove && f.action != "gomod" {
		f.base.RecordID = id.String()
	}
	back := f.values.Query.Get("backurl")
	if len(back) == 0 {
		back = f.values.Form.Get("backurl")
	}
	if len(back) != 0 {
		back, e = f.page.filter.ToHtm(back)
		if e == nil {
			back, e = legacy.ReferenceURLDecode(back)
		}
		if e == nil {
			back, e = auth.AdminLayoutURLtoWAP(back)
		}
		if e != nil {
			return f, unlock, e
		}
	}
	fallback := "/myfile.html?" + url.Values{"siteid": {f.base.SiteID}, "classid": {f.base.ClassID}}.Encode()
	f.base.BackURL = nativeAlbumReturnURL(back.String(), f.base, fallback)
	f.base.ReturnLinks = []frontend.BookListLink{{Key: "return", Label: "\u8fd4\u56de\u6765\u6e90\u9875", URL: f.base.BackURL}, {Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: "/wapindex.html?" + url.Values{"siteid": {f.base.SiteID}}.Encode()}}
	targetText := legacy.Text{}
	if kind == frontend.MemberAlbumOverview || kind == frontend.MemberAlbumList {
		targetText, e = f.get("touserid")
		if e != nil {
			return f, unlock, e
		}
	}
	targetID := actor
	if len(targetText) != 0 {
		targetID, e = legacy.ParseCLRInt64ZhCN(targetText)
		if e != nil {
			return f, unlock, e
		}
	}
	actorText, targetValue := "", ""
	if actor > 0 {
		actorText = strconv.FormatInt(actor, 10)
	}
	if targetID > 0 {
		targetValue = strconv.FormatInt(targetID, 10)
	}
	f.base.Admission = &frontend.MemberAlbumAdmission{ActorUserID: actorText, TargetUserID: targetValue, Granted: f.page.access == NativeMemberLoginAllowed, Owner: actor > 0 && actor == targetID}
	if member := f.page.envelope.Identity.Member; member != nil && len(targetText) != 0 {
		f.base.Admission.Owner = f.base.Admission.Owner && slices.Equal(targetText, member.PasswordIdentity().UserIDText)
	}
	small, e := f.get("smalltypeid")
	if e != nil {
		return f, unlock, e
	}
	numeric, e := auth.NativeAlbumIsNumeric(small)
	if e != nil {
		return f, unlock, e
	}
	if numeric {
		n, e := legacy.ParseCLRInt64ZhCN(small)
		if e != nil {
			return f, unlock, e
		}
		f.base.SmallTypeID = strconv.FormatInt(n, 10)
	}
	return f, unlock, nil
}

func nativeAlbumPageTitle(kind frontend.MemberAlbumKind) string {
	switch kind {
	case frontend.MemberAlbumOverview:
		return "\u6211\u7684\u76f8\u518c"
	case frontend.MemberAlbumList:
		return "\u76f8\u518c\u5217\u8868"
	case frontend.MemberAlbumPublicList:
		return "\u6240\u6709\u76f8\u7247"
	case frontend.MemberAlbumSearch:
		return "\u67e5\u8be2\u76f8\u7247"
	case frontend.MemberAlbumUpload:
		return "\u4e0a\u4f20\u76f8\u7247"
	case frontend.MemberAlbumEdit:
		return "\u4fee\u6539\u76f8\u7247"
	case frontend.MemberAlbumMove:
		return "\u79fb\u52a8\u76f8\u7247"
	case frontend.MemberAlbumDelete:
		return "\u5220\u9664\u76f8\u7247"
	case frontend.MemberAlbumCategories:
		return "\u76f8\u518c\u7c7b\u522b\u7ba1\u7406"
	case frontend.MemberAlbumCategoryEdit:
		return "\u4fee\u6539\u7c7b\u522b"
	case frontend.MemberAlbumCategoryDelete:
		return "\u5220\u9664\u7c7b\u522b"
	case frontend.MemberAlbumReplies:
		return "\u76f8\u7247\u8bc4\u8bba"
	case frontend.MemberAlbumResize:
		return "\u76f8\u7247\u7f29\u653e"
	default:
		return "\u76f8\u7247"
	}
}

func nativeAlbumReturnURL(source string, view frontend.MemberAlbumView, fallback string) string {
	if source == "" {
		return fallback
	}
	u, e := url.Parse(strings.ReplaceAll(source, "&amp;", "&"))
	if e != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Opaque != "" || u.RawPath != "" || u.Fragment != "" {
		return fallback
	}
	target := strings.ToLower(u.Path)
	if !strings.HasPrefix(target, "/") {
		target = "/" + target
	}
	if strings.HasSuffix(target, ".aspx") {
		target = strings.TrimSuffix(target, ".aspx") + ".html"
	}
	if !strings.HasSuffix(target, ".html") {
		return fallback
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return fallback
	}
	if q.Get("siteid") != "" && q.Get("siteid") != view.SiteID {
		return fallback
	}
	q.Set("siteid", view.SiteID)
	for name, values := range q {
		if name != strings.ToLower(name) || len(values) != 1 || strings.ContainsAny(values[0], "\x00\r\n") {
			return fallback
		}
		switch name {
		case "siteid", "classid", "page", "lpage", "id", "touserid", "smalltypeid", "favtypeid", "key", "type", "action", "gettotal":
		case "sid":
			if values[0] != view.SID {
				return fallback
			}
		default:
			return fallback
		}
	}
	u.Path, u.RawQuery = target, q.Encode()
	native, e := frontend.NativePageURL(u.String())
	if e != nil {
		return fallback
	}
	return native
}

func (f nativeAlbumFrame) link(target, key, label string, extra url.Values) frontend.BookListLink {
	q := url.Values{"siteid": {f.base.SiteID}, "classid": {f.base.ClassID}}
	if f.base.SID != "" {
		q.Set("sid", f.base.SID)
	}
	for name, values := range extra {
		q[name] = slices.Clone(values)
	}
	return frontend.BookListLink{Key: key, Label: label, URL: target + "?" + q.Encode()}
}
func (f nativeAlbumFrame) hidden(order []string, operation, token string, extra map[string]string) []frontend.NativeHiddenField {
	values := map[string]string{"action": operation, "siteid": f.base.SiteID, "classid": f.base.ClassID, "sid": f.base.SID, "id": f.base.RecordID, "page": f.base.OriginalPage, "lpage": f.base.OriginalPage, "smalltypeid": f.base.SmallTypeID, "favtypeid": f.base.SmallTypeID, "backurl": f.base.BackURL}
	for k, v := range extra {
		values[k] = v
	}
	out := []frontend.NativeHiddenField{}
	for _, name := range order {
		out = append(out, frontend.NativeHiddenField{Name: name, Value: values[name]})
	}
	return out
}
