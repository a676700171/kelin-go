package frontend

import (
	"bytes"
	"errors"
	"html/template"
	"io"
	"net/url"
	"strconv"
	"strings"
)

var memberAlbumTemplate = template.Must(template.New("member-album.html").Funcs(template.FuncMap{
	"mod": func(value, divisor int) int { return value % divisor },
	"albumForm": func(form *MemberAlbumForm, text bool) any {
		return struct {
			Form *MemberAlbumForm
			Text bool
		}{form, text}
	},
}).ParseFS(files, "templates/layout.html", "templates/member-album.html"))

type memberAlbumRenderedReply struct {
	MemberAlbumReply
	HTML template.HTML
}

type memberAlbumData struct {
	View                                               MemberAlbumView
	Layout                                             pageLayout
	Text, Safe                                         bool
	PasswordGate                                       bool
	PasswordLabels                                     memberPasswordLabels
	TopHTML, BottomHTML, IntroductionHTML, ContentHTML template.HTML
	DetailReplies, Replies                             []memberAlbumRenderedReply
	GeneratedFiles, PresetDownloads                    []BookListLink
}

func memberAlbumOneBody(view MemberAlbumView) error {
	count := 0
	for _, present := range []bool{view.Overview != nil, view.List != nil, view.Detail != nil, view.Editor != nil, view.Categories != nil, view.Replies != nil} {
		if present {
			count++
		}
	}
	if view.Kind == MemberAlbumDelete || view.Kind == MemberAlbumCategoryDelete {
		if count != 0 {
			return errors.New("album deletion mixes another page body")
		}
		return nil
	}
	if count != 1 || view.Confirmation != nil {
		return errors.New("album page body is missing or mixed with another operation")
	}
	want := false
	switch view.Kind {
	case MemberAlbumOverview:
		want = view.Overview != nil
	case MemberAlbumList, MemberAlbumPublicList, MemberAlbumSearch:
		want = view.List != nil
	case MemberAlbumDetail:
		want = view.Detail != nil
	case MemberAlbumUpload, MemberAlbumEdit, MemberAlbumMove, MemberAlbumResize:
		want = view.Editor != nil
	case MemberAlbumCategories, MemberAlbumCategoryEdit:
		want = view.Categories != nil
	case MemberAlbumReplies:
		want = view.Replies != nil
	}
	if !want {
		return errors.New("album body does not belong to this native page")
	}
	return nil
}

func memberAlbumOverviewPrepare(view *MemberAlbumView) error {
	v := *view.Overview
	if v.RecentNull && len(v.Recent) != 0 || v.CategoriesNull && len(v.Categories) != 0 {
		return errors.New("album original null collections contradict actual rows")
	}
	if view.Admission.TargetUserID == "" {
		return errors.New("album overview lacks actual target owner")
	}
	if err := memberAlbumPhotosValidate(v.Recent, *view, false); err != nil {
		return err
	}
	if err := memberAlbumCategoriesValidate(v.Categories, *view, false); err != nil {
		return err
	}
	for _, link := range []BookListLink{v.DefaultCategory, v.ViewAll} {
		if err := memberAlbumLink(link, *view, MemberAlbumListPath, map[string]string{"touserid": view.Admission.TargetUserID}, false); err != nil {
			return err
		}
	}
	if (v.Upload != nil || v.AddCategory != nil) && !view.Admission.Owner {
		return errors.New("album overview exposes another member's editor controls")
	}
	if view.Admission.Owner && (v.Upload == nil || v.AddCategory == nil) {
		return errors.New("album owner overview omits original upload/category controls")
	}
	if v.Upload != nil {
		if err := memberAlbumLink(*v.Upload, *view, MemberAlbumUploadPath, nil, false); err != nil {
			return err
		}
	}
	if v.AddCategory != nil {
		if err := memberAlbumLink(*v.AddCategory, *view, MemberAlbumCategoriesPath, nil, false); err != nil {
			return err
		}
	}
	view.Overview = &v
	return nil
}

func memberAlbumListPrepare(view *MemberAlbumView) error {
	v := *view.List
	if v.RowsNull && len(v.Rows) != 0 {
		return errors.New("album original null list contradicts actual rows")
	}
	if view.Kind == MemberAlbumSearch {
		if len(v.Rows) != 0 || v.RowsNull || v.Upload != nil || v.Introduction != nil || v.LogoURL != "" || v.LayoutKind != "" || v.TopPager != nil || v.BottomPager != nil {
			return errors.New("album search page carries result-list data")
		}
		var err error
		v.Search, err = memberAlbumFormPrepare(v.Search, *view, MemberAlbumPublicListPath, "get", "", []memberAlbumFieldSpec{{"key", "text", 0, 0, 0}, {"type", "select", 0, 0, 0}}, []string{"action", "siteid", "classid", "sid"}, map[string]string{"action": "search"}, false)
		if err != nil {
			return err
		}
		options := v.Search.Fields[1].Options
		if len(options) != 3 || options[0].Value != "title" || options[1].Value != "author" || options[2].Value != "days" {
			return errors.New("album original title/author/days search options differ")
		}
	} else {
		if err := memberAlbumPhotosValidate(v.Rows, *view, view.Kind == MemberAlbumPublicList && view.Variant == "HTML"); err != nil {
			return err
		}
		if v.LogoURL != "" {
			if err := memberAlbumFileURL(v.LogoURL); err != nil {
				return err
			}
		}
		if v.Upload != nil {
			if view.Kind == MemberAlbumList && !view.Admission.Owner {
				return errors.New("album owner list exposes unadmitted upload")
			}
			if err := memberAlbumLink(*v.Upload, *view, MemberAlbumUploadPath, nil, false); err != nil {
				return err
			}
		}
		if view.Kind == MemberAlbumList {
			if view.Admission.TargetUserID == "" || v.LayoutKind != "" {
				return errors.New("album owner list target or original layout is invalid")
			}
			method := "post"
			if view.Variant == "TEXT" {
				method = "get"
			}
			var err error
			v.Search, err = memberAlbumFormPrepare(v.Search, *view, MemberAlbumListPath, method, "", []memberAlbumFieldSpec{{"key", "text", 5, 0, 0}}, []string{"action", "siteid", "classid", "touserid", "backurl", "smalltypeid", "sid"}, map[string]string{"action": "class", "touserid": view.Admission.TargetUserID}, false)
			if err != nil {
				return err
			}
			for _, row := range v.Rows {
				if strings.TrimSpace(row.IndexText) == "" {
					return errors.New("album original row index is missing")
				}
				if view.Admission.Owner && (row.Move == nil || row.Edit == nil || row.Delete == nil) {
					return errors.New("album original owner row controls are missing")
				}
			}
		} else {
			if v.LayoutKind != "6*130*0" || v.Upload == nil {
				return errors.New("album public list lost original Page_Layout or upload entry")
			}
			allPhotos := false
			for _, link := range v.Navigation {
				u, err := memberAlbumNativeURL(link.URL, *view, 0)
				if err == nil && u.Path == MemberAlbumPublicListPath && u.Query().Get("classid") == "0" {
					allPhotos = true
				}
			}
			if !allPhotos {
				return errors.New("album public list lost original all-photo navigation")
			}
			if view.Variant == "HTML" {
				if v.Search != nil {
					return errors.New("album HTML public list invents a TEXT sort form")
				}
			} else {
				var err error
				v.Search, err = memberAlbumFormPrepare(v.Search, *view, MemberAlbumPublicListPath, "get", "", []memberAlbumFieldSpec{{"sort", "select", 0, 0, 0}}, []string{"siteid"}, nil, false)
				if err != nil {
					return err
				}
				if v.Search.Name != "sort" || v.Search.Fields[0].Value != view.ClassID {
					return errors.New("album TEXT sort does not select original current class")
				}
				for _, option := range v.Search.Fields[0].Options {
					if !memberAlbumNumber(option.Value, true) {
						return errors.New("album TEXT sort option is not an actual original class")
					}
				}
			}
		}
		var err error
		target, _ := MemberAlbumPath(view.Kind)
		v.TopPager, err = memberAlbumPagerPrepare(v.TopPager, *view, target)
		if err != nil {
			return err
		}
		v.BottomPager, err = memberAlbumPagerPrepare(v.BottomPager, *view, target)
		if err != nil {
			return err
		}
	}
	for _, link := range v.Navigation {
		if err := memberAlbumLink(link, *view, "", nil, false); err != nil {
			return err
		}
	}
	view.List = &v
	return nil
}

func memberAlbumReplyForm(source *MemberAlbumForm, view MemberAlbumView, target string, detail bool) (*MemberAlbumForm, error) {
	kind, rows, max := "textarea", 5, 0
	if view.Variant == "TEXT" {
		kind, rows, max = "text", 0, 300
		if detail {
			max = 200
		}
	}
	return memberAlbumFormPrepare(source, view, target, "post", "", []memberAlbumFieldSpec{{"content", kind, 0, rows, max}}, []string{"action", "id", "siteid", "lpage", "classid", "sid", "backurl"}, map[string]string{"action": "add"}, false)
}

func memberAlbumRepliesPrepare(rows []MemberAlbumReply, view MemberAlbumView) ([]memberAlbumRenderedReply, error) {
	result := make([]memberAlbumRenderedReply, 0, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(row.Floor) == "" || memberAlbumText(row.Floor, row.Date) != nil {
			return nil, errors.New("album reply floor or date is missing")
		}
		if err := memberAlbumLink(row.Author, view, "/bbs/userinfo.html", nil, false); err != nil {
			return nil, err
		}
		if row.Delete != nil {
			return nil, errors.New("album original member reply list has no invented delete control")
		}
		content, err := RenderBookViewContent(&BookViewContent{HTML: row.ContentHTML})
		if err != nil {
			return nil, err
		}
		result = append(result, memberAlbumRenderedReply{MemberAlbumReply: row, HTML: content})
	}
	return result, nil
}

func memberAlbumDetailPrepare(view *MemberAlbumView, data *memberAlbumData) error {
	v := *view.Detail
	if !memberAlbumNumber(view.RecordID, false) || strings.TrimSpace(v.Title) == "" || view.Title != v.Title || memberAlbumText(v.Title, v.UploadedAt, v.Clicks, v.ReplyPendingReason) != nil || v.RepliesNull && len(v.Replies) != 0 {
		return errors.New("album detail context or original reply collection is invalid")
	}
	if err := memberAlbumLink(v.Author, *view, "/bbs/userinfo.html", map[string]string{"touserid": view.Admission.TargetUserID}, false); err != nil {
		return err
	}
	if err := memberAlbumLink(v.AuthorAlbum, *view, MemberAlbumOverviewPath, map[string]string{"touserid": view.Admission.TargetUserID}, false); err != nil {
		return err
	}
	v.Images = append([]MemberAlbumImage(nil), v.Images...)
	for index := range v.Images {
		if err := memberAlbumImageValidate(v.Images[index], *view, index == 0); err != nil {
			return err
		}
		if v.Images[index].Download == nil || index == 0 && view.Admission.Owner && v.Images[index].SetAvatar == nil {
			return errors.New("album original image download or first-photo owner avatar control is missing")
		}
		if v.Images[index].SetAvatar != nil {
			form, err := memberAlbumConfirmationPrepare(v.Images[index].SetAvatar, *view, MemberAlbumDetailPath, "addhead", []string{"action", "siteid", "classid", "id", "sid"})
			if err != nil {
				return err
			}
			v.Images[index].SetAvatar = form
		}
	}
	var err error
	data.ContentHTML, err = RenderBookViewContent(&BookViewContent{HTML: v.ContentHTML})
	if err != nil {
		return err
	}
	v.ContentPager, err = memberAlbumPagerPrepare(v.ContentPager, *view, MemberAlbumDetailPath)
	if err != nil {
		return err
	}
	for _, link := range v.PreviousNext {
		if err := memberAlbumLink(link, *view, MemberAlbumDetailPath, nil, true); err != nil {
			return err
		}
	}
	if v.ReplyForm != nil {
		if v.ReplyPendingReason != "" {
			return errors.New("album reply is simultaneously active and pending")
		}
		v.ReplyForm, err = memberAlbumReplyForm(v.ReplyForm, *view, MemberAlbumDetailPath, true)
		if err != nil {
			return err
		}
	} else if strings.TrimSpace(v.ReplyPendingReason) == "" {
		return errors.New("album reply capability or actual pending reason is missing")
	}
	data.DetailReplies, err = memberAlbumRepliesPrepare(v.Replies, *view)
	if err != nil {
		return err
	}
	if v.MoreReplies != nil {
		if err := memberAlbumLink(*v.MoreReplies, *view, MemberAlbumRepliesPath, map[string]string{"id": view.RecordID}, false); err != nil {
			return err
		}
	}
	for _, link := range v.OwnerLinks {
		if err := memberAlbumLink(link, *view, "", map[string]string{"touserid": view.Admission.TargetUserID}, false); err != nil {
			return err
		}
		u, _ := url.Parse(link.URL)
		if u.Path != MemberAlbumOverviewPath && u.Path != MemberAlbumListPath {
			return errors.New("album author's return links are not original read-only album navigation")
		}
	}
	view.Detail = &v
	return nil
}

func memberAlbumEditorPrepare(view *MemberAlbumView, data *memberAlbumData) error {
	v := *view.Editor
	target, _ := MemberAlbumPath(view.Kind)
	var err error
	if view.Kind != MemberAlbumUpload && (v.NumberForm != nil || v.Upgrade != nil || v.FileSlots != 0 || len(v.UploadAddresses) != 0 || v.ReviewRequired) {
		return errors.New("album editor mixes upload-only state")
	}
	if view.Kind != MemberAlbumResize && (v.OriginalDownload != nil || len(v.GeneratedDownloads) != 0) {
		return errors.New("album editor mixes resize-only downloads")
	}
	switch view.Kind {
	case MemberAlbumUpload:
		if view.Variant == "TEXT" {
			if v.Upgrade == nil || v.Form != nil || v.NumberForm != nil || v.FileSlots != 0 || len(v.UploadAddresses) != 0 || view.Outcome == MemberAlbumSuccess {
				return errors.New("TEXT album upload must retain only the original HTML upgrade")
			}
			if err := memberAlbumLink(*v.Upgrade, *view, MemberAlbumUploadPath, map[string]string{"ver": "2"}, false); err != nil {
				return err
			}
			break
		}
		if v.Upgrade != nil || v.FileSlots < 0 {
			return errors.New("album upload display slots are invalid")
		}
		// Preserve signed int32 num; a negative count has zero file controls but keeps the base form.
		v.NumberForm, err = memberAlbumFormPrepare(v.NumberForm, *view, target, "get", "", []memberAlbumFieldSpec{{"num", "text", 2, 0, 0}}, []string{"action", "classid", "siteid", "smalltypeid", "sid"}, map[string]string{"action": "go"}, false)
		if err != nil {
			return err
		}
		number, numberErr := strconv.ParseInt(v.NumberForm.Fields[0].Value, 10, 32)
		if numberErr != nil || int(max(int64(0), number)) != v.FileSlots {
			return errors.New("album file controls differ from original signed num")
		}
		{
			specs := []memberAlbumFieldSpec{{"book_title", "text", 0, 0, 0}, {"book_content", "textarea", 0, 5, 0}, {"swidth", "text", 5, 0, 0}, {"sheight", "text", 5, 0, 0}, {"smalltypeid", "select", 0, 0, 0}, {"toclassid", "select", 0, 0, 0}, {"ishidden", "select", 0, 0, 0}}
			for i := 0; i < v.FileSlots; i++ {
				specs = append(specs, memberAlbumFieldSpec{"book_file", "file", 0, 0, 0})
			}
			v.Form, err = memberAlbumFormPrepare(v.Form, *view, target, "post", "multipart/form-data", specs, []string{"action", "classid", "siteid", "num", "sid"}, map[string]string{"action": "gomod", "num": v.NumberForm.Fields[0].Value}, false)
			if err != nil {
				return err
			}
		}
		if view.Outcome == MemberAlbumSuccess && (v.Form == nil || view.Receipt == nil || !memberAlbumNumber(view.RecordID, false)) {
			return errors.New("album original upload success omitted preserved form or actual inserted row receipt")
		}
		if view.Outcome != MemberAlbumSuccess && len(v.UploadAddresses) != 0 {
			return errors.New("album upload addresses project an uncommitted success")
		}
		for _, address := range v.UploadAddresses {
			if err := memberAlbumFileURL(address); err != nil {
				return err
			}
		}
	case MemberAlbumEdit:
		if !memberAlbumNumber(view.RecordID, false) {
			return errors.New("album edit record is missing")
		}
		v.Form, err = memberAlbumFormPrepare(v.Form, *view, target, "post", "", []memberAlbumFieldSpec{{"book_title", "text", 0, 0, 0}, {"book_content", "text", 0, 0, 0}, {"smalltypeid", "select", 0, 0, 0}, {"toclassid", "select", 0, 0, 0}, {"ishidden", "select", 0, 0, 0}, {"book_img", "text", 0, 0, 0}, {"book_file", "text", 0, 0, 0}}, []string{"action", "id", "classid", "siteid", "page", "sid"}, map[string]string{"action": "gomod"}, false)
	case MemberAlbumMove:
		v.Form, err = memberAlbumFormPrepare(v.Form, *view, target, "post", "", []memberAlbumFieldSpec{{"tosmalltypeid", "select", 0, 0, 0}, {"toclassid", "select", 0, 0, 0}}, []string{"action", "id", "classid", "siteid", "page", "smalltypeid", "sid"}, map[string]string{"action": "gomod"}, false)
	case MemberAlbumResize:
		if v.OriginalDownload == nil {
			return errors.New("album resize lacks actual selected original image")
		}
		if err := memberAlbumFileURL(v.OriginalDownload.URL); err != nil {
			return err
		}
		if err := memberAlbumDownload(*v.OriginalDownload, *view); err != nil {
			return err
		}
		selectedPath := ""
		if v.Form != nil {
			for _, field := range v.Form.HiddenFields {
				if field.Name == "path" {
					selectedPath = field.Value
				}
			}
		}
		original, _ := url.Parse(v.OriginalDownload.URL)
		if strings.TrimPrefix(strings.ReplaceAll(selectedPath, "\\", "/"), "/") != strings.TrimPrefix(original.Path, "/") {
			return errors.New("album resize form selected path differs from backend original image")
		}
		v.Form, err = memberAlbumFormPrepare(v.Form, *view, target, "post", "", []memberAlbumFieldSpec{{"swidth", "text", 3, 0, 0}, {"sheight", "text", 3, 0, 0}}, []string{"action", "classid", "siteid", "lpage", "id", "path", "sid"}, map[string]string{"action": "gomod", "path": selectedPath}, false)
		if err != nil {
			return err
		}
		for _, link := range v.GeneratedDownloads {
			if err := memberAlbumDownload(link, *view); err != nil {
				return err
			}
			u, _ := url.Parse(link.URL)
			if strings.HasSuffix(u.Path, ".html") {
				q := u.Query()
				if q.Get("action") != "gomod" || q.Get("path") != selectedPath {
					return errors.New("album predefined resize changes selected image or operation")
				}
				data.PresetDownloads = append(data.PresetDownloads, link)
			} else {
				if view.Outcome != MemberAlbumSuccess {
					return errors.New("album generated file projects an uncommitted resize")
				}
				data.GeneratedFiles = append(data.GeneratedFiles, link)
			}
		}
		originalSizes := []string{"128*128", "128*160", "208*208", "220*176", "240*320", "480*800", "640*800"}
		if len(data.PresetDownloads) != len(originalSizes) {
			return errors.New("album original predefined download controls are missing")
		}
		for index, link := range data.PresetDownloads {
			u, _ := url.Parse(link.URL)
			q := u.Query()
			if q.Get("swidth")+"*"+q.Get("sheight") != originalSizes[index] {
				return errors.New("album predefined download order or dimensions differ from original controls")
			}
		}
		if view.Outcome == MemberAlbumSuccess && len(data.GeneratedFiles) == 0 {
			return errors.New("album resize success lacks a real generated file")
		}
	}
	if err != nil {
		return err
	}
	view.Editor = &v
	return nil
}

func memberAlbumCategoryPrepare(view *MemberAlbumView) error {
	v := *view.Categories
	if v.RowsNull && len(v.Rows) != 0 {
		return errors.New("album category null list contradicts actual rows")
	}
	fields := []memberAlbumFieldSpec{{"subjectname", "text", 0, 0, 0}, {"ordernum", "text", 5, 0, 0}}
	var err error
	if view.Kind == MemberAlbumCategories {
		v.Form, err = memberAlbumFormPrepare(v.Form, *view, MemberAlbumCategoriesPath, "post", "", fields, []string{"action", "siteid", "classid", "backurl", "sid"}, map[string]string{"action": "goadd"}, false)
		if err != nil {
			return err
		}
		if err := memberAlbumCategoriesValidate(v.Rows, *view, true); err != nil {
			return err
		}
		if v.Clear == nil {
			return errors.New("album original category clear-all is missing")
		}
		if err := memberAlbumLink(*v.Clear, *view, MemberAlbumCategoryDeletePath, map[string]string{"action": "delall"}, false); err != nil {
			return err
		}
	} else {
		if !memberAlbumNumber(view.RecordID, false) || len(v.Rows) != 0 || v.RowsNull || v.Clear != nil {
			return errors.New("album category edit mixes category-list state")
		}
		if view.Outcome == MemberAlbumSuccess {
			if v.Form != nil {
				return errors.New("album original MODOK branch hides category editor")
			}
		} else {
			v.Form, err = memberAlbumFormPrepare(v.Form, *view, MemberAlbumCategoryEditPath, "post", "", fields, []string{"action", "siteid", "classid", "id", "backurl", "sid"}, map[string]string{"action": "gomod"}, false)
		}
	}
	if err != nil {
		return err
	}
	view.Categories = &v
	return nil
}

func memberAlbumDeletePrepare(view *MemberAlbumView) error {
	if view.Outcome != MemberAlbumConfirm {
		if view.Confirmation != nil || view.Outcome != MemberAlbumSuccess && view.Outcome != MemberAlbumInvalid {
			return errors.New("album deletion lacks an actual confirmation or terminal result")
		}
		return nil
	}
	operation := ""
	if view.Confirmation != nil {
		for _, field := range view.Confirmation.HiddenFields {
			if field.Name == "action" {
				operation = field.Value
			}
		}
	}
	if view.Confirmation == nil || memberAlbumText(view.Confirmation.SourceAction) != nil || operation != "go"+view.Confirmation.SourceAction {
		return errors.New("album deletion changes original go+action branch")
	}
	if !memberAlbumNumber(view.RecordID, true) {
		return errors.New("album deletion actual record context is invalid")
	}
	target, _ := MemberAlbumPath(view.Kind)
	typeName := "smalltypeid"
	if view.Kind == MemberAlbumCategoryDelete {
		typeName = "favtypeid"
	}
	form, err := memberAlbumConfirmationPrepare(view.Confirmation, *view, target, operation, []string{"action", "siteid", "classid", "id", "page", typeName, "backurl", "sid"})
	if err != nil {
		return err
	}
	view.Confirmation = form
	return nil
}

func memberAlbumPrepare(source MemberAlbumView) (memberAlbumData, error) {
	view := source
	view.PageContext = ClonePageContext(source.PageContext)
	if err := memberAlbumBaseValidate(view); err != nil {
		return memberAlbumData{}, err
	}
	data := memberAlbumData{Text: view.Variant == "TEXT", Safe: view.Outcome == MemberAlbumDenied || view.Outcome == MemberAlbumNotFound || view.Outcome == MemberAlbumPending}
	if data.Safe {
		data.View = view
		return data, nil
	}
	if memberAlbumPasswordOutcome(view.Outcome) {
		var err error
		view.PasswordPrompt, err = memberAlbumPasswordPromptPrepare(view)
		if err != nil {
			return data, err
		}
		data.PasswordGate, data.PasswordLabels = true, memberPasswordLabelsFor(view.Lang)
		view.Title, view.Message = data.PasswordLabels.Title, data.PasswordLabels.Required
		if view.Outcome == MemberAlbumPasswordRejected {
			view.Message = data.PasswordLabels.Rejected
		}
		data.View = view
		return data, nil
	}
	if err := memberAlbumOneBody(view); err != nil {
		return data, err
	}
	var err error
	switch view.Kind {
	case MemberAlbumOverview:
		err = memberAlbumOverviewPrepare(&view)
	case MemberAlbumList, MemberAlbumPublicList, MemberAlbumSearch:
		err = memberAlbumListPrepare(&view)
	case MemberAlbumDetail:
		err = memberAlbumDetailPrepare(&view, &data)
	case MemberAlbumUpload, MemberAlbumEdit, MemberAlbumMove, MemberAlbumResize:
		err = memberAlbumEditorPrepare(&view, &data)
	case MemberAlbumCategories, MemberAlbumCategoryEdit:
		err = memberAlbumCategoryPrepare(&view)
	case MemberAlbumDelete, MemberAlbumCategoryDelete:
		err = memberAlbumDeletePrepare(&view)
	case MemberAlbumReplies:
		v := *view.Replies
		if !memberAlbumNumber(view.RecordID, false) || v.RowsNull && len(v.Rows) != 0 {
			return data, errors.New("album replies context or null collection is invalid")
		}
		v.Form, err = memberAlbumReplyForm(v.Form, view, MemberAlbumRepliesPath, false)
		if err != nil {
			return data, err
		}
		data.Replies, err = memberAlbumRepliesPrepare(v.Rows, view)
		if err != nil {
			return data, err
		}
		v.TopPager, err = memberAlbumPagerPrepare(v.TopPager, view, MemberAlbumRepliesPath)
		if err != nil {
			return data, err
		}
		v.BottomPager, err = memberAlbumPagerPrepare(v.BottomPager, view, MemberAlbumRepliesPath)
		if err != nil {
			return data, err
		}
		for _, link := range v.Navigation {
			if err := memberAlbumLink(link, view, "", nil, false); err != nil {
				return data, err
			}
		}
		view.Replies = &v
	}
	if err != nil {
		return data, err
	}
	data.TopHTML, err = renderBookListFragment(view.TopAd, view.PageContext)
	if err != nil {
		return data, err
	}
	data.BottomHTML, err = renderBookListFragment(view.BottomAd, view.PageContext)
	if err != nil {
		return data, err
	}
	if view.List != nil {
		data.IntroductionHTML, err = renderBookListFragment(view.List.Introduction, view.PageContext)
		if err != nil {
			return data, err
		}
	}
	data.View = view
	return data, nil
}

func RenderMemberAlbum(w io.Writer, source MemberAlbumView) error {
	data, err := memberAlbumPrepare(source)
	if err != nil {
		return err
	}
	page := ClonePageContext(data.View.PageContext)
	custom := data.View.CustomLayout
	if data.Safe {
		page, err = nativeDeniedPageContext(page)
		if err != nil {
			return err
		}
		custom = nil
	}
	for _, stylesheet := range page.Stylesheets {
		if bookViewURLHasSID(stylesheet) {
			return errors.New("album stylesheet leaks SID")
		}
	}
	page.Stylesheets = append(page.Stylesheets, MemberAlbumStylesheetPath+"?v=20261117-original-v1")
	data.Layout, err = newPageLayout(page, data.View.Title)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	// Default body and custom .Page slots receive the same memberAlbumData root.
	if err := renderNativeLayout(&body, memberAlbumTemplate, "member-album.html", custom, nativeLayoutData{Layout: data.Layout, Page: data}); err != nil {
		return err
	}
	_, err = io.Copy(w, &body)
	return err
}

func ValidateMemberAlbumView(view MemberAlbumView) error { return RenderMemberAlbum(io.Discard, view) }
