package frontend

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const BookViewAddAssetVersion = "20261117-original-post-v1"

//go:embed templates/book_view_add.html assets/book-view-add.css assets/book-view-add.js
var bookViewAddAssets embed.FS

var bookViewAddTemplate = template.Must(template.Must(template.ParseFS(files, "templates/layout.html")).ParseFS(bookViewAddAssets, "templates/book_view_add.html"))

type bookViewAddTemplateData struct {
	BookViewAddView
	Layout      pageLayout
	Labels      map[string]string
	Interactive bool
	EditorBody  template.HTML
	ScriptURL   string
	ToolPairs   [][]BookListLink
}

func bookViewAddLabels(lang string) map[string]string {
	labels := map[string]string{
		"Title": "\u53d1\u8868\u4e3b\u9898", "Class": "\u9009\u62e9\u7248\u5757", "Face": "\u8868\u60c5", "SubType": "\u7c7b\u522b",
		"PostTitle": "\u6807\u9898", "Content": "\u5185\u5bb9", "Submit": "\u53d1\u8868\u65b0\u5e16\u5b50",
		"ImageHint": "\u5982\u9700\u56fe\u6587\u6392\u7248", "AdminReshow": "\u6bcf\u65e5\u7b7e\u5230\u9001\u5e01", "SendMoney": "\u60ac\u8d4f\u5e01",
		"ViewMoney": "\u9700\u8981", "Files": "\u6dfb\u52a0\u6587\u4ef6\u53ef\u591a\u9009", "Width": "\u56fe\u538b\u7f29\u6700\u5927\u5bbd",
		"WidthHint": "px,\u7559\u7a7a\u4e0d\u538b\u7f29\u3002", "Password": "\u6211\u7684\u5bc6\u7801", "Secret": "\u672c\u7248\u6697\u53f7",
		"Instructions": "\u8bf4\u660e:\u4e0b\u62c9\u64cd\u4f5c\u7684\u7279\u6b8a\u5e16\u63a7\u5236\u5f00\u59cb\u53ef\u4ee5\u8f93\u5165[go]\uff0c\u5373[go]\u5b57\u7b26\u540e\u624d\u5f00\u59cb\u63a7\u5236\uff0c\u81ea\u5b9a\u4e49\u5206\u9875[next]\u3002\u4e5f\u53ef\u4ee5\u5b8c\u5168\u7528UBB\u7279\u6b8a\u5e16\u6765\u5b9e\u73b0\uff0c\u8bf7\u67e5\u770bUBB\u65b9\u6cd5\u3002",
		"Bold":         "\u52a0\u7c97", "Italic": "\u659c\u4f53", "Underline": "\u4e0b\u5212\u7ebf", "UL": "\u65e0\u5e8f\u5217\u8868", "OL": "\u6709\u5e8f\u5217\u8868",
		"Link": "\u63d2\u5165\u94fe\u63a5", "Image": "\u63d2\u5165\u56fe\u7247", "Paste": "\u5207\u6362\u7c98\u8d34\u6a21\u5f0f",
		"URL": "URL", "LinkText": "\u94fe\u63a5\u6587\u672c", "Cancel": "\u53d6\u6d88", "Insert": "\u63d2\u5165", "TextMode": "\u5207\u6362\u5230\u7eaf\u6587\u672c",
		"RichMode": "\u56fe\u6587\u6a21\u5f0f", "Close": "\u5173\u95ed", "Plain": "\u7eaf\u6587\u672c\u6a21\u5f0f",
		"ImageURLPrompt": "\u8bf7\u8f93\u5165\u56fe\u7247URL\u5730\u5740", "ImageTip": "\u63d0\u793a\uff1a\u8bf7\u5148\u4e0a\u4f20\u56fe\u7247\u5230\u76f8\u518c\uff0c\u7136\u540e\u590d\u5236\u56fe\u7247\u94fe\u63a5\u7c98\u8d34\u5230\u8fd9\u91cc",
		"LinkURLPrompt": "\u94fe\u63a5URL", "LinkTextPlaceholder": "\u70b9\u51fb\u8fd9\u91cc", "CurrentMode": "\u5f53\u524d\u6a21\u5f0f",
		"RichModeTip": "\u56fe\u6587\u6a21\u5f0f\uff1a\u4fdd\u7559\u56fe\u7247\u548c\u683c\u5f0f", "PlainModeTip": "\u7eaf\u6587\u672c\u6a21\u5f0f\uff1a\u53ea\u4fdd\u7559\u6587\u5b57", "RichSwitch": "\u5207\u6362\u5230\u56fe\u6587\u6a21\u5f0f",
	}
	if lang == "1" {
		labels["Title"], labels["PostTitle"], labels["Content"] = "\u767c\u8868\u4e3b\u984c", "\u6a19\u984c", "\u5167\u5bb9"
	} else if lang != "0" {
		labels["Title"], labels["PostTitle"], labels["Content"], labels["Submit"] = "add subject", "Title", "Content", "submit new subject"
	}
	return labels
}

func bookViewAddNumber(value string, allowZero bool) bool {
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && strconv.FormatInt(n, 10) == value && (n > 0 || allowZero && n == 0)
}

func bookViewAddLink(link BookListLink, view BookViewAddView, paths ...string) error {
	if err := bookViewText(link.Key, link.Label, link.URL, link.PendingReason); err != nil {
		return err
	}
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if link.URL == "" {
		return nil
	}
	u, err := accountNavigationURL(link.URL, paths...)
	if err != nil || u.Fragment != "" || layoutURLHasLegacyTarget(link.URL) {
		return errors.New("ordinary post link is not an admitted native target")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query["siteid"]) != 1 || query.Get("siteid") != view.SiteID {
		return errors.New("ordinary post link changes the selected site")
	}
	for key, values := range query {
		name := strings.ToLower(key)
		if len(values) != 1 || bookViewContentChoice(name, "sid", "csrf", "password", "needpw", "secret", "book_content") || !bookViewContentText(values[0]) {
			return errors.New("ordinary post link duplicates context or carries SID")
		}
		if name == "return" || name == "backurl" {
			back, err := accountNavigationURL(values[0], BookViewAddPath, BookListPath, HomepagePath)
			if err != nil || back.Fragment != "" || layoutURLHasLegacyTarget(values[0]) || bookViewURLHasSID(values[0]) {
				return errors.New("ordinary post nested return is not a safe local target")
			}
			backQuery, err := url.ParseQuery(back.RawQuery)
			if err != nil || len(backQuery["siteid"]) != 1 || backQuery.Get("siteid") != view.SiteID || backQuery.Has("return") || backQuery.Has("backurl") {
				return errors.New("ordinary post nested return changes site or is recursive")
			}
		}
	}
	return nil
}

func bookViewAddOptions(options []BookViewAddOption, selected string, numeric bool, emptySelected bool) error {
	seen := make(map[string]bool)
	for _, option := range options {
		if err := bookViewRequired(option.Value, option.Label); err != nil {
			return err
		}
		if seen[option.Value] || numeric && !bookViewAddNumber(option.Value, false) {
			return errors.New("ordinary post option is duplicated or invalid")
		}
		seen[option.Value] = true
	}
	if !seen[selected] && !(emptySelected && selected == "") {
		return errors.New("ordinary post selected option is absent")
	}
	return nil
}

func validateBookViewAddForm(form *BookViewAddFormData, view BookViewAddView) (template.HTML, error) {
	if form == nil || form.ActionURL != BookViewAddPath || form.ClassID != view.ClassID || !bookViewAddNumber(form.ClassID, false) || !bookViewAddNumber(form.Page, false) {
		return "", errors.New("ordinary post form has invalid native context")
	}
	if form.EntryAction != "" && form.EntryAction != "class" && form.EntryAction != "friends" {
		return "", errors.New("ordinary post entry action is unsupported")
	}
	if err := bookViewText(form.Title, form.Content, form.Face, form.SubType, form.Reshow, form.SendMoney, form.ViewType, form.ViewMoney, form.Width, form.Height, form.UploadPendingReason); err != nil {
		return "", err
	}
	if len(form.Content) > maxBookViewContentSource {
		return "", errors.New("ordinary post redisplay exceeds content limit")
	}
	if len(form.ClassOptions) != 0 {
		if err := bookViewAddOptions(form.ClassOptions, form.ClassID, true, false); err != nil {
			return "", err
		}
	}
	for _, options := range []struct {
		list     []BookViewAddOption
		selected string
	}{{form.FaceOptions, form.Face}, {form.SubTypeOptions, form.SubType}} {
		if err := bookViewAddOptions(options.list, options.selected, false, true); err != nil {
			return "", err
		}
	}
	if len(form.ViewTypeOptions) != 8 {
		return "", errors.New("ordinary post requires original eight view-condition options")
	}
	for i, option := range form.ViewTypeOptions {
		if option.Value != strconv.Itoa(i) || strings.TrimSpace(option.Label) == "" || !bookViewContentText(option.Label) {
			return "", errors.New("ordinary post view-condition order is invalid")
		}
	}
	if !bookViewContentChoice(form.ViewType, "0", "1", "2", "3", "4", "5", "6", "7") {
		return "", errors.New("ordinary post view condition is invalid")
	}
	required := map[string]string{"action": "gomod", "siteid": view.SiteID, "page": form.Page, "sid": view.SID}
	ordered := []string{"action", "siteid", "page", "sid", "csrf"}
	if len(form.HiddenFields) < len(ordered) {
		return "", errors.New("ordinary post hidden context is incomplete")
	}
	for i, name := range ordered {
		if form.HiddenFields[i].Name != name {
			return "", errors.New("ordinary post hidden context order differs from original form")
		}
	}
	seen := make(map[string]bool)
	for _, field := range form.HiddenFields {
		if !nativeHiddenFieldName(field.Name) || field.Name != strings.ToLower(field.Name) || seen[field.Name] || !bookViewContentText(field.Value) {
			return "", errors.New("ordinary post hidden field is invalid or duplicated")
		}
		seen[field.Name] = true
		if value, ok := required[field.Name]; ok {
			if field.Value != value {
				return "", errors.New("ordinary post hidden field changes native context")
			}
			continue
		}
		switch field.Name {
		case "csrf":
			if strings.TrimSpace(field.Value) == "" {
				return "", errors.New("ordinary post CSRF token is missing")
			}
		case "return", "backurl":
			if err := bookViewAddLink(BookListLink{Key: field.Name, Label: field.Name, URL: field.Value}, view, BookListPath, HomepagePath); err != nil {
				return "", err
			}
		default:
			return "", errors.New("ordinary post hidden field shadows a control or lacks a protocol")
		}
	}
	for _, name := range ordered {
		if !seen[name] {
			return "", errors.New("ordinary post hidden context is incomplete")
		}
	}
	if err := validateBookViewFields(form.Notices); err != nil {
		return "", err
	}
	for _, notice := range form.Notices {
		if notice.Link != nil {
			return "", errors.New("ordinary post notices require provider-formatted text, not hidden links")
		}
	}
	if form.Upload != nil {
		if err := bookViewText(form.Upload.Accept, form.Upload.Hint); err != nil || form.UploadPendingReason != "" {
			return "", errors.New("ordinary post upload display is ambiguous")
		}
	} else if strings.TrimSpace(form.UploadPendingReason) == "" {
		return "", errors.New("ordinary post upload capability or pending reason is missing")
	}
	if form.Challenge != nil {
		challenge := form.Challenge
		if challenge.FieldName != "checkcode" || strings.TrimSpace(challenge.Label) == "" || (challenge.Image == nil) == (strings.TrimSpace(challenge.Text) == "") {
			return "", errors.New("ordinary post verification challenge is incomplete")
		}
		if err := bookViewText(challenge.Label, challenge.Text); err != nil {
			return "", err
		}
		if challenge.Image != nil {
			if _, ok := bookViewContentURL(challenge.Image.URL, true); !ok {
				return "", errors.New("ordinary post verification image URL is invalid")
			}
			if err := validateBookViewImage(*challenge.Image); err != nil {
				return "", err
			}
		}
	}
	if form.EntryAction == "friends" {
		if err := bookViewAddLink(form.FriendsProfile, view, "/bbs/modifyuserfriends.html"); err != nil {
			return "", err
		}
	} else if err := bookViewAddLink(form.ImageUpload, view, "/album/admin_wapadd.html"); err != nil {
		return "", err
	}
	if form.EditorHTML == nil {
		return "", nil
	}
	if form.EditorHTML.HTML != form.Content {
		return "", errors.New("ordinary post rich initial content differs from its submitted source")
	}
	z := html.NewTokenizer(strings.NewReader(form.EditorHTML.HTML))
	for token := z.Next(); token != html.ErrorToken; token = z.Next() {
		if token != html.StartTagToken && token != html.SelfClosingTagToken {
			continue
		}
		for _, attr := range z.Token().Attr {
			if attr.Key == "id" || attr.Key == "name" {
				return "", errors.New("ordinary post editor content cannot claim control identities")
			}
		}
	}
	return RenderBookViewContent(form.EditorHTML)
}

func ValidateBookViewAddView(view BookViewAddView) error { return RenderBookViewAdd(io.Discard, view) }

func RenderBookViewAdd(w io.Writer, view BookViewAddView) error {
	view.PageContext = ClonePageContext(view.PageContext)
	if !bookViewAddNumber(view.SiteID, false) {
		return errors.New("ordinary post site identity is invalid")
	}
	if err := bookViewText(view.Message); err != nil {
		return err
	}
	data := bookViewAddTemplateData{BookViewAddView: view, Labels: bookViewAddLabels(view.Lang)}
	switch view.Outcome {
	case BookViewAddForm, BookViewAddInvalid:
		if view.Outcome == BookViewAddInvalid && strings.TrimSpace(view.Message) == "" {
			return errors.New("ordinary post rejection must have an actual message")
		}
		if view.Receipt != nil {
			return errors.New("ordinary post form cannot carry a success receipt")
		}
		body, err := validateBookViewAddForm(view.Form, view)
		if err != nil {
			return err
		}
		data.EditorBody, data.Interactive = body, true
	case BookViewAddCreated:
		if view.Form != nil || view.Receipt == nil || !bookViewAddNumber(view.Receipt.PostID, false) || strings.TrimSpace(view.Receipt.Message) == "" {
			return errors.New("ordinary post success requires its real receipt, not a form")
		}
		if err := bookViewText(append([]string{view.Receipt.Message}, view.Receipt.Details...)...); err != nil {
			return err
		}
		if err := bookViewAddLink(view.Receipt.Continue, view, BookViewPath); err != nil || view.Receipt.Continue.URL == "" {
			return errors.New("ordinary post receipt requires its native created-post destination")
		}
		u, _ := url.Parse(view.Receipt.Continue.URL)
		if u.Query().Get("id") != view.Receipt.PostID || u.Query().Get("classid") != view.ClassID {
			return errors.New("ordinary post receipt destination differs from created identity")
		}
	case BookViewAddDenied, BookViewAddPending:
		if strings.TrimSpace(view.Message) == "" {
			return errors.New("ordinary post denied or pending state requires a message")
		}
		// Dirty private producer fields must not leak into a denied page.
		view.Form, view.Receipt, view.Tools, view.CustomLayout = nil, nil, nil, nil
		data.BookViewAddView = view
	default:
		return errors.New("unknown ordinary post outcome")
	}
	if data.Interactive || view.Outcome == BookViewAddCreated {
		keys := []string{"bet", "gift", "friends", "vote", "file", "ubb"}
		paths := []string{"/bbs/marksix/doit.html", "/bbs/book_view_sendmoney.html", BookViewAddPath, "/bbs/book_view_addvote.html", "/bbs/book_view_addfile.html", "/bbs/book_view_ubb.html"}
		if len(view.Tools) != len(keys) {
			return errors.New("ordinary post original tool group is incomplete")
		}
		for i, link := range view.Tools {
			if link.Key != keys[i] {
				return errors.New("ordinary post original tool order is invalid")
			}
			if err := bookViewAddLink(link, view, paths[i]); err != nil {
				return err
			}
		}
		data.ToolPairs = [][]BookListLink{view.Tools[:2], view.Tools[2:4], view.Tools[4:6]}
		data.ScriptURL = BookViewAddScriptPath + "?v=" + BookViewAddAssetVersion
	}
	if len(view.ReturnLinks) == 0 {
		return errors.New("ordinary post has no actual return navigation")
	}
	for _, link := range view.ReturnLinks {
		if link.URL == "" {
			return errors.New("ordinary post return cannot be pending")
		}
		if err := bookViewAddLink(link, view, BookListPath, HomepagePath); err != nil {
			return err
		}
	}
	public, err := bookViewPublicContext(view.PageContext)
	if err != nil {
		return err
	}
	public.Stylesheets = append(public.Stylesheets, BookViewAddStylesheetPath+"?v="+BookViewAddAssetVersion)
	data.PageContext = public
	data.Layout, err = newPageLayout(public, data.Labels["Title"])
	if err != nil {
		return err
	}
	return renderNativeLayout(w, bookViewAddTemplate, "book_view_add.html", view.CustomLayout, nativeLayoutData{Layout: data.Layout, Page: data})
}
