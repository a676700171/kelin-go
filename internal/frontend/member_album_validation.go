package frontend

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf16"
)

func MemberAlbumPath(kind MemberAlbumKind) (string, error) {
	switch kind {
	case MemberAlbumOverview:
		return MemberAlbumOverviewPath, nil
	case MemberAlbumList:
		return MemberAlbumListPath, nil
	case MemberAlbumPublicList:
		return MemberAlbumPublicListPath, nil
	case MemberAlbumSearch:
		return MemberAlbumSearchPath, nil
	case MemberAlbumDetail:
		return MemberAlbumDetailPath, nil
	case MemberAlbumUpload:
		return MemberAlbumUploadPath, nil
	case MemberAlbumEdit:
		return MemberAlbumEditPath, nil
	case MemberAlbumMove:
		return MemberAlbumMovePath, nil
	case MemberAlbumDelete:
		return MemberAlbumDeletePath, nil
	case MemberAlbumCategories:
		return MemberAlbumCategoriesPath, nil
	case MemberAlbumCategoryEdit:
		return MemberAlbumCategoryEditPath, nil
	case MemberAlbumCategoryDelete:
		return MemberAlbumCategoryDeletePath, nil
	case MemberAlbumReplies:
		return MemberAlbumRepliesPath, nil
	case MemberAlbumResize:
		return MemberAlbumResizePath, nil
	}
	return "", errors.New("unknown member album page")
}

func memberAlbumText(values ...string) error {
	for _, value := range values {
		if !bookViewContentText(value) {
			return errors.New("album display text is invalid")
		}
	}
	return nil
}

func memberAlbumNumber(value string, zero bool) bool {
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && (n > 0 || zero && n == 0) && strconv.FormatInt(n, 10) == value
}

func memberAlbumNativeURL(value string, view MemberAlbumView, depth int) (*url.URL, error) {
	if depth > 2 {
		return nil, errors.New("album return context is too deeply nested")
	}
	native, err := NativePageURL(value)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(native)
	if err != nil || u.RawPath != "" || u.Fragment != "" || u.ForceQuery || u.Path != strings.ToLower(u.Path) {
		return nil, errors.New("album navigation is not a canonical native page")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["siteid"]) != 1 || q.Get("siteid") != view.SiteID {
		return nil, errors.New("album navigation leaves the admitted site")
	}
	for key, values := range q {
		if key != strings.ToLower(key) || len(values) != 1 || memberAlbumText(values[0]) != nil {
			return nil, errors.New("album query is duplicated or malformed")
		}
		switch key {
		case "csrf", "password", "needpassword", "n", "logpass", "secret", "book_content", "content":
			return nil, errors.New("album navigation carries private form data")
		case "sid":
			if view.Outcome == MemberAlbumDenied || view.Outcome == MemberAlbumNotFound || view.Outcome == MemberAlbumPending {
				return nil, errors.New("unavailable album navigation carries SID at a nested level")
			}
			if values[0] != "" && (view.Navigation == nil || view.Navigation.State != NativeAccountMember || values[0] != view.SID) {
				return nil, errors.New("album navigation changes the admitted SID")
			}
		case "backurl":
			if values[0] != "" {
				if _, err := memberAlbumNativeURL(values[0], view, depth+1); err != nil {
					return nil, err
				}
			}
		}
	}
	return u, nil
}

func memberAlbumLink(link BookListLink, view MemberAlbumView, target string, expected map[string]string, pending bool) error {
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if link.URL == "" {
		if pending {
			return nil
		}
		return errors.New("album original capability is missing")
	}
	u, err := memberAlbumNativeURL(link.URL, view, 0)
	if err != nil {
		return err
	}
	if target != "" && u.Path != target {
		return errors.New("album capability targets a different page")
	}
	for key, value := range expected {
		if len(u.Query()[key]) != 1 || u.Query().Get(key) != value {
			return errors.New("album capability changes its admitted target")
		}
	}
	return nil
}

func memberAlbumFileURL(value string) error {
	canonical, ok := bookViewContentURL(value, true)
	if !ok || canonical != value || bookViewURLHasSID(value) {
		return errors.New("album file URL is invalid or leaks SID")
	}
	u, err := url.Parse(value)
	if err != nil || u.Fragment != "" || u.ForceQuery {
		return errors.New("album file URL has ambiguous context")
	}
	for key := range u.Query() {
		switch strings.ToLower(key) {
		case "csrf", "password", "logpass", "secret":
			return errors.New("album file URL carries credentials")
		}
	}
	return nil
}

func memberAlbumDownload(link BookListLink, view MemberAlbumView) error {
	if memberAlbumText(link.Key, link.Label, link.PendingReason) != nil || link.Key == "" || strings.TrimSpace(link.Label) == "" || link.URL == "" || link.PendingReason != "" {
		return errors.New("album download lacks an actual generated file or native operation")
	}
	u, err := url.Parse(link.URL)
	if err != nil {
		return err
	}
	if strings.HasSuffix(u.Path, ".html") {
		return memberAlbumLink(link, view, MemberAlbumResizePath, map[string]string{"id": view.RecordID}, false)
	}
	return memberAlbumFileURL(link.URL)
}

func memberAlbumOwnerKind(kind MemberAlbumKind) bool {
	switch kind {
	case MemberAlbumEdit, MemberAlbumDelete, MemberAlbumCategoryEdit:
		return true
	}
	return false
}

func memberAlbumBaseValidate(view MemberAlbumView) error {
	if _, err := MemberAlbumPath(view.Kind); err != nil {
		return err
	}
	if !memberAlbumNumber(view.SiteID, false) || !memberAlbumNumber(view.ClassID, true) || view.Kind != MemberAlbumResize && !memberAlbumNumber(view.OriginalPage, false) || view.Variant != "HTML" && view.Variant != "TEXT" {
		return errors.New("album original site, class, page or variant is missing")
	}
	if strings.TrimSpace(view.Title) == "" || memberAlbumText(view.Title, view.Info, view.Message, view.RecordID, view.SmallTypeID, view.BackURL, view.SID) != nil {
		return errors.New("album page display identity is invalid")
	}
	if err := ValidatePageContextNavigation(view.PageContext); err != nil {
		return err
	}
	if view.Navigation == nil {
		return errors.New("album requires actual account navigation")
	}
	linkView := view
	if view.Outcome == MemberAlbumDenied || view.Outcome == MemberAlbumNotFound || view.Outcome == MemberAlbumPending {
		// Validate the real member context first, then check every return level
		// against a separate public projection without altering actor admission.
		publicPage, err := nativeDeniedPageContext(view.PageContext)
		if err != nil {
			return err
		}
		linkView.PageContext = publicPage
	}
	if view.BackURL != "" {
		if _, err := memberAlbumNativeURL(view.BackURL, linkView, 0); err != nil {
			return err
		}
	}
	if len(view.ReturnLinks) == 0 {
		return errors.New("album original return navigation is missing")
	}
	for _, link := range view.ReturnLinks {
		if err := memberAlbumLink(link, linkView, "", nil, false); err != nil {
			return err
		}
	}
	switch view.Outcome {
	case MemberAlbumDenied, MemberAlbumNotFound, MemberAlbumPending:
		if view.Admission != nil || view.Receipt != nil || view.PasswordPrompt != nil || strings.TrimSpace(view.Message) == "" || view.Overview != nil || view.List != nil || view.Detail != nil || view.Editor != nil || view.Categories != nil || view.Replies != nil || view.Confirmation != nil || view.TopAd != nil || view.BottomAd != nil || view.CustomLayout != nil {
			return errors.New("unavailable album page carries private or successful data")
		}
		if view.Info == "OK" || view.Info == "ADDOK" || view.Info == "MODOK" {
			return errors.New("unavailable album page projects successful feedback")
		}
		for _, link := range view.ReturnLinks {
			if bookViewURLHasSID(link.URL) {
				return errors.New("unavailable album return navigation leaks SID")
			}
		}
		return nil
	case MemberAlbumPasswordRequired, MemberAlbumPasswordRejected:
		if view.Navigation.State != NativeAccountMember || view.Admission != nil || view.Receipt != nil || view.Info != "" || view.Message != "" ||
			view.Overview != nil || view.List != nil || view.Detail != nil || view.Editor != nil || view.Categories != nil || view.Replies != nil || view.Confirmation != nil ||
			view.TopAd != nil || view.BottomAd != nil || view.CustomLayout != nil {
			return errors.New("album password gate carries admitted body or write feedback")
		}
		_, err := memberAlbumPasswordPromptPrepare(view)
		return err
	case MemberAlbumReady, MemberAlbumConfirm, MemberAlbumSuccess, MemberAlbumInvalid:
	default:
		return errors.New("unknown album outcome")
	}
	if view.PasswordPrompt != nil {
		return errors.New("album non-gate result carries a stale password prompt")
	}
	a := view.Admission
	if a == nil || !a.Granted || a.TargetUserID != "" && !memberAlbumNumber(a.TargetUserID, false) || a.ActorUserID != "" && !memberAlbumNumber(a.ActorUserID, false) {
		return errors.New("album page has no actual admission")
	}
	if a.Owner && (a.ActorUserID == "" || a.ActorUserID != a.TargetUserID || view.Navigation.State != NativeAccountMember) {
		return errors.New("album owner flag contradicts actual account admission")
	}
	if memberAlbumOwnerKind(view.Kind) && !a.Owner {
		return errors.New("album owner editor lacks actual owner admission")
	}
	// A public-class upload is admitted for the actual actor, not another album owner.
	if (view.Kind == MemberAlbumUpload || view.Kind == MemberAlbumMove || view.Kind == MemberAlbumCategories || view.Kind == MemberAlbumCategoryDelete) && (a.ActorUserID == "" || view.Navigation.State != NativeAccountMember) {
		return errors.New("album upload lacks actual authenticated actor admission")
	}
	if a.ActorUserID != "" && view.Navigation.State != NativeAccountMember {
		return errors.New("album actor is not an authenticated member")
	}
	if view.SmallTypeID != "" && !memberAlbumNumber(view.SmallTypeID, true) {
		return errors.New("album category context is invalid")
	}
	if view.Outcome == MemberAlbumInvalid && strings.TrimSpace(view.Message) == "" {
		return errors.New("album validation failure has no actual original feedback")
	}
	if view.Outcome != MemberAlbumSuccess {
		if view.Receipt != nil || view.Info == "OK" || view.Info == "ADDOK" || view.Info == "MODOK" {
			return errors.New("album page projects unverified success")
		}
		return nil
	}
	r := view.Receipt
	if r == nil || !r.Committed || !r.ReadBackVerified || r.ActorUserID != a.ActorUserID || r.TargetUserID != a.TargetUserID || r.RecordID != view.RecordID || !memberAlbumNumber(view.RecordID, true) || strings.TrimSpace(view.Message) == "" && view.Kind != MemberAlbumResize {
		return errors.New("album success requires matching actual commit and read-back receipt")
	}
	want := "OK"
	allowed := false
	switch view.Kind {
	case MemberAlbumUpload, MemberAlbumEdit, MemberAlbumMove:
		allowed = r.Operation == "gomod"
	case MemberAlbumDelete, MemberAlbumCategoryDelete:
		allowed = r.Operation == "godel" || r.Operation == "godelall"
	case MemberAlbumCategories:
		allowed = r.Operation == "goadd"
		want = "ADDOK"
	case MemberAlbumCategoryEdit:
		allowed = r.Operation == "gomod"
		want = "MODOK"
	case MemberAlbumDetail:
		allowed = r.Operation == "add" || r.Operation == "addhead"
		if r.Operation == "addhead" && !a.Owner {
			return errors.New("album avatar success lacks actual owner admission")
		}
	case MemberAlbumReplies:
		allowed = r.Operation == "add"
	case MemberAlbumResize:
		allowed = r.Operation == "gomod"
		want = ""
	}
	if !allowed || view.Info != want {
		return errors.New("album success receipt or INFO differs from the original operation")
	}
	return nil
}

type memberAlbumFieldSpec struct {
	name, kind      string
	size, rows, max int
}

func memberAlbumFormName(value string) bool {
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func memberAlbumHidden(fields []NativeHiddenField, view MemberAlbumView, order []string, expected map[string]string, csrf bool) ([]NativeHiddenField, error) {
	values := map[string]string{}
	context := map[string]string{"siteid": view.SiteID, "classid": view.ClassID, "sid": view.SID, "id": view.RecordID, "page": view.OriginalPage, "lpage": view.OriginalPage, "smalltypeid": view.SmallTypeID, "favtypeid": view.SmallTypeID, "backurl": view.BackURL}
	for key, value := range expected {
		context[key] = value
	}
	for _, field := range fields {
		if _, duplicate := values[field.Name]; duplicate || memberAlbumText(field.Name, field.Value) != nil {
			return nil, errors.New("album hidden context is invalid or duplicated")
		}
		values[field.Name] = field.Value
	}
	order = append([]string(nil), order...)
	if csrf {
		order = append(order, "csrf")
	}
	if len(values) != len(order) {
		return nil, errors.New("album hidden context contains missing or shadow fields")
	}
	result := make([]NativeHiddenField, 0, len(order))
	for _, key := range order {
		value, present := values[key]
		if !present {
			return nil, errors.New("album original hidden field is missing")
		}
		if key == "csrf" {
			if strings.TrimSpace(value) == "" || value == view.SID {
				return nil, errors.New("album operation has no independent backend CSRF")
			}
		} else if match, known := context[key]; !known || value != match {
			return nil, errors.New("album hidden context changes actual target or operation")
		}
		result = append(result, NativeHiddenField{Name: key, Value: value})
	}
	return result, nil
}

func memberAlbumFormPrepare(source *MemberAlbumForm, view MemberAlbumView, target, method, encoding string, specs []memberAlbumFieldSpec, order []string, expected map[string]string, csrf bool) (*MemberAlbumForm, error) {
	if source == nil || source.ActionURL != target || source.Method != method || source.Encoding != encoding || strings.TrimSpace(source.SubmitLabel) == "" || memberAlbumText(source.Name, source.SubmitName, source.SubmitLabel) != nil || !memberAlbumFormName(source.Name) {
		return nil, errors.New("album original form transport is missing or altered")
	}
	switch source.SubmitName {
	case "", "bt", "f", "g", "go":
	default:
		return nil, errors.New("album submit control changes the original request fields")
	}
	form := *source
	var err error
	form.HiddenFields, err = memberAlbumHidden(source.HiddenFields, view, order, expected, csrf)
	if err != nil {
		return nil, err
	}
	if len(source.Fields) != len(specs) {
		return nil, errors.New("album original visible field sequence is incomplete")
	}
	form.Fields = append([]MemberAlbumField(nil), source.Fields...)
	for i, spec := range specs {
		field := &form.Fields[i]
		if field.Name != spec.name || field.Kind != spec.kind || field.Size != spec.size || field.Rows != spec.rows || field.MaxLength != spec.max || memberAlbumText(field.Label, field.Value, field.Hint) != nil {
			return nil, errors.New("album visible control differs from the original field, size or variant")
		}
		if field.Kind == "file" && field.Value != "" || field.Kind != "select" && len(field.Options) != 0 {
			return nil, errors.New("album file or nonselect control carries unsupported values")
		}
		if field.Kind == "select" {
			if len(field.Options) == 0 {
				return nil, errors.New("album select lacks actual backend options")
			}
			field.Options = append([]MemberAlbumOption(nil), field.Options...)
			seen, selected := map[string]bool{}, 0
			originalPrefix := memberAlbumOriginalSelectShape(*field, view, target)
			if memberAlbumOriginalSelectPrefix(view, field.Name) && len(field.Options) > 1 &&
				field.Options[0].Selected && field.Options[0].Value == field.Value &&
				field.Options[0].Label == field.Value && !originalPrefix {
				return nil, errors.New("album original current-prefix options are incomplete or altered")
			}
			for optionIndex, option := range field.Options {
				originalRepeat := originalPrefix && optionIndex > 0 && option.Value == field.Value
				blankCurrent := originalPrefix && optionIndex == 0 && option.Value == "" && option.Label == ""
				if seen[option.Value] && !originalRepeat || memberAlbumText(option.Value, option.Label) != nil || strings.TrimSpace(option.Label) == "" && !blankCurrent {
					return nil, errors.New("album select options differ from the original current-prefix/full-list controls")
				}
				seen[option.Value] = true
				if option.Selected {
					selected++
					if option.Value != field.Value {
						return nil, errors.New("album selected option differs from actual display value")
					}
				}
			}
			if selected > 1 || !seen[field.Value] {
				return nil, errors.New("album selected value is absent or ambiguous")
			}
		}
	}
	return &form, nil
}

func memberAlbumOriginalSelectPrefix(view MemberAlbumView, name string) bool {
	if view.Variant != "HTML" {
		return false
	}
	switch view.Kind {
	case MemberAlbumUpload:
		return name == "smalltypeid" || name == "toclassid"
	case MemberAlbumEdit:
		return name == "smalltypeid" || name == "toclassid" || name == "ishidden"
	case MemberAlbumMove:
		return name == "tosmalltypeid" || name == "toclassid"
	}
	return false
}

// Original HTML current/default/list shape; raw current text is display data,
// not proof of category membership, ownership or permission.
func memberAlbumOriginalSelectShape(field MemberAlbumField, view MemberAlbumView, target string) bool {
	path, err := MemberAlbumPath(view.Kind)
	if err != nil || target != path || field.Kind != "select" ||
		!memberAlbumOriginalSelectPrefix(view, field.Name) || len(field.Options) < 2 {
		return false
	}
	first := field.Options[0]
	if first.Value != field.Value || first.Label != field.Value || !first.Selected {
		return false
	}
	zeroLabel := "0_\u9ed8\u8ba4"
	if view.Kind == MemberAlbumMove && field.Name == "tosmalltypeid" {
		zeroLabel = "0_\u7cfb\u7edf\u5206\u7c7b\u6240\u6709"
	}
	if field.Name == "ishidden" {
		zeroLabel = "0_\u662f"
	}
	if field.Options[1].Value != "0" || field.Options[1].Label != zeroLabel {
		return false
	}
	tail := map[string]bool{}
	for index, option := range field.Options[1:] {
		if option.Selected || tail[option.Value] {
			return false
		}
		tail[option.Value] = true
		if index > 0 && (!memberAlbumNumber(option.Value, false) || !strings.HasPrefix(option.Label, option.Value+"_")) {
			return false
		}
	}
	if field.Name == "ishidden" {
		return len(field.Options) == 3 && field.Options[2].Value == "1" && field.Options[2].Label == "1_\u5426"
	}
	return true
}

func memberAlbumConfirmationPrepare(source *MemberAlbumConfirmation, view MemberAlbumView, target, operation string, order []string) (*MemberAlbumConfirmation, error) {
	if source == nil || source.Method != "get" || source.ActionURL != target || strings.TrimSpace(source.Label) == "" || memberAlbumText(source.Label) != nil {
		return nil, errors.New("album confirmation differs from the original GET operation")
	}
	form := *source
	var err error
	form.HiddenFields, err = memberAlbumHidden(source.HiddenFields, view, order, map[string]string{"action": operation}, false)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	for _, field := range form.HiddenFields {
		q.Set(field.Name, field.Value)
	}
	form.LinkURL = target + "?" + q.Encode()
	if source.LinkURL != "" && source.LinkURL != form.LinkURL {
		return nil, errors.New("album confirmation link shadows original parameters")
	}
	if err := memberAlbumLink(BookListLink{Key: "confirmation", Label: form.Label, URL: form.LinkURL}, view, target, map[string]string{"action": operation}, false); err != nil {
		return nil, err
	}
	return &form, nil
}

func memberAlbumPagerPrepare(source *MemberAlbumPager, view MemberAlbumView, target string) (*MemberAlbumPager, error) {
	if source == nil {
		return nil, nil
	}
	if memberAlbumText(source.Summary) != nil {
		return nil, errors.New("album pager text is invalid")
	}
	pager := *source
	pager.Links = append([]BookListLink(nil), source.Links...)
	expected := map[string]string{"classid": view.ClassID}
	if target == MemberAlbumListPath {
		expected["smalltypeid"] = view.SmallTypeID
		if view.Admission != nil {
			expected["touserid"] = view.Admission.TargetUserID
		}
	}
	if target == MemberAlbumDetailPath || target == MemberAlbumRepliesPath {
		expected["id"] = view.RecordID
	}
	for _, link := range pager.Links {
		if err := memberAlbumLink(link, view, target, expected, true); err != nil {
			return nil, err
		}
	}
	if source.Jump != nil {
		j := *source.Jump
		// Only the actual Book_View ContentPager submits vpage, not another pager.
		detailContentPager := view.Kind == MemberAlbumDetail && target == MemberAlbumDetailPath &&
			view.Detail != nil && source == view.Detail.ContentPager
		validJumpField := len(j.Fields) == 1 && (j.Fields[0].Name == "page" || j.Fields[0].Name == "lpage" ||
			detailContentPager && j.Fields[0].Name == "vpage")
		if j.Method != "get" || j.Encoding != "" || j.ActionURL != target || !validJumpField || j.Fields[0].Kind != "text" || strings.TrimSpace(j.SubmitLabel) == "" {
			return nil, errors.New("album original page jump is invalid")
		}
		q := url.Values{}
		for _, field := range j.HiddenFields {
			if field.Name == j.Fields[0].Name || q.Has(field.Name) {
				return nil, errors.New("album page jump shadows its page control")
			}
			q.Set(field.Name, field.Value)
		}
		if _, err := memberAlbumNativeURL(target+"?"+q.Encode(), view, 0); err != nil {
			return nil, err
		}
		if memberAlbumText(j.Fields[0].Value, j.Fields[0].Label, j.SubmitLabel, j.SubmitName, j.Name) != nil {
			return nil, errors.New("album page jump text is invalid")
		}
		j.HiddenFields = append([]NativeHiddenField(nil), j.HiddenFields...)
		j.Fields = append([]MemberAlbumField(nil), j.Fields...)
		pager.Jump = &j
	}
	return &pager, nil
}

func memberAlbumImageValidate(image MemberAlbumImage, view MemberAlbumView, avatar bool) error {
	if err := memberAlbumFileURL(image.URL); err != nil {
		return err
	}
	if err := memberAlbumText(image.Alt); err != nil {
		return err
	}
	if image.Download != nil {
		if err := memberAlbumDownload(*image.Download, view); err != nil {
			return err
		}
	}
	if image.SetAvatar != nil {
		if !avatar || view.Admission == nil || !view.Admission.Owner {
			return errors.New("album avatar control is not the first admitted owner photo")
		}
		_, err := memberAlbumConfirmationPrepare(image.SetAvatar, view, MemberAlbumDetailPath, "addhead", []string{"action", "siteid", "classid", "id", "sid"})
		if err != nil {
			return err
		}
	}
	return nil
}

func memberAlbumPhotosValidate(rows []MemberAlbumPhoto, view MemberAlbumView, public bool) error {
	seen := map[string]bool{}
	for _, row := range rows {
		if !memberAlbumNumber(row.ID, false) || seen[row.ID] || strings.TrimSpace(row.Title) == "" || memberAlbumText(row.IndexText, row.Title, row.Clicks, row.Replies, row.UploadedAt) != nil {
			return errors.New("album photo identity or display text is invalid")
		}
		seen[row.ID] = true
		if public && len(utf16.Encode([]rune(row.Title))) > 8 {
			return errors.New("album public title was not trimmed by the original backend rule")
		}
		if err := memberAlbumLink(row.Detail, view, MemberAlbumDetailPath, map[string]string{"id": row.ID}, false); err != nil {
			return err
		}
		if err := memberAlbumImageValidate(row.Thumbnail, view, false); err != nil {
			return err
		}
		for _, image := range row.Images {
			if err := memberAlbumImageValidate(image, view, false); err != nil {
				return err
			}
		}
		for _, operation := range []struct {
			link *BookListLink
			path string
		}{{row.Move, MemberAlbumMovePath}, {row.Edit, MemberAlbumEditPath}, {row.Delete, MemberAlbumDeletePath}} {
			if operation.link == nil {
				continue
			}
			if view.Admission == nil || !view.Admission.Owner {
				return errors.New("album nonowner row exposes owner controls")
			}
			if err := memberAlbumLink(*operation.link, view, operation.path, map[string]string{"id": row.ID}, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func memberAlbumCategoriesValidate(rows []MemberAlbumCategory, view MemberAlbumView, editor bool) error {
	seen := map[string]bool{}
	for _, row := range rows {
		if !memberAlbumNumber(row.ID, false) || seen[row.ID] || memberAlbumText(row.Order, row.Title) != nil || strings.TrimSpace(row.Title) == "" {
			return errors.New("album category identity or title is invalid")
		}
		seen[row.ID] = true
		if !editor || row.Link != (BookListLink{}) {
			if err := memberAlbumLink(row.Link, view, MemberAlbumListPath, map[string]string{"smalltypeid": row.ID}, false); err != nil {
				return err
			}
		}
		if !editor && (row.Edit != nil || row.Delete != nil) {
			return errors.New("album overview mixes category editor controls")
		}
		if editor {
			if row.Edit == nil || row.Delete == nil {
				return errors.New("album original category edit/delete controls are missing")
			}
			if err := memberAlbumLink(*row.Edit, view, MemberAlbumCategoryEditPath, map[string]string{"id": row.ID}, false); err != nil {
				return err
			}
			if err := memberAlbumLink(*row.Delete, view, MemberAlbumCategoryDeletePath, map[string]string{"id": row.ID}, false); err != nil {
				return err
			}
		}
	}
	return nil
}
