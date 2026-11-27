package frontend

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const MemberMessageStylesheetVersion = "20261118-original-v2"

//go:embed assets/member-messages.css assets/member-messages/*.png
var MemberMessageAssets embed.FS

var MemberMessageTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/member_messages.html"))

type MemberMessageChatDisplay struct {
	MemberMessageChatRow
	HTML template.HTML
}

type MemberMessageTemplateData struct {
	MemberMessageView
	Layout                                        pageLayout
	Labels                                        map[string]string
	IsList, IsCompose, IsDetail, IsDelete, Public bool
	Password                                      bool
	PasswordLabels                                memberPasswordLabels
	PasswordMessage                               string
	DiagnosticSend, DiagnosticList, ShowReturns   bool
	DiagnosticHTML, ConversationHTML              template.HTML
	Chats                                         []MemberMessageChatDisplay
	TopHTML, BottomHTML                           template.HTML
}

func MemberMessageLabels(lang string) map[string]string {
	i := 2
	if lang == "0" {
		i = 0
	} else if lang == "1" {
		i = 1
	}
	values := map[string][3]string{
		"List":           {"\u7ad9\u5185\u4fe1\u606f", "\u7ad9\u5167\u4fe1\u606f", "Messages"},
		"Compose":        {"\u53d1\u77ed\u4fe1\u606f", "\u767c\u77ed\u4fe1\u606f", "Send message"},
		"Detail":         {"\u67e5\u770b\u4fe1\u606f", "\u67e5\u770b\u4fe1\u606f", "View message"},
		"Delete":         {"\u5220\u9664", "\u522a\u9664", "Delete"},
		"Recipient":      {"\u5bf9\u65b9\u4f1a\u5458ID", "\u5c0d\u65b9\u6703\u54e1ID", "To userID"},
		"RecipientsHelp": {"(\u591a\u4e2a\u7528\u6237\u7528\u70b9\u53f7.\u9694\u5f00)", "(\u591a\u500b\u7528\u6236\u7528\u9ede\u865f.\u9694\u958b)", "(Separate multiple IDs with a dot.)"},
		"Content":        {"\u5185\u5bb9", "\u5167\u5bb9", "Content"},
		"Title":          {"\u6807\u9898(\u53ef\u7559\u7a7a)", "\u6a19\u984c(\u53ef\u7559\u7a7a)", "Title (optional)"},
		"Password":       {"\u6211\u7684\u5bc6\u7801", "\u6211\u7684\u5bc6\u78bc", "My password"},
		"Send":           {"\u53d1 \u9001", "\u767c \u9001", "Send"},
		"Reply":          {"\u8f93\u5165\u56de\u590d\u5185\u5bb9", "\u8f38\u5165\u56de\u8986\u5167\u5bb9", "Enter reply content"},
		"Online":         {"\u5728\u7ebf", "\u5728\u7dda", "Online"}, "Offline": {"\u79bb\u7ebf", "\u96e2\u7dda", "Offline"},
		"Recent": {"\u663e\u793a\u6700\u8fd130\u6761\u804a\u5929\u8bb0\u5f55", "\u986f\u793a\u6700\u8fd130\u689d\u804a\u5929\u8a18\u9304", "Showing the latest 30 messages"},
		"Search": {"\u641c\u7d22", "\u641c\u5c0b", "Search"}, "Refresh": {"\u5237\u65b0", "\u5237\u65b0", "Refresh"},
		"Back": {"\u8fd4\u56de\u4e0a\u7ea7", "\u8fd4\u56de\u4e0a\u7d1a", "Back"},
	}
	labels := make(map[string]string, len(values))
	for key, value := range values {
		labels[key] = value[i]
	}
	return labels
}

func MemberMessageText(values ...string) error {
	for _, value := range values {
		if !utf8.ValidString(value) {
			return errors.New("member message text is not UTF-8")
		}
	}
	return nil
}

func MemberMessageRequiredText(values ...string) error {
	if err := MemberMessageText(values...); err != nil {
		return err
	}
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return errors.New("member message required display is missing")
		}
	}
	return nil
}

func MemberMessageNumber(value string, zero bool) bool {
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && strconv.FormatInt(n, 10) == value && (n > 0 || zero && n == 0)
}

func MemberMessageURL(value string, page PageContext, paths ...string) error {
	return memberMessageURL(value, page, 0, paths...)
}

func memberMessageURL(value string, page PageContext, depth int, paths ...string) error {
	if depth > 4 {
		return errors.New("member message return URL nesting exceeds four levels")
	}
	if depth > 0 && !strings.HasPrefix(value, "/") {
		return errors.New("member message nested return must have an unencoded native root")
	}
	if _, err := NativePageURL(value); err != nil {
		return err
	}
	u, err := url.Parse(value)
	if err != nil || u.Fragment != "" {
		return errors.New("member message URL is invalid")
	}
	if depth > 0 && strings.Contains(u.Path, "%") {
		return errors.New("member message nested navigation path is multiply encoded")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	for name, values := range query {
		if len(values) != 1 {
			return errors.New("member message URL has duplicate query fields")
		}
		if strings.Contains(name, "%") {
			decoded, decodeErr := url.QueryUnescape(name)
			if depth > 0 || decodeErr == nil && strings.EqualFold(decoded, "backurl") {
				return errors.New("member message return query field is multiply encoded")
			}
		}
		switch strings.ToLower(name) {
		case "password", "passwd", "needpw", "logpass", "session", "sessionid":
			return errors.New("member message URL contains credential fields")
		case "siteid":
			if name != "siteid" || values[0] != page.SiteID {
				return errors.New("member message URL crosses sites")
			}
		case "sid":
			if name != "sid" || values[0] != page.SID {
				return errors.New("member message URL crosses identities")
			}
		case "backurl":
			if values[0] != "" {
				if err := memberMessageURL(values[0], page, depth+1); err != nil {
					return err
				}
			}
		}
	}
	if len(paths) > 0 {
		found := false
		for _, path := range paths {
			found = found || u.Path == path
		}
		if !found || query.Get("siteid") != page.SiteID {
			return errors.New("member message URL has wrong native target")
		}
	}
	return nil
}

func MemberMessageValidateLink(link MemberMessageLink, page PageContext, active bool, paths ...string) error {
	if err := MemberMessageRequiredText(link.Key, link.Label); err != nil {
		return err
	}
	if link.URL == "" {
		if active || strings.TrimSpace(link.PendingReason) == "" {
			return errors.New("member message capability is missing")
		}
		return MemberMessageText(link.PendingReason)
	}
	if link.PendingReason != "" {
		return errors.New("member message link mixes active and pending")
	}
	return MemberMessageURL(link.URL, page, paths...)
}

func MemberMessageValidateLinks(links []MemberMessageLink, page PageContext) error {
	seen := map[string]bool{}
	for _, link := range links {
		if seen[link.Key] {
			return errors.New("duplicate member message navigation key")
		}
		seen[link.Key] = true
		if err := MemberMessageValidateLink(link, page, false); err != nil {
			return err
		}
	}
	return nil
}

func MemberMessageFormURL(value string, page PageContext, path string) error {
	if err := MemberMessageURL(value, page); err != nil {
		return err
	}
	u, _ := url.Parse(value)
	if u.Path != path {
		return errors.New("member message form has wrong native target")
	}
	return nil
}

func MemberMessageHidden(fields []NativeHiddenField, page PageContext, action string, csrf bool, extra ...string) (map[string]string, error) {
	allowed := map[string]bool{"action": true, "siteid": true, "classid": true, "types": true, "issystem": true, "page": true, "backurl": true, "sid": true, "csrf": true, "id": true, "toid": true, "title": true, "touseridlist": true}
	values := make(map[string]string, len(fields))
	for _, field := range fields {
		if !allowed[field.Name] {
			return nil, errors.New("unknown member message hidden field")
		}
		if _, exists := values[field.Name]; exists {
			return nil, errors.New("duplicate member message hidden field")
		}
		if err := MemberMessageText(field.Value); err != nil {
			return nil, err
		}
		values[field.Name] = field.Value
	}
	for _, name := range append([]string{"action", "siteid", "classid", "types", "issystem", "backurl", "sid"}, extra...) {
		if _, exists := values[name]; !exists {
			return nil, errors.New("incomplete member message hidden context")
		}
	}
	if values["action"] != action || values["siteid"] != page.SiteID || values["classid"] != page.ClassID || values["sid"] != page.SID ||
		(values["types"] != "0" && values["types"] != "2") || (values["issystem"] != "0" && values["issystem"] != "1" && values["issystem"] != "2") {
		return nil, errors.New("member message form scope/action differs from page")
	}
	if csrf && strings.TrimSpace(values["csrf"]) == "" {
		return nil, errors.New("member message native CSRF admission is missing")
	}
	if values["backurl"] != "" {
		if err := memberMessageURL(values["backurl"], page, 1); err != nil {
			return nil, err
		}
	}
	return values, nil
}

func MemberMessageValidateForm(form *MemberMessageForm, page PageContext, reply bool) error {
	if form == nil || form.Reply != reply || reply && form.NeedPassword {
		return errors.New("member message form mode is not admitted")
	}
	if err := MemberMessageFormURL(form.ActionURL, page, MemberMessageComposePath); err != nil {
		return err
	}
	extra := []string{"page"}
	if reply {
		extra = append(extra, "toid", "title", "touseridlist")
	}
	values, err := MemberMessageHidden(form.HiddenFields, page, "gomod", true, extra...)
	if err != nil {
		return err
	}
	if reply && (!memberMessageOriginalPositiveID(values["toid"]) || values["title"] != "" || strings.TrimSpace(values["touseridlist"]) == "") {
		return errors.New("member message reply target is incomplete")
	}
	if !reply {
		for _, name := range []string{"content", "title", "touseridlist"} {
			if _, exists := values[name]; exists {
				return errors.New("compose form duplicates visible fields")
			}
		}
	}
	return MemberMessageText(form.Recipients, form.Content, form.Title)
}

func MemberMessageValidateImage(image MemberMessageImage) error {
	if !myFileImageURL(image.URL) {
		return errors.New("member message image is invalid")
	}
	return MemberMessageText(image.Alt)
}

func MemberMessageValidateRow(row MemberMessageRow, page PageContext, system bool) error {
	if err := MemberMessageRequiredText(row.Nickname); err != nil {
		return err
	}
	if err := MemberMessageText(row.Title, row.Date); err != nil {
		return err
	}
	path := MemberMessageDetailPath
	if system {
		path = MemberMessageListPath
	} else if !MemberMessageNumber(row.ID, false) {
		return errors.New("member message row ID is missing")
	}
	if err := MemberMessageURL(row.URL, page, path); err != nil {
		return err
	}
	return MemberMessageValidateImage(row.Avatar)
}

func MemberMessageValidateRows(state MemberMessageRowsState, count int, empty string) error {
	switch state {
	case MemberMessageRecords:
		if count < 0 || empty != "" {
			return errors.New("member message records are not confirmed")
		}
	case MemberMessageEmpty:
		if count != 0 {
			return errors.New("member message empty state carries rows")
		}
		return MemberMessageRequiredText(empty)
	default:
		return errors.New("member message query state is missing")
	}
	return nil
}

func MemberMessageValidateDetailRows(state MemberMessageRowsState, count int, empty string) error {
	if empty != "" {
		return errors.New("member message detail has no original empty-message display")
	}
	if state == MemberMessageEmpty {
		if count != 0 {
			return errors.New("member message empty detail state carries rows")
		}
		return nil
	}
	return MemberMessageValidateRows(state, count, empty)
}

func MemberMessageValidateList(list *MemberMessageList, page PageContext) error {
	if list == nil || !MemberMessageNumber(list.Total, true) || len(list.Tabs) != 3 || list.Search == nil || list.SystemNotice == nil || list.SendLink == nil || list.ClearLink == nil {
		return errors.New("member message list is incomplete")
	}
	if list.Types != "0" && list.Types != "2" || list.IsSystem != "0" && list.IsSystem != "1" && list.IsSystem != "2" || list.Types == "2" && list.IsSystem != "0" {
		return errors.New("member message mailbox branch is invalid")
	}
	if err := MemberMessageRequiredText(list.BoxTitle, list.Search.Placeholder); err != nil {
		return err
	}
	for i, tab := range list.Tabs {
		keys := []string{"inbox", "sent", "saved"}
		types, system := "0", "0"
		if i == 1 {
			types = "2"
		}
		if i == 2 {
			system = "2"
		}
		if tab.Key != keys[i] || tab.Selected != (list.Types == types && list.IsSystem == system) {
			return errors.New("member message original tabs/order differs")
		}
		if err := MemberMessageValidateLink(tab.MemberMessageLink, page, true, MemberMessageListPath); err != nil {
			return err
		}
		u, _ := url.Parse(tab.URL)
		if u.Query().Get("types") != types || u.Query().Get("issystem") != system {
			return errors.New("member message tab query differs")
		}
	}
	if err := MemberMessageFormURL(list.Search.ActionURL, page, MemberMessageListPath); err != nil {
		return err
	}
	values, err := MemberMessageHidden(list.Search.HiddenFields, page, "class", false)
	if err != nil {
		return err
	}
	if values["types"] != list.Types || values["issystem"] != list.IsSystem {
		return errors.New("member message search mailbox differs")
	}
	if err := MemberMessageText(list.Search.Key); err != nil {
		return err
	}
	if err := MemberMessageValidateRow(*list.SystemNotice, page, true); err != nil {
		return err
	}
	notice, _ := url.Parse(list.SystemNotice.URL)
	if notice.Query().Get("types") != "0" || notice.Query().Get("issystem") != "1" {
		return errors.New("member message system notice target differs")
	}
	if err := MemberMessageValidateRows(list.RowsState, len(list.Rows), list.EmptyMessage); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, row := range list.Rows {
		if seen[row.ID] {
			return errors.New("duplicate member message row")
		}
		seen[row.ID] = true
		if err := MemberMessageValidateRow(row, page, false); err != nil {
			return err
		}
		target, _ := url.Parse(row.URL)
		if target.Query().Get("id") != row.ID || target.Query().Get("types") != list.Types || target.Query().Get("issystem") != list.IsSystem {
			return errors.New("member message row target differs")
		}
	}
	if err := MemberMessageValidateLinks(list.PageLinks, page); err != nil {
		return err
	}
	if err := memberMessageValidatePagination(list, page); err != nil {
		return err
	}
	if err := memberMessageValidatePaginationFallback(list, page); err != nil {
		return err
	}
	if err := MemberMessageValidateLink(*list.SendLink, page, true, MemberMessageComposePath); err != nil {
		return err
	}
	if err := MemberMessageValidateLink(*list.ClearLink, page, false, MemberMessageDeletePath); err != nil {
		return err
	}
	if list.ClearLink.URL != "" {
		target, _ := url.Parse(list.ClearLink.URL)
		if target.Query().Get("action") != "delall" || target.Query().Get("types") != list.Types || target.Query().Get("issystem") != list.IsSystem {
			return errors.New("member message clear action/mailbox differs")
		}
	}
	return nil
}

func MemberMessageValidateDetail(detail *MemberMessageDetail, page PageContext) error {
	if detail == nil || !memberMessageOriginalPositiveID(detail.ID) || !MemberMessageNumber(detail.PeerID, false) || len(detail.Rows) > 30 {
		return errors.New("member message detail is incomplete")
	}
	if err := MemberMessageRequiredText(detail.PeerNickname); err != nil {
		return err
	}
	if err := MemberMessageValidateLink(detail.BackLink, page, true, MemberMessageListPath); err != nil {
		return err
	}
	if err := MemberMessageValidateLink(detail.RefreshLink, page, true, MemberMessageDetailPath); err != nil {
		return err
	}
	refresh, _ := url.Parse(detail.RefreshLink.URL)
	if refresh.Query().Get("id") != detail.ID {
		return errors.New("member message refresh changes original raw detail ID")
	}
	if detail.ReplyForm != nil {
		if detail.ReplyPendingReason != "" {
			return errors.New("member message reply mixes capability states")
		}
		if err := MemberMessageValidateForm(detail.ReplyForm, page, true); err != nil {
			return err
		}
		for _, field := range detail.ReplyForm.HiddenFields {
			if field.Name == "toid" && field.Value != detail.ID {
				return errors.New("member message reply changes original raw detail ID")
			}
		}
	} else if err := MemberMessageRequiredText(detail.ReplyPendingReason); err != nil {
		return err
	}
	if err := MemberMessageValidateDetailRows(detail.RowsState, len(detail.Rows), detail.EmptyMessage); err != nil {
		return err
	}
	if detail.ConversationHTML != "" {
		if detail.Rows != nil || detail.RowsState != MemberMessageRecords {
			return errors.New("member message aggregate mixes rows or empty collection state")
		}
		if _, err := memberMessageConversationHTML(detail.ConversationHTML, page); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, row := range detail.Rows {
		if !MemberMessageNumber(row.ID, false) || seen[row.ID] || row.Outgoing && row.Selected {
			return errors.New("invalid member message chat identity/direction")
		}
		seen[row.ID] = true
		if err := MemberMessageRequiredText(row.Date); err != nil {
			return err
		}
		if err := MemberMessageValidateImage(row.Avatar); err != nil {
			return err
		}
		if err := MemberMessageValidateLink(row.ProfileLink, page, true); err != nil {
			return err
		}
		if _, err := RenderBookViewContent(&BookViewContent{HTML: row.ContentHTML}); err != nil {
			return err
		}
	}
	if len(detail.DeleteLinks) != 2 || len(detail.ViewLinks) != 2 {
		return errors.New("member message original detail tools are incomplete")
	}
	for i, link := range detail.DeleteLinks {
		key := "delete-current"
		if i == 1 {
			key = "delete-page"
		}
		if link.Key != key {
			return errors.New("member message delete tool order differs")
		}
		if err := MemberMessageValidateLink(link, page, false, MemberMessageDeletePath); err != nil {
			return err
		}
		if link.URL != "" {
			target, _ := url.Parse(link.URL)
			action := "del"
			if i == 1 {
				action = "delother"
			}
			if target.Query().Get("action") != action || target.Query().Get("id") != detail.ID {
				return errors.New("member message detail delete target differs")
			}
		}
	}
	for i, link := range detail.ViewLinks {
		key := "save"
		if i == 1 {
			key = "return-list"
		}
		if link.Key != key {
			return errors.New("member message detail return/save order differs")
		}
		if err := MemberMessageValidateLink(link, page, false, MemberMessageListPath); err != nil {
			return err
		}
		if i == 0 && link.URL != "" {
			target, _ := url.Parse(link.URL)
			if target.Query().Get("action") != "save" || target.Query().Get("id") != detail.ID {
				return errors.New("member message save target differs")
			}
		}
	}
	return nil
}

func MemberMessageValidateConfirmation(del *MemberMessageDelete, page PageContext) error {
	if del == nil || del.Confirmation == nil || del.Operation != "del" && del.Operation != "delall" && del.Operation != "delother" {
		return errors.New("member message deletion is not admitted")
	}
	c := del.Confirmation
	if err := MemberMessageRequiredText(c.Label); err != nil {
		return err
	}
	if err := MemberMessageFormURL(c.ActionURL, page, MemberMessageDeletePath); err != nil {
		return err
	}
	switch c.Method {
	case "GET":
		if err := MemberMessageURL(c.ActionURL, page, MemberMessageDeletePath); err != nil {
			return err
		}
		u, _ := url.Parse(c.ActionURL)
		if len(c.HiddenFields) != 0 || u.Query().Get("action") != "go"+del.Operation {
			return errors.New("member message original confirmation link differs")
		}
	case "POST":
		if _, err := MemberMessageHidden(c.HiddenFields, page, "go"+del.Operation, true, "page", "id"); err != nil {
			return err
		}
	default:
		return errors.New("member message confirmation method is not admitted")
	}
	return nil
}

func MemberMessagePublicPage(page PageContext) (PageContext, error) {
	page, err := bookViewPublicContext(page)
	if err != nil {
		return PageContext{}, err
	}
	page.Header, page.Breadcrumbs, page.Footer, page.InlineCSS = nil, nil, nil, nil
	if page.Navigation != nil {
		page.Navigation.State = NativeAccountGuest
		page.Navigation.MyFileURL, page.Navigation.LogoutURL = "", ""
	}
	return page, nil
}

func MemberMessageFragment(fragment *BookListFragment, page PageContext) (template.HTML, error) {
	value, err := renderBookViewFragment(fragment, page, false)
	if err != nil {
		return "", err
	}
	z := html.NewTokenizer(strings.NewReader(string(value)))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		for _, attr := range z.Token().Attr {
			if strings.HasPrefix(attr.Key, "data-member-message-") || attr.Key == "id" &&
				(strings.HasPrefix(attr.Val, "member-message-") || attr.Val == "message-search-form" || attr.Val == "search-hidden-params") {
				return "", errors.New("member message fragment overrides a protected slot")
			}
		}
	}
	if z.Err() != io.EOF {
		return "", z.Err()
	}
	return value, nil
}

func MemberMessageRender(w io.Writer, source MemberMessageView) error {
	if w == nil {
		return errors.New("member message writer is required")
	}
	view := memberMessageCloneFinalView(source)
	view.PageContext = ClonePageContext(source.PageContext)
	view.PasswordPrompt = cloneMemberPasswordPrompt(source.PasswordPrompt)
	if err := MemberMessageRequiredText(view.SiteID); err != nil {
		return err
	}
	if err := MemberMessageText(view.Message); err != nil {
		return err
	}
	labels := MemberMessageLabels(view.Lang)
	title := ""
	switch view.Kind {
	case MemberMessageListKind:
		title = labels["List"]
	case MemberMessageComposeKind:
		title = labels["Compose"]
	case MemberMessageDetailKind:
		title = labels["Detail"]
	case MemberMessageDeleteKind:
		title = labels["Delete"]
	default:
		return errors.New("unknown member message page kind")
	}
	public := view.Outcome == MemberMessageDenied || view.Outcome == MemberMessagePending || view.Outcome == MemberMessageNotFound || view.Outcome == MemberMessageReviewRequired
	if public {
		page, err := MemberMessagePublicPage(view.PageContext)
		if err != nil {
			return err
		}
		if err := MemberMessageRequiredText(view.Message); err != nil {
			return err
		}
		view = MemberMessageView{PageContext: page, Kind: view.Kind, Outcome: view.Outcome, Message: view.Message, ReturnLinks: view.ReturnLinks}
	} else {
		if view.Navigation == nil || view.Navigation.State != NativeAccountMember {
			return errors.New("member message page has no confirmed member navigation")
		}
		password := view.Outcome == MemberMessagePasswordRequired || view.Outcome == MemberMessagePasswordRejected
		terminal := view.Outcome == MemberMessageTaskCompleted || view.Outcome == MemberMessageNoop
		if !password && view.PasswordPrompt != nil || !terminal && view.Terminal != nil {
			return errors.New("member message remaining slots differ from outcome")
		}
		if view.Outcome != MemberMessageSourceError && (view.Diagnostic != nil || view.List != nil && view.List.PaginationFallbackText != "") {
			return errors.New("member message diagnostic/fallback is not a real source error")
		}
		switch view.Outcome {
		case MemberMessageSourceError:
			if err := memberMessageValidateDiagnostic(view); err != nil {
				return err
			}
			if view.List != nil {
				title = view.List.BoxTitle
			}
		case MemberMessagePasswordRequired, MemberMessagePasswordRejected:
			if err := memberMessageValidatePassword(view); err != nil {
				return err
			}
			title = memberPasswordLabelsFor(view.Lang).Title
		case MemberMessageTaskCompleted, MemberMessageNoop:
			if err := memberMessageValidateTerminal(view); err != nil {
				return err
			}
		case MemberMessageReady:
			if view.Kind == MemberMessageListKind {
				if view.Compose != nil || view.Detail != nil || view.Delete != nil {
					return errors.New("member message list mixes private slots")
				}
				if err := MemberMessageValidateList(view.List, view.PageContext); err != nil {
					return err
				}
				title = view.List.BoxTitle
			} else if view.Kind == MemberMessageDetailKind {
				if view.List != nil || view.Compose != nil || view.Delete != nil {
					return errors.New("member message detail mixes private slots")
				}
				if err := MemberMessageValidateDetail(view.Detail, view.PageContext); err != nil {
					return err
				}
			} else {
				return errors.New("member message READY kind differs")
			}
		case MemberMessageFormReady, MemberMessageRepeat, MemberMessageRequired, MemberMessageWaiting, MemberMessagePasswordError, MemberMessageBatchLimit, MemberMessageDailyLimit, MemberMessageLocked, MemberMessageAllDenied:
			if view.Kind != MemberMessageComposeKind || view.Compose == nil || view.List != nil || view.Detail != nil || view.Delete != nil {
				return errors.New("member message send form kind differs")
			}
			if view.Outcome != MemberMessageFormReady {
				if err := MemberMessageRequiredText(view.Message); err != nil {
					return err
				}
			}
			if err := memberMessageValidateCompose(view.Compose, view.PageContext); err != nil {
				return err
			}
		case MemberMessageConfirm:
			if view.Kind != MemberMessageDeleteKind || view.List != nil || view.Compose != nil || view.Detail != nil {
				return errors.New("member message confirmation kind differs")
			}
			if err := MemberMessageValidateConfirmation(view.Delete, view.PageContext); err != nil {
				return err
			}
		case MemberMessageOK:
			r := view.Receipt
			if r == nil || !r.WriteConfirmed || !r.ReadbackConfirmed || view.List != nil || view.Compose != nil || view.Detail != nil || view.Delete != nil {
				return errors.New("member message success has no confirmed receipt or carries a form")
			}
			if view.Kind == MemberMessageComposeKind && r.Operation != "send" || view.Kind == MemberMessageListKind && r.Operation != "save" || view.Kind == MemberMessageDetailKind ||
				view.Kind == MemberMessageDeleteKind && r.Operation != "del" && r.Operation != "delall" && r.Operation != "delother" {
				return errors.New("member message receipt operation differs")
			}
			if err := MemberMessageRequiredText(r.Message); err != nil {
				return err
			}
			if r.Continue != nil {
				if err := MemberMessageValidateLink(*r.Continue, view.PageContext, true); err != nil {
					return err
				}
			}
		default:
			return errors.New("unknown member message outcome")
		}
		if view.Outcome != MemberMessageOK && view.Receipt != nil {
			return errors.New("member message receipt is not a success")
		}
	}
	readyDetail := view.Kind == MemberMessageDetailKind && view.Outcome == MemberMessageReady
	earlyComposePassword := view.Kind == MemberMessageComposeKind && view.PasswordPrompt != nil && (view.Outcome == MemberMessagePasswordRequired || view.Outcome == MemberMessagePasswordRejected)
	if len(view.ReturnLinks) == 0 && !readyDetail && !earlyComposePassword {
		return errors.New("member message return navigation is missing")
	}
	if err := MemberMessageValidateLinks(view.ReturnLinks, view.PageContext); err != nil {
		return err
	}
	for _, link := range view.ReturnLinks {
		if link.URL == "" {
			return errors.New("member message return must be active")
		}
		if public && bookViewURLHasSID(link.URL) {
			return errors.New("member message public return carries SID")
		}
	}
	page := ClonePageContext(view.PageContext)
	page.Stylesheets = append(page.Stylesheets, MemberMessageStylesheetPath+"?v="+MemberMessageStylesheetVersion)
	layout, err := newPageLayout(page, title)
	if err != nil {
		return err
	}
	data := MemberMessageTemplateData{MemberMessageView: view, Layout: layout, Labels: labels, Public: public,
		IsList: view.List != nil, IsCompose: view.Compose != nil, IsDetail: view.Detail != nil, IsDelete: view.Delete != nil}
	data.ShowReturns = len(view.ReturnLinks) > 0 && !readyDetail
	if view.Diagnostic != nil {
		data.DiagnosticSend = view.Diagnostic.Operation == "send"
		data.DiagnosticList = view.Diagnostic.Operation == "list"
		data.DiagnosticHTML, err = memberMessageDiagnosticHTML(view.Diagnostic.HTML)
		if err != nil {
			return err
		}
	}
	if view.PasswordPrompt != nil {
		data.Password = true
		data.PasswordLabels = memberPasswordLabelsFor(view.Lang)
		data.PasswordMessage = view.Message
		if data.PasswordMessage == "" {
			data.PasswordMessage = data.PasswordLabels.Required
			if view.Outcome == MemberMessagePasswordRejected {
				data.PasswordMessage = data.PasswordLabels.Rejected
			}
		}
	}
	if view.Detail != nil {
		data.ConversationHTML, err = memberMessageConversationHTML(view.Detail.ConversationHTML, view.PageContext)
		if err != nil {
			return err
		}
		for _, row := range view.Detail.Rows {
			value, err := RenderBookViewContent(&BookViewContent{HTML: row.ContentHTML})
			if err != nil {
				return err
			}
			data.Chats = append(data.Chats, MemberMessageChatDisplay{MemberMessageChatRow: row, HTML: value})
		}
	}
	if !public {
		data.TopHTML, err = MemberMessageFragment(view.TopAd, view.PageContext)
		if err != nil {
			return err
		}
		data.BottomHTML, err = MemberMessageFragment(view.BottomAd, view.PageContext)
		if err != nil {
			return err
		}
	}
	return renderNativeLayout(w, MemberMessageTemplate, "member_messages.html", view.CustomLayout, nativeLayoutData{Layout: layout, Page: data})
}

func MemberMessageValidateView(view MemberMessageView) error {
	return MemberMessageRender(io.Discard, view)
}
