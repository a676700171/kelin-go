package frontend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

var memberAlbumFixtureKinds = []MemberAlbumKind{MemberAlbumOverview, MemberAlbumList, MemberAlbumPublicList, MemberAlbumSearch, MemberAlbumDetail, MemberAlbumUpload, MemberAlbumEdit, MemberAlbumMove, MemberAlbumDelete, MemberAlbumCategories, MemberAlbumCategoryEdit, MemberAlbumCategoryDelete, MemberAlbumReplies, MemberAlbumResize}

func memberAlbumFixtureLink(key, target string, extra map[string]string) BookListLink {
	q := url.Values{"siteid": {"1000"}, "classid": {"0"}}
	for k, v := range extra {
		q.Set(k, v)
	}
	return BookListLink{Key: key, Label: key, URL: target + "?" + q.Encode()}
}

func memberAlbumFixtureForm(view MemberAlbumView, target, method, encoding, action string, specs []memberAlbumFieldSpec, order []string, extra map[string]string, csrf bool) *MemberAlbumForm {
	context := map[string]string{"action": action, "siteid": view.SiteID, "classid": view.ClassID, "sid": view.SID, "id": view.RecordID, "page": view.OriginalPage, "lpage": view.OriginalPage, "smalltypeid": view.SmallTypeID, "favtypeid": view.SmallTypeID, "backurl": view.BackURL, "touserid": view.Admission.TargetUserID}
	for k, v := range extra {
		context[k] = v
	}
	form := &MemberAlbumForm{Name: "go", ActionURL: target, Method: method, Encoding: encoding, SubmitName: "bt", SubmitLabel: "Submit original"}
	for _, k := range order {
		form.HiddenFields = append(form.HiddenFields, NativeHiddenField{Name: k, Value: context[k]})
	}
	// Ordinary original forms have no mutation CSRF; gate fixtures are separate.
	for _, spec := range specs {
		f := MemberAlbumField{Name: spec.name, Label: spec.name, Kind: spec.kind, Size: spec.size, Rows: spec.rows, MaxLength: spec.max, Value: "Original <value>"}
		if spec.kind == "file" {
			f.Value = ""
		}
		if spec.kind == "select" {
			f.Value = "0"
			f.Options = []MemberAlbumOption{{Value: "0", Label: "Original option", Selected: true}}
		}
		form.Fields = append(form.Fields, f)
	}
	return form
}

func memberAlbumFixtureConfirmation(view MemberAlbumView, target, action string, order []string) *MemberAlbumConfirmation {
	f := memberAlbumFixtureForm(view, target, "get", "", action, nil, order, nil, false)
	sourceAction := ""
	if action == "godel" {
		sourceAction = "del"
	}
	if action == "godelall" {
		sourceAction = "delall"
	}
	return &MemberAlbumConfirmation{Method: f.Method, ActionURL: f.ActionURL, SourceAction: sourceAction, Label: "Original confirmation", HiddenFields: f.HiddenFields}
}

func memberAlbumFixture(kind MemberAlbumKind, variant string) MemberAlbumView {
	view := MemberAlbumView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "member-cookie-sid", Lang: "0", SiteName: "Original site",
		Navigation: &NativeAccountNavigation{State: NativeAccountMember, LoginURL: LoginPath + "?siteid=1000", MyFileURL: MyFilePath + "?siteid=1000", LogoutURL: LogoutPath + "?siteid=1000", RegistrationPendingReason: "Unavailable"}},
		Kind: kind, Outcome: MemberAlbumReady, Variant: variant, Title: "Original album", RecordID: "7", SmallTypeID: "3", OriginalPage: "2", BackURL: MyFilePath + "?siteid=1000",
		Admission:   &MemberAlbumAdmission{ActorUserID: "42", TargetUserID: "42", Granted: true, Owner: true},
		ReturnLinks: []BookListLink{memberAlbumFixtureLink("return", MemberAlbumOverviewPath, map[string]string{"touserid": "42"}), memberAlbumFixtureLink("home", "/wapindex.html", nil)}}
	photo := MemberAlbumPhoto{ID: "7", IndexText: "8", Title: "Photo 7", Clicks: "9", Replies: "2", UploadedAt: "11-17 21:00",
		Detail: memberAlbumFixtureLink("detail", MemberAlbumDetailPath, map[string]string{"id": "7"}), Thumbnail: MemberAlbumImage{URL: "/album/upload/p7.jpg", Alt: "Original photo"},
		Images: []MemberAlbumImage{{URL: "/album/upload/p7.jpg", Alt: "Original photo"}}}
	category := MemberAlbumCategory{ID: "3", Order: "2", Title: "Original category", Link: memberAlbumFixtureLink("category", MemberAlbumListPath, map[string]string{"smalltypeid": "3", "touserid": "42"})}
	reply := MemberAlbumReply{Floor: "2", Date: "11-17 21:01", Author: memberAlbumFixtureLink("author", "/bbs/userinfo.html", map[string]string{"touserid": "99"}), ContentHTML: "<p>Original <b>reply</b></p>"}
	target, _ := MemberAlbumPath(kind)
	switch kind {
	case MemberAlbumOverview:
		upload := memberAlbumFixtureLink("upload", MemberAlbumUploadPath, nil)
		add := memberAlbumFixtureLink("add-category", MemberAlbumCategoriesPath, nil)
		view.Overview = &MemberAlbumOverviewView{Recent: []MemberAlbumPhoto{photo}, Categories: []MemberAlbumCategory{category}, DefaultCategory: memberAlbumFixtureLink("default", MemberAlbumListPath, map[string]string{"smalltypeid": "0", "touserid": "42"}), ViewAll: memberAlbumFixtureLink("all", MemberAlbumListPath, map[string]string{"smalltypeid": "3", "touserid": "42"}), Upload: &upload, AddCategory: &add}
	case MemberAlbumList:
		move := memberAlbumFixtureLink("move", MemberAlbumMovePath, map[string]string{"id": "7"})
		edit := memberAlbumFixtureLink("edit", MemberAlbumEditPath, map[string]string{"id": "7"})
		del := memberAlbumFixtureLink("delete", MemberAlbumDeletePath, map[string]string{"id": "7"})
		photo.Move, photo.Edit, photo.Delete = &move, &edit, &del
		method := "post"
		if variant == "TEXT" {
			method = "get"
		}
		view.List = &MemberAlbumListView{Rows: []MemberAlbumPhoto{photo}, Search: memberAlbumFixtureForm(view, target, method, "", "class", []memberAlbumFieldSpec{{"key", "text", 5, 0, 0}}, []string{"action", "siteid", "classid", "touserid", "backurl", "smalltypeid", "sid"}, nil, false)}
	case MemberAlbumPublicList:
		upload := memberAlbumFixtureLink("upload", MemberAlbumUploadPath, nil)
		view.List = &MemberAlbumListView{LayoutKind: "6*130*0", Rows: []MemberAlbumPhoto{photo}, Upload: &upload, Navigation: []BookListLink{memberAlbumFixtureLink("all-photos", target, nil)}}
		if variant == "TEXT" {
			view.List.Search = memberAlbumFixtureForm(view, target, "get", "", "", []memberAlbumFieldSpec{{"sort", "select", 0, 0, 0}}, []string{"siteid"}, nil, false)
			view.List.Search.Name = "sort"
			view.List.Search.SubmitName = ""
		}
	case MemberAlbumSearch:
		form := memberAlbumFixtureForm(view, MemberAlbumPublicListPath, "get", "", "search", []memberAlbumFieldSpec{{"key", "text", 0, 0, 0}, {"type", "select", 0, 0, 0}}, []string{"action", "siteid", "classid", "sid"}, nil, false)
		form.SubmitName = ""
		form.Fields[1].Value = "title"
		form.Fields[1].Options = []MemberAlbumOption{{Value: "title", Label: "Title", Selected: true}, {Value: "author", Label: "Author"}, {Value: "days", Label: "Days"}}
		view.List = &MemberAlbumListView{Search: form}
	case MemberAlbumDetail:
		view.Title = photo.Title
		download := memberAlbumFixtureLink("custom-download", MemberAlbumResizePath, map[string]string{"id": "7", "path": "album\\upload\\p7.jpg"})
		image := photo.Images[0]
		image.Download = &download
		image.SetAvatar = memberAlbumFixtureConfirmation(view, target, "addhead", []string{"action", "siteid", "classid", "id", "sid"})
		form := memberAlbumFixtureReplyForm(view, target, variant, true)
		more := memberAlbumFixtureLink("more", MemberAlbumRepliesPath, map[string]string{"id": "7"})
		view.Detail = &MemberAlbumDetailView{Title: photo.Title, Author: memberAlbumFixtureLink("author", "/bbs/userinfo.html", map[string]string{"touserid": "42"}), AuthorAlbum: memberAlbumFixtureLink("author-album", MemberAlbumOverviewPath, map[string]string{"touserid": "42"}), UploadedAt: photo.UploadedAt, Clicks: photo.Clicks, ContentHTML: "<p>Original introduction</p>", Images: []MemberAlbumImage{image}, ReplyForm: form, Replies: []MemberAlbumReply{reply}, MoreReplies: &more}
	case MemberAlbumUpload:
		if variant == "TEXT" {
			upgrade := memberAlbumFixtureLink("upgrade", target, map[string]string{"ver": "2"})
			view.Editor = &MemberAlbumEditorView{Upgrade: &upgrade}
			break
		}
		specs := []memberAlbumFieldSpec{{"book_title", "text", 0, 0, 0}, {"book_content", "textarea", 0, 5, 0}, {"swidth", "text", 5, 0, 0}, {"sheight", "text", 5, 0, 0}, {"smalltypeid", "select", 0, 0, 0}, {"toclassid", "select", 0, 0, 0}, {"ishidden", "select", 0, 0, 0}, {"book_file", "file", 0, 0, 0}, {"book_file", "file", 0, 0, 0}}
		view.Editor = &MemberAlbumEditorView{FileSlots: 2, NumberForm: memberAlbumFixtureForm(view, target, "get", "", "go", []memberAlbumFieldSpec{{"num", "text", 2, 0, 0}}, []string{"action", "classid", "siteid", "smalltypeid", "sid"}, nil, false), Form: memberAlbumFixtureForm(view, target, "post", "multipart/form-data", "gomod", specs, []string{"action", "classid", "siteid", "num", "sid"}, map[string]string{"num": "2"}, true)}
	case MemberAlbumEdit:
		view.Editor = &MemberAlbumEditorView{Form: memberAlbumFixtureForm(view, target, "post", "", "gomod", []memberAlbumFieldSpec{{"book_title", "text", 0, 0, 0}, {"book_content", "text", 0, 0, 0}, {"smalltypeid", "select", 0, 0, 0}, {"toclassid", "select", 0, 0, 0}, {"ishidden", "select", 0, 0, 0}, {"book_img", "text", 0, 0, 0}, {"book_file", "text", 0, 0, 0}}, []string{"action", "id", "classid", "siteid", "page", "sid"}, nil, true)}
	case MemberAlbumMove:
		view.Editor = &MemberAlbumEditorView{Form: memberAlbumFixtureForm(view, target, "post", "", "gomod", []memberAlbumFieldSpec{{"tosmalltypeid", "select", 0, 0, 0}, {"toclassid", "select", 0, 0, 0}}, []string{"action", "id", "classid", "siteid", "page", "smalltypeid", "sid"}, nil, true)}
	case MemberAlbumDelete, MemberAlbumCategoryDelete:
		typeName := "smalltypeid"
		if kind == MemberAlbumCategoryDelete {
			typeName = "favtypeid"
		}
		view.Outcome = MemberAlbumConfirm
		view.Confirmation = memberAlbumFixtureConfirmation(view, target, "godel", []string{"action", "siteid", "classid", "id", "page", typeName, "backurl", "sid"})
	case MemberAlbumCategories:
		edit := memberAlbumFixtureLink("edit", MemberAlbumCategoryEditPath, map[string]string{"id": "3"})
		del := memberAlbumFixtureLink("delete", MemberAlbumCategoryDeletePath, map[string]string{"id": "3"})
		clear := memberAlbumFixtureLink("clear", MemberAlbumCategoryDeletePath, map[string]string{"action": "delall"})
		category.Edit, category.Delete = &edit, &del
		view.Categories = &MemberAlbumCategoryView{Rows: []MemberAlbumCategory{category}, Clear: &clear, Form: memberAlbumFixtureForm(view, target, "post", "", "goadd", []memberAlbumFieldSpec{{"subjectname", "text", 0, 0, 0}, {"ordernum", "text", 5, 0, 0}}, []string{"action", "siteid", "classid", "backurl", "sid"}, nil, true)}
	case MemberAlbumCategoryEdit:
		view.Categories = &MemberAlbumCategoryView{Form: memberAlbumFixtureForm(view, target, "post", "", "gomod", []memberAlbumFieldSpec{{"subjectname", "text", 0, 0, 0}, {"ordernum", "text", 5, 0, 0}}, []string{"action", "siteid", "classid", "id", "backurl", "sid"}, nil, true)}
	case MemberAlbumReplies:
		view.Replies = &MemberAlbumRepliesView{Form: memberAlbumFixtureReplyForm(view, target, variant, false), Rows: []MemberAlbumReply{reply}}
	case MemberAlbumResize:
		original := BookListLink{Key: "original", Label: "Original download", URL: "/album/upload/p7.jpg"}
		selected := "album\\upload\\p7.jpg"
		view.Editor = &MemberAlbumEditorView{OriginalDownload: &original, Form: memberAlbumFixtureForm(view, target, "post", "", "gomod", []memberAlbumFieldSpec{{"swidth", "text", 3, 0, 0}, {"sheight", "text", 3, 0, 0}}, []string{"action", "classid", "siteid", "lpage", "id", "path", "sid"}, map[string]string{"path": selected}, true)}
		for _, size := range []string{"128x128", "128x160", "208x208", "220x176", "240x320", "480x800", "640x800"} {
			dimensions := strings.Split(size, "x")
			view.Editor.GeneratedDownloads = append(view.Editor.GeneratedDownloads, memberAlbumFixtureLink(size, target, map[string]string{"action": "gomod", "id": "7", "path": selected, "swidth": dimensions[0], "sheight": dimensions[1]}))
		}
	}
	if view.Editor != nil && view.Editor.NumberForm != nil {
		view.Editor.NumberForm.Fields[0].Value = "2"
	}
	return view
}

func memberAlbumFixtureReplyForm(view MemberAlbumView, target, variant string, detail bool) *MemberAlbumForm {
	kind, rows, max := "textarea", 5, 0
	if variant == "TEXT" {
		kind, rows, max = "text", 0, 300
		if detail {
			max = 200
		}
	}
	form := memberAlbumFixtureForm(view, target, "post", "", "add", []memberAlbumFieldSpec{{"content", kind, 0, rows, max}}, []string{"action", "id", "siteid", "lpage", "classid", "sid", "backurl"}, nil, true)
	form.SubmitName = "go"
	return form
}

func TestMemberAlbumAllFourteenNativePagesPreserveVariantsAndOriginalControls(t *testing.T) {
	for _, kind := range memberAlbumFixtureKinds {
		for _, variant := range []string{"HTML", "TEXT"} {
			t.Run(string(kind)+"/"+variant, func(t *testing.T) {
				view := memberAlbumFixture(kind, variant)
				before, _ := json.Marshal(view)
				var output bytes.Buffer
				if err := RenderMemberAlbum(&output, view); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(output.String(), `data-album-kind="`+string(kind)+`"`) || strings.Contains(output.String(), ".aspx") {
					t.Fatal("native album kind or URL contract lost")
				}
				after, _ := json.Marshal(view)
				if !bytes.Equal(before, after) {
					t.Fatal("album renderer mutated service DTO")
				}
				if kind == MemberAlbumUpload && variant == "HTML" {
					if strings.Count(output.String(), `type="file" name="book_file"`) != 2 || !strings.Contains(output.String(), `enctype="multipart/form-data"`) {
						t.Fatal("original repeated multipart file controls lost")
					}
				}
				if kind == MemberAlbumUpload && variant == "TEXT" && strings.Contains(output.String(), `type="file"`) {
					t.Fatal("TEXT upgrade became a fake upload form")
				}
				if kind == MemberAlbumEdit && strings.Contains(output.String(), `<textarea name="book_content"`) {
					t.Fatal("original single-text album editor replaced with textarea")
				}
				if kind == MemberAlbumDetail && variant == "TEXT" && !strings.Contains(output.String(), `maxlength="200"`) {
					t.Fatal("detail TEXT comment limit lost")
				}
				if kind == MemberAlbumReplies && variant == "TEXT" && !strings.Contains(output.String(), `maxlength="300"`) {
					t.Fatal("reply-list TEXT comment limit lost")
				}
				if kind == MemberAlbumPublicList && variant == "HTML" && !strings.Contains(output.String(), `data-original-layout="6*130*0"`) {
					t.Fatal("original public album layout lost")
				}
			})
		}
	}
}

func memberAlbumFixtureSuccess(kind MemberAlbumKind) MemberAlbumView {
	v := memberAlbumFixture(kind, "HTML")
	v.Outcome = MemberAlbumSuccess
	v.Info = "OK"
	v.Message = "Original actual success"
	op := "gomod"
	switch kind {
	case MemberAlbumDelete, MemberAlbumCategoryDelete:
		op = "godel"
		v.Confirmation = nil
	case MemberAlbumCategories:
		op = "goadd"
		v.Info = "ADDOK"
	case MemberAlbumCategoryEdit:
		v.Info = "MODOK"
		v.Categories.Form = nil
	case MemberAlbumDetail:
		op = "addhead"
	case MemberAlbumReplies:
		op = "add"
	case MemberAlbumUpload:
		v.Editor.UploadAddresses = []string{"/album/upload/p7.jpg"}
	case MemberAlbumResize:
		v.Info = ""
		v.Editor.GeneratedDownloads = append(v.Editor.GeneratedDownloads, BookListLink{Key: "generated", Label: "Actual generated download", URL: "/album/upload/resized7.jpg"})
	}
	v.Receipt = &MemberAlbumReceipt{ActorUserID: "42", TargetUserID: "42", Operation: op, RecordID: "7", Committed: true, ReadBackVerified: true}
	return v
}

func TestMemberAlbumSuccessRequiresActualOperationCommitAndReadback(t *testing.T) {
	for _, kind := range []MemberAlbumKind{MemberAlbumUpload, MemberAlbumEdit, MemberAlbumMove, MemberAlbumDelete, MemberAlbumCategories, MemberAlbumCategoryEdit, MemberAlbumCategoryDelete, MemberAlbumDetail, MemberAlbumReplies, MemberAlbumResize} {
		t.Run(string(kind), func(t *testing.T) {
			if err := ValidateMemberAlbumView(memberAlbumFixtureSuccess(kind)); err != nil {
				t.Fatal(err)
			}
			for _, mutate := range []func(*MemberAlbumView){func(v *MemberAlbumView) { v.Receipt = nil }, func(v *MemberAlbumView) { v.Receipt.Committed = false }, func(v *MemberAlbumView) { v.Receipt.ReadBackVerified = false }, func(v *MemberAlbumView) { v.Receipt.ActorUserID = "99" }, func(v *MemberAlbumView) { v.Receipt.TargetUserID = "99" }, func(v *MemberAlbumView) { v.Receipt.RecordID = "99" }, func(v *MemberAlbumView) { v.Receipt.Operation = "other" }} {
				view := memberAlbumFixtureSuccess(kind)
				mutate(&view)
				var output bytes.Buffer
				output.WriteString("prior")
				if err := RenderMemberAlbum(&output, view); err == nil || output.String() != "prior" {
					t.Fatal("forged success did not fail atomically")
				}
			}
			view := memberAlbumFixtureSuccess(kind)
			view.Message = ""
			err := ValidateMemberAlbumView(view)
			if kind == MemberAlbumResize {
				if err != nil {
					t.Fatal("original resize link-only success feedback lost", err)
				}
			} else if err == nil {
				t.Fatal("original actual success feedback is missing")
			}
		})
	}
}

func TestMemberAlbumHiddenContextOrderCSRFAndOriginalFieldShapes(t *testing.T) {
	view := memberAlbumFixture(MemberAlbumUpload, "HTML")
	fields := view.Editor.Form.HiddenFields
	for i, j := 0, len(fields)-1; i < j; i, j = i+1, j-1 {
		fields[i], fields[j] = fields[j], fields[i]
	}
	before, _ := json.Marshal(view)
	var output bytes.Buffer
	if err := RenderMemberAlbum(&output, view); err != nil {
		t.Fatal(err)
	}
	last := -1
	uploadStart := strings.Index(output.String(), `enctype="multipart/form-data"`)
	if uploadStart < 0 {
		t.Fatal("original upload form missing")
	}
	markup := output.String()[uploadStart:]
	for _, key := range []string{"action", "classid", "siteid", "num", "sid"} {
		next := strings.Index(markup[last+1:], `type="hidden" name="`+key+`"`)
		if next < 0 {
			t.Fatal("original hidden order lost")
		}
		last += next + 1
	}
	after, _ := json.Marshal(view)
	if !bytes.Equal(before, after) {
		t.Fatal("hidden ordering mutated backend DTO")
	}
	for _, mutate := range []func(*MemberAlbumView){func(v *MemberAlbumView) { v.Editor.Form.HiddenFields = v.Editor.Form.HiddenFields[:4] }, func(v *MemberAlbumView) { v.Editor.Form.HiddenFields[4].Value = "different-sid" }, func(v *MemberAlbumView) {
		v.Editor.Form.HiddenFields = append(v.Editor.Form.HiddenFields, v.Editor.Form.HiddenFields[0])
	}, func(v *MemberAlbumView) { v.Editor.Form.Encoding = "" }, func(v *MemberAlbumView) { v.Editor.Form.Fields[1].Rows = 1 }, func(v *MemberAlbumView) { v.Editor.Form.Fields[7].Name = "other_file" }, func(v *MemberAlbumView) { v.Admission.ActorUserID = "" }, func(v *MemberAlbumView) { v.Editor.Form.SubmitName = "csrf" }} {
		v := memberAlbumFixture(MemberAlbumUpload, "HTML")
		mutate(&v)
		if err := ValidateMemberAlbumView(v); err == nil {
			t.Fatal("invalid multipart/CSRF/owner projection accepted")
		}
	}
}

func TestMemberAlbumNullEmptyNativeLinksContentAndFirstPhotoAvatar(t *testing.T) {
	view := memberAlbumFixture(MemberAlbumOverview, "HTML")
	view.Overview.Recent = nil
	view.Overview.Categories = nil
	var empty bytes.Buffer
	if err := RenderMemberAlbum(&empty, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(empty.String(), "没有记录") || strings.Contains(empty.String(), "还没有建分类") {
		t.Fatal("empty non-null album lists became null messages")
	}
	view.Overview.RecentNull = true
	view.Overview.CategoriesNull = true
	var null bytes.Buffer
	if err := RenderMemberAlbum(&null, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(null.String(), "没有记录") || !strings.Contains(null.String(), "还没有建分类") {
		t.Fatal("separate original null messages lost")
	}
	for _, mutate := range []func(*MemberAlbumView){func(v *MemberAlbumView) { v.Detail.ContentHTML = "<script>alert(1)</script>" }, func(v *MemberAlbumView) { v.Detail.Images[0].URL = "/album/photo.aspx" }, func(v *MemberAlbumView) { v.Detail.Images = append(v.Detail.Images, v.Detail.Images[0]) }, func(v *MemberAlbumView) { v.Detail.Images[0].SetAvatar = nil }, func(v *MemberAlbumView) { v.Detail.RepliesNull = true }, func(v *MemberAlbumView) { v.Detail.Author.URL = "/bbs/userinfo.html?siteid=999&touserid=42" }} {
		v := memberAlbumFixture(MemberAlbumDetail, "HTML")
		mutate(&v)
		var output bytes.Buffer
		if err := RenderMemberAlbum(&output, v); err == nil || output.Len() != 0 {
			t.Fatal("invalid rich content, file, owner avatar or reply state leaked output")
		}
	}
	public := memberAlbumFixture(MemberAlbumPublicList, "HTML")
	public.List.Rows[0].Title = "more than eight"
	if err := ValidateMemberAlbumView(public); err == nil {
		t.Fatal("frontend silently replaced original backend title trimming")
	}
	search := memberAlbumFixture(MemberAlbumSearch, "HTML")
	search.List.Search.Fields[0].Value = "ordinary .aspx search"
	if err := ValidateMemberAlbumView(search); err != nil {
		t.Fatal("ordinary search input changed", err)
	}
}

func TestMemberAlbumDeniedTerminalViewsNeverCarryPrivateBodiesOrReceipts(t *testing.T) {
	for _, outcome := range []MemberAlbumOutcome{MemberAlbumDenied, MemberAlbumNotFound, MemberAlbumPending} {
		v := memberAlbumFixture(MemberAlbumOverview, "HTML")
		v.Outcome = outcome
		v.Message = "Actual unavailable"
		v.Admission = nil
		v.Overview = nil
		if err := ValidateMemberAlbumView(v); err != nil {
			t.Fatal(err)
		}
		v.Overview = &MemberAlbumOverviewView{}
		if err := ValidateMemberAlbumView(v); err == nil {
			t.Fatal("denied album returned owner body")
		}
	}
}

type memberAlbumFixtureService struct {
	calls   int
	submit  bool
	request *http.Request
	result  MemberAlbumResult
	err     error
}

func (s *memberAlbumFixtureService) LoadMemberAlbumPage(ctx context.Context, r *http.Request, kind MemberAlbumKind) (MemberAlbumResult, error) {
	s.calls++
	if s.submit || s.request != nil && s.request != r || ctx != r.Context() {
		return MemberAlbumResult{}, errors.New("wrong delegation")
	}
	if s.result.Status != 0 {
		return s.result, s.err
	}
	return MemberAlbumResult{Status: http.StatusOK, View: memberAlbumFixture(kind, "HTML")}, s.err
}
func (s *memberAlbumFixtureService) SubmitMemberAlbumPage(ctx context.Context, r *http.Request, kind MemberAlbumKind) (MemberAlbumResult, error) {
	s.calls++
	if !s.submit || s.request != nil && s.request != r || ctx != r.Context() {
		return MemberAlbumResult{}, errors.New("wrong delegation")
	}
	if s.result.Status != 0 {
		return s.result, s.err
	}
	return MemberAlbumResult{Status: http.StatusOK, View: memberAlbumFixture(kind, "HTML")}, s.err
}

type memberAlbumUnreadBody struct{ reads int }

func (r *memberAlbumUnreadBody) Read([]byte) (int, error) { r.reads++; return 0, io.EOF }
func (*memberAlbumUnreadBody) Close() error               { return nil }

func TestMemberAlbumThirtyRoutesDelegateCompleteRequestExactlyOnce(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &memberAlbumFixtureService{}
	f, err := NewMemberAlbumFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	memberAlbumAssertOriginalRouteMatrix(t, r)
	for _, kind := range memberAlbumFixtureKinds {
		target, _ := MemberAlbumPath(kind)
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			body := &memberAlbumUnreadBody{}
			req := httptest.NewRequest(method, target+"?siteid=1000&classid=0", nil)
			req.Body = body
			req.Header.Set("Content-Type", "multipart/form-data; boundary=unchanged")
			service.calls = 0
			service.submit = method == http.MethodPost
			service.request = req
			out := httptest.NewRecorder()
			r.ServeHTTP(out, req)
			if out.Code != 200 || service.calls != 1 || body.reads != 0 || req.Form != nil || req.MultipartForm != nil {
				t.Fatal("frontend parsed/duplicated complete service request", kind, method, out.Code, service.calls, body.reads)
			}
		}
	}
	for _, target := range []string{MemberAlbumStylesheetPath, MemberAlbumScriptPath} {
		out := httptest.NewRecorder()
		r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, target, nil))
		if out.Code != 200 {
			t.Fatal("album asset unavailable")
		}
	}
	for _, target := range []string{"/album/albumlist.aspx", "/album/view.html", "/album/myalbum.aspx"} {
		out := httptest.NewRecorder()
		r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, target, nil))
		if out.Code != 404 {
			t.Fatal("old ASPX or view alias was introduced")
		}
	}
}

func TestMemberAlbumRouteOutcomesAndRedirectsFailClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	safe := memberAlbumFixture(MemberAlbumOverview, "HTML")
	safe.Outcome = MemberAlbumDenied
	safe.Message = "Actual denied"
	safe.Admission = nil
	safe.Overview = nil
	cases := []struct {
		name   string
		result MemberAlbumResult
		err    error
		status int
	}{
		{"wrong-kind", MemberAlbumResult{Status: 200, View: memberAlbumFixture(MemberAlbumList, "HTML")}, nil, 503},
		{"wrong-status", MemberAlbumResult{Status: 400, View: memberAlbumFixture(MemberAlbumOverview, "HTML")}, nil, 503},
		{"service-error", MemberAlbumResult{Status: 200, View: memberAlbumFixture(MemberAlbumOverview, "HTML")}, errors.New("actual service failed"), 503},
		{"redirect-data", MemberAlbumResult{Status: 303, RedirectURL: MemberAlbumOverviewPath + "?siteid=1000", View: memberAlbumFixture(MemberAlbumOverview, "HTML")}, nil, 503},
		{"redirect", MemberAlbumResult{Status: 303, RedirectURL: MemberAlbumOverviewPath + "?siteid=1000"}, nil, 303},
		{"denied", MemberAlbumResult{Status: 403, View: safe}, nil, 403},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			service := &memberAlbumFixtureService{result: tt.result, err: tt.err}
			f, err := NewMemberAlbumFrontend(service)
			if err != nil {
				t.Fatal(err)
			}
			r := gin.New()
			if err := f.RegisterNativeRoutes(r); err != nil {
				t.Fatal(err)
			}
			out := httptest.NewRecorder()
			r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, MemberAlbumOverviewPath+"?siteid=1000", nil))
			if out.Code != tt.status || service.calls != 1 {
				t.Fatal("actual album outcome/redirect gate changed", out.Code, tt.status, service.calls)
			}
			if tt.status == 503 && strings.Contains(out.Body.String(), "Photo 7") {
				t.Fatal("failed album DTO leaked private body")
			}
		})
	}
}
