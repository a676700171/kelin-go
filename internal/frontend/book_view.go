package frontend

import (
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const (
	BookViewStylesheetVersion = "20261118-view-v3-quick-popup"
	BookViewScriptVersion     = "20261118-view-v2-quick-ajax"
)

//go:embed assets/book-view.css assets/book-view.js
var bookViewAssets embed.FS

var bookViewTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/book_view.html"))

type bookViewReplyDisplay struct {
	BookViewReply
	ContentHTML               template.HTML
	OriginalAuthor            *bookViewOriginalAuthor
	DisplayDate, DisplayFloor string
	RowClass                  string
}

type bookViewTemplateData struct {
	BookViewView
	Layout                                              pageLayout
	Ready                                               bool
	Labels                                              map[string]string
	BodyHTML, TopHTML, BottomHTML, FooterHTML, DownHTML template.HTML
	ReplyRows                                           []bookViewReplyDisplay
	OriginalAuthor                                      *bookViewOriginalAuthor
	OriginalReplyForm, OriginalConfirmation             *bookViewOriginalForm
	ShareActions, MoreActions, OtherActions             []bookViewOriginalAction
	HTMLActionPending                                   string
	ScriptURL                                           string
}

func bookViewLabelsFor(lang string) map[string]string {
	index := 2
	if lang == "0" {
		index = 0
	} else if lang == "1" {
		index = 1
	}
	values := map[string][3]string{
		"PageTitle": {"\u5e16\u5b50\u8be6\u60c5", "\u5e16\u5b50\u8a73\u60c5", "Post details"},
		"Date":      {"\u65f6\u95f4", "\u6642\u9593", "Date"}, "Views": {"\u9605\u8bfb", "\u95b1\u8b80", "Views"},
		"Class": {"\u680f\u76ee", "\u6b04\u76ee", "Column"}, "Author": {"\u697c\u4e3b", "\u6a13\u4e3b", "Author"},
		"AuthorID": {"\u4f1a\u5458ID", "\u6703\u54e1ID", "Member ID"}, "Replies": {"\u6700\u65b0\u56de\u590d", "\u6700\u65b0\u56de\u8986", "Latest replies"},
		"Reward": {"\u5f97\u91d1", "\u5f97\u91d1", "Reward"}, "Signature": {"\u7b7e\u540d", "\u7c3d\u540d", "Signature"},
		"Content": {"\u5185\u5bb9", "\u5167\u5bb9", "Content"}, "Secret": {"\u672c\u7248\u6697\u53f7", "\u672c\u7248\u6697\u865f", "Board secret"},
		"SendMessage": {"\u901a\u77e5\u697c\u4e3b", "\u901a\u77e5\u6a13\u4e3b", "Notify author"}, "Return": {"\u8fd4\u56de", "\u8fd4\u56de", "Return"},
		"Metadata":     {"\u5e16\u5b50\u4fe1\u606f", "\u5e16\u5b50\u8cc7\u8a0a", "Post information"},
		"PreviousNext": {"\u524d\u540e\u5e16\u5b50", "\u524d\u5f8c\u5e16\u5b50", "Previous and next posts"},
		"Vote":         {"\u6295\u7968", "\u6295\u7968", "Poll"}, "Attachments": {"\u9644\u4ef6", "\u9644\u4ef6", "Attachments"},
		"Pending":           {"\u5f85\u63a5\u5165", "\u5f85\u63a5\u5165", "Pending"},
		"Popularity":        {"\u4eba\u6c14", "\u4eba\u6c23", "Popularity"},
		"AuthorDetails":     {"\u697c\u4e3b\u8d44\u6599", "\u6a13\u4e3b\u8cc7\u6599", "Author details"},
		"MoreActions":       {"\u66f4\u591a\u64cd\u4f5c", "\u66f4\u591a\u64cd\u4f5c", "More actions"},
		"HTMLActionPending": {"\u539f\u751f\u4e92\u52a8\u5f85\u63a5\u5165", "\u539f\u751f\u4e92\u52d5\u5f85\u63a5\u5165", "Native interactions pending"},
		"PublishReply":      {"\u53d1\u8868\u56de\u590d", "\u767c\u8868\u56de\u8986", "Publish reply"},
	}
	labels := make(map[string]string, len(values))
	for key, texts := range values {
		labels[key] = texts[index]
	}
	return labels
}

func bookViewText(values ...string) error {
	for _, value := range values {
		if !utf8.ValidString(value) {
			return errors.New("book view display is not UTF-8")
		}
	}
	return nil
}

func bookViewRequired(values ...string) error {
	if err := bookViewText(values...); err != nil {
		return err
	}
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return errors.New("book view required display field is missing")
		}
	}
	return nil
}

func validateBookViewLink(link BookListLink) error {
	if err := bookViewRequired(link.Key, link.Label); err != nil {
		return err
	}
	if err := validateBookListLink(link); err != nil {
		return err
	}
	if link.URL == "" {
		return nil
	}
	u, err := url.Parse(link.URL)
	if err != nil {
		return err
	}
	if _, err := url.ParseQuery(u.RawQuery); err != nil {
		return errors.New("book view link query is invalid")
	}
	return validateLayoutURLs(&html.Node{Type: html.ElementNode, Data: "a", Attr: []html.Attribute{{Key: "href", Val: link.URL}}})
}

func validateBookViewLinks(links []BookListLink) error {
	seen := make(map[string]bool, len(links))
	for _, link := range links {
		if seen[link.Key] {
			return errors.New("book view duplicate navigation key")
		}
		seen[link.Key] = true
		if err := validateBookViewLink(link); err != nil {
			return err
		}
	}
	return nil
}

func bookViewURLHasSID(value string) bool {
	u, err := url.Parse(value)
	if err != nil {
		return true
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return true
	}
	for name := range query {
		if strings.EqualFold(name, "sid") {
			return true
		}
	}
	return false
}

func validateBookViewReturns(links []BookListLink, hasDown bool) error {
	if hasDown {
		if len(links) != 0 {
			return errors.New("book view custom down navigation duplicates return links")
		}
		return nil
	}
	if len(links) == 0 {
		return errors.New("book view has no real return navigation")
	}
	if err := validateBookViewLinks(links); err != nil {
		return err
	}
	for _, link := range links {
		if link.URL == "" || bookViewURLHasSID(link.URL) {
			return errors.New("book view return must be active and must not carry SID")
		}
	}
	return nil
}

func validateBookViewFields(fields []BookViewField) error {
	seen := make(map[string]bool, len(fields))
	for _, field := range fields {
		if err := bookViewRequired(field.Key, field.Label); err != nil {
			return err
		}
		if seen[field.Key] || (field.Link == nil) == (field.Text == "") {
			return errors.New("book view display field is duplicate or has ambiguous content")
		}
		seen[field.Key] = true
		if err := bookViewText(field.Text); err != nil {
			return err
		}
		if field.Link != nil {
			if err := validateBookViewLink(*field.Link); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateBookViewImage(image BookViewImage) error {
	if !myFileImageURL(image.URL) {
		return errors.New("book view image URL is invalid")
	}
	return bookViewText(image.Alt)
}

func validateBookViewAuthor(author BookViewAuthor) error {
	if err := bookViewRequired(author.ID, author.Nickname); err != nil {
		return err
	}
	if !bookListColor(author.Color) {
		return errors.New("book view author color is invalid")
	}
	if err := bookViewText(author.Signature); err != nil {
		return err
	}
	if author.Avatar != nil {
		if err := validateBookViewImage(*author.Avatar); err != nil {
			return err
		}
	}
	for _, image := range author.Icons {
		if err := validateBookViewImage(image); err != nil {
			return err
		}
	}
	if err := validateBookViewFields(author.Fields); err != nil {
		return err
	}
	return validateBookViewLinks(author.Links)
}

func validateBookViewForm(form *BookViewForm, view BookViewView) error {
	if form == nil {
		return nil
	}
	if err := bookViewRequired(form.ActionURL, form.SubmitLabel); err != nil {
		return err
	}
	if err := bookViewText(form.Message, form.ContentLabel, form.SecretLabel, form.SendMessageLabel); err != nil {
		return err
	}
	u, err := accountNavigationURL(form.ActionURL, BookViewPath)
	if err != nil || u.Fragment != "" || layoutURLHasLegacyTarget(form.ActionURL) {
		return errors.New("book view form must target its native POST page")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return errors.New("book view form query is invalid")
	}
	context := map[string]string{"id": view.ID, "siteid": view.SiteID, "classid": view.ClassID, "sid": view.SID}
	seen := make(map[string]bool, len(form.Hidden))
	for key, value := range form.Hidden {
		name := strings.ToLower(key)
		if !nativeHiddenFieldName(key) || !utf8.ValidString(value) || seen[name] {
			return errors.New("book view form hidden field is invalid or duplicated")
		}
		seen[name] = true
		switch name {
		case "password", "needpassword", "logpass", "content", "secret", "sendmsg", "submit":
			return errors.New("book view form cannot reflect credentials or shadow its controls")
		case "action", "csrf":
			if strings.TrimSpace(value) == "" || key != name {
				return errors.New("book view form action or CSRF is invalid")
			}
		case "backurl":
			if _, err := accountNavigationURL(value); err != nil || layoutURLHasLegacyTarget(value) {
				return errors.New("book view form return URL is invalid")
			}
		}
		if expected, ok := context[name]; ok && (key != name || value != expected) {
			return errors.New("book view form hidden identity does not match its page")
		}
	}
	for _, key := range []string{"action", "id", "siteid"} {
		if !seen[key] || strings.TrimSpace(form.Hidden[key]) == "" {
			return errors.New("book view form hidden context is incomplete")
		}
	}
	for _, key := range []string{"classid", "sid"} {
		if context[key] != "" && !seen[key] {
			return errors.New("book view form hidden context is incomplete")
		}
	}
	queryNames := make(map[string]bool, len(query))
	for name, values := range query {
		key := strings.ToLower(name)
		if !nativeHiddenFieldName(name) || queryNames[key] || len(values) != 1 || !utf8.ValidString(values[0]) {
			return errors.New("book view form query field is invalid or duplicated")
		}
		queryNames[key] = true
		switch key {
		case "password", "needpassword", "logpass", "content", "secret", "sendmsg", "submit":
			return errors.New("book view form query cannot reflect credentials or shadow its controls")
		case "action", "csrf":
			if name != key || !seen[key] || values[0] != form.Hidden[key] {
				return errors.New("book view form query does not match its action or CSRF")
			}
		case "backurl":
			if _, err := accountNavigationURL(values[0]); err != nil || layoutURLHasLegacyTarget(values[0]) {
				return errors.New("book view form query return URL is invalid")
			}
		}
		if expected, ok := context[key]; ok && (name != key || values[0] != expected) {
			return errors.New("book view form query identity does not match its page")
		}
		for hiddenName, hiddenValue := range form.Hidden {
			if strings.EqualFold(name, hiddenName) && values[0] != hiddenValue {
				return errors.New("book view form query shadows its hidden context")
			}
		}
	}
	return validateBookViewLinks(form.Tools)
}

func validateBookViewReady(view BookViewView) error {
	if err := bookViewRequired(view.ID, view.Title, view.Date, view.Views, view.ClassID, view.ClassName); err != nil {
		return err
	}
	if err := bookViewText(view.Message, view.AuthorPendingReason, view.LockReason, view.ReplyPendingReason, view.ReplyMessage, view.ReplySummary); err != nil {
		return err
	}
	if view.Body == nil || view.Confirmation != nil {
		return errors.New("book view ready body is missing or carries a confirmation")
	}
	if (view.Author == nil) == (strings.TrimSpace(view.AuthorPendingReason) == "") {
		return errors.New("book view author requires a real record or exclusive pending reason")
	}
	if view.Author != nil {
		if err := validateBookViewAuthor(*view.Author); err != nil {
			return err
		}
	}
	if err := validateBookViewFields(view.Metadata); err != nil {
		return err
	}
	if view.ClassLink != nil {
		if err := validateBookViewLink(*view.ClassLink); err != nil {
			return err
		}
	}
	if view.LockMore != nil {
		if strings.TrimSpace(view.LockReason) == "" {
			return errors.New("book view lock history link has no reason")
		}
		if err := validateBookViewLink(*view.LockMore); err != nil {
			return err
		}
	}
	for _, links := range [][]BookListLink{view.BodyLinks, view.Actions, view.PreviousNext, view.ReplyPageLinks, view.ReplyTools} {
		if err := validateBookViewLinks(links); err != nil {
			return err
		}
	}
	if view.Vote != nil {
		if err := bookViewRequired(view.Vote.Title); err != nil {
			return err
		}
		if err := bookViewText(view.Vote.Message); err != nil {
			return err
		}
		if len(view.Vote.Options) == 0 && strings.TrimSpace(view.Vote.Message) == "" {
			return errors.New("book view poll has no options or explicit pending message")
		}
		seen := make(map[string]bool, len(view.Vote.Options))
		for _, option := range view.Vote.Options {
			if err := bookViewRequired(option.ID, option.Sequence, option.Title, option.Count); err != nil {
				return err
			}
			if seen[option.ID] {
				return errors.New("book view poll option is duplicated")
			}
			seen[option.ID] = true
			if err := validateBookViewLink(option.Action); err != nil {
				return err
			}
		}
	}
	replyActions := 0
	if view.ReplyForm != nil {
		replyActions++
	}
	if view.QuickReply != nil {
		replyActions++
	}
	if strings.TrimSpace(view.ReplyPendingReason) != "" {
		replyActions++
	}
	if replyActions != 1 {
		return errors.New("book view reply action requires a real form or exclusive pending reason")
	}
	if err := validateBookViewForm(view.ReplyForm, view); err != nil {
		return err
	}
	if err := ValidateBookViewQuickReply(view.QuickReply, view); err != nil {
		return err
	}
	switch view.ReplyState {
	case BookViewRepliesRecords:
		if len(view.Replies) == 0 || len(view.Replies) > 5 {
			return errors.New("book view latest reply records must contain one to five rows")
		}
	case BookViewRepliesEmpty, BookViewRepliesPending:
		if len(view.Replies) != 0 || strings.TrimSpace(view.ReplyMessage) == "" {
			return errors.New("book view empty or pending replies require an explicit source message")
		}
	default:
		return errors.New("book view reply source state is missing")
	}
	seen := make(map[string]bool, len(view.Replies))
	for _, reply := range view.Replies {
		if err := bookViewRequired(reply.ID, reply.Floor, reply.Date); err != nil {
			return err
		}
		if seen[reply.ID] || reply.Content == nil {
			return errors.New("book view reply is duplicated or has no real content")
		}
		seen[reply.ID] = true
		if err := bookViewText(reply.Reward); err != nil {
			return err
		}
		if err := validateBookViewAuthor(reply.Author); err != nil {
			return err
		}
		if reply.Attachments != nil {
			if err := validateBookViewLink(*reply.Attachments); err != nil {
				return err
			}
		}
		if err := validateBookViewLinks(reply.Actions); err != nil {
			return err
		}
	}
	return validateBookViewReturns(view.ReturnLinks, view.DownNavigation != nil)
}

func cloneBookViewFields(fields []BookViewField) []BookViewField {
	copy := append([]BookViewField(nil), fields...)
	for i := range copy {
		if copy[i].Link != nil {
			value := *copy[i].Link
			copy[i].Link = &value
		}
	}
	return copy
}

func cloneBookViewAuthor(author BookViewAuthor) BookViewAuthor {
	if author.Avatar != nil {
		image := *author.Avatar
		author.Avatar = &image
	}
	author.Icons = append([]BookViewImage(nil), author.Icons...)
	author.Fields = cloneBookViewFields(author.Fields)
	author.Links = append([]BookListLink(nil), author.Links...)
	return author
}

func cloneBookViewForm(form *BookViewForm) *BookViewForm {
	if form == nil {
		return nil
	}
	copy := *form
	if form.Hidden != nil {
		copy.Hidden = make(map[string]string, len(form.Hidden))
		for key, value := range form.Hidden {
			copy.Hidden[key] = value
		}
	}
	copy.Tools = append([]BookListLink(nil), form.Tools...)
	return &copy
}

func cloneBookViewFragment(fragment *BookListFragment) *BookListFragment {
	if fragment == nil {
		return nil
	}
	copy := *fragment
	if fragment.Values != nil {
		copy.Values = make(map[string]string, len(fragment.Values))
		for key, value := range fragment.Values {
			copy.Values[key] = value
		}
	}
	return &copy
}

// CloneBookViewView keeps all caller-owned slices, forms and display pointers out
// of the rendering snapshot, including the private data stripped on denials.
func CloneBookViewView(view BookViewView) BookViewView {
	view.PageContext = ClonePageContext(view.PageContext)
	view.Metadata = cloneBookViewFields(view.Metadata)
	for _, link := range []**BookListLink{&view.ClassLink, &view.LockMore} {
		if *link != nil {
			copy := **link
			*link = &copy
		}
	}
	for _, links := range []*[]BookListLink{&view.BodyLinks, &view.Actions, &view.PreviousNext, &view.ReplyPageLinks, &view.ReplyTools, &view.ReturnLinks} {
		*links = append([]BookListLink(nil), (*links)...)
	}
	if view.Body != nil {
		copy := *view.Body
		view.Body = &copy
	}
	if view.Author != nil {
		copy := cloneBookViewAuthor(*view.Author)
		view.Author = &copy
	}
	if view.Vote != nil {
		copy := *view.Vote
		copy.Options = append([]BookViewVoteOption(nil), copy.Options...)
		view.Vote = &copy
	}
	view.ReplyForm = cloneBookViewForm(view.ReplyForm)
	view.QuickReply = cloneBookViewQuickReply(view.QuickReply)
	view.Confirmation = cloneBookViewForm(view.Confirmation)
	view.Replies = append([]BookViewReply(nil), view.Replies...)
	for i := range view.Replies {
		reply := &view.Replies[i]
		reply.Author = cloneBookViewAuthor(reply.Author)
		if reply.Content != nil {
			copy := *reply.Content
			reply.Content = &copy
		}
		if reply.Attachments != nil {
			copy := *reply.Attachments
			reply.Attachments = &copy
		}
		reply.Actions = append([]BookListLink(nil), reply.Actions...)
	}
	for _, fragment := range []**BookListFragment{&view.TopAd, &view.BottomAd, &view.FooterNote, &view.DownNavigation} {
		*fragment = cloneBookViewFragment(*fragment)
	}
	if view.CustomLayout != nil {
		copy := *view.CustomLayout
		view.CustomLayout = &copy
	}
	return view
}

func bookViewPublicContext(page PageContext) (PageContext, error) {
	// Reject an invalid original header before stripping any admitted SID.
	if err := validatePageHeader(page); err != nil {
		return PageContext{}, err
	}
	page = ClonePageContext(page)
	if err := ValidatePageContextNavigation(page); err != nil {
		return PageContext{}, err
	}
	for _, stylesheet := range page.Stylesheets {
		if bookViewURLHasSID(stylesheet) {
			return PageContext{}, errors.New("book view public stylesheet query must be valid and must not carry SID")
		}
	}
	page.SID = ""
	if nav := page.Navigation; nav != nil {
		for _, target := range []*string{&nav.LoginURL, &nav.MyFileURL, &nav.LogoutURL, &nav.RegistrationURL} {
			if *target == "" {
				continue
			}
			u, err := url.Parse(*target)
			if err != nil {
				return PageContext{}, err
			}
			query, err := url.ParseQuery(u.RawQuery)
			if err != nil {
				return PageContext{}, err
			}
			for key := range query {
				if strings.EqualFold(key, "sid") {
					delete(query, key)
				}
			}
			u.RawQuery = query.Encode()
			*target = u.String()
		}
	}
	if page.Header != nil && page.Header.Member != nil {
		for i := range page.Header.Member.QuickLinks {
			link := &page.Header.Member.QuickLinks[i]
			if link.URL == "" {
				continue
			}
			target, err := url.Parse(link.URL)
			if err != nil {
				return PageContext{}, err
			}
			parts := strings.Split(target.RawQuery, "&")
			kept := parts[:0]
			for _, part := range parts {
				name, _, _ := strings.Cut(part, "=")
				key, err := url.QueryUnescape(name)
				if err != nil {
					return PageContext{}, err
				}
				if !strings.EqualFold(key, "sid") {
					kept = append(kept, part)
				}
			}
			target.RawQuery = strings.Join(kept, "&")
			link.URL = target.String()
		}
	}
	return page, nil
}

func renderBookViewFragment(fragment *BookListFragment, page PageContext, public bool) (template.HTML, error) {
	if fragment == nil {
		return "", nil
	}
	if public {
		var err error
		page, err = bookViewPublicContext(page)
		if err != nil {
			return "", err
		}
	}
	value, err := renderBookListFragment(fragment, page)
	if err != nil {
		return "", err
	}
	z := html.NewTokenizer(strings.NewReader(string(value)))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		for _, attr := range token.Attr {
			if strings.HasPrefix(attr.Key, "data-view-") || attr.Key == "data-book-state" || attr.Key == "id" && strings.HasPrefix(strings.ToLower(attr.Val), "book-view-") {
				return "", errors.New("book view fragment overrides a protected display slot")
			}
			if public && (attr.Key == "href" || attr.Key == "action") && bookViewURLHasSID(attr.Val) {
				return "", errors.New("book view down navigation must not carry SID")
			}
		}
	}
	if z.Err() != io.EOF {
		return "", z.Err()
	}
	return RenderBookViewContent(&BookViewContent{HTML: string(value)})
}

func ValidateBookViewView(view BookViewView) error { return RenderBookView(io.Discard, view) }

func RenderBookView(w io.Writer, source BookViewView) error {
	view := CloneBookViewView(source)
	if err := bookViewRequired(view.SiteID); err != nil {
		return err
	}
	if err := bookViewText(view.SiteName, view.ClassID, view.SID, view.Lang); err != nil {
		return err
	}
	if err := ValidatePageContextNavigation(view.PageContext); err != nil {
		return err
	}
	custom := view.CustomLayout
	if view.Outcome == BookViewReady {
		if err := validateBookViewReady(view); err != nil {
			return err
		}
	} else {
		switch view.Outcome {
		case BookViewDenied, BookViewLocked, BookViewConfirm, BookViewPending, BookViewNotFound:
		default:
			return errors.New("unknown book view outcome")
		}
		if err := bookViewRequired(view.Message); err != nil {
			return err
		}
		if err := validateBookViewReturns(view.ReturnLinks, false); err != nil {
			return err
		}
		var confirmation *BookViewForm
		if view.Outcome == BookViewConfirm {
			if err := validateBookViewForm(view.Confirmation, view); err != nil {
				return err
			}
			confirmation = view.Confirmation
		}
		var reason string
		var more *BookListLink
		if view.Outcome == BookViewLocked {
			if err := bookViewText(view.LockReason); err != nil {
				return err
			}
			reason, more = view.LockReason, view.LockMore
			if more != nil {
				if strings.TrimSpace(reason) == "" {
					return errors.New("book view lock history link has no reason")
				}
				if err := validateBookViewLink(*more); err != nil {
					return err
				}
				if bookViewURLHasSID(more.URL) {
					return errors.New("book view public lock history must not carry SID")
				}
			}
		}
		page, err := bookViewPublicContext(view.PageContext)
		if err != nil {
			return err
		}
		view = BookViewView{PageContext: page, Outcome: view.Outcome, Message: view.Message, ReturnLinks: view.ReturnLinks,
			LockReason: reason, LockMore: more, Confirmation: confirmation}
		custom = nil
	}
	view.CustomLayout = nil
	page := ClonePageContext(view.PageContext)
	page.Stylesheets = append(page.Stylesheets, BookViewStylesheetPath+"?v="+BookViewStylesheetVersion)
	if view.QuickReply != nil && view.QuickReply.Form.ShowAjax {
		page.Stylesheets = append(page.Stylesheets, BookRepliesStylesheetPath+"?v="+BookRepliesStylesheetVersion)
	}
	labels := bookViewLabelsFor(view.Lang)
	title := labels["PageTitle"]
	if view.Outcome == BookViewReady {
		title = view.Title
	}
	layout, err := newPageLayout(page, title)
	if err != nil {
		return err
	}
	data := bookViewTemplateData{BookViewView: view, Layout: layout, Ready: view.Outcome == BookViewReady, Labels: labels}
	// Project only the cloned, admitted view; non-READY private slots stay empty.
	if view.Outcome == BookViewConfirm {
		data.OriginalConfirmation = bookViewOriginalFormDisplay(view.Confirmation)
	}
	if data.Ready {
		data.OriginalAuthor = bookViewOriginalAuthorDisplay(view.Author)
		data.OriginalReplyForm = bookViewOriginalFormDisplay(view.ReplyForm)
		data.ShareActions, data.MoreActions, data.OtherActions, data.HTMLActionPending = bookViewOriginalActions(view.Actions)
		data.ScriptURL = BookViewScriptPath + "?v=" + BookViewScriptVersion
		data.BodyHTML, err = RenderBookViewContent(view.Body)
		if err != nil {
			return err
		}
		for index, reply := range view.Replies {
			value, err := RenderBookViewContent(reply.Content)
			if err != nil {
				return err
			}
			rowClass := "line4"
			if index%2 != 0 {
				rowClass = "line5"
			}
			data.ReplyRows = append(data.ReplyRows, bookViewReplyDisplay{
				BookViewReply: reply, ContentHTML: value, OriginalAuthor: bookViewOriginalAuthorDisplay(&reply.Author),
				DisplayDate: bookViewOriginalReplyDate(reply.Date), DisplayFloor: bookViewOriginalReplyFloor(reply.Floor, view.Lang), RowClass: rowClass,
			})
		}
		for i, fragment := range []*BookListFragment{view.TopAd, view.BottomAd, view.FooterNote, view.DownNavigation} {
			value, err := renderBookViewFragment(fragment, view.PageContext, i == 3)
			if err != nil {
				return fmt.Errorf("book view display fragment %d: %w", i, err)
			}
			*[]*template.HTML{&data.TopHTML, &data.BottomHTML, &data.FooterHTML, &data.DownHTML}[i] = value
		}
	}
	return renderNativeLayout(w, bookViewTemplate, "book_view.html", custom, nativeLayoutData{Layout: layout, Page: data})
}
