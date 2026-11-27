package frontend

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

//go:embed assets/member-guestbook.css assets/member-guestbook.js
var memberGuestbookAssets embed.FS
var memberGuestbookTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/member-guestbook.html"))
var memberGuestbookFace = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type memberGuestbookEntryDisplay struct {
	MemberGuestbookEntry
	HTML template.HTML
}
type memberGuestbookPageChoice struct {
	Number   int64
	URL      string
	Selected bool
}
type memberGuestbookPagerDisplay struct {
	MemberGuestbookPager
	TopNextURL, TopPreviousURL, NextURL, PreviousURL string
	Choices                                          []memberGuestbookPageChoice
	Hidden                                           []NativeHiddenField
	PendingReason                                    string
}
type memberGuestbookTemplateData struct {
	MemberGuestbookView
	Layout                                          pageLayout
	Text, Denied, FormReady, FooterLinks            bool
	Title, Message, FormPending, FaceURL, ScriptURL string
	Hidden                                          []NativeHiddenField
	Rows                                            []memberGuestbookEntryDisplay
	ListStart, ListEnd                              template.HTML
	PagerDisplay                                    *memberGuestbookPagerDisplay
	Tail                                            []MemberProfileViewTailPart
}

func memberGuestbookNonce(value string) bool {
	n, err := strconv.Atoi(value)
	return err == nil && n >= 5000 && n < 99999 && strconv.Itoa(n) == value
}

// Match the exact admitted source context, including guest display SID. This
// is limited to the original guestbook controls and never admits a principal.
func memberGuestbookURL(value string, page PageContext, path string, required map[string]string, allowSID bool) (*url.URL, error) {
	native, err := NativePageURL(value)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(native)
	if err != nil || u.Path != path || u.Fragment != "" || u.ForceQuery {
		return nil, ErrNonNativeURL
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, err
	}
	expected := map[string]string{"siteid": page.SiteID, "classid": page.ClassID}
	for key, value := range required {
		expected[key] = value
	}
	for key, value := range expected {
		if len(q[key]) != 1 || q.Get(key) != value {
			return nil, errors.New("guestbook URL changes source context")
		}
	}
	for key, values := range q {
		if len(values) != 1 {
			return nil, errors.New("guestbook URL duplicates a source field")
		}
		if _, ok := expected[key]; ok {
			continue
		}
		if key == "sid" && allowSID && (values[0] == "" || values[0] == page.SID) {
			continue
		}
		return nil, errors.New("guestbook URL contains an unknown field")
	}
	return u, nil
}

func memberGuestbookLink(link BookListLink, view MemberGuestbookView, key, path string, required map[string]string) error {
	if link.Key != key || profileViewText(link.Key, link.Label, link.URL, link.PendingReason) != nil || validateBookListLink(link) != nil {
		return errors.New("guestbook capability has a different source purpose")
	}
	if link.URL == "" {
		return nil
	}
	_, err := memberGuestbookURL(link.URL, view.Page, path, required, true)
	return err
}

func memberGuestbookFeedback(view MemberGuestbookView) (string, error) {
	if err := profileViewText(view.Info, view.PublicError, view.PendingReason, view.IPTimeText, view.ZoneLimitText); err != nil {
		return "", err
	}
	switch view.Info {
	case "":
		return "", nil
	case "OK":
		return "\u7559\u8a00\u6210\u529f\uff01", nil
	case "NULL":
		return "\u7559\u8a00\u5185\u5bb9\u4e0d\u80fd\u4e3a\u7a7a\uff01", nil
	case "REPEAT":
		return "\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01", nil
	case "WAITING":
		return "\u8bf7\u518d\u8fc7" + view.IPTimeText + "\u79d2\u540e\u64cd\u4f5c\uff01", nil
	case "MAX":
		return "\u62b1\u6b49\uff0c\u60a8\u5df2\u8d85\u8fc7\u4e00\u5929\u7559\u8a00\u603b\u6570" + view.ZoneLimitText + "\u6761\u4e86\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01", nil
	case "LOCK":
		return "\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u5e16\u89c4\u5219\uff01", nil
	default:
		return "", errors.New("guestbook INFO branch is unknown")
	}
}

func memberGuestbookPrepareControls(view MemberGuestbookView, data *memberGuestbookTemplateData) error {
	if view.ContentPostFieldName != "content" || view.PagerInputName != "page" {
		return errors.New("guestbook post/page field differs from source")
	}
	if view.SourceNoncePending {
		if view.SourceNonce != "" || view.ContentInputName != "content" && !data.Text || data.Text && view.ContentInputName != "" {
			return errors.New("guestbook missing nonce has a manufactured display input")
		}
	} else {
		if !memberGuestbookNonce(view.SourceNonce) {
			return errors.New("guestbook source nonce is missing or invalid")
		}
		want := "content"
		if data.Text {
			want = "con" + view.SourceNonce + "tent"
		}
		if view.ContentInputName != want {
			return errors.New("guestbook input does not use the resolved page nonce")
		}
	}
	keys := []string{"newest", "earliest"}
	if data.Text {
		keys = []string{"earliest"}
		if view.Order == "1" {
			keys = []string{"newest"}
		}
	}
	if len(view.OrderActions) != len(keys) {
		return errors.New("guestbook source order controls are incomplete")
	}
	data.OrderActions = append([]BookListLink(nil), view.OrderActions...)
	base := map[string]string{"action": "class", "page": strconv.FormatInt(view.CurrentPage, 10), "touserid": view.TargetUserIDText, "go": view.SourceNonce}
	for i, key := range keys {
		base["ot"] = "0"
		if key == "earliest" {
			base["ot"] = "1"
		}
		if view.SourceNoncePending && view.OrderActions[i].URL != "" {
			return errors.New("guestbook order URL lacks the actual page nonce")
		}
		if err := memberGuestbookLink(view.OrderActions[i], view, key, MemberGuestbookPath, base); err != nil {
			return err
		}
		data.OrderActions[i].Label = "\u6309\u6700\u65b0\u56de\u590d"
		if key == "earliest" {
			data.OrderActions[i].Label = "\u6309\u6700\u65e9\u56de\u590d"
		}
	}
	base["ot"] = view.Order
	if view.SourceNoncePending && view.FacePicker.URL != "" {
		return errors.New("guestbook face URL lacks the actual page nonce")
	}
	if err := memberGuestbookLink(view.FacePicker, view, "face", "/bbs/userguessbook_pic.html", base); err != nil {
		return err
	}
	data.FacePicker.Label = "\u8868\u60c5"
	if !memberGuestbookFace.MatchString(view.Face) {
		return errors.New("guestbook face image differs from the safe source name")
	}
	data.FaceURL = "/bbs/face/" + view.Face + ".gif"
	if view.Form == nil {
		data.FormPending = "original native guestbook form registrar is not bound"
		return nil
	}
	if view.Form.ActionURL != MemberGuestbookPath {
		return errors.New("guestbook form changes native action")
	}
	hidden, err := memberEditorHidden(view.Form.HiddenFields, view.Page, map[string]string{"action": "add", "touserid": view.TargetUserIDText, "face": view.Face}, []string{"action", "touserid", "siteid", "face", "classid", "sid"}, false)
	if err != nil {
		return err
	}
	data.Hidden = hidden
	if data.Text && view.SourceNoncePending {
		data.FormPending = "original page nonce provider is not bound"
		return nil
	}
	data.FormReady = true
	return nil
}

func memberGuestbookPrepareEntries(view MemberGuestbookView, data *memberGuestbookTemplateData) error {
	if view.ListReached && !view.ListAttempted || view.SourceListNil && view.Entries != nil || !view.SourceListNil && view.Entries == nil || len(view.Entries) > 12000 {
		return errors.New("guestbook source list/nil witness differs from entries")
	}
	if !view.ListReached && len(view.Entries) > 0 {
		return errors.New("guestbook unreached source list has display entries")
	}
	for _, slot := range view.PendingSlots {
		if slot.Key != "guestbook-content" || strings.TrimSpace(slot.Reason) == "" || profileViewText(slot.Reason) != nil {
			return errors.New("guestbook pending slot differs from original content position")
		}
	}
	for i, entry := range view.Entries {
		if entry.Alternate != (i%2 != 0) {
			return errors.New("guestbook alternating source rows changed")
		}
		if entry.Content == nil && strings.TrimSpace(entry.PendingReason) == "" || entry.Content != nil && entry.PendingReason != "" || profileViewText(entry.PendingReason) != nil {
			return errors.New("guestbook entry has missing or ambiguous rich content")
		}
		args := map[string]string{"action": "go", "page": strconv.FormatInt(view.CurrentPage, 10), "touserid": view.TargetUserIDText, "ot": view.Order}
		check := func(link BookListLink, key, path string) error {
			if link.URL != "" {
				u, err := url.Parse(link.URL)
				if err != nil {
					return err
				}
				id := u.Query().Get("reid")
				if !memberUserInfoID(id, false) {
					return errors.New("guestbook reply/delete lacks source row ID")
				}
				args["reid"] = id
			}
			return memberGuestbookLink(link, view, key, path, args)
		}
		if err := check(entry.Reply, "guestbook-reply", "/bbs/userguessbook_re.html"); err != nil {
			return err
		}
		if entry.Delete != nil {
			copy := *entry.Delete
			if err := check(copy, "guestbook-delete", "/bbs/userguessbook_del.html"); err != nil {
				return err
			}
			if entry.Reply.URL != "" && copy.URL != "" {
				a, _ := url.Parse(entry.Reply.URL)
				b, _ := url.Parse(copy.URL)
				if a.Query().Get("reid") != b.Query().Get("reid") {
					return errors.New("guestbook delete targets a different entry")
				}
			}
			copy.Label = "\u5220"
			entry.Delete = &copy
		}
		entry.Reply.Label = "\u56de"
		row := memberGuestbookEntryDisplay{MemberGuestbookEntry: entry}
		if entry.Content != nil {
			var err error
			row.HTML, err = RenderBookViewContent(entry.Content)
			if err != nil {
				return err
			}
		}
		data.Rows = append(data.Rows, row)
	}
	return nil
}

func memberGuestbookPageURL(source string, page int64) string {
	u, _ := url.Parse(source)
	q := u.Query()
	q.Set("page", strconv.FormatInt(page, 10))
	u.RawQuery = q.Encode()
	return u.String()
}

func memberGuestbookPreparePager(view MemberGuestbookView, data *memberGuestbookTemplateData) error {
	p := view.Pager
	if p == nil {
		if view.ListReached {
			return errors.New("guestbook reached list lacks its source pager")
		}
		return nil
	}
	if p.Version != view.Version || p.Language != view.Page.Lang || p.SourceNonce != view.SourceNonce || p.Total != view.Total || p.PageSize != view.PageSize || p.PageSize <= 0 {
		return errors.New("guestbook pager changes original resolved context")
	}
	_, err := memberGuestbookURL(p.SourceLink, view.Page, MemberGuestbookPath, map[string]string{"action": "class", "touserid": view.TargetUserIDText, "ot": view.Order, "getTotal": strconv.FormatInt(view.Total, 10)}, false)
	if err != nil {
		return err
	}
	count := p.Total / p.PageSize
	if p.Total%p.PageSize != 0 {
		count++
	}
	top := view.CurrentPage
	if top > count {
		top = count
	} else if top < 1 {
		top = 1
	}
	bottom := view.CurrentPage
	if bottom < 1 {
		bottom = 1
	}
	if p.PageCount != count || p.TopPage != top || p.BottomPage != bottom || p.TopNext != top+1 || p.TopPrevious != top-1 || p.TopVisible != (count > 1) || p.TopWrapped != (count > 1 && !data.Text) || p.TopTextBreak != (count > 1 && data.Text) {
		return errors.New("guestbook TOP pager source witness changed")
	}
	copy := memberGuestbookPagerDisplay{MemberGuestbookPager: *p, TopNextURL: memberGuestbookPageURL(p.SourceLink, p.TopNext), TopPreviousURL: memberGuestbookPageURL(p.SourceLink, p.TopPrevious)}
	if count < 2 {
		if p.BottomVisible || p.LoadMore || p.Classic || p.NeedsNativeScript || p.Mode != "" || len(p.GETFields) != 0 {
			return errors.New("guestbook single-page source carries fabricated pagination")
		}
		data.PagerDisplay = &copy
		return nil
	}
	if p.BottomNext != bottom+1 || p.BottomPrevious != bottom-1 {
		return errors.New("guestbook bottom pager changes unclamped source page")
	}
	copy.NextURL = memberGuestbookPageURL(p.SourceLink, p.BottomNext)
	copy.PreviousURL = memberGuestbookPageURL(p.SourceLink, p.BottomPrevious)
	if p.Flag == "3" || p.Version == "3" {
		group := int64(8)
		if p.Version == "2" {
			group = 3
		}
		first := ((bottom+group-1)/group-1)*group + 1
		last := min(first+group-1, count)
		if p.Mode != "grouped" || !p.BottomVisible || !p.NeedsNativeScript || p.BottomPreviousVisible != (bottom > 1) || p.InputPage != bottom+1 || p.GroupFirst != first || p.GroupLast != last || p.Classic || p.TextForm || p.LoadMore || len(p.GETFields) != 0 {
			return errors.New("guestbook grouped source pager shape changed")
		}
		for n := first; n <= last; n++ {
			copy.Choices = append(copy.Choices, memberGuestbookPageChoice{n, memberGuestbookPageURL(p.SourceLink, n), n == bottom})
		}
	} else if p.Flag == "2" {
		if p.Mode != "select" || !p.BottomVisible || !p.NeedsNativeScript || !p.BottomPreviousVisible || p.SelectFirst != 1 || p.SelectLast != count || p.Classic || p.TextForm || p.LoadMore || len(p.GETFields) != 0 {
			return errors.New("guestbook select source pager shape changed")
		}
	} else {
		load := (p.Flag == "0" || p.Flag == "1") && !data.Text
		classic := p.Flag == "1" || strings.Contains(p.SourceLink, "classid=0")
		if p.Mode != "classic" || p.LoadMore != load || p.NeedsNativeScript != load || p.Classic != classic || p.BottomVisible != (load || classic) || p.BottomPreviousVisible != classic || p.BottomWrapped != (classic && !data.Text) || p.TextForm != (classic && data.Text) {
			return errors.New("guestbook classic/load-more source pager changed")
		}
		if classic {
			if p.InputPage != bottom {
				return errors.New("guestbook page input changes source current page")
			}
			u, _ := url.Parse(p.SourceLink)
			if data.Text {
				if len(p.GETFields) != 0 {
					return errors.New("guestbook TEXT source has fabricated GETFields")
				}
				for key, values := range u.Query() {
					copy.Hidden = append(copy.Hidden, NativeHiddenField{key, values[0]})
				}
			} else {
				q := url.Values{}
				for _, field := range p.GETFields {
					if len(q[field.Name]) > 0 || profileViewText(field.Name, field.Value) != nil {
						return errors.New("guestbook pager hidden duplicates source query")
					}
					q.Set(field.Name, field.Value)
				}
				if !reflect.DeepEqual(q, u.Query()) {
					return errors.New("guestbook pager GETFields differ from seven-argument source link")
				}
				copy.Hidden = append([]NativeHiddenField(nil), p.GETFields...)
			}
		} else if len(p.GETFields) != 0 {
			return errors.New("guestbook absent classic form carries hidden fields")
		}
	}
	if p.NeedsNativeScript && view.SourceNoncePending {
		copy.PendingReason = "original page nonce provider is not bound"
	}
	data.PagerDisplay = &copy
	return nil
}

func RenderMemberGuestbook(w io.Writer, view MemberGuestbookView) error {
	page := ClonePageContext(view.Page)
	if page.Navigation == nil || profileViewText(view.Version, page.SiteID, page.ClassID, page.SID, page.Lang, view.LPage, view.Order, view.TargetUserIDText, view.Face) != nil {
		return errors.New("guestbook resolved native page is missing")
	}
	data := memberGuestbookTemplateData{MemberGuestbookView: view, Text: view.Version == "1", FooterLinks: view.CustomLayout == nil || view.Version == "1", Title: "\u7559\u8a00\u677f", ScriptURL: MemberGuestbookScriptPath + "?v=" + MemberGuestbookAssetVersion}
	if !data.Text {
		data.ListStart = template.HTML("<!--listS-->")
		data.ListEnd = template.HTML("<!--listE-->")
	}
	if page.Lang != "0" && page.Lang != "1" {
		data.Title = "GuessBook"
	}
	custom := view.CustomLayout
	switch view.Outcome {
	case "DENIED":
		if view.Form != nil || view.Pager != nil || view.Entries != nil || len(view.OrderActions) != 0 || len(view.PendingSlots) != 0 || view.Info != "" || view.PublicError != "" || view.ListAttempted || view.ListReached {
			return errors.New("denied guestbook carries source payload")
		}
		var err error
		page, err = nativeDeniedPageContext(page)
		if err != nil {
			return err
		}
		custom = nil
		data.Text = false
		data.Denied = true
		data.FooterLinks = false
		data.Message = "\u6ca1\u6709\u6743\u9650\u3002"
	case "READY_SOURCE", "PENDING", "SOURCE_ERROR":
		if _, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(view.TargetUserIDText)); err != nil {
			return errors.New("guestbook source target ID is invalid")
		}
		var err error
		data.Message, err = memberGuestbookFeedback(view)
		if err != nil {
			return err
		}
		if err := memberGuestbookPrepareControls(view, &data); err != nil {
			return err
		}
		if err := memberGuestbookPrepareEntries(view, &data); err != nil {
			return err
		}
		if err := memberGuestbookPreparePager(view, &data); err != nil {
			return err
		}
		if err := memberGuestbookLink(view.Parent, view, "parent", MemberUserInfoPath, map[string]string{"touserid": view.TargetUserIDText}); err != nil {
			return err
		}
		if err := memberGuestbookLink(view.MyFile, view, "myfile", MyFilePath, nil); err != nil {
			return err
		}
		data.Parent.Label = "\u8fd4\u56de\u4e0a\u7ea7"
		data.MyFile.Label = "\u6211\u7684\u5730\u76d8"
		if data.Text {
			data.Tail, err = profileViewTail(view.TextTail, page, "")
			if err != nil {
				return err
			}
		} else if view.TextTail != nil {
			return errors.New("HTML guestbook carries a source TEXT tail")
		}
	default:
		return errors.New("guestbook outcome is not a renderable native source branch")
	}
	page.Stylesheets = append(page.Stylesheets, MemberGuestbookStylesheetPath+"?v="+MemberGuestbookAssetVersion)
	var err error
	data.Layout, err = newPageLayout(page, data.Title)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	if err := renderNativeLayout(&body, memberGuestbookTemplate, "member-guestbook.html", custom, nativeLayoutData{Layout: data.Layout, Page: data}); err != nil {
		return err
	}
	_, err = io.Copy(w, &body)
	return err
}

func ValidateMemberGuestbookView(view MemberGuestbookView) error {
	return RenderMemberGuestbook(io.Discard, view)
}
