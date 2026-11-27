package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

type NativeMemberRelationsStore interface {
	FriendCount(context.Context, *auth.NativeMemberRelationOwner, legacy.Text, bool) (int64, error)
	FriendList(context.Context, *auth.NativeMemberRelationOwner, auth.WAPReferenceUserInfoListQuery, bool) ([]*auth.WAPReferenceFriendListItem, error)
	Friend(context.Context, *auth.NativeMemberRelationOwner, int64, int64) (*auth.WAPReferenceFriendListItem, error)
	FriendToday(context.Context, *auth.NativeMemberRelationOwner) (int64, error)
	FriendLocked(context.Context, *auth.NativeMemberRelationOwner) (int64, error)
	FriendExists(context.Context, *auth.NativeMemberRelationOwner, int64, int64) (bool, error)
	AddFriend(context.Context, *auth.NativeMemberRelationOwner, int64, int64, legacy.Text) (repository.NativeMemberRelationReceipt, error)
	NotifyFriend(context.Context, *auth.NativeMemberRelationOwner, int64, legacy.Text, legacy.Text, legacy.Text) error
	FriendActionSnapshot(context.Context, *auth.NativeMemberRelationOwner) (repository.NativeForumDetailActionState, error)
	FriendAction6(context.Context, *auth.NativeMemberRelationOwner, *auth.SiteInfo, repository.NativeForumDetailActionState, legacy.Text, legacy.Text, func() time.Time) (legacy.Text, error)
	RemarkFriend(context.Context, *auth.NativeMemberRelationOwner, *auth.WAPReferenceFriendListItem) (repository.NativeMemberRelationReceipt, error)
	FavoriteCount(context.Context, *auth.NativeMemberRelationOwner, legacy.Text) (int32, error)
	Favorites(context.Context, *auth.NativeMemberRelationOwner, auth.WAPFavoritesListQuery) ([]*auth.WAPFavoriteDetail, error)
	Categories(context.Context, *auth.NativeMemberRelationOwner) ([]*auth.WAPFavoriteSubject, error)
	Category(context.Context, *auth.NativeMemberRelationOwner, int64) (*auth.WAPFavoriteSubject, error)
	AddCategory(context.Context, *auth.NativeMemberRelationOwner, *auth.WAPFavoriteSubject) (repository.NativeMemberRelationReceipt, error)
	ModifyCategory(context.Context, *auth.NativeMemberRelationOwner, *auth.WAPFavoriteSubject) (repository.NativeMemberRelationReceipt, error)
	DeleteCategories(context.Context, *auth.NativeMemberRelationOwner, int64, bool) (repository.NativeMemberRelationReceipt, error)
	Favorite(context.Context, *auth.NativeMemberRelationOwner, int64) (*auth.WAPFavoriteDetail, error)
	AddFavorite(context.Context, *auth.NativeMemberRelationOwner, *auth.WAPFavoriteDetail) (repository.NativeMemberRelationReceipt, error)
	MoveFavorite(context.Context, *auth.NativeMemberRelationOwner, *auth.WAPFavoriteDetail) (repository.NativeMemberRelationReceipt, error)
	DeleteRelations(context.Context, *auth.NativeMemberRelationOwner, bool, int64, int64, bool) (repository.NativeMemberRelationReceipt, error)
}

type NativeMemberRelationsService struct {
	Pages                 NativeMemberPages
	Sessions              *ASPNETSessionStore
	Storage               NativeMemberRelationsStore
	Now                   func() time.Time
	MessageRouteEnabled   bool
	ProfileRouteEnabled   bool
	CategoryRoutesEnabled bool
	// Explicitly true in the latest-original main wiring: its UserInfo href
	// invokes addfriend on GET after real member admission, without a token.
	SourceFriendAddGET bool
}

type NativeMemberRelationsError struct {
	Stage          string
	RetryForbidden bool
	Receipts       []repository.NativeMemberRelationReceipt
	Cause          error
}

func (e *NativeMemberRelationsError) Error() string {
	return "native member relations failed at " + e.Stage
}
func (e *NativeMemberRelationsError) Unwrap() error { return e.Cause }

var _ frontend.MemberSocialPageService = NativeMemberRelationsService{}
var _ frontend.MemberFavoritePageService = NativeMemberRelationsService{}
var _ frontend.MemberFavoriteCategoryPageService = NativeMemberRelationsService{}
var _ NativeMemberRelationsStore = repository.NativeMemberRelationsRepository{}

type nativeRelationsFrame struct {
	page    nativeMemberResolvedPage
	owner   *auth.NativeMemberRelationOwner
	values  legacy.RequestValues
	session *ASPNETSession
	body    *auth.WAPLoadBodyState
	base    frontend.MemberSocialBaseView
	cookies []string
	action  string
	raw     func(string) legacy.Text
	get     func(string) (legacy.Text, error)
	post    bool
}

func nativeRelationsNumber(value legacy.Text, empty int64) (int64, error) {
	if len(value) == 0 {
		return empty, nil
	}
	return legacy.ParseCLRInt64ZhCN(value)
}
func nativeRelationsText(value legacy.Text) legacy.Text {
	if value == nil {
		return legacy.Text{}
	}
	return value
}

// Session.LockRequest is returned to the caller and held through every business
// statement, CSRF rotation, close receipt and final frontend validation.
func (s NativeMemberRelationsService) open(ctx context.Context, r *http.Request, path string) (f nativeRelationsFrame, unlock func(), redirect string, err error) {
	unlock = func() {}
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != path || r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") || r.Method != http.MethodGet && r.Method != http.MethodPost || s.Sessions == nil || s.Now == nil || nativeMemberLoginMissing(s.Storage) {
		return f, unlock, "", auth.ErrNativeMemberRelations
	}
	f.post = r.Method == http.MethodPost
	var body []byte
	if f.post && r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil {
			return f, unlock, "", err
		}
		if len(body) > maxLegacyFormSize {
			return f, unlock, "", auth.ErrNativeMemberRelations
		}
	}
	f.values, err = legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return f, unlock, "", err
	}
	var cookie *string
	if c, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookie = &c.Value
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return f, unlock, "", err
	}
	f.session = session
	unlock = session.LockRequest()
	f.page, err = s.Pages.resolve(ctx, r, f.values, session, NativeMemberLayoutView)
	if err != nil {
		return f, unlock, "", err
	}
	f.cookies = slices.Clone(f.page.cookies)
	if emit {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return f, unlock, "", e
		}
		f.cookies = append(f.cookies, header)
	}
	if err := nativeMemberLoginCookies(f.cookies); err != nil {
		return f, unlock, "", err
	}
	f.get = func(name string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(f.values, name, f.page.filter)
	}
	f.raw = func(name string) legacy.Text {
		value := f.values.Query.Get(name)
		if len(value) == 0 {
			value = f.values.Form.Get(name)
		}
		return nativeRelationsText(value)
	}
	action, err := f.get("action")
	if err != nil {
		return f, unlock, "", err
	}
	f.action = action.String()
	page, err := nativeRelationsNumber(f.raw("page"), 1)
	if err != nil {
		return f, unlock, "", err
	}
	if page <= 0 {
		page = 1
	}
	variant := "HTML"
	if f.page.display.Ver.String() == "1" {
		variant = "TEXT"
	}
	f.base = frontend.MemberSocialBaseView{PageContext: f.page.context, Outcome: frontend.MemberSocialReady, OriginalPage: strconv.FormatInt(page, 10), Variant: variant, CustomLayout: f.page.layout}
	fallback := "/myfile.html?" + url.Values{"siteid": {f.base.SiteID}, "classid": {f.base.ClassID}}.Encode()
	back := f.raw("backurl")
	if path == "/bbs/friendlist_mod.html" {
		back, err = f.get("backurl")
		if err != nil {
			return f, unlock, "", err
		}
	}
	if len(back) != 0 {
		back, err = f.page.filter.ToHtm(back)
		if err == nil {
			back, err = legacy.ReferenceURLDecode(back)
		}
		if err == nil {
			back, err = auth.AdminLayoutURLtoWAP(back)
		}
		if err != nil {
			return f, unlock, "", err
		}
	}
	f.base.BackURL = nativeRelationsReturnURL(back.String(), f.base, fallback)
	f.base.SourceReturn = frontend.BookListLink{Key: "source-return", Label: "\u8fd4\u56de\u6e90\u6765\u9875", URL: f.base.BackURL}
	f.base.Home = frontend.BookListLink{Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: "/wapindex.html?" + url.Values{"siteid": {f.base.SiteID}}.Encode()}
	if f.page.access == NativeMemberLoginDenied {
		f.base.Outcome = frontend.MemberSocialDenied
		f.base.Feedback.Text = f.page.message
		return f, unlock, "", nil
	}
	if f.page.envelope.Identity.Member == nil {
		return f, unlock, "/waplogin.html?" + url.Values{"siteid": {f.base.SiteID}, "backurl": {path + "?" + url.Values{"siteid": {f.base.SiteID}, "classid": {f.base.ClassID}}.Encode()}}.Encode(), nil
	}
	f.owner, err = auth.AdmitNativeMemberRelationOwner(f.page.envelope.Identity.Member, f.page.envelope.Site, f.page.user)
	if err != nil {
		return f, unlock, "", err
	}
	site, user, _ := f.owner.IDs()
	f.base.Admission = &frontend.MemberSocialAdmission{OwnerUserID: strconv.FormatInt(user, 10), Granted: true}
	f.body = &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{SiteID: legacy.TextFromString(strconv.FormatInt(site, 10)), UserID: legacy.TextFromString(strconv.FormatInt(user, 10)), Ver: slices.Clone(f.page.display.Ver), Lang: legacy.TextFromString(f.base.Lang)}, Site: f.page.envelope.Site, User: f.page.user, SID: legacy.TextFromString(f.base.SID), ClassID: legacy.TextFromString(f.base.ClassID), HTTPStart: legacy.TextFromString("/"), Nickname: slices.Clone(f.page.nickname), IP: legacy.TextFromString(f.page.ip)}
	// These latest controllers have no explicit Visit call. resolve already
	// executes the real common Prelude; do not invent online/counter writes.
	return f, unlock, "", nil
}

func nativeRelationsReturnURL(source string, base frontend.MemberSocialBaseView, fallback string) string {
	source = strings.TrimSpace(source)
	if source == "" {
		return fallback
	}
	u, err := url.Parse(strings.ReplaceAll(source, "&amp;", "&"))
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawPath != "" {
		return fallback
	}
	path := strings.ToLower(u.Path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	path = strings.TrimSuffix(path, ".aspx")
	if !strings.HasSuffix(path, ".html") {
		path += ".html"
	}
	allowed := map[string]bool{"/myfile.html": true, "/wapindex.html": true, "/bbs/friendlist.html": true, "/bbs/friendlist_mod.html": true, "/bbs/friendlist_del.html": true, "/bbs/myfav.html": true, "/bbs/favlist.html": true, "/bbs/favlist_add.html": true, "/bbs/favlist_change.html": true, "/bbs/favlist_del.html": true, "/bbs/myfav_admin.html": true, "/bbs/myfav_admin_mod.html": true, "/bbs/myfav_admin_del.html": true, "/bbs/userinfo.html": true}
	if !allowed[path] {
		return fallback
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return fallback
	}
	if q.Get("siteid") != "" && q.Get("siteid") != base.SiteID {
		return fallback
	}
	q.Set("siteid", base.SiteID)
	for name, values := range q {
		if name != strings.ToLower(name) || len(values) != 1 || strings.ContainsAny(values[0], "\x00\r\n") {
			return fallback
		}
		switch name {
		case "siteid", "classid", "friendtype", "favtypeid", "page", "id", "key", "touserid", "action":
		case "sid":
			if values[0] != base.SID {
				return fallback
			}
		default:
			return fallback
		}
	}
	u.Path, u.RawQuery = path, q.Encode()
	return u.String()
}

func (f nativeRelationsFrame) link(path, label string, params map[string]string) frontend.BookListLink {
	q := url.Values{"siteid": {f.base.SiteID}, "classid": {f.base.ClassID}, "sid": {f.base.SID}}
	for k, v := range params {
		q.Set(k, v)
	}
	return frontend.BookListLink{Key: strings.TrimSuffix(path[strings.LastIndexByte(path, '/')+1:], ".html"), Label: label, URL: path + "?" + q.Encode()}
}
func (f nativeRelationsFrame) fields(values map[string]string, token string) []frontend.NativeHiddenField {
	valuesCopy := map[string]string{"siteid": f.base.SiteID, "classid": f.base.ClassID, "sid": f.base.SID}
	for k, v := range values {
		valuesCopy[k] = v
	}
	if token != "" {
		valuesCopy["csrf"] = token
	}
	names := make([]string, 0, len(valuesCopy))
	for name := range valuesCopy {
		names = append(names, name)
	}
	slices.Sort(names)
	out := make([]frontend.NativeHiddenField, 0, len(names))
	for _, name := range names {
		out = append(out, frontend.NativeHiddenField{Name: name, Value: valuesCopy[name]})
	}
	return out
}
func (f nativeRelationsFrame) tokenKey(path, operation, record, kind string) string {
	material := "NativeRelations:" + f.base.SiteID + ":" + f.base.Admission.OwnerUserID + ":" + f.base.ClassID + ":" + path + ":" + operation + ":" + record + ":" + kind
	if f.page.envelope.Identity.Member != nil {
		material += ":" + f.page.envelope.Identity.Member.SID1().String() + ":" + f.page.envelope.Identity.Member.Record().SIDTimeOut.String()
	}
	digest := sha256.Sum256([]byte(material))
	return hex.EncodeToString(digest[:])
}
func (f nativeRelationsFrame) token(path, operation, record, kind string) (string, error) {
	value, err := auth.GetWAPReferenceActionToken(legacy.TextFromString("native_relations"), legacy.TextFromString(f.tokenKey(path, operation, record, kind)), wapReferenceActionTokenSteps(f.session))
	return value.String(), err
}
func (f nativeRelationsFrame) consume(path, operation, record, kind string) (bool, error) {
	if !f.post {
		return false, nil
	}
	key := legacy.TextFromString(f.tokenKey(path, operation, record, kind))
	steps := wapReferenceActionTokenSteps(f.session)
	request := auth.WAPReferenceActionTokenRequestSteps{Form: func(legacy.Text) (legacy.Text, error) { return f.values.Form.Get("csrf"), nil }, Query: func(legacy.Text) (legacy.Text, error) { return nil, nil }}
	valid, err := auth.IsValidWAPReferenceActionToken(legacy.TextFromString("native_relations"), key, steps, request)
	if err != nil || !valid {
		return false, err
	}
	// Reserve once before DML. A partial commit or failed final presentation
	// cannot make an old token replayable merely because INFO was not emitted.
	if err := auth.ResetWAPReferenceActionToken(legacy.TextFromString("native_relations"), key, steps); err != nil {
		return false, err
	}
	return true, nil
}

func (f nativeRelationsFrame) pager(path, typeName, typeID, key string, total, size, page int64) (*frontend.MemberSocialPager, error) {
	if size <= 0 {
		return nil, legacy.ErrCLROverflow
	}
	pages := total / size
	if total%size != 0 {
		pages++
	}
	if pages <= 1 {
		return nil, nil
	}
	result := &frontend.MemberSocialPager{Summary: strconv.FormatInt(page, 10) + "/" + strconv.FormatInt(pages, 10)}
	for _, step := range []struct {
		page  int64
		label string
	}{{page + 1, "\u4e0b\u4e00\u9875"}, {page - 1, "\u4e0a\u4e00\u9875"}} {
		if step.page < 1 || step.page > pages {
			continue
		}
		result.Links = append(result.Links, f.link(path, step.label, map[string]string{"action": "class", typeName: typeID, "key": key, "page": strconv.FormatInt(step.page, 10), "gettotal": strconv.FormatInt(total, 10), "backurl": f.base.BackURL}))
	}
	return result, nil
}
func nativeRelationsReceipt(f nativeRelationsFrame, r repository.NativeMemberRelationReceipt, from, to string) *frontend.MemberSocialReceipt {
	return &frontend.MemberSocialReceipt{OwnerUserID: f.base.Admission.OwnerUserID, Operation: r.Operation, RecordID: strconv.FormatInt(r.RecordID, 10), FromTypeID: from, ToTypeID: to, Committed: r.Committed, ReadBackVerified: r.ReadBackVerified}
}
func nativeRelationsInvalid(base *frontend.MemberSocialBaseView, text string) {
	base.Outcome = frontend.MemberSocialInvalid
	base.Feedback = frontend.MemberSocialFeedback{Text: text}
}

func (s NativeMemberRelationsService) favoriteSteps(ctx context.Context, f nativeRelationsFrame, action string) auth.WAPMyFavoritesPageSteps {
	t := legacy.TextFromString
	return auth.WAPMyFavoritesPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "action" {
				return t(action), nil
			}
			return f.get(name.String())
		},
		QueryValue: func(name legacy.Text) (legacy.Text, error) { return f.raw(name.String()), nil },
		FormValue: func(name legacy.Text) (legacy.Text, error) {
			return nativeRelationsText(f.values.Form.Get(name.String())), nil
		},
		URLDecode: legacy.ReferenceURLDecode, URLtoWAP: auth.AdminLayoutURLtoWAP,
		IsLogin:    func(legacy.Text, legacy.Text) error { _, _, err := f.owner.IDs(); return err },
		NewDetails: func(legacy.Text) (any, error) { return s.Storage, nil }, NewSubjects: func(legacy.Text) (any, error) { return s.Storage, nil },
		DetailList: func(_ any, q auth.WAPFavoritesListQuery) ([]*auth.WAPFavoriteDetail, error) {
			return s.Storage.Favorites(ctx, f.owner, q)
		},
		SubjectList: func(any, auth.WAPFavoritesListQuery) ([]*auth.WAPFavoriteSubject, error) {
			return s.Storage.Categories(ctx, f.owner)
		},
		IsPending:     func(err error) bool { return err != nil },
		ExceptionText: func(error) (legacy.Text, error) { return nil, auth.ErrNativeMemberRelations }, ErrorToString: func(legacy.Text) (legacy.Text, error) { return nil, auth.ErrNativeMemberRelations },
	}
}

func (s NativeMemberRelationsService) now() (legacy.CLRDateTimeValue, error) {
	return legacy.CLRBusinessDateTime(s.Now().In(legacy.Shanghai()), 2)
}
func nativeRelationsFailure(stage string, err error, written bool, receipts ...repository.NativeMemberRelationReceipt) error {
	if err == nil {
		return nil
	}
	return &NativeMemberRelationsError{Stage: stage, RetryForbidden: written, Receipts: slices.Clone(receipts), Cause: err}
}
func nativeRelationsDate(date legacy.CLRDateTimeValue) (string, error) {
	text, err := legacy.FormatCLRVisitGeneralDateZhCN(date)
	return text.String(), err
}
