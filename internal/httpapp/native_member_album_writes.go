package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeAlbumFeedback(info string) string {
	switch info {
	case "OK":
		return "\u64cd\u4f5c\u6210\u529f\uff01"
	case "ADDOK":
		return "\u6dfb\u52a0\u6210\u529f\uff01"
	case "MODOK":
		return "\u4fee\u6539\u6210\u529f\uff01"
	case "NULL":
		return "\u5185\u5bb9\u4e0d\u80fd\u4e3a\u7a7a\uff01"
	case "ERR_FORMAT":
		return "\u683c\u5f0f\u4e0d\u6b63\u786e\uff01"
	case "REPEAT":
		return "\u4e0d\u80fd\u91cd\u590d\u63d0\u4ea4\u76f8\u540c\u5185\u5bb9\uff01"
	case "WAITING":
		return "\u8bf7\u7a0d\u540e\u518d\u8bd5\uff01"
	case "EXTERR":
		return "\u6b64\u683c\u5f0f\u4e0d\u5141\u8bb8\u4e0a\u4f20\uff01"
	case "NOTSPACE":
		return "\u7a7a\u95f4\u4e0d\u8db3\uff01"
	case "MAXFILE":
		return "\u6587\u4ef6\u8d85\u8fc7\u4e0a\u4f20\u5927\u5c0f\u9650\u5236\uff01"
	case "LOCK":
		return "\u60a8\u88ab\u9501\u5b9a\u4e86\uff0c\u4e0d\u80fd\u4e0a\u4f20\uff01"
	}
	return "\u8bf7\u91cd\u65b0\u786e\u8ba4\u63d0\u4ea4\u3002"
}
func nativeAlbumWriteView(f nativeAlbumFrame, view *frontend.MemberAlbumView, operation, info string, receipts []auth.NativeAlbumReceipt) error {
	if info == "" {
		return nil
	}
	view.Info, view.Message = info, nativeAlbumOriginalFeedback(f, view.Kind, operation, info)
	if info != "OK" && info != "ADDOK" && info != "MODOK" {
		view.Outcome = frontend.MemberAlbumInvalid
		return nil
	}
	if len(receipts) == 0 {
		return auth.ErrNativeMemberAlbum
	}
	for _, r := range receipts {
		if !r.Committed || !r.ReadBackVerified {
			return auth.ErrNativeMemberAlbum
		}
	}
	view.Outcome = frontend.MemberAlbumSuccess
	view.Receipt = &frontend.MemberAlbumReceipt{ActorUserID: view.Admission.ActorUserID, TargetUserID: view.Admission.TargetUserID, Operation: operation, RecordID: view.RecordID, Committed: true, ReadBackVerified: true}
	return nil
}
func (s NativeMemberAlbumService) mutationSteps(ctx context.Context, r *http.Request, f *nativeAlbumFrame, operation string) (auth.NativeAlbumMutationSteps, error) {
	if f.scope.ActorID <= 0 || f.page.envelope.Identity.Member == nil {
		return auth.NativeAlbumMutationSteps{}, auth.ErrNativeMemberAlbumOwner
	}
	steps := auth.NativeAlbumMutationSteps{Store: s.Store, Clock: s.Now}
	if operation == "photo-delete" {
		denied, e := s.Pages.setting("KL_NotDownAndUpload")
		if e != nil {
			return steps, e
		}
		member := f.page.envelope.Identity.Member.Record()
		steps.DeleteFiles = func(ctx context.Context, book *auth.WAPAlbumBook) (auth.NativeAlbumReceipt, error) {
			return s.Files.DeletePhotoFiles(ctx, book, f.scope.SiteID, member.ManagerLevel.String(), denied, s.Pages.Matching)
		}
	}
	if operation != "reply" {
		return steps, nil
	}
	wait, e := s.Pages.setting("KL_CheckIPTime")
	if e != nil {
		return steps, e
	}
	f.wait = wait
	seconds, e := legacy.ParseCLRInt64ZhCN(wait)
	if e != nil {
		return steps, e
	}
	return auth.NativeAlbumMutationSteps{Store: s.Store, Clock: s.Now, Elapsed: func(ctx context.Context) (int64, error) {
		return s.Store.ReadAlbumReplyElapsed(ctx, f.scope, f.page.ip)
	}, WaitSeconds: seconds, Nickname: f.page.nickname,
		SetContent: func(value legacy.Text) error {
			if !f.session.SetText("content", value) {
				return auth.ErrNativeMemberAlbum
			}
			return nil
		},
		VisitReply: func(ctx context.Context, value legacy.Text) error {
			link := f.link(frontend.MemberAlbumDetailPath, "reply", "reply", url.Values{"id": {f.base.RecordID}})
			action := legacy.TextFromString("\u53d1\u8868\u8bc4\u8bba:<a href=\"" + link.URL + "\">" + value.String() + "</a>")
			return s.visit(ctx, r, f, action)
		},
	}, nil
}
func (s NativeMemberAlbumService) mutate(ctx context.Context, r *http.Request, f *nativeAlbumFrame, operation string, fields []string) (auth.NativeAlbumMutationResult, error) {
	values := map[string]legacy.Text{}
	for _, name := range fields {
		value, e := f.get(name)
		if e != nil {
			return auth.NativeAlbumMutationResult{}, e
		}
		values[name] = value
	}
	steps, e := s.mutationSteps(ctx, r, f, operation)
	if e != nil {
		return auth.NativeAlbumMutationResult{}, e
	}
	var previous legacy.Text
	if text, ok := f.session.GetText("content"); ok {
		previous = text
	}
	out, e := auth.MutateNativeAlbum(ctx, auth.NativeAlbumMutation{Operation: operation, Scope: f.scope, ID: f.id, Values: values, ActorUserIDText: f.page.envelope.Identity.Member.PasswordIdentity().UserIDText, InitialBook: f.initialBook, InitialCategory: f.initialCategory, PreviousContent: previous, Review: f.page.envelope.Site.IsCheck}, steps)
	f.progress.Receipts = append(f.progress.Receipts, out.Receipts...)
	f.progress.RetryForbidden = f.progress.RetryForbidden || out.RetryForbidden
	return out, e
}
func nativeAlbumSelect(name, label, value string, options []frontend.MemberAlbumOption) frontend.MemberAlbumField {
	return frontend.MemberAlbumField{Name: name, Label: label, Kind: "select", Value: value, Options: options}
}

// Original HTML controls put the selected raw number before the default and
// complete list, even when that repeats an option value. Do not let a renderer
// infer a different selected record or silently deduplicate the source layout.
func nativeAlbumOptions(selected string, rows []frontend.MemberAlbumOption, html bool) []frontend.MemberAlbumOption {
	out := []frontend.MemberAlbumOption{}
	if html {
		out = append(out, frontend.MemberAlbumOption{Value: selected, Label: selected, Selected: true})
	}
	for _, row := range rows {
		row.Selected = !html && row.Value == selected
		out = append(out, row)
	}
	return out
}
func (s NativeMemberAlbumService) editorOptions(ctx context.Context, f nativeAlbumFrame, small, class string) ([]frontend.MemberAlbumOption, []frontend.MemberAlbumOption, error) {
	var categories []*auth.WAPAlbumListSubject
	var classes []*auth.ClassInfo
	var e error
	if f.base.Kind == frontend.MemberAlbumEdit {
		classes, e = s.Store.ReadAlbumClassOptions(ctx, f.scope)
		if e != nil {
			return nil, nil, e
		}
		categories, e = s.Store.ReadAlbumCategories(ctx, f.scope, f.scope.ActorID)
	} else {
		categories, e = s.Store.ReadAlbumCategories(ctx, f.scope, f.scope.ActorID)
		if e != nil {
			return nil, nil, e
		}
		classes, e = s.Store.ReadAlbumClassOptions(ctx, f.scope)
	}
	if e != nil {
		return nil, nil, e
	}
	categoryDefault := "0_\u9ed8\u8ba4"
	if f.base.Kind == frontend.MemberAlbumMove && f.base.Variant == "HTML" {
		categoryDefault = "0_\u7cfb\u7edf\u5206\u7c7b\u6240\u6709"
	}
	a := []frontend.MemberAlbumOption{{Value: "0", Label: categoryDefault}}
	for _, row := range categories {
		a = append(a, frontend.MemberAlbumOption{Value: nativeAlbumNumber(row.ID), Label: nativeAlbumNumber(row.ID) + "_" + row.Name.String()})
	}
	b := []frontend.MemberAlbumOption{{Value: "0", Label: "0_\u9ed8\u8ba4"}}
	for _, row := range classes {
		b = append(b, frontend.MemberAlbumOption{Value: nativeAlbumNumber(row.ClassID), Label: nativeAlbumNumber(row.ClassID) + "_" + row.Name})
	}
	return nativeAlbumOptions(small, a, f.base.Variant == "HTML"), nativeAlbumOptions(class, b, f.base.Variant == "HTML"), nil
}

func (s NativeMemberAlbumService) photoEditor(ctx context.Context, r *http.Request, f *nativeAlbumFrame) (frontend.MemberAlbumView, error) {
	view := f.base
	book := &auth.WAPAlbumBook{}
	var e error
	if view.Kind != frontend.MemberAlbumMove {
		book, e = s.Store.ReadAlbumPhoto(ctx, f.scope, f.id)
		if e != nil {
			return view, e
		}
		if book == nil {
			return nativeAlbumTerminalView(*f, frontend.MemberAlbumNotFound, "\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01")
		}
		if nativeAlbumNumber(book.UserID) != view.SiteID || f.page.envelope.Identity.Member.PasswordIdentity().UserIDText.String() != nativeAlbumNumber(book.MakerID) {
			return nativeAlbumTerminalView(*f, frontend.MemberAlbumDenied, "\u65e0\u6743\u4fee\u6539\u6b64\u76f8\u7247\u3002")
		}
		f.initialBook = book
	}
	operation := "photo-edit"
	fields := []string{"book_title", "book_content", "book_img", "book_file", "smalltypeid", "toclassid", "ishidden"}
	if view.Kind == frontend.MemberAlbumMove {
		operation = "photo-move"
		fields = []string{"tosmalltypeid", "toclassid", "smalltypeid"}
	}
	view.Admission = &frontend.MemberAlbumAdmission{ActorUserID: view.Admission.ActorUserID, Granted: true}
	if view.Kind != frontend.MemberAlbumMove {
		view.Admission.TargetUserID = nativeAlbumNumber(book.MakerID)
		view.Admission.Owner = true
	}
	f.base.Admission = view.Admission
	small, class := nativeAlbumNumber(book.SmallType), nativeAlbumNumber(book.ClassID)
	if view.Kind == frontend.MemberAlbumMove {
		value, e := f.get("tosmalltypeid")
		if e != nil {
			return view, e
		}
		small = value.String()
		if small == "" {
			small = view.SmallTypeID
		}
		value, e = f.get("toclassid")
		if e != nil {
			return view, e
		}
		class = value.String()
		if class == "" && view.Variant == "TEXT" {
			class = "0"
		}
	}
	a, b, e := s.editorOptions(ctx, *f, small, class)
	if e != nil {
		return view, e
	}
	token := ""
	if f.action == "gomod" {
		out, e := s.mutate(ctx, r, f, operation, fields)
		if e != nil {
			return view, e
		}
		if out.Book != nil {
			book = out.Book
			view.Admission.TargetUserID = nativeAlbumNumber(book.MakerID)
			view.Admission.Owner = f.page.envelope.Identity.Member.PasswordIdentity().UserIDText.String() == nativeAlbumNumber(book.MakerID)
			f.base.Admission = view.Admission
		}
		if e := nativeAlbumWriteView(*f, &view, "gomod", out.Info, out.Receipts); e != nil {
			return view, e
		}
		if view.Kind != frontend.MemberAlbumMove {
			small, class = nativeAlbumNumber(book.SmallType), nativeAlbumNumber(book.ClassID)
			if view.Variant == "HTML" {
				a = nativeAlbumOptions(small, a[1:], true)
				b = nativeAlbumOptions(class, b[1:], true)
			} else {
				a = nativeAlbumOptions(small, a, false)
				b = nativeAlbumOptions(class, b, false)
			}
		}
	}
	form := &frontend.MemberAlbumForm{Name: "edit", ActionURL: f.path, Method: "post", SubmitLabel: "\u786e\u5b9a", HiddenFields: f.hidden([]string{"action", "id", "classid", "siteid", "page", "sid"}, "gomod", token, nil)}
	if view.Kind == frontend.MemberAlbumMove {
		form.HiddenFields = f.hidden([]string{"action", "id", "classid", "siteid", "page", "smalltypeid", "sid"}, "gomod", token, nil)
		form.Fields = []frontend.MemberAlbumField{nativeAlbumSelect("tosmalltypeid", "\u8f6c\u79fb\u5230\u5206\u7c7b", small, a), nativeAlbumSelect("toclassid", "\u6240\u5c5e\u680f\u76ee", class, b)}
	} else {
		hidden := nativeAlbumNumber(book.IsHidden)
		visibility := nativeAlbumOptions(hidden, []frontend.MemberAlbumOption{{Value: "0", Label: "0_\u662f"}, {Value: "1", Label: "1_\u5426"}}, view.Variant == "HTML")
		form.Fields = []frontend.MemberAlbumField{{Name: "book_title", Label: "\u6807\u9898", Kind: "text", Value: book.Title.String()}, {Name: "book_content", Label: "\u5185\u5bb9", Kind: "text", Value: book.Content.String()}, nativeAlbumSelect("smalltypeid", "\u5206\u7c7b", small, a), nativeAlbumSelect("toclassid", "\u6240\u5c5e\u680f\u76ee", class, b), nativeAlbumSelect("ishidden", "\u662f\u5426\u516c\u5f00", hidden, visibility), {Name: "book_img", Label: "\u7f29\u7565\u56fe", Kind: "text", Value: book.Image.String()}, {Name: "book_file", Label: "\u6587\u4ef6\u5730\u5740", Kind: "text", Value: book.File.String()}}
	}
	view.Editor = &frontend.MemberAlbumEditorView{Form: form}
	return view, nil
}
func (s NativeMemberAlbumService) categories(ctx context.Context, r *http.Request, f *nativeAlbumFrame) (frontend.MemberAlbumView, error) {
	view := f.base
	body := &frontend.MemberAlbumCategoryView{}
	operation, action := "category-add", "goadd"
	var model *auth.WAPAlbumListSubject
	var e error
	if view.Kind == frontend.MemberAlbumCategoryEdit {
		operation, action = "category-edit", "gomod"
		model, e = s.Store.ReadAlbumCategory(ctx, f.scope, f.id)
		if e != nil {
			return view, e
		}
		if model == nil {
			return nativeAlbumTerminalView(*f, frontend.MemberAlbumNotFound, "\u7c7b\u522b\u5df2\u5220\u9664\u6216\u4e0d\u5b58\u5728\u3002")
		}
		if nativeAlbumNumber(model.SiteID) != view.SiteID || nativeAlbumNumber(model.UserID) != f.page.envelope.Identity.Member.PasswordIdentity().UserIDText.String() {
			return nativeAlbumTerminalView(*f, frontend.MemberAlbumDenied, "\u65e0\u6743\u4fee\u6539\u6b64\u7c7b\u522b\u3002")
		}
		f.initialCategory = model
	}
	if f.action == action {
		out, e := s.mutate(ctx, r, f, operation, []string{"subjectname", "ordernum"})
		if e != nil {
			return view, e
		}
		if out.Category != nil {
			model = out.Category
		}
		if operation == "category-add" && out.Info == "ADDOK" {
			view.RecordID = nativeAlbumNumber(model.ID)
		}
		if e := nativeAlbumWriteView(*f, &view, action, out.Info, out.Receipts); e != nil {
			return view, e
		}
	}
	name, order := "", "0"
	if model != nil {
		name, order = model.Name.String(), nativeAlbumNumber(model.OrderNum)
	}
	if view.Kind == frontend.MemberAlbumCategories {
		name, order = "", ""
		rows, e := s.Store.ReadAlbumCategories(ctx, f.scope, f.scope.ActorID)
		if e != nil {
			return view, e
		}
		body.RowsNull = rows == nil
		for _, row := range rows {
			category, e := nativeAlbumCategory(*f, row, true)
			if e != nil {
				return view, e
			}
			body.Rows = append(body.Rows, category)
		}
		clear := f.link(frontend.MemberAlbumCategoryDeletePath, "clear", "\u6e05\u7a7a\u6240\u6709\u7c7b\u522b", url.Values{"action": {"delall"}, "id": {"0"}, "backurl": {view.BackURL}})
		body.Clear = &clear
	}
	if view.Kind != frontend.MemberAlbumCategoryEdit || view.Outcome != frontend.MemberAlbumSuccess {
		orderFields := []string{"action", "siteid", "classid", "backurl", "sid"}
		if view.Kind == frontend.MemberAlbumCategoryEdit {
			orderFields = []string{"action", "siteid", "classid", "id", "backurl", "sid"}
		}
		body.Form = &frontend.MemberAlbumForm{Name: "category", ActionURL: f.path, Method: "post", SubmitLabel: "\u786e\u5b9a", HiddenFields: f.hidden(orderFields, action, "", nil), Fields: []frontend.MemberAlbumField{{Name: "subjectname", Label: "\u7c7b\u522b\u540d\u79f0", Kind: "text", Value: name}, {Name: "ordernum", Label: "\u6392\u5e8f", Kind: "text", Size: 5, Value: order}}}
	}
	view.Categories = body
	return view, nil
}
func (s NativeMemberAlbumService) deletion(ctx context.Context, r *http.Request, f *nativeAlbumFrame) (frontend.MemberAlbumView, error) {
	view := f.base
	action := "godel"
	if f.action == "delall" || f.action == "godelall" {
		action = "godelall"
	}
	operation := "photo-delete"
	typeName := "smalltypeid"
	if view.Kind == frontend.MemberAlbumCategoryDelete {
		typeName = "favtypeid"
		operation = "category-delete"
		if action == "godelall" {
			operation = "category-clear"
		}
	}
	if f.action == "godel" || f.action == "godelall" {
		if view.Kind != frontend.MemberAlbumDelete || action != "godelall" {
			out, e := s.mutate(ctx, r, f, operation, nil)
			if e != nil {
				return view, e
			}
			if e := nativeAlbumWriteView(*f, &view, action, out.Info, out.Receipts); e != nil {
				return view, e
			}
			return view, nil
		}
	}
	// Original markup always emits action="go" + incoming action when INFO is
	// empty, including empty action and the intentionally empty godelall body.
	action = "go" + f.action
	view.Outcome = frontend.MemberAlbumConfirm
	view.Confirmation = &frontend.MemberAlbumConfirmation{Method: "get", ActionURL: f.path, SourceAction: f.action, Label: "\u786e\u8ba4\u5220\u9664", HiddenFields: f.hidden([]string{"action", "siteid", "classid", "id", "page", typeName, "backurl", "sid"}, action, "", nil)}
	return view, nil
}

func (s NativeMemberAlbumService) upload(ctx context.Context, r *http.Request, f *nativeAlbumFrame) (frontend.MemberAlbumView, error) {
	view := f.base
	body := &frontend.MemberAlbumEditorView{}
	view.Editor = body
	if view.Variant == "TEXT" {
		if s.UpgradeURL == nil {
			return view, auth.ErrNativeMemberAlbum
		}
		target, e := s.UpgradeURL(view.PageContext, f.path)
		if e != nil {
			return view, e
		}
		body.Upgrade = &frontend.BookListLink{Key: "upgrade", Label: "\u5347\u7ea7\u81f3HTML\u4e0a\u4f20", URL: target}
		return view, nil
	}
	number, e := f.get("num")
	if e != nil {
		return view, e
	}
	slots := int64(1)
	if len(number) != 0 {
		slots, e = legacy.ParseCLRInt64ZhCN(number)
		if e != nil {
			return view, e
		}
	}
	if slots < -2147483648 || slots > 2147483647 {
		return view, legacy.ErrCLROverflow
	}
	body.FileSlots = int(max(int64(0), slots))
	values := map[string]legacy.Text{}
	for _, name := range []string{"book_title", "book_content", "swidth", "sheight", "smalltypeid", "toclassid", "ishidden"} {
		value, e := f.get(name)
		if e != nil {
			return view, e
		}
		values[name] = value
	}
	if len(values["ishidden"]) == 0 {
		values["ishidden"] = legacy.TextFromString("0")
	}
	if len(values["smalltypeid"]) == 0 {
		values["smalltypeid"] = legacy.TextFromString("0")
	}
	if f.action == "gomod" {
		denied, e := s.Pages.setting("KL_NotDownAndUpload")
		if e != nil {
			return view, e
		}
		snapshot, e := NativeMemberAlbumInitialActionSnapshot(f.page.user)
		if e != nil {
			return view, e
		}
		clock := func() (legacy.CLRDateTimeValue, error) {
			now, e := s.Now()
			if e != nil {
				return legacy.CLRDateTimeValue{}, e
			}
			return legacy.CLRBusinessDateTime(now, 0)
		}
		steps := auth.NativeAlbumUploadSteps{Store: s.Store, Clock: s.Now, DatePath: func() (legacy.Text, error) { return legacy.WAPAlbumUploadDatePath(clock) }, Extension: nativeAlbumUploadFileExtension, IndexOf: s.Pages.Matching.IndexOf, EnsureDirectory: s.Files.EnsureDirectory, SaveAs: s.Files.SaveAs, SaveStream: s.Files.SaveStream, Thumbnail: s.Files.Thumbnail, Watermark: s.Files.Watermark,
			Action8: func(ctx context.Context) ([]auth.NativeAlbumReceipt, string, error) {
				out, e := auth.RunNativeAlbumAction8(ctx, auth.NativeAlbumActionInput{Scope: f.scope, ActionTime: snapshot.Time, ActionState: snapshot.State, SnapshotRead: true, Version: f.page.envelope.Site.Version, MoneyName: f.page.envelope.Site.SiteMoneyName, Nickname: f.page.nickname.String(), IP: f.page.ip}, s.Store, s.Now)
				return out.Receipts, out.Message, e
			}}
		out, e := auth.SubmitNativeAlbumUpload(ctx, auth.NativeAlbumUploadInput{Scope: f.scope, Site: f.page.envelope.Site, Nickname: f.page.nickname, Title: values["book_title"], Content: values["book_content"], ClassText: values["toclassid"], SmallTypeText: values["smalltypeid"], HiddenText: values["ishidden"], Width: values["swidth"], Height: values["sheight"], DeniedExtensions: denied, Files: f.files, Host: r.Host}, steps)
		f.progress.Receipts = append(f.progress.Receipts, out.Receipts...)
		f.progress.SwallowedImageErrors = append(f.progress.SwallowedImageErrors, out.SwallowedImageErrors...)
		f.progress.RetryForbidden = f.progress.RetryForbidden || out.RetryForbidden
		if e != nil {
			return view, e
		}
		verified := out.Receipts
		if out.Book != nil {
			view.RecordID = nativeAlbumNumber(out.Book.ID)
		}
		// MakeThumbnail's original empty catch can coexist with a successful
		// photo INSERT. Its failed image receipt is diagnostic, never a fake
		// generated-file proof and never a reason to replay the committed row.
		if out.Info == "OK" && out.Book != nil {
			verified = nil
			for _, receipt := range out.Receipts {
				if receipt.Stage == "album-photo-insert" && receipt.ID == out.Book.ID {
					verified = append(verified, receipt)
				}
			}
		}
		if e := nativeAlbumWriteView(*f, &view, "gomod", out.Info, verified); e != nil {
			return view, e
		}
		if view.Outcome == frontend.MemberAlbumSuccess {
			for _, file := range out.Files {
				address, e := nativeAlbumFileURL(file)
				if e != nil {
					return view, e
				}
				body.UploadAddresses = append(body.UploadAddresses, address)
			}
			view.Message += out.ActionMessage
			body.ReviewRequired = f.page.envelope.Site.IsCheck != 0
		}
	}
	a, b, e := s.editorOptions(ctx, *f, values["smalltypeid"].String(), view.ClassID)
	if e != nil {
		return view, e
	}
	body.NumberForm = &frontend.MemberAlbumForm{Name: "number", ActionURL: f.path, Method: "get", SubmitName: "bt", SubmitLabel: "\u786e\u5b9a", HiddenFields: f.hidden([]string{"action", "classid", "siteid", "smalltypeid", "sid"}, "go", "", nil), Fields: []frontend.MemberAlbumField{{Name: "num", Label: "\u4e0a\u4f20\u6587\u4ef6\u6570", Kind: "text", Size: 2, Value: strconv.FormatInt(slots, 10)}}}
	{
		visibility := []frontend.MemberAlbumOption{{Value: "0", Label: "0_\u662f", Selected: true}, {Value: "1", Label: "1_\u5426"}}
		body.Form = &frontend.MemberAlbumForm{Name: "upload", ActionURL: f.path, Method: "post", Encoding: "multipart/form-data", SubmitLabel: "\u4e0a\u4f20", HiddenFields: f.hidden([]string{"action", "classid", "siteid", "num", "sid"}, "gomod", "", map[string]string{"num": strconv.FormatInt(slots, 10)}), Fields: []frontend.MemberAlbumField{{Name: "book_title", Label: "\u6807\u9898", Kind: "text", Value: values["book_title"].String()}, {Name: "book_content", Label: "\u5185\u5bb9", Kind: "textarea", Rows: 5, Value: values["book_content"].String()}, {Name: "swidth", Label: "\u5bbd", Kind: "text", Size: 5, Value: values["swidth"].String()}, {Name: "sheight", Label: "\u9ad8", Kind: "text", Size: 5, Value: values["sheight"].String()}, nativeAlbumSelect("smalltypeid", "\u5206\u7c7b", values["smalltypeid"].String(), a), nativeAlbumSelect("toclassid", "\u6240\u5c5e\u680f\u76ee", view.ClassID, b), nativeAlbumSelect("ishidden", "\u662f\u5426\u516c\u5f00", "0", visibility)}}
		for i := int64(0); i < slots; i++ {
			body.Form.Fields = append(body.Form.Fields, frontend.MemberAlbumField{Name: "book_file", Label: "\u6587\u4ef6", Kind: "file"})
		}
	}
	return view, nil
}
