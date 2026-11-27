package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// These ordinary service tests call real request/session/admission/dispatch and
// renderer validation. Repository/Visit callbacks are deterministic test seams,
// not live SQL witnesses. They are never registered in application main.
type nativeAlbumServiceChainStore struct {
	stages   []string
	book     *auth.WAPAlbumBook
	category *auth.WAPAlbumListSubject
	reply    *auth.WAPAlbumReply
	avatar   legacy.Text
	fail     map[string]error
	payment  legacy.Text
}

var _ NativeMemberAlbumStore = (*nativeAlbumServiceChainStore)(nil)

func (f *nativeAlbumServiceChainStore) edge(name string) error {
	f.stages = append(f.stages, name)
	return f.fail[name]
}
func (f *nativeAlbumServiceChainStore) write(name string, id int64) (auth.NativeAlbumReceipt, error) {
	e := f.edge(name)
	return auth.NativeAlbumReceipt{Stage: name, ID: id, Rows: 1, Attempted: true, Committed: e == nil, ReadBackVerified: e == nil}, e
}
func (f *nativeAlbumServiceChainStore) ValidateNativeAlbumConfiguration() error { return nil }
func nativeAlbumChainCloneBook(book *auth.WAPAlbumBook) *auth.WAPAlbumBook {
	if book == nil {
		return nil
	}
	copy := *book
	copy.Title = slices.Clone(book.Title)
	copy.Content = slices.Clone(book.Content)
	copy.Image = slices.Clone(book.Image)
	copy.File = slices.Clone(book.File)
	return &copy
}
func (f *nativeAlbumServiceChainStore) ReadAlbumPhoto(_ context.Context, _ auth.NativeAlbumScope, id int64) (*auth.WAPAlbumBook, error) {
	e := f.edge("read-photo")
	if f.book == nil || f.book.ID != id {
		return nil, e
	}
	return nativeAlbumChainCloneBook(f.book), e
}
func (f *nativeAlbumServiceChainStore) ReadAlbumCategory(_ context.Context, _ auth.NativeAlbumScope, id int64) (*auth.WAPAlbumListSubject, error) {
	e := f.edge("read-category")
	if f.category == nil || f.category.ID != id {
		return nil, e
	}
	copy := *f.category
	copy.Name = slices.Clone(copy.Name)
	return &copy, e
}
func (f *nativeAlbumServiceChainStore) ReadAlbumCategories(context.Context, auth.NativeAlbumScope, int64) ([]*auth.WAPAlbumListSubject, error) {
	e := f.edge("categories")
	if f.category == nil {
		return nil, e
	}
	copy := *f.category
	return []*auth.WAPAlbumListSubject{&copy}, e
}
func (f *nativeAlbumServiceChainStore) ListAlbumPhotos(context.Context, auth.NativeAlbumScope, auth.WAPMyAlbumQuery, bool) ([]*auth.WAPAlbumBook, error) {
	e := f.edge("list-photos")
	if f.book == nil {
		return nil, e
	}
	return []*auth.WAPAlbumBook{nativeAlbumChainCloneBook(f.book)}, e
}
func (f *nativeAlbumServiceChainStore) CountAlbumPhotos(context.Context, auth.NativeAlbumScope, legacy.Text, bool) (int64, error) {
	return 1, f.edge("count-photos")
}
func (f *nativeAlbumServiceChainStore) ListAlbumReplies(context.Context, auth.NativeAlbumScope, auth.WAPMyAlbumQuery) ([]*auth.WAPAlbumReply, error) {
	return nil, f.edge("list-replies")
}
func (f *nativeAlbumServiceChainStore) CountAlbumReplies(context.Context, auth.NativeAlbumScope, legacy.Text) (int64, error) {
	return 0, f.edge("count-replies")
}
func (f *nativeAlbumServiceChainStore) ReadAlbumPreviousNext(context.Context, auth.NativeAlbumScope, int64) ([]*auth.WAPAlbumBook, error) {
	return nil, f.edge("adjacent")
}
func (f *nativeAlbumServiceChainStore) ReadAlbumClassOptions(context.Context, auth.NativeAlbumScope) ([]*auth.ClassInfo, error) {
	return []*auth.ClassInfo{{ClassID: 9, UserID: 1000, Name: "original class"}}, f.edge("classes")
}
func (f *nativeAlbumServiceChainStore) ReadAlbumAds(context.Context, auth.NativeAlbumScope) (*auth.WAPAdShowModel, error) {
	return nil, f.edge("ads")
}
func (f *nativeAlbumServiceChainStore) ReadAlbumReplyElapsed(context.Context, auth.NativeAlbumScope, string) (int64, error) {
	return 100, f.edge("elapsed")
}
func (f *nativeAlbumServiceChainStore) InsertAlbumCategory(_ context.Context, _ auth.NativeAlbumScope, model *auth.WAPAlbumListSubject) (auth.NativeAlbumReceipt, error) {
	r, e := f.write("album-category-add", 55)
	if e == nil {
		copy := *model
		copy.ID = r.ID
		f.category = &copy
	}
	return r, e
}
func (f *nativeAlbumServiceChainStore) UpdateAlbumCategory(_ context.Context, _ auth.NativeAlbumScope, model *auth.WAPAlbumListSubject) (auth.NativeAlbumReceipt, error) {
	r, e := f.write("album-category-edit", model.ID)
	if e == nil {
		copy := *model
		f.category = &copy
	}
	return r, e
}
func (f *nativeAlbumServiceChainStore) DeleteAlbumCategories(_ context.Context, _ auth.NativeAlbumScope, id *int64) (auth.NativeAlbumReceipt, error) {
	name := "album-category-clear"
	record := int64(0)
	if id != nil {
		name = "album-category-delete"
		record = *id
	}
	r, e := f.write(name, record)
	if e == nil {
		f.category = nil
	}
	return r, e
}
func (f *nativeAlbumServiceChainStore) UpdateAlbumPhoto(_ context.Context, _ auth.NativeAlbumScope, model *auth.WAPAlbumBook) (auth.NativeAlbumReceipt, error) {
	r, e := f.write("album-photo-update", model.ID)
	if e == nil {
		f.book = nativeAlbumChainCloneBook(model)
	}
	return r, e
}
func (f *nativeAlbumServiceChainStore) DeleteAlbumPhoto(_ context.Context, _ auth.NativeAlbumScope, id int64) (auth.NativeAlbumReceipt, error) {
	r, e := f.write("album-photo-delete", id)
	if e == nil {
		f.book = nil
	}
	return r, e
}
func (f *nativeAlbumServiceChainStore) IncrementAlbumCounter(_ context.Context, _ auth.NativeAlbumScope, id int64, reply bool) (auth.NativeAlbumReceipt, error) {
	name := "album-click"
	if reply {
		name = "album-reply-counter"
	}
	r, e := f.write(name, id)
	if e == nil && f.book != nil {
		if reply {
			f.book.Replies++
		} else {
			f.book.Clicks++
		}
	}
	return r, e
}
func (f *nativeAlbumServiceChainStore) InsertAlbumReply(_ context.Context, _ auth.NativeAlbumScope, model *auth.WAPAlbumReply) (auth.NativeAlbumReceipt, error) {
	r, e := f.write("album-reply-insert", 66)
	if e == nil {
		copy := *model
		copy.Content = slices.Clone(model.Content)
		f.reply = &copy
	}
	return r, e
}
func (f *nativeAlbumServiceChainStore) SetAlbumAvatar(_ context.Context, scope auth.NativeAlbumScope, value legacy.Text) (auth.NativeAlbumReceipt, error) {
	r, e := f.write("album-avatar", scope.ActorID)
	if e == nil {
		f.avatar = slices.Clone(value)
	}
	return r, e
}
func (f *nativeAlbumServiceChainStore) UpdateAlbumSpace(context.Context, auth.NativeAlbumScope, int64) (auth.NativeAlbumReceipt, error) {
	return f.write("album-space", 1000)
}
func (f *nativeAlbumServiceChainStore) InsertAlbumUploadLog(context.Context, auth.NativeAlbumScope, auth.WAPAlbumUploadLog) (auth.NativeAlbumReceipt, error) {
	return f.write("album-upload-log", 88)
}
func (f *nativeAlbumServiceChainStore) InsertAlbumPhoto(_ context.Context, _ auth.NativeAlbumScope, model *auth.WAPAlbumBook) (auth.NativeAlbumReceipt, error) {
	r, e := f.write("album-photo-insert", 77)
	if e == nil {
		f.book = nativeAlbumChainCloneBook(model)
		f.book.ID = r.ID
	}
	return r, e
}
func (f *nativeAlbumServiceChainStore) AlbumUploadLock(context.Context, auth.NativeAlbumScope) (int64, error) {
	return -1, f.edge("upload-lock")
}
func (f *nativeAlbumServiceChainStore) ProgressAlbumAction8(context.Context, auth.NativeAlbumScope) (auth.NativeAlbumReceipt, error) {
	return f.write("album-action8", 1001)
}
func (f *nativeAlbumServiceChainStore) CountAlbumCompletedActions(context.Context, auth.NativeAlbumScope) (int64, error) {
	return 1, f.edge("action-count")
}
func (f *nativeAlbumServiceChainStore) RewardAlbumAction(context.Context, auth.NativeAlbumScope, int64, int64) (auth.NativeAlbumReceipt, error) {
	return f.write("album-action-reward", 1001)
}
func (f *nativeAlbumServiceChainStore) AlbumActionBankLog(context.Context, auth.NativeAlbumScope, int64, string, string, string, legacy.Text) (auth.NativeAlbumReceipt, error) {
	return f.write("album-action-banklog", 89)
}
func (f *nativeAlbumServiceChainStore) ReadAlbumPaymentFlag(context.Context, auth.NativeAlbumScope, string) (legacy.Text, error) {
	return slices.Clone(f.payment), f.edge("payment-flag")
}
func (f *nativeAlbumServiceChainStore) DebitAlbumPayment(context.Context, auth.NativeAlbumScope, int64) (auth.NativeAlbumReceipt, error) {
	return f.write("album-payment-debit", 1001)
}
func (f *nativeAlbumServiceChainStore) SetAlbumPaymentFlag(_ context.Context, _ auth.NativeAlbumScope, _ string, value legacy.Text) (auth.NativeAlbumReceipt, error) {
	r, e := f.write("album-payment-flag", 1001)
	if e == nil {
		f.payment = slices.Clone(value)
	}
	return r, e
}
func (f *nativeAlbumServiceChainStore) AlbumPaymentBankLog(context.Context, auth.NativeAlbumScope, legacy.Text, string, string, legacy.Text) (auth.NativeAlbumReceipt, error) {
	return f.write("album-payment-banklog", 90)
}

func nativeAlbumServiceChainSource(t *testing.T) (NativeMemberAlbumService, *nativeAlbumServiceChainStore, *nativePageFixture, *ASPNETSession) {
	t.Helper()
	return nativeAlbumServiceChainSourceWithDetailCount(t, "0")
}

func nativeAlbumServiceChainSourceWithDetailCount(t *testing.T, detailCount string) (NativeMemberAlbumService, *nativeAlbumServiceChainStore, *nativePageFixture, *ASPNETSession) {
	t.Helper()
	pages, profile, sessions, session := nativePageTestSource(t)
	x := legacy.TextFromString
	profile.envelope.site.MaxPerPageDefault = 10
	profile.envelope.site.MaxPerPageContent = 50
	profile.envelope.site.MySpace = 1
	profile.envelope.site.SiteSpace = 100
	profile.envelope.site.MaxFileSize = 100
	profile.envelope.site.UpFileType = "txt|png|jpg"
	version := strings.Split(profile.envelope.site.Version, "|")
	version[8] = "130"
	version[9] = "0"
	profile.envelope.site.Version = strings.Join(version, "|")
	profile.profile.LatestProfileFieldsRead = true
	profile.profile.ActionTime = profile.envelope.clock
	profile.profile.ActionState = "1"
	profile.profile.Money = 100
	profile.class = &auth.ClassInfo{ClassID: 9, UserID: 1000, Name: "original class", IsModel: 10, SubMoney: "0"}
	pages.Settings = nativePageTestSettings(t, map[string]string{"KL_DelOnlineTime": "0", "KL_CheckIPTime": "0", "KL_NotDownAndUpload": "exe", "KL_DownThread": "1", "KL_DownSpeed": "0", "KL_VisiteCount_Close": "0", "KL_VisiteCount_Detail": detailCount, "KL_CLOSE_LOG_INFO": "1"})
	date, e := legacy.CLRBusinessDateTime(profile.envelope.clock, 0)
	if e != nil {
		t.Fatal(e)
	}
	store := &nativeAlbumServiceChainStore{fail: map[string]error{}, payment: x(""), book: &auth.WAPAlbumBook{ID: 7, UserID: 1000, MakerID: 1001, ClassID: 9, SmallType: 0, Title: x("original photo"), Author: x("member"), Content: x("original body"), Image: x("upload/1000/a.png"), File: x("upload/1000/a.png"), Date: date}, category: &auth.WAPAlbumListSubject{ID: 5, SiteID: 1000, UserID: 1001, Name: x("original category")}}
	now := func() (time.Time, error) { return profile.envelope.clock, nil }
	visits := nativeVisitTestExecutor(t, func(NativeMemberVisitBinding, NativeMemberCountFrame) (NativeMemberVisitResult, error) {
		e := store.edge("visit-count")
		if e != nil {
			return NativeMemberVisitResult{RetryForbidden: true}, e
		}
		return nativeVisitConfirmed("daily"), nil
	}, func(NativeMemberVisitBinding, repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
		e := store.edge("visit-online")
		if e != nil {
			return NativeMemberVisitResult{RetryForbidden: true}, e
		}
		return nativeVisitConfirmed("online"), nil
	})
	service := NativeMemberAlbumService{Pages: pages, Store: store, Sessions: sessions, Gate: auth.NativeMemberPasswordGate{Now: now, CheckCode: x(""), PasswordPromptDisabled: x("1")}, Files: NativeAlbumFiles{Root: t.TempDir(), SiteRoot: t.TempDir(), BackupRoot: t.TempDir(), FontPath: filepath.Join(t.TempDir(), "configured-font.ttf")}, Visits: visits, Now: now, TickCount: func() (int32, error) { return 17, nil }, Content: func(_ context.Context, in NativeMemberAlbumContent) (string, error) { return in.Content.String(), nil }, ProfileURL: func(site, user, back string) (string, error) {
		return frontend.NativePageURL(frontend.MemberUserInfoPath + "?" + url.Values{"siteid": {site}, "touserid": {user}, "backurl": {back}}.Encode())
	}, UpgradeURL: func(page frontend.PageContext, target string) (string, error) {
		return target + "?" + url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}, "sid": {page.SID}, "ver": {"2"}}.Encode(), nil
	}, Downloads: NewNativeAlbumDownloads(), FilePathOptions: &WAPAlbumUploadFilePathOptions{WorkingDirectory: t.TempDir()}, SpoolOptions: &WAPAlbumUploadSpoolOptions{Directory: t.TempDir()}}
	service, e = NewNativeMemberAlbumService(service)
	if e != nil {
		t.Fatal(e)
	}
	return service, store, profile, session
}
func nativeAlbumServiceChainRequest(t *testing.T, kind frontend.MemberAlbumKind, method string, extra url.Values, session *ASPNETSession) *http.Request {
	t.Helper()
	target, e := frontend.MemberAlbumPath(kind)
	if e != nil {
		t.Fatal(e)
	}
	query := url.Values{"siteid": {"1000"}, "classid": {"9"}, "id": {"7"}, "smalltypeid": {"0"}, "touserid": {"1001"}}
	for key, value := range extra {
		query[key] = value
	}
	var r *http.Request
	if method == http.MethodPost {
		r = httptest.NewRequest(method, "http://example.test"+target, strings.NewReader(query.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(method, "http://example.test"+target+"?"+query.Encode(), nil)
	}
	token, e := legacy.EncodeSIDPayload("1000_8_1001_unused_1111111111111111")
	if e != nil {
		t.Fatal(e)
	}
	r.AddCookie(&http.Cookie{Name: "sidexample", Value: token + "-5-2-0-0-320"})
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	r.RemoteAddr = "198.51.100.7:3210"
	return r
}
func nativeAlbumChainRun(t *testing.T, s NativeMemberAlbumService, r *http.Request, kind frontend.MemberAlbumKind) (frontend.MemberAlbumResult, error) {
	t.Helper()
	if r.Method == http.MethodPost {
		return s.SubmitMemberAlbumPage(context.Background(), r, kind)
	}
	return s.LoadMemberAlbumPage(context.Background(), r, kind)
}

func TestNativeMemberAlbumFourteenKindsUseActualServiceDispatch(t *testing.T) {
	cases := []struct {
		kind  frontend.MemberAlbumKind
		stage string
	}{{frontend.MemberAlbumOverview, "list-photos"}, {frontend.MemberAlbumList, "count-photos"}, {frontend.MemberAlbumPublicList, "count-photos"}, {frontend.MemberAlbumSearch, ""}, {frontend.MemberAlbumDetail, "album-click"}, {frontend.MemberAlbumUpload, "categories"}, {frontend.MemberAlbumEdit, "read-photo"}, {frontend.MemberAlbumMove, "categories"}, {frontend.MemberAlbumDelete, ""}, {frontend.MemberAlbumCategories, "categories"}, {frontend.MemberAlbumCategoryEdit, "read-category"}, {frontend.MemberAlbumCategoryDelete, ""}, {frontend.MemberAlbumReplies, "list-replies"}, {frontend.MemberAlbumResize, ""}}
	for _, item := range cases {
		t.Run(string(item.kind), func(t *testing.T) {
			s, store, profile, session := nativeAlbumServiceChainSource(t)
			extra := url.Values{"path": {"images/original.png"}}
			if item.kind == frontend.MemberAlbumCategoryEdit {
				extra.Set("id", "5")
			}
			r := nativeAlbumServiceChainRequest(t, item.kind, http.MethodGet, extra, session)
			result, e := nativeAlbumChainRun(t, s, r, item.kind)
			if e != nil || result.Status != http.StatusOK || result.View.Kind != item.kind {
				t.Fatalf("result=%+v stages=%v error=%v", result, store.stages, e)
			}
			if profile.profileReads != 1 {
				t.Fatalf("initial native48 profile reads=%d", profile.profileReads)
			}
			if item.stage != "" && !slices.Contains(store.stages, item.stage) {
				t.Fatalf("dispatch never reached %s: %v", item.stage, store.stages)
			}
			if item.kind == frontend.MemberAlbumResize && slices.Contains(store.stages, "read-photo") {
				t.Fatal("picDIY invented book membership")
			}
			var body bytes.Buffer
			if e := frontend.RenderMemberAlbum(&body, result.View); e != nil {
				t.Fatal(e)
			}
			if !strings.Contains(body.String(), `data-album-kind="`+string(item.kind)+`"`) {
				t.Fatal("renderer did not receive actual dispatch view")
			}
		})
	}
}

func TestNativeMemberAlbumMoveGetKeepsRawIDWithoutBookOrOwner(t *testing.T) {
	// GetRequestValue accepts these separators without normalizing the raw ID.
	for _, id := range []string{"", "1-2", "-1", "0007"} {
		t.Run(id, func(t *testing.T) {
			s, store, _, session := nativeAlbumServiceChainSource(t)
			store.book = nil
			result, e := s.LoadMemberAlbumPage(context.Background(), nativeAlbumServiceChainRequest(t, frontend.MemberAlbumMove, http.MethodGet, url.Values{"id": {id}}, session), frontend.MemberAlbumMove)
			if e != nil || result.View.RecordID != id || result.View.Editor == nil || result.View.Admission == nil || result.View.Admission.Owner || result.View.Admission.TargetUserID != "" || slices.Contains(store.stages, "read-photo") {
				t.Fatalf("result=%+v stages=%v error=%v", result, store.stages, e)
			}
			if !slices.Equal(store.stages, []string{"categories", "classes"}) {
				t.Fatalf("move GET order=%v", store.stages)
			}
		})
	}
}

func TestNativeMemberAlbumEditAndMovePreserveOptionReadOrder(t *testing.T) {
	for _, kind := range []frontend.MemberAlbumKind{frontend.MemberAlbumEdit, frontend.MemberAlbumMove} {
		t.Run(string(kind), func(t *testing.T) {
			s, store, _, session := nativeAlbumServiceChainSource(t)
			result, e := nativeAlbumChainRun(t, s, nativeAlbumServiceChainRequest(t, kind, http.MethodGet, url.Values{"action": {"gomod"}, "book_title": {"changed"}, "book_content": {"body"}, "book_img": {"upload/1000/a.png"}, "book_file": {"upload/1000/a.png"}, "smalltypeid": {"0"}, "tosmalltypeid": {"0"}, "toclassid": {"9"}, "ishidden": {"0"}}, session), kind)
			want := []string{"read-photo", "classes", "categories", "album-photo-update"}
			if kind == frontend.MemberAlbumMove {
				want = []string{"categories", "classes", "read-photo", "album-photo-update"}
			}
			if e != nil || result.View.Outcome != frontend.MemberAlbumSuccess || !slices.Equal(store.stages, want) {
				t.Fatalf("result=%+v stages=%v error=%v", result, store.stages, e)
			}
		})
	}
}

func TestNativeMemberAlbumOriginalEmptyInfoConfirmationUsesGoPlusIncomingAction(t *testing.T) {
	for _, item := range []struct {
		kind   frontend.MemberAlbumKind
		action string
	}{{frontend.MemberAlbumDelete, ""}, {frontend.MemberAlbumDelete, "del"}, {frontend.MemberAlbumDelete, "delall"}, {frontend.MemberAlbumDelete, "godelall"}, {frontend.MemberAlbumCategoryDelete, ""}, {frontend.MemberAlbumCategoryDelete, "del"}, {frontend.MemberAlbumCategoryDelete, "delall"}} {
		t.Run(string(item.kind)+"-"+item.action, func(t *testing.T) {
			s, store, _, session := nativeAlbumServiceChainSource(t)
			result, e := nativeAlbumChainRun(t, s, nativeAlbumServiceChainRequest(t, item.kind, http.MethodGet, url.Values{"action": {item.action}}, session), item.kind)
			if e != nil || result.View.Outcome != frontend.MemberAlbumConfirm || result.View.Confirmation == nil || result.View.Confirmation.Method != "get" || result.View.Confirmation.SourceAction != item.action || len(store.stages) != 0 {
				t.Fatalf("result=%+v stages=%v error=%v", result, store.stages, e)
			}
			action := ""
			for _, field := range result.View.Confirmation.HiddenFields {
				if field.Name == "action" {
					action = field.Value
				}
				if field.Name == "csrf" {
					t.Fatal("invented mutation gate")
				}
			}
			if action != "go"+item.action {
				t.Fatal(action)
			}
		})
	}
}

func TestNativeMemberAlbumCategoryEditUsesOnlyOriginalInitialRead(t *testing.T) {
	s, store, _, session := nativeAlbumServiceChainSource(t)
	result, e := nativeAlbumChainRun(t, s, nativeAlbumServiceChainRequest(t, frontend.MemberAlbumCategoryEdit, http.MethodGet, url.Values{"id": {"5"}, "action": {"gomod"}, "subjectname": {"changed category"}, "ordernum": {"2"}}, session), frontend.MemberAlbumCategoryEdit)
	if e != nil || result.View.Outcome != frontend.MemberAlbumSuccess || !slices.Equal(store.stages, []string{"read-category", "album-category-edit"}) {
		t.Fatalf("result=%+v stages=%v error=%v", result, store.stages, e)
	}
}

func TestNativeMemberAlbumOriginalGetWritesNeedNoMutationCSRF(t *testing.T) {
	cases := []struct {
		kind  frontend.MemberAlbumKind
		extra url.Values
		stage string
	}{{frontend.MemberAlbumEdit, url.Values{"action": {"gomod"}, "book_title": {"changed title"}, "book_content": {"changed body"}, "book_img": {"upload/1000/a.png"}, "book_file": {"upload/1000/a.png"}, "toclassid": {"9"}, "ishidden": {"0"}}, "album-photo-update"}, {frontend.MemberAlbumMove, url.Values{"action": {"gomod"}, "tosmalltypeid": {"0"}, "toclassid": {"9"}}, "album-photo-update"}, {frontend.MemberAlbumDelete, url.Values{"action": {"godel"}}, "album-photo-delete"}, {frontend.MemberAlbumCategories, url.Values{"action": {"goadd"}, "subjectname": {"new category"}, "ordernum": {"2"}}, "album-category-add"}, {frontend.MemberAlbumCategoryEdit, url.Values{"action": {"gomod"}, "id": {"5"}, "subjectname": {"changed category"}, "ordernum": {"2"}}, "album-category-edit"}, {frontend.MemberAlbumCategoryDelete, url.Values{"action": {"godel"}, "id": {"5"}}, "album-category-delete"}, {frontend.MemberAlbumCategoryDelete, url.Values{"action": {"godelall"}, "id": {"0"}}, "album-category-clear"}, {frontend.MemberAlbumDetail, url.Values{"action": {"addhead"}}, "album-avatar"}, {frontend.MemberAlbumUpload, url.Values{"action": {"gomod"}, "num": {"0"}, "book_title": {"empty file list"}, "book_content": {"body"}, "toclassid": {"9"}, "ishidden": {"0"}}, "album-photo-insert"}}
	for _, item := range cases {
		t.Run(string(item.kind)+"-"+item.stage, func(t *testing.T) {
			s, store, _, session := nativeAlbumServiceChainSource(t)
			if item.kind == frontend.MemberAlbumMove {
				store.book.UserID = 2000
				store.book.MakerID = 43
			}
			if item.kind == frontend.MemberAlbumDetail {
				store.book.UserID = 2000
			}
			r := nativeAlbumServiceChainRequest(t, item.kind, http.MethodGet, item.extra, session)
			result, e := nativeAlbumChainRun(t, s, r, item.kind)
			if e != nil || result.View.Outcome != frontend.MemberAlbumSuccess || result.View.Receipt == nil || !result.View.Receipt.ReadBackVerified || !slices.Contains(store.stages, item.stage) {
				t.Fatalf("result=%+v stages=%v error=%v", result, store.stages, e)
			}
			if item.kind == frontend.MemberAlbumMove && result.View.Admission.Owner {
				t.Fatal("move fabricated ownership")
			}
			if item.kind == frontend.MemberAlbumUpload && (result.View.RecordID != "77" || len(result.View.Editor.UploadAddresses) != 0) {
				t.Fatal("empty filename success invented addresses or row")
			}
			if r.URL.Query().Has("csrf") {
				t.Fatal("fixture used a new mutation gate")
			}
		})
	}
}

func TestNativeMemberAlbumOriginalSignedNumRetainsBaseForm(t *testing.T) {
	for _, num := range []string{"-1", "0", "1025"} {
		t.Run(num, func(t *testing.T) {
			s, _, _, session := nativeAlbumServiceChainSource(t)
			result, e := s.LoadMemberAlbumPage(context.Background(), nativeAlbumServiceChainRequest(t, frontend.MemberAlbumUpload, http.MethodGet, url.Values{"num": {num}}, session), frontend.MemberAlbumUpload)
			if e != nil || result.View.Editor == nil || result.View.Editor.Form == nil || result.View.Editor.NumberForm.Fields[0].Value != num {
				t.Fatalf("result=%+v error=%v", result, e)
			}
			slots := 0
			if num == "1025" {
				slots = 1025
			}
			if result.View.Editor.FileSlots != slots {
				t.Fatal(result.View.Editor.FileSlots)
			}
			for _, field := range result.View.Editor.Form.HiddenFields {
				if field.Name == "csrf" {
					t.Fatal("new mutation csrf")
				}
				if field.Name == "num" && field.Value != num {
					t.Fatal("signed num was normalized")
				}
			}
		})
	}
}

func TestNativeMemberAlbumReplyUsesFormActionAndPreservesOrder(t *testing.T) {
	s, store, _, session := nativeAlbumServiceChainSourceWithDetailCount(t, "1")
	get := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumReplies, http.MethodGet, url.Values{"action": {"add"}, "content": {"must not submit"}}, session)
	if _, e := nativeAlbumChainRun(t, s, get, frontend.MemberAlbumReplies); e != nil {
		t.Fatal(e)
	}
	if store.reply != nil {
		t.Fatal("Book_Re accepted Query.action as Form.action")
	}
	store.stages = nil
	post := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumReplies, http.MethodPost, url.Values{"action": {"add"}, "content": {"abcdefghijk"}}, session)
	result, e := nativeAlbumChainRun(t, s, post, frontend.MemberAlbumReplies)
	if e != nil || result.View.Outcome != frontend.MemberAlbumSuccess || store.reply == nil || store.reply.Content.String() != "abcdefghijk" {
		t.Fatalf("result=%+v stages=%v error=%v", result, store.stages, e)
	}
	want := []string{"album-reply-counter", "album-reply-insert", "visit-count", "visit-online", "count-replies", "list-replies"}
	if !slices.Equal(store.stages, want) {
		t.Fatalf("stages=%v", store.stages)
	}
	content, ok := session.GetText("content")
	if !ok || content.String() != "abcdefghijk" {
		t.Fatal("session content changed after Visit truncation")
	}
}

func TestNativeMemberAlbumPasswordContinuationRestoresGetWriteOnce(t *testing.T) {
	s, store, _, session := nativeAlbumServiceChainSource(t)
	s.Gate.PasswordPromptDisabled = legacy.TextFromString("0")
	r := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumCategories, http.MethodGet, url.Values{"action": {"goadd"}, "subjectname": {"suspended category"}, "ordernum": {"3"}}, session)
	prompt, e := nativeAlbumChainRun(t, s, r, frontend.MemberAlbumCategories)
	if e != nil || prompt.View.Outcome != frontend.MemberAlbumPasswordRequired || prompt.View.PasswordPrompt == nil || len(store.stages) != 0 {
		t.Fatalf("prompt=%+v stages=%v error=%v", prompt, store.stages, e)
	}
	form := url.Values{"go": {"Confirm"}}
	for _, field := range prompt.View.PasswordPrompt.HiddenFields {
		form.Set(field.Name, field.Value)
	}
	resume := func(password string) (frontend.MemberAlbumResult, error) {
		copy := url.Values{}
		for key, values := range form {
			copy[key] = slices.Clone(values)
		}
		copy.Set("needpassword", password)
		request := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumCategories, http.MethodPost, nil, session)
		request.URL.RawQuery = ""
		request.Body = ioNativeAlbumBody(copy.Encode())
		request.ContentLength = int64(len(copy.Encode()))
		return nativeAlbumChainRun(t, s, request, frontend.MemberAlbumCategories)
	}
	rejected, e := resume("wrong")
	if e != nil || rejected.View.Outcome != frontend.MemberAlbumPasswordRejected || len(store.stages) != 0 {
		t.Fatalf("rejected=%+v error=%v", rejected, e)
	}
	accepted, e := resume("secret")
	if e != nil || accepted.View.Outcome != frontend.MemberAlbumSuccess || store.category.Name.String() != "suspended category" {
		t.Fatalf("accepted=%+v stages=%v error=%v", accepted, store.stages, e)
	}
	count := len(store.stages)
	if _, e := resume("secret"); e == nil || len(store.stages) != count {
		t.Fatal("consumed continuation replayed original SQL")
	}
}

type nativeAlbumChainReadCloser struct{ *strings.Reader }

func (nativeAlbumChainReadCloser) Close() error { return nil }
func ioNativeAlbumBody(value string) nativeAlbumChainReadCloser {
	return nativeAlbumChainReadCloser{strings.NewReader(value)}
}

func TestNativeMemberAlbumPartialReplyFailureKeepsActualReceipts(t *testing.T) {
	s, store, _, session := nativeAlbumServiceChainSource(t)
	marker := errors.New("test reply insert failure")
	store.fail["album-reply-insert"] = marker
	result, e := nativeAlbumChainRun(t, s, nativeAlbumServiceChainRequest(t, frontend.MemberAlbumReplies, http.MethodPost, url.Values{"action": {"add"}, "content": {"partial reply"}}, session), frontend.MemberAlbumReplies)
	var failure *NativeMemberAlbumError
	if !errors.As(e, &failure) || !errors.Is(e, marker) || !failure.RetryForbidden || len(failure.Receipts) != 2 || !failure.Receipts[0].Committed || failure.Receipts[1].Committed || result.View.Receipt != nil {
		t.Fatalf("result=%+v failure=%+v error=%v", result, failure, e)
	}
	if _, ok := session.GetText("content"); ok {
		t.Fatal("failed insert updated session")
	}
	if slices.Contains(store.stages, "visit-count") {
		t.Fatal("failed insert ran Visit")
	}
}

func nativeAlbumChainSiteImage(t *testing.T, root string) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var data bytes.Buffer
	if e := png.Encode(&data, img); e != nil {
		t.Fatal(e)
	}
	name := "images/original.png"
	if e := os.MkdirAll(filepath.Join(root, "images"), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), data.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	return name
}

func TestNativeMemberAlbumResizeUsesSiteRootAndBinaryBeforeVisit(t *testing.T) {
	s, store, _, session := nativeAlbumServiceChainSourceWithDetailCount(t, "1")
	source := nativeAlbumChainSiteImage(t, s.Files.SiteRoot)
	request := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumResize, http.MethodPost, url.Values{"action": {"gomod"}, "path": {"images/../" + source}, "id": {"1-2"}, "swidth": {"2"}, "sheight": {"2"}}, session)
	recorder := httptest.NewRecorder()
	written, e := s.ServeNativeMemberAlbumResize(recorder, request)
	if e != nil || !written || recorder.Code != http.StatusOK || !strings.HasPrefix(recorder.Header().Get("Content-Type"), "image/png") {
		t.Fatalf("written=%v headers=%v error=%v", written, recorder.Header(), e)
	}
	if _, e := png.Decode(bytes.NewReader(recorder.Body.Bytes())); e != nil {
		t.Fatal("binary included HTML or was not generated image")
	}
	if !slices.Equal(store.stages, []string{"elapsed", "visit-count", "visit-online"}) {
		t.Fatalf("resize stages=%v", store.stages)
	}
}
func TestNativeMemberAlbumResizeWriteFailureDoesNotRenderOrVisit(t *testing.T) {
	s, store, _, session := nativeAlbumServiceChainSource(t)
	source := nativeAlbumChainSiteImage(t, s.Files.SiteRoot)
	marker := errors.New("test socket failure")
	writer := &nativeAlbumChainFailedWriter{header: http.Header{}, failure: marker}
	written, e := s.ServeNativeMemberAlbumResize(writer, nativeAlbumServiceChainRequest(t, frontend.MemberAlbumResize, http.MethodGet, url.Values{"action": {"gomod"}, "path": {source}, "swidth": {"2"}, "sheight": {"2"}}, session))
	var failure *NativeMemberAlbumError
	if !written || !errors.As(e, &failure) || !errors.Is(e, marker) || len(failure.Receipts) != 1 || !failure.Receipts[0].Committed || !failure.Receipts[0].ReadBackVerified || !failure.RetryForbidden || writer.writes != 1 || slices.Contains(store.stages, "visit-count") {
		t.Fatalf("written=%v stages=%v failure=%+v error=%v", written, store.stages, failure, e)
	}
}

type nativeAlbumChainFailedWriter struct {
	header  http.Header
	failure error
	writes  int
}

func (w *nativeAlbumChainFailedWriter) Header() http.Header { return w.header }
func (w *nativeAlbumChainFailedWriter) WriteHeader(int)     {}
func (w *nativeAlbumChainFailedWriter) Write(data []byte) (int, error) {
	w.writes++
	return min(1, len(data)), w.failure
}

func TestNativeMemberAlbumSiteRootMappingOnlyRestrictsRootEscape(t *testing.T) {
	for _, value := range []string{"images/a.png", "/images/a.png", "images/../images/a.png", "album/other.png"} {
		got, e := nativeAlbumSiteRelativePath(value)
		if e != nil || got == "" {
			t.Fatalf("%q => %q: %v", value, got, e)
		}
	}
	for _, value := range []string{"../outside.png", "images/../../outside.png", "\x00"} {
		if _, e := nativeAlbumSiteRelativePath(value); e == nil {
			t.Fatalf("root escape accepted %q", value)
		}
	}
}
func TestNativeMemberAlbumOriginalRequestBudgetIgnoresAdditionalCallerLimits(t *testing.T) {
	options := nativeAlbumOriginalSpoolOptions(WAPAlbumUploadSpoolOptions{Directory: t.TempDir(), MaxRequestBytes: 1, MaxFormBytes: 1, MaxParts: 1})
	if options.MaxRequestBytes != 2097151*1024 || options.MaxFormBytes != options.MaxRequestBytes || options.MaxParts != 2147483647 {
		t.Fatal(options)
	}
}

func TestNativeMemberAlbumStreamingMultipartUsesRealServiceFilesAndReceipts(t *testing.T) {
	s, store, profile, session := nativeAlbumServiceChainSource(t)
	profile.envelope.site.MaxFileSize = 2000
	s.FilePathOptions = nil
	var observed NativeMemberAlbumObservation
	s.Observe = func(value NativeMemberAlbumObservation) { observed = value }
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, value := range map[string]string{"siteid": "1000", "classid": "9", "action": "gomod", "num": "1", "book_title": "streamed upload", "book_content": "body", "toclassid": "9", "smalltypeid": "0", "ishidden": "0"} {
		if e := writer.WriteField(name, value); e != nil {
			t.Fatal(e)
		}
	}
	file, e := writer.CreateFormFile("book_file", `C:\fakepath\first.txt`)
	if e != nil {
		t.Fatal(e)
	}
	payload := bytes.Repeat([]byte("stream"), 200000)
	if _, e := file.Write(payload); e != nil {
		t.Fatal(e)
	}
	if e := writer.Close(); e != nil {
		t.Fatal(e)
	}
	request := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumUpload, http.MethodPost, nil, session)
	request.Body = ioNativeAlbumBytes(body.Bytes())
	request.ContentLength = int64(body.Len())
	request.Header.Set("Content-Type", writer.FormDataContentType())
	result, e := nativeAlbumChainRun(t, s, request, frontend.MemberAlbumUpload)
	if e != nil || result.View.Outcome != frontend.MemberAlbumSuccess || len(result.View.Editor.UploadAddresses) != 1 || store.book == nil || profile.profileReads != 1 {
		t.Fatalf("result=%+v stages=%v observation=%+v error=%v", result, store.stages, observed, e)
	}
	var saved *auth.NativeAlbumReceipt
	for i := range observed.Receipts {
		if observed.Receipts[i].Stage == "album-file-save" {
			saved = &observed.Receipts[i]
		}
	}
	if saved == nil || !saved.Attempted || !saved.Committed || !saved.ReadBackVerified || saved.Bytes != int64(len(payload)) || saved.AfterSHA256 != nativeAlbumSHA(payload) {
		t.Fatalf("actual streamed receipt=%+v", saved)
	}
	data, e := os.ReadFile(filepath.Join(s.Files.Root, filepath.FromSlash(saved.Path)))
	if e != nil || !bytes.Equal(data, payload) {
		t.Fatal("uploaded physical file was not the request stream")
	}
	if len(observed.SwallowedImageErrors) != 1 {
		t.Fatal("non-image first thumbnail failure was not retained separately")
	}
	if len(store.stages) == 0 || !slices.Contains(store.stages, "album-action8") {
		t.Fatal("real upload never reached initial snapshot Action8")
	}
}

type nativeAlbumChainBytesCloser struct{ *bytes.Reader }

func (nativeAlbumChainBytesCloser) Close() error { return nil }
func ioNativeAlbumBytes(value []byte) nativeAlbumChainBytesCloser {
	return nativeAlbumChainBytesCloser{bytes.NewReader(value)}
}
func TestNativeMemberAlbumUploadExtensionIsPortableWithoutOpeningClientPaths(t *testing.T) {
	for _, item := range []struct{ value, want string }{{"a.txt", ".txt"}, {`C:\fakepath\a.JPG`, ".JPG"}, {"/tmp/a.png", ".png"}, {"a.txt. ", ".txt"}} {
		got, e := nativeAlbumUploadFileExtension(legacy.TextFromString(item.value))
		if e != nil || got.String() != item.want {
			t.Fatalf("%q => %q: %v", item.value, got.String(), e)
		}
	}
}
