package frontend

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"strconv"
	"strings"
)

//go:embed assets/member-mobileua.css assets/member-mobileua.js
var memberMobileUAAssets embed.FS
var memberMobileUATemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/member-mobileua.html"))

type memberMobileUATemplateData struct {
	MemberMobileUAView
	Layout                                    pageLayout
	Title, Message, ScriptURL                 string
	Text, Detail, AddForm, Success, HasParent bool
	Hidden                                    []NativeHiddenField
	Description                               template.HTML
	Tail                                      []MemberProfileViewTailPart
}

func memberMobileUAPositiveID(value string) bool {
	id, err := strconv.ParseInt(value, 10, 64)
	return err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}

func memberMobileUAInsertID(value string) bool {
	id, err := strconv.ParseInt(value, 10, 32)
	return err == nil && id > 0 && strconv.FormatInt(id, 10) == value
}

// UA source controls use the admitted display SID for guests too. This
// narrow original-path validator does not grant a member or modify admission.
func memberMobileUAURL(value string, page PageContext, sid string, depth int) error {
	if depth > 2 {
		return errors.New("mobile UA return nesting exceeds source contract")
	}
	native, err := NativePageURL(value)
	if err != nil {
		return err
	}
	u, err := url.Parse(native)
	if err != nil || u.Fragment != "" || u.ForceQuery {
		return ErrNonNativeURL
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["siteid"]) != 1 || q.Get("siteid") != page.SiteID {
		return errors.New("mobile UA target differs from selected site")
	}
	for key, values := range q {
		if len(values) != 1 || key != strings.ToLower(key) {
			return errors.New("mobile UA query is duplicated or noncanonical")
		}
		switch key {
		case "password", "passwd", "logpass", "csrf", "token", "actiontoken", "cookie", "session", "sessionid":
			return errors.New("mobile UA target contains private action data")
		case "sid":
			if values[0] != "" && values[0] != sid {
				return errors.New("mobile UA target SID differs from source display")
			}
		case "backurl":
			if err := memberMobileUAURL(values[0], page, page.SID, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func memberMobileUAOperation(link BookListLink, page PageContext, key, path, back string, required map[string]string) error {
	if link.Key != key || profileViewText(link.Key, link.Label, link.URL, link.PendingReason) != nil || validateBookListLink(link) != nil {
		return errors.New("mobile UA operation lacks its original purpose or state")
	}
	if link.URL == "" {
		return nil
	}
	if err := memberMobileUAURL(link.URL, page, page.SID, 0); err != nil {
		return err
	}
	u, _ := url.Parse(link.URL)
	q := u.Query()
	if u.Path != path || q.Get("classid") != page.ClassID || len(q["classid"]) != 1 ||
		len(q["backurl"]) != 1 || q.Get("backurl") != back {
		return errors.New("mobile UA operation changes source page or return")
	}
	allowed := map[string]bool{"siteid": true, "classid": true, "backurl": true, "sid": true}
	for field, value := range required {
		allowed[field] = true
		if len(q[field]) != 1 || q.Get(field) != value {
			return errors.New("mobile UA operation changes source selector")
		}
	}
	if key == "reselect" || key == "parent" {
		allowed["key"] = true
	}
	for field := range q {
		if !allowed[field] {
			return errors.New("mobile UA operation has an unknown selector")
		}
	}
	return nil
}

func memberMobileUAValidateTimer(timer *MemberMobileUATimer, detail *MemberMobileUADetail, page PageContext, back string) error {
	if timer == nil || timer.Seconds != 30 || detail == nil {
		return errors.New("mobile UA detail lacks original 30-second timer")
	}
	parts := strings.Split(page.SID, "-")
	if len(parts) != 6 {
		return errors.New("mobile UA timer lacks admitted six-part source SID")
	}
	parts[4] = detail.ID
	sid := strings.Join(parts, "-")
	if err := memberMobileUAURL(timer.URL, page, sid, 0); err != nil {
		return err
	}
	target, _ := url.Parse(timer.URL)
	source, _ := url.Parse(back)
	q, expected := target.Query(), source.Query()
	if len(q["sid"]) != 1 || q.Get("sid") != sid {
		return errors.New("mobile UA timer changes original UA/width SID")
	}
	q.Del("sid")
	expected.Del("sid")
	if target.Path != source.Path || !reflect.DeepEqual(q, expected) {
		return errors.New("mobile UA timer changes original return destination")
	}
	return nil
}

func memberMobileUAPrepareDetail(source MemberMobileUAView, data *memberMobileUATemplateData) error {
	v := source.Data
	if v == nil || !memberMobileUAPositiveID(v.ID) || source.Form != nil || source.Receipt != nil || source.Feedback.Code != "" {
		return errors.New("mobile UA detail lacks actual model or mixes command data")
	}
	if err := profileViewText(v.Mode, v.NameCN, v.NameEN, v.Series, v.OSystem, v.WidthPX, v.HeightPX, v.Version); err != nil {
		return err
	}
	back := source.SourceReturn.URL
	for _, spec := range []struct {
		link      BookListLink
		key, path string
		required  map[string]string
	}{
		{v.SelectScreen, "select-screen", MemberMobileUAViewPath, map[string]string{"action": "OK", "type": "1", "id": v.ID}},
		{v.SelectFullWidth, "select-full-width", MemberMobileUAViewPath, map[string]string{"action": "OK", "type": "1", "id": v.ID, "width": "0"}},
		{v.Correct, "correct", "/wapstyle/mobileua_mod.html", map[string]string{"id": v.ID}},
		{v.Reselect, "reselect", "/wapstyle/mobileua.html", map[string]string{"action": "OK"}},
	} {
		if err := memberMobileUAOperation(spec.link, source.PageContext, spec.key, spec.path, back, spec.required); err != nil {
			return err
		}
	}
	if err := memberMobileUAValidateTimer(source.Timer, v, source.PageContext, back); err != nil {
		return err
	}
	copy := *v
	copy.SelectScreen.Label = "\u6309\u624b\u673a\u5c4f\u5bbd\u5b8c\u6210\u5e76\u4fdd\u5b58"
	copy.SelectFullWidth.Label = "\u6309100%\u5c4f\u5bbd\u5b8c\u6210\u5e76\u4fdd\u5b58"
	copy.Correct.Label = "\u6211\u8981\u6311\u9519"
	copy.Reselect.Label = "\u91cd\u65b0\u9009\u62e9"
	data.Data = &copy
	if v.Description != nil {
		var err error
		data.Description, err = RenderBookViewContent(v.Description)
		if err != nil {
			return err
		}
	}
	data.Detail = true
	data.ScriptURL = MemberMobileUAScriptPath + "?v=" + MemberMobileUAAssetVersion
	return nil
}

func memberMobileUAPrepareForm(source MemberMobileUAView, data *memberMobileUATemplateData) error {
	v := source.Form
	if v == nil || v.ActionURL != MemberMobileUAAddPath || source.Data != nil || source.Timer != nil || source.Receipt != nil {
		return errors.New("mobile UA add lacks original form or mixes outcomes")
	}
	if source.Outcome == MemberMobileUAForm && source.Feedback.Code != "" || source.Outcome == MemberMobileUAInvalid && source.Feedback.Code != "ERR" {
		return errors.New("mobile UA add feedback differs from original INFO branch")
	}
	if err := profileViewText(v.NameCN, v.NameEN, v.Mode, v.Series, v.OSystem, v.Screen, v.Version); err != nil {
		return err
	}
	for _, options := range [][]MemberMobileUAOption{v.Brands, v.Platforms, v.Screens, v.Serials} {
		if options == nil || len(options) > 4096 {
			return errors.New("mobile UA add lacks completed original option query")
		}
		for _, option := range options {
			if err := profileViewText(option.Value, option.Label); err != nil {
				return err
			}
		}
	}
	hidden, err := memberEditorHidden(v.HiddenFields, source.PageContext, map[string]string{"action": "gomod", "id": "", "backurl": source.SourceReturn.URL}, []string{"action", "id", "classid", "siteid", "backurl", "sid"}, false)
	if err != nil {
		return err
	}
	copy := *v
	copy.HiddenFields = append([]NativeHiddenField(nil), v.HiddenFields...)
	copy.Brands = append([]MemberMobileUAOption{}, v.Brands...)
	copy.Platforms = append([]MemberMobileUAOption{}, v.Platforms...)
	copy.Screens = append([]MemberMobileUAOption{}, v.Screens...)
	copy.Serials = append([]MemberMobileUAOption{}, v.Serials...)
	data.Form = &copy
	data.Hidden = hidden
	data.AddForm = true
	if source.Outcome == MemberMobileUAInvalid {
		data.Message = "\u63d0\u4ea4\u6570\u636e\u9519\u8bef\uff0c\u6240\u6709\u9879\u4e0d\u80fd\u4e3a\u7a7a\uff01"
		if data.Text {
			data.Message = "*\u9879\u4e0d\u80fd\u4e3a\u7a7a\uff01"
		}
	}
	return nil
}

// Original UA home return sets classid=0, independently of the selected class.
// All other home fields retain the old site-only boundary; no SID is added.
func memberMobileUAHome(link BookListLink, page PageContext) error {
	if link.Key != "home" || link.URL == "" || profileViewText(link.Key, link.Label, link.URL, link.PendingReason) != nil || validateBookListLink(link) != nil {
		return errors.New("mobile UA home return is missing")
	}
	if err := memberMobileUAURL(link.URL, page, page.SID, 0); err != nil {
		return err
	}
	u, _ := url.Parse(link.URL)
	q := u.Query()
	if u.Path != HomepagePath {
		return errors.New("mobile UA home changes native destination")
	}
	for key, values := range q {
		switch key {
		case "siteid":
		case "classid":
			if values[0] != "0" {
				return errors.New("mobile UA home class differs from original zero class")
			}
		default:
			return errors.New("mobile UA home carries unknown source context")
		}
	}
	return nil
}

func RenderMemberMobileUA(w io.Writer, source MemberMobileUAView) error {
	if source.Kind != MemberMobileUAViewKind && source.Kind != MemberMobileUAAddKind {
		return errors.New("mobile UA page kind is unknown")
	}
	if source.Variant != MemberProfileViewHTML && source.Variant != MemberProfileViewText {
		return errors.New("mobile UA original variant is missing")
	}
	page := ClonePageContext(source.PageContext)
	if page.Navigation == nil {
		return errors.New("mobile UA needs confirmed source page navigation")
	}
	data := memberMobileUATemplateData{MemberMobileUAView: source, Text: source.Variant == MemberProfileViewText}
	data.Title = "\u9009\u5b9a\u578b\u53f7"
	if source.Kind == MemberMobileUAAddKind {
		data.Title = "\u6dfb\u52a0\u578b\u53f7"
	}
	if source.Lang != "0" && source.Lang != "1" {
		data.Title = "Select phone model"
		if source.Kind == MemberMobileUAAddKind {
			data.Title = "add phone model"
		}
	}
	if err := memberMobileUAHome(source.Home, page); err != nil {
		return err
	}
	if source.SourceReturn.Key != "source" || source.SourceReturn.URL == "" || validateBookListLink(source.SourceReturn) != nil {
		return errors.New("mobile UA source return is missing")
	}
	if err := memberMobileUAURL(source.SourceReturn.URL, page, page.SID, 0); err != nil {
		return err
	}
	data.Home.Label = "\u8fd4\u56de\u9996\u9875"
	data.SourceReturn.Label = "\u8fd4\u56de\u6e90\u6765\u9875"
	custom := source.CustomLayout
	switch source.Outcome {
	case MemberMobileUAForm:
		if source.Kind == MemberMobileUAViewKind {
			if err := memberMobileUAPrepareDetail(source, &data); err != nil {
				return err
			}
		} else {
			if err := memberMobileUAPrepareForm(source, &data); err != nil {
				return err
			}
		}
	case MemberMobileUAInvalid:
		if source.Kind != MemberMobileUAAddKind {
			return errors.New("mobile UA invalid input is not an add form")
		}
		if err := memberMobileUAPrepareForm(source, &data); err != nil {
			return err
		}
	case MemberMobileUACommitted:
		r := source.Receipt
		if source.Kind != MemberMobileUAAddKind || source.Data != nil || source.Form != nil || source.Timer != nil || source.Feedback.Code != "" || r == nil || !r.Committed || !r.ReadBackVerified || !memberMobileUAInsertID(r.InsertID) {
			return errors.New("mobile UA success lacks actual inserted/readback receipt")
		}
		data.Success = true
		data.Message = "\u63d0\u4ea4\u6210\u529f\uff0c\u611f\u8c22\u60a8\u7684\u652f\u6301\uff01(\u6570\u636e\u7531\u8d85\u7ea7\u7ba1\u7406\u5458\u5ba1\u6838)"
	case MemberMobileUADenied, MemberMobileUAMissing, MemberMobileUAPending:
		if source.Data != nil || source.Form != nil || source.Receipt != nil || source.Timer != nil || source.Feedback.Code != "" {
			return errors.New("mobile UA unavailable page carries source data")
		}
		custom = nil
		data.Text = false
		var err error
		page, err = nativeDeniedPageContext(page)
		if err != nil {
			return err
		}
		if err := memberMobileUAURL(source.SourceReturn.URL, page, page.SID, 0); err != nil {
			return err
		}
		data.Message = "\u539f\u751f\u624b\u673a\u578b\u53f7\u670d\u52a1\u5c1a\u672a\u5c31\u7eea\u3002"
		if source.Outcome == MemberMobileUADenied {
			data.Message = "\u6ca1\u6709\u6743\u9650\u3002"
		}
		if source.Outcome == MemberMobileUAMissing {
			data.Message = "\u578b\u53f7\u8bb0\u5f55\u4e0d\u5b58\u5728\u3002"
		}
	default:
		return errors.New("mobile UA outcome is unknown")
	}
	if source.Kind == MemberMobileUAAddKind && (data.AddForm || data.Success) {
		if err := memberMobileUAOperation(source.Parent, page, "parent", "/wapstyle/mobileua.html", source.SourceReturn.URL, map[string]string{}); err != nil {
			return err
		}
		data.Parent.Label = "\u8fd4\u56de\u4e0a\u7ea7"
		data.HasParent = true
	}
	if data.Text {
		var err error
		data.Tail, err = profileViewTail(source.TextTail, page, "")
		if err != nil {
			return err
		}
	} else if source.TextTail != nil {
		return errors.New("mobile UA HTML carries a text tail")
	}
	page.Stylesheets = append(page.Stylesheets, MemberMobileUAStylesheetPath+"?v="+MemberMobileUAAssetVersion)
	var err error
	data.Layout, err = newPageLayout(page, data.Title)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	if err := renderNativeLayout(&body, memberMobileUATemplate, "member-mobileua.html", custom, nativeLayoutData{Layout: data.Layout, Page: data}); err != nil {
		return err
	}
	_, err = io.Copy(w, &body)
	return err
}

func ValidateMemberMobileUAView(source MemberMobileUAView) error {
	return RenderMemberMobileUA(io.Discard, source)
}
